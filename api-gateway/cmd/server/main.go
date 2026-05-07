package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cloudphone/api-gateway/internal/config"
	"github.com/cloudphone/api-gateway/internal/handler"
	"github.com/cloudphone/api-gateway/internal/middleware"
	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/repository"
	"github.com/cloudphone/api-gateway/internal/router"
	"github.com/cloudphone/api-gateway/internal/seed"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/cloudphone/api-gateway/internal/websocket"
	"github.com/cloudphone/api-gateway/pkg/agent"
	"github.com/cloudphone/api-gateway/pkg/database"
	"github.com/cloudphone/api-gateway/pkg/jwt"
	"github.com/cloudphone/api-gateway/pkg/loadbalancer"
	"github.com/cloudphone/api-gateway/pkg/logger"
	"github.com/cloudphone/api-gateway/pkg/mq"
	"github.com/cloudphone/api-gateway/pkg/redis"
	"github.com/cloudphone/api-gateway/pkg/registry"
	"github.com/cloudphone/api-gateway/pkg/storage"
	"github.com/gin-gonic/gin"
	"github.com/nats-io/nats.go"
	"go.uber.org/zap"
)

var (
	Version   = "dev"
	BuildTime = "unknown"
)

type app struct {
	cfg            *config.Config
	log            *zap.Logger
	db             *database.MongoDB
	storageAdapter storage.Storage
	bucketName     string
	jwtService     *jwt.JWTService
	agentClient    *agent.Client
	agentMgr       *agent.Manager
	redisClient    *redis.Client
	streamClient   *service.StreamClient
	natsClient     *mq.NATSClient
	streamLB       *loadbalancer.StreamLoadBalancer
	deviceService  *service.DeviceService
	agentService   *service.AgentService
	categoryRepo   repository.AppCategoryRepository
	wsHub          *websocket.Hub
}

func main() {
	cfg := config.Load()

	log := logger.NewZapLogger(cfg.Log.Level, cfg.Log.Format)
	defer log.Sync()
	zap.ReplaceGlobals(log)

	log.Info("Starting API Gateway",
		zap.String("version", Version),
		zap.String("build_time", BuildTime),
	)

	a := &app{cfg: cfg, log: log}

	db := a.initDatabase()
	defer db.Close()
	defer a.closeRedis()

	a.initStorage()
	a.initAgentManager()
	a.initRedis()
	a.initStreamClient()
	a.initNATSSubscription()

	repos := a.initRepositories()
	services := a.initServices(repos)
	a.deviceService = services.deviceService
	a.agentService = services.agentService
	a.categoryRepo = repos.appCategoryRepo
	a.wsHub = services.wsHub
	handlers := a.initHandlers(services)

	ginEngine := a.createEngine(handlers, a.jwtService, services.wsHub, services.deviceService)
	a.startServer(ginEngine)
}

func (a *app) initDatabase() *database.MongoDB {
	db, err := database.NewMongoDB(&a.cfg.Database)
	if err != nil {
		a.log.Fatal("Failed to connect to database", zap.Error(err))
	}
	a.db = db
	a.log.Info("Connected to MongoDB")

	userRepo := repository.NewUserRepository(db)
	ctx := context.Background()
	if err := seed.SeedDatabase(ctx, userRepo, a.log); err != nil {
		a.log.Warn("数据库种子数据初始化失败", zap.Error(err))
	}

	a.jwtService = jwt.NewJWTService(&a.cfg.JWT)

	return db
}

func (a *app) initStorage() {
	switch a.cfg.Storage.Type {
	case config.StorageTypeMinIO:
		minioClient, err := storage.NewMinIOStorage(&a.cfg.Storage.MinIO)
		if err != nil {
			a.log.Warn("Failed to connect to MinIO", zap.Error(err))
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := storage.InitializeBucket(ctx, minioClient, a.cfg.Storage.MinIO.Bucket); err != nil {
			a.log.Warn("Failed to initialize MinIO bucket", zap.Error(err))
		} else {
			a.log.Info("MinIO bucket initialized", zap.String("bucket", a.cfg.Storage.MinIO.Bucket))
		}
		cancel()
		a.storageAdapter = storage.NewMinIOStorageAdapter(minioClient)
		a.bucketName = a.cfg.Storage.MinIO.Bucket
		a.log.Info("Storage initialized", zap.String("type", "minio"))

	case config.StorageTypeCOS, config.StorageTypeOSS:
		a.log.Warn("Storage type not implemented yet", zap.String("type", string(a.cfg.Storage.Type)))

	default:
		a.log.Warn("Unknown storage type", zap.String("type", string(a.cfg.Storage.Type)))
	}
}

type repositories struct {
	userRepo        *repository.UserRepository
	agentRepo       *repository.AgentRepository
	deviceRepo      *repository.DeviceRepository
	backupRepo      *repository.BackupRepository
	transactionRepo *repository.TransactionRepository
	recycleRepo     *repository.RecycleRepository
	proxyRepo       *repository.ProxyRepository
	automationRepo  *repository.AutomationRepository
	fileLibraryRepo repository.FileLibraryRepository
	appCategoryRepo repository.AppCategoryRepository
	notificationRepo *repository.NotificationRepository
	apiKeyRepo      *repository.APIKeyRepository
	sessionRepo     *repository.SessionRepository
}

func (a *app) initRepositories() *repositories {
	return &repositories{
		userRepo:        repository.NewUserRepository(a.db),
		agentRepo:       repository.NewAgentRepository(a.db.Database, a.log),
		deviceRepo:      repository.NewDeviceRepository(a.db),
		backupRepo:      repository.NewBackupRepository(a.db),
		transactionRepo: repository.NewTransactionRepository(a.db),
		recycleRepo:     repository.NewRecycleRepository(a.db),
		proxyRepo:       repository.NewProxyRepository(a.db),
		automationRepo:  repository.NewAutomationRepository(a.db),
		fileLibraryRepo: repository.NewFileLibraryRepository(a.db),
		appCategoryRepo: repository.NewAppCategoryRepository(a.db),
		notificationRepo: repository.NewNotificationRepository(a.db),
		apiKeyRepo:      repository.NewAPIKeyRepository(a.db),
		sessionRepo:     repository.NewSessionRepository(a.db),
	}
}

func (a *app) initAgentManager() {
	client, err := agent.NewClient(agent.Config{
		NATSURL: a.cfg.NATS.URL,
		Timeout: 30 * time.Second,
	})
	if err != nil {
		a.log.Warn("Failed to create agent client", zap.Error(err))
		return
	}
	a.agentClient = client
	a.agentMgr = agent.NewManager(client)
	a.log.Info("Agent manager initialized")
}

func (a *app) initRedis() {
	client, err := redis.NewClient(redis.Config{URL: a.cfg.Redis.URL}, a.log)
	if err != nil {
		a.log.Warn("Failed to connect to Redis, using fallback mode", zap.Error(err))
		return
	}
	a.redisClient = client
	a.log.Info("Connected to Redis")
}

func (a *app) closeRedis() {
	if a.redisClient != nil {
		a.redisClient.Close()
	}
}

func (a *app) initStreamClient() {
	reg := registry.NewRegistry(a.cfg.NATS.URL, a.log)

	adapter := loadbalancer.NewRegistryAdapter(func(ctx context.Context, serviceName string) ([]*loadbalancer.Instance, error) {
		return reg.DiscoverLB(ctx, serviceName)
	})
	a.streamLB = loadbalancer.NewStreamLoadBalancer(adapter, loadbalancer.RoundRobin)

	if a.redisClient != nil {
		a.streamClient = service.NewStreamClientWithRedis(a.streamLB, a.cfg.JWT.Secret, a.redisClient.GetClient(), a.log)
		a.log.Info("StreamClient initialized with Redis")
	} else {
		a.streamClient = service.NewStreamClient(a.streamLB, a.cfg.JWT.Secret, a.log)
		a.log.Info("StreamClient initialized without Redis")
	}
}

func (a *app) initNATSSubscription() {
	natsClient, err := mq.NewNATSClient(&a.cfg.NATS)
	if err != nil {
		a.log.Warn("Failed to connect to NATS", zap.Error(err))
		return
	}
	a.natsClient = natsClient
	a.streamClient.SetNatsClient(natsClient)
	a.log.Info("NATS client initialized")

	ctx, cancel := context.WithCancel(context.Background())

	go func() {
		subject := "stream.session.request.*"
		sub, err := natsClient.GetConnection().Subscribe(subject, func(msg *nats.Msg) {
			a.handleSessionRequest(msg)
		})
		if err != nil {
			a.log.Error("Failed to subscribe to session requests", zap.Error(err))
			return
		}
		a.log.Info("Subscribed to Agent session requests", zap.String("subject", subject))
		<-ctx.Done()
		_ = sub.Unsubscribe()
	}()

	go func() {
		subject := "device.*.status"
		sub, err := natsClient.GetConnection().Subscribe(subject, func(msg *nats.Msg) {
			a.handleDeviceStatusNATS(msg)
		})
		if err != nil {
			a.log.Error("Failed to subscribe to device status", zap.Error(err))
			return
		}
		a.log.Info("Subscribed to device status updates", zap.String("subject", subject))
		<-ctx.Done()
		_ = sub.Unsubscribe()
	}()

	go func() {
		subject := "agent.heartbeat"
		sub, err := natsClient.GetConnection().Subscribe(subject, func(msg *nats.Msg) {
			a.handleAgentHeartbeat(msg)
		})
		if err != nil {
			a.log.Error("Failed to subscribe to agent heartbeat", zap.Error(err))
			return
		}
		a.log.Info("Subscribed to agent heartbeat", zap.String("subject", subject))
		<-ctx.Done()
		_ = sub.Unsubscribe()
	}()

	go func() {
		subject := "agent.register"
		sub, err := natsClient.GetConnection().Subscribe(subject, func(msg *nats.Msg) {
			a.handleAgentRegister(msg)
		})
		if err != nil {
			a.log.Error("Failed to subscribe to agent register", zap.Error(err))
			return
		}
		a.log.Info("Subscribed to agent register", zap.String("subject", subject))
		<-ctx.Done()
		_ = sub.Unsubscribe()
	}()

	go func() {
		subject := "agent.unregister"
		sub, err := natsClient.GetConnection().Subscribe(subject, func(msg *nats.Msg) {
			a.handleAgentUnregister(msg)
		})
		if err != nil {
			a.log.Error("Failed to subscribe to agent unregister", zap.Error(err))
			return
		}
		a.log.Info("Subscribed to agent unregister", zap.String("subject", subject))
		<-ctx.Done()
		_ = sub.Unsubscribe()
	}()

	_ = cancel
}

func (a *app) handleSessionRequest(msg *nats.Msg) {
	agentID := msg.Subject[len("stream.session.request."):]

	a.log.Info("Received session request from Agent", zap.String("agent_id", agentID))

	var req struct {
		DeviceID string `json:"device_id"`
		UserID   string `json:"user_id"`
	}
	if err := json.Unmarshal(msg.Data, &req); err != nil {
		a.log.Error("Failed to unmarshal session request", zap.Error(err))
		reply, _ := json.Marshal(map[string]interface{}{"success": false, "error": "invalid request format"})
		msg.Respond(reply)
		return
	}

	tokens, err := a.streamClient.GenerateSessionTokens(context.Background(), req.DeviceID, req.UserID, agentID, 30*time.Minute)
	if err != nil {
		a.log.Error("Failed to generate session tokens", zap.Error(err))
		reply, _ := json.Marshal(map[string]interface{}{"success": false, "error": err.Error()})
		msg.Respond(reply)
		return
	}

	a.log.Info("Generated new session tokens", zap.String("agent_id", agentID), zap.String("session_id", tokens.SessionID))

	reply, _ := json.Marshal(map[string]interface{}{
		"success":     true,
		"session_key": tokens.AgentToken,
		"stream_url":  tokens.AgentWSURL,
		"expires_at":  tokens.ExpiresAt,
	})
	msg.Respond(reply)
}

func (a *app) handleDeviceStatusNATS(msg *nats.Msg) {
	var data struct {
		DeviceID    string  `json:"device_id"`
		AgentID     string  `json:"agent_id"`
		Status      string  `json:"status"`
		ContainerID string  `json:"container_id"`
		AdbPort     float64 `json:"adb_port"`
		StreamPort  float64 `json:"stream_port"`
		Error       string  `json:"error"`
		Timestamp   string  `json:"timestamp"`
	}
	if err := json.Unmarshal(msg.Data, &data); err != nil {
		a.log.Error("Failed to unmarshal device status", zap.Error(err))
		return
	}

	if data.DeviceID == "" || data.Status == "" {
		return
	}

	ctx := context.Background()

	device, err := a.deviceService.GetDeviceByDeviceID(ctx, data.DeviceID)
	if err != nil || device == nil {
		return
	}

	adbPort := int(data.AdbPort)
	streamPort := int(data.StreamPort)

	if data.ContainerID != "" || adbPort > 0 || streamPort > 0 {
		if err := a.deviceService.UpdateDeviceStatusWithContainer(ctx, data.DeviceID, data.Status, data.ContainerID, adbPort, streamPort); err != nil {
			a.log.Error("Failed to update device status with container", zap.Error(err))
			return
		}
	} else {
		if err := a.deviceService.UpdateDeviceStatus(ctx, data.DeviceID, data.Status); err != nil {
			a.log.Error("Failed to update device status", zap.Error(err))
			return
		}
	}

	a.log.Info("Device status updated via NATS",
		zap.String("device_id", data.DeviceID),
		zap.String("status", data.Status),
		zap.String("container_id", data.ContainerID),
		zap.Int("adb_port", adbPort),
		zap.Int("stream_port", streamPort),
	)

	if a.wsHub != nil && !device.UserID.IsZero() {
		a.wsHub.BroadcastToUser(device.UserID.Hex(), map[string]interface{}{
			"type": "device_status",
			"data": map[string]interface{}{
				"device_id":    data.DeviceID,
				"status":       data.Status,
				"container_id": data.ContainerID,
				"adb_port":     adbPort,
				"stream_port":  streamPort,
			},
		})
	}
}

func (a *app) handleAgentHeartbeat(msg *nats.Msg) {
	if a.agentService == nil {
		return
	}

	var heartbeat service.AgentHeartbeat
	if err := json.Unmarshal(msg.Data, &heartbeat); err != nil {
		a.log.Error("Failed to unmarshal agent heartbeat", zap.Error(err))
		return
	}

	if heartbeat.AgentID == "" {
		return
	}

	ctx := context.Background()
	if err := a.agentService.UpdateHeartbeat(ctx, &heartbeat); err != nil {
		a.log.Error("Failed to update agent heartbeat",
			zap.Error(err),
			zap.String("agent_id", heartbeat.AgentID),
		)
		return
	}

	a.log.Debug("Agent heartbeat updated",
		zap.String("agent_id", heartbeat.AgentID),
		zap.Int("device_count", heartbeat.DeviceCount),
		zap.Int("running_count", heartbeat.RunningCount),
	)
}

func (a *app) handleAgentRegister(msg *nats.Msg) {
	if a.agentService == nil {
		return
	}

	var data struct {
		AgentID    string                 `json:"agent_id"`
		Name       string                 `json:"name"`
		Host       string                 `json:"host"`
		MaxDevices int                    `json:"max_devices"`
		Version    string                 `json:"version"`
		Labels     map[string]interface{} `json:"labels"`
		Timestamp  string                 `json:"timestamp"`
	}
	if err := json.Unmarshal(msg.Data, &data); err != nil {
		a.log.Error("Failed to unmarshal agent register", zap.Error(err))
		return
	}

	if data.AgentID == "" {
		return
	}

	ctx := context.Background()
	agent := &model.Agent{
		AgentID:       data.AgentID,
		Name:          data.Name,
		Host:          data.Host,
		Status:        "online",
		MaxDevices:    data.MaxDevices,
		Version:       data.Version,
		Labels:        data.Labels,
		LastHeartbeat: time.Now(),
	}

	if err := a.agentService.RegisterAgent(ctx, agent); err != nil {
		a.log.Error("Failed to register agent",
			zap.Error(err),
			zap.String("agent_id", data.AgentID),
		)
		return
	}

	a.log.Info("Agent registered via NATS",
		zap.String("agent_id", data.AgentID),
		zap.String("name", data.Name),
	)
}

func (a *app) handleAgentUnregister(msg *nats.Msg) {
	if a.agentService == nil {
		return
	}

	var data struct {
		AgentID   string `json:"agent_id"`
		Timestamp string `json:"timestamp"`
	}
	if err := json.Unmarshal(msg.Data, &data); err != nil {
		a.log.Error("Failed to unmarshal agent unregister", zap.Error(err))
		return
	}

	if data.AgentID == "" {
		return
	}

	ctx := context.Background()
	if err := a.agentService.UnregisterAgent(ctx, data.AgentID); err != nil {
		a.log.Error("Failed to unregister agent",
			zap.Error(err),
			zap.String("agent_id", data.AgentID),
		)
		return
	}

	a.log.Info("Agent unregistered via NATS", zap.String("agent_id", data.AgentID))
}

type services struct {
	authService        *service.AuthService
	userService        *service.UserService
	agentService       *service.AgentService
	deviceService      *service.DeviceService
	proxyService       *service.ProxyService
	groupService       *service.GroupService
	notificationService *service.NotificationService
	apiKeyService      *service.APIKeyService
	backupService      *service.BackupService
	recycleService     *service.RecycleService
	billingService     *service.BillingService
	automationService  *service.AutomationService
	fileLibraryService *service.FileLibraryService
	appMarketService   *service.AppMarketService
	backgroundTaskMgr  *service.BackgroundTaskManager
	wsHub              *websocket.Hub
}

func (a *app) initServices(r *repositories) *services {
	authService := service.NewAuthService(r.userRepo, r.sessionRepo, a.jwtService, nil)
	userService := service.NewUserService(r.userRepo)
	agentService := service.NewAgentService(r.agentRepo, a.log)
	deviceService := service.NewDeviceService(r.deviceRepo, r.userRepo, r.proxyRepo, a.agentMgr, nil)
	deviceService.SetAgentService(agentService)
	if a.storageAdapter != nil {
		deviceService.SetStorage(a.storageAdapter)
	}
	deviceService.SetStreamClient(a.streamClient)
	deviceService.SetDefaultAndroidImage(a.cfg.Agent.DefaultAndroidImage)

	proxyService := service.NewProxyService(r.proxyRepo)
	groupService := service.NewGroupService(r.deviceRepo)
	notificationService := service.NewNotificationService(r.notificationRepo, r.userRepo, nil, nil)
	apiKeyService := service.NewAPIKeyService(r.apiKeyRepo, r.userRepo)

	backupService := service.NewBackupServiceSimple(r.backupRepo, r.deviceRepo)
	if a.storageAdapter != nil {
		backupService.SetStorage(a.storageAdapter)
	}
	if a.bucketName != "" {
		backupService.SetBucketName(a.bucketName)
	}
	if a.agentClient != nil {
		backupService.SetAgentClient(a.agentClient)
	}

	recycleService := service.NewRecycleService(r.recycleRepo, r.deviceRepo, r.backupRepo, nil)
	billingService := service.NewBillingService(r.transactionRepo, r.userRepo)
	billingService.SetDB(a.db.Database)
	automationService := service.NewAutomationService(r.automationRepo, service.NewAgentCommander(a.agentMgr, r.deviceRepo))

	fileLibraryService := service.NewFileLibraryService(r.fileLibraryRepo, r.deviceRepo, r.userRepo, a.agentMgr)
	if a.storageAdapter != nil {
		fileLibraryService.SetStorage(a.storageAdapter)
		fileLibraryService.SetBucketName(a.bucketName)
	}

	appMarketService := service.NewAppMarketService(r.fileLibraryRepo, r.deviceRepo, a.agentMgr)
	if a.storageAdapter != nil {
		appMarketService.SetStorage(a.storageAdapter)
		appMarketService.SetBucketName(a.bucketName)
	}

	backgroundTaskMgr := service.NewBackgroundTaskManager()
	backgroundTaskMgr.SetCollection(a.db.Database.Collection("background_tasks"))

	wsHub := websocket.NewHub(a.log, deviceService)
	go wsHub.Run()

	return &services{
		authService:        authService,
		userService:        userService,
		agentService:       agentService,
		deviceService:      deviceService,
		proxyService:       proxyService,
		groupService:       groupService,
		notificationService: notificationService,
		apiKeyService:      apiKeyService,
		backupService:      backupService,
		recycleService:     recycleService,
		billingService:     billingService,
		automationService:  automationService,
		fileLibraryService: fileLibraryService,
		appMarketService:   appMarketService,
		backgroundTaskMgr:  backgroundTaskMgr,
		wsHub:              wsHub,
	}
}

func (a *app) initHandlers(s *services) *router.Handlers {
	return &router.Handlers{
		Auth:          handler.NewAuthHandler(s.authService),
		User:          handler.NewUserHandler(s.userService),
		Agent:         handler.NewAgentHandler(s.agentService, a.log),
		Device:        handler.NewDeviceHandler(s.deviceService, a.streamClient),
		StreamSession: handler.NewStreamSessionHandler(s.deviceService, a.streamClient, a.agentClient),
		DeviceGroup:   handler.NewDeviceGroupHandler(s.groupService),
		Backup:        handler.NewBackupHandler(s.backupService),
		Billing:       handler.NewBillingHandler(s.billingService),
		Recycle:       handler.NewRecycleHandler(s.recycleService),
		Proxy:         handler.NewProxyHandler(s.proxyService),
		Automation:    handler.NewAutomationHandler(s.automationService, s.deviceService),
		FileLibrary:   handler.NewFileLibraryHandler(s.fileLibraryService, s.backgroundTaskMgr),
		AppMarket:     handler.NewAppMarketHandler(s.appMarketService, s.fileLibraryService, s.backgroundTaskMgr, a.categoryRepo),
		Notification:  handler.NewNotificationHandler(s.notificationService),
		APIKey:        handler.NewAPIKeyHandler(s.apiKeyService),
		Security:      handler.NewSecurityHandler(nil),
	}
}

func (a *app) createEngine(handlers *router.Handlers, jwtService *jwt.JWTService, wsHub *websocket.Hub, deviceService *service.DeviceService) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()

	engine.Use(
		middleware.RequestID(),
		middleware.Logger(a.log),
		middleware.Recovery(a.log),
		middleware.CORS(),
	)

	wsHandler := websocket.NewHandler(wsHub, a.log, jwtService, deviceService)

	router.Setup(engine, handlers, jwtService, wsHandler)

	a.registerStreamRoutes(engine, jwtService)
	a.registerHealthRoutes(engine)

	return engine
}

func (a *app) registerStreamRoutes(engine *gin.Engine, jwtService *jwt.JWTService) {
	engine.GET("/api/v1/stream/assign", func(c *gin.Context) {
		token := c.GetHeader("Authorization")
		if token == "" {
			token = c.Query("token")
		}
		if token == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "token required"})
			return
		}
		if len(token) > 7 && token[:7] == "Bearer " {
			token = token[7:]
		}
		if _, err := jwtService.ParseToken(token); err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			return
		}

		deviceID := c.Query("device_id")
		if deviceID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "device_id required"})
			return
		}

		instance := a.streamLB.Select()
		if instance == nil {
			c.JSON(http.StatusOK, gin.H{
				"stream_url":   fmt.Sprintf("ws://%s/api/v1/ws/device/%s?token=%s", c.Request.Host, deviceID, token),
				"server_id":    "local",
				"load_balance": false,
			})
			return
		}

		streamURL := fmt.Sprintf("ws://%s/ws/device/%s?token=%s", instance.Address, deviceID, token)
		a.streamLB.IncrementConnections(instance.ID)

		c.JSON(http.StatusOK, gin.H{
			"stream_url":   streamURL,
			"server_id":    instance.ID,
			"load_balance": true,
		})
	})

	engine.GET("/api/v1/stream/servers", func(c *gin.Context) {
		instances := a.streamLB.GetAll()
		servers := make([]map[string]interface{}, len(instances))
		for i, inst := range instances {
			servers[i] = map[string]interface{}{"id": inst.ID, "address": inst.Address}
		}
		c.JSON(http.StatusOK, gin.H{"servers": servers, "count": len(servers)})
	})
}

func (a *app) registerHealthRoutes(engine *gin.Engine) {
	engine.GET("/ready", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := a.db.Client.Ping(ctx, nil); err != nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		c.Status(http.StatusOK)
	})
	engine.GET("/live", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
}

func (a *app) startServer(engine *gin.Engine) {
	addr := fmt.Sprintf("%s:%d", a.cfg.Server.Host, a.cfg.Server.Port)
	srv := &http.Server{
		Addr:         addr,
		Handler:      engine,
		ReadTimeout:  a.cfg.Server.ReadTimeout,
		WriteTimeout: a.cfg.Server.WriteTimeout,
		IdleTimeout:  a.cfg.Server.IdleTimeout,
	}

	go func() {
		a.log.Info("Server starting", zap.String("addr", addr))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			a.log.Fatal("Failed to start server", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	a.log.Info("Shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		a.log.Error("Server forced to shutdown", zap.Error(err))
	}

	a.log.Info("Server exited")
}
