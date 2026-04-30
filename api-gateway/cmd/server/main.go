// Package main API Gateway 主入口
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

func main() {
	// 加载配置
	cfg := config.Load()

	// 初始化日志
	log := logger.NewZapLogger(cfg.Log.Level, cfg.Log.Format)
	defer log.Sync()
	zap.ReplaceGlobals(log)

	log.Info("Starting API Gateway",
		zap.String("version", Version),
		zap.String("build_time", BuildTime),
	)

	// 连接数据库
	db, err := database.NewMongoDB(&cfg.Database)
	if err != nil {
		log.Fatal("Failed to connect to database", zap.Error(err))
	}
	defer db.Close()

	log.Info("Connected to MongoDB")

	// 初始化 Repository
	userRepo := repository.NewUserRepository(db)
	agentRepo := repository.NewAgentRepository(db.Database, log)

	// 初始化数据库种子数据
	ctx := context.Background()
	if err := seed.SeedDatabase(ctx, userRepo, log); err != nil {
		log.Warn("数据库种子数据初始化失败", zap.Error(err))
	}

	// 初始化依赖
	jwtService := jwt.NewJWTService(&cfg.JWT)

	// 初始化 Repository
	deviceRepo := repository.NewDeviceRepository(db)
	backupRepo := repository.NewBackupRepository(db)
	transactionRepo := repository.NewTransactionRepository(db)
	recycleRepo := repository.NewRecycleRepository(db)
	proxyRepo := repository.NewProxyRepository(db)
	automationRepo := repository.NewAutomationRepository(db)
	fileLibraryRepo := repository.NewFileLibraryRepository(db)
	notificationRepo := repository.NewNotificationRepository(db)
	apiKeyRepo := repository.NewAPIKeyRepository(db)

	// 初始化存储
	var storageAdapter storage.Storage
	var bucketName string

	switch cfg.Storage.Type {
	case config.StorageTypeMinIO:
		minioClient, err := storage.NewMinIOStorage(&cfg.Storage.MinIO)
		if err != nil {
			log.Warn("Failed to connect to MinIO, backup service will run in degraded mode",
				zap.Error(err),
				zap.String("endpoint", cfg.Storage.MinIO.Endpoint),
			)
		} else {
			// 初始化存储桶
			initCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			if err := storage.InitializeBucket(initCtx, minioClient, cfg.Storage.MinIO.Bucket); err != nil {
				log.Warn("Failed to initialize MinIO bucket",
					zap.Error(err),
					zap.String("bucket", cfg.Storage.MinIO.Bucket),
				)
			} else {
				log.Info("MinIO bucket initialized",
					zap.String("bucket", cfg.Storage.MinIO.Bucket),
				)
			}
			cancel()
			storageAdapter = storage.NewMinIOStorageAdapter(minioClient)
			bucketName = cfg.Storage.MinIO.Bucket
		}
		log.Info("Storage initialized", zap.String("type", "minio"))

	case config.StorageTypeCOS:
		// TODO: 实现 COS 存储适配器
		log.Warn("COS storage not implemented yet, using MinIO fallback")

	case config.StorageTypeOSS:
		// TODO: 实现 OSS 存储适配器
		log.Warn("OSS storage not implemented yet, using MinIO fallback")

	default:
		log.Warn("Unknown storage type, backup service will run in degraded mode",
			zap.String("type", string(cfg.Storage.Type)),
		)
	}

	// 初始化 Repository
	sessionRepo := repository.NewSessionRepository(db)

	// 初始化 Service (使用 nil 作为未实现的依赖)
	authService := service.NewAuthService(userRepo, sessionRepo, jwtService, nil)
	userService := service.NewUserService(userRepo)

	// 初始化 AgentService 和调度器
	agentService := service.NewAgentService(agentRepo, log)

	// 初始化 Agent Manager (用于与 Agent 通信)
	agentClient, err := agent.NewClient(agent.Config{
		NATSURL: cfg.NATS.URL,
		Timeout: 30 * time.Second,
	})
	if err != nil {
		log.Warn("Failed to create agent client, device operations may fail", zap.Error(err))
	}
	var agentMgr *agent.Manager
	if agentClient != nil {
		agentMgr = agent.NewManager(agentClient)
		log.Info("Agent manager initialized")
	}

	deviceService := service.NewDeviceService(deviceRepo, userRepo, proxyRepo, agentMgr, nil)
	deviceService.SetAgentService(agentService)
	if storageAdapter != nil {
		deviceService.SetStorage(storageAdapter)
	}

	proxyService := service.NewProxyService(proxyRepo)
	groupService := service.NewGroupService(deviceRepo)
	notificationService := service.NewNotificationService(notificationRepo, userRepo, nil, nil)
	apiKeyService := service.NewAPIKeyService(apiKeyRepo, userRepo)

	// 初始化 BackupService 并设置存储
	backupService := service.NewBackupServiceSimple(backupRepo, deviceRepo)
	if storageAdapter != nil {
		backupService.SetStorage(storageAdapter)
	}
	if bucketName != "" {
		backupService.SetBucketName(bucketName)
	}
	// 设置 Agent 客户端用于备份/还原命令
	if agentClient != nil {
		backupService.SetAgentClient(agentClient)
	}

	recycleService := service.NewRecycleService(recycleRepo, deviceRepo, backupRepo, nil)
	billingService := service.NewBillingService(transactionRepo, userRepo)
	billingService.SetDB(db.Database)
	automationService := service.NewAutomationService(automationRepo, service.NewAgentCommander(agentMgr, deviceRepo))

	// 初始化 Redis 客户端 (用于分布式锁)
	var redisClient *redis.Client
	redisClient, err = redis.NewClient(redis.Config{URL: cfg.Redis.URL}, log)
	if err != nil {
		log.Warn("Failed to connect to Redis, device lock will use fallback mode",
			zap.Error(err),
			zap.String("url", cfg.Redis.URL),
		)
	} else {
		defer redisClient.Close()
		log.Info("Connected to Redis for distributed lock")
	}

	// 初始化服务注册表和 Stream Server 负载均衡器
	reg := registry.NewRegistry(cfg.NATS.URL, log)
	defer reg.Close()

	// 创建负载均衡器适配器
	adapter := loadbalancer.NewRegistryAdapter(func(ctx context.Context, serviceName string) ([]*loadbalancer.Instance, error) {
		return reg.DiscoverLB(ctx, serviceName)
	})
	streamLB := loadbalancer.NewStreamLoadBalancer(adapter, loadbalancer.RoundRobin)

	// 初始化 Stream Client (用于生成 JWT session token)
	var streamClient *service.StreamClient
	if redisClient != nil {
		streamClient = service.NewStreamClientWithRedis(streamLB, cfg.JWT.Secret, redisClient.GetClient(), log)
		log.Info("StreamClient initialized with Redis distributed lock")
	} else {
		streamClient = service.NewStreamClient(streamLB, cfg.JWT.Secret, log)
		log.Info("StreamClient initialized without Redis (fallback mode)")
	}

	// 初始化 NATS 客户端用于发送命令到 Agent
	natsClient, err := mq.NewNATSClient(&cfg.NATS)
	if err != nil {
		log.Warn("Failed to connect to NATS, stream commands will not be sent to Agent",
			zap.Error(err),
			zap.String("url", cfg.NATS.URL),
		)
	} else {
		streamClient.SetNatsClient(natsClient)
		log.Info("NATS client initialized for stream commands")

		// 订阅 Agent 的 session 请求 - 用于 Agent 重连时获取新的 session_key
		go func() {
			subject := "stream.session.request.*"
			sub, err := natsClient.GetConnection().Subscribe(subject, func(msg *nats.Msg) {
				// 从 subject 中提取 agent_id
				// subject 格式: stream.session.request.{agent_id}
				agentID := msg.Subject[len("stream.session.request."):]

				log.Info("Received session request from Agent",
					zap.String("agent_id", agentID),
					zap.String("subject", msg.Subject),
				)

				// 解析请求
				var req struct {
					DeviceID string `json:"device_id"`
					UserID   string `json:"user_id"`
				}
				if err := json.Unmarshal(msg.Data, &req); err != nil {
					log.Error("Failed to unmarshal session request", zap.Error(err))
					reply := map[string]interface{}{
						"success": false,
						"error":   "invalid request format",
					}
					replyData, _ := json.Marshal(reply)
					msg.Respond(replyData)
					return
				}

				// 生成新的 session tokens
				ctx := context.Background()
				tokens, err := streamClient.GenerateSessionTokens(ctx, req.DeviceID, req.UserID, agentID, 30*time.Minute)
				if err != nil {
					log.Error("Failed to generate session tokens",
						zap.Error(err),
						zap.String("device_id", req.DeviceID),
						zap.String("agent_id", agentID),
					)
					reply := map[string]interface{}{
						"success": false,
						"error":   err.Error(),
					}
					replyData, _ := json.Marshal(reply)
					msg.Respond(replyData)
					return
				}

				log.Info("Generated new session tokens for Agent",
					zap.String("agent_id", agentID),
					zap.String("device_id", req.DeviceID),
					zap.String("session_id", tokens.SessionID),
				)

				// 返回新的 session_key
				reply := map[string]interface{}{
					"success":     true,
					"session_key": tokens.AgentToken,
					"stream_url":  tokens.AgentWSURL,
					"expires_at":  tokens.ExpiresAt,
				}
				replyData, err := json.Marshal(reply)
				if err != nil {
					log.Error("Failed to marshal session response", zap.Error(err))
					return
				}

				if err := msg.Respond(replyData); err != nil {
					log.Error("Failed to respond to session request", zap.Error(err))
				}
			})

			if err != nil {
				log.Error("Failed to subscribe to session requests", zap.Error(err))
			} else {
				log.Info("Subscribed to Agent session requests", zap.String("subject", subject))
			}

			// 保持订阅活跃，直到程序退出
			<-make(chan struct{})
			_ = sub
		}()
	}

	deviceService.SetStreamClient(streamClient) // 注入 StreamClient
	deviceService.SetDefaultAndroidImage(cfg.Agent.DefaultAndroidImage) // 设置默认镜像

	log.Info("Stream load balancer initialized")

	// 初始化 Handler
	authHandler := handler.NewAuthHandler(authService)
	userHandler := handler.NewUserHandler(userService)
	agentHandler := handler.NewAgentHandler(agentService, log)
	deviceHandler := handler.NewDeviceHandler(deviceService, streamClient)
	backupHandler := handler.NewBackupHandler(backupService)
	recycleHandler := handler.NewRecycleHandler(recycleService)
	proxyHandler := handler.NewProxyHandler(proxyService)
	billingHandler := handler.NewBillingHandler(billingService)
	streamSessionHandler := handler.NewStreamSessionHandler(deviceService, streamClient, agentClient)
	automationHandler := handler.NewAutomationHandler(automationService, deviceService)
	deviceGroupHandler := handler.NewDeviceGroupHandler(groupService)

	fileLibraryService := service.NewFileLibraryService(fileLibraryRepo, deviceRepo, userRepo, agentMgr)
	if storageAdapter != nil {
		fileLibraryService.SetStorage(storageAdapter)
		fileLibraryService.SetBucketName("cloudphone")
	}
	// 初始化应用市场服务
	appMarketService := service.NewAppMarketService(fileLibraryRepo, deviceRepo, agentMgr)
	if storageAdapter != nil {
		appMarketService.SetStorage(storageAdapter)
		appMarketService.SetBucketName("cloudphone")
	}
	// 初始化后台任务管理器（应用安装 + 文件推送）
	backgroundTaskMgr := service.NewBackgroundTaskManager()
	backgroundTaskMgr.SetCollection(db.Database.Collection("background_tasks"))
	appMarketHandler := handler.NewAppMarketHandler(appMarketService, fileLibraryService, backgroundTaskMgr)
	fileLibraryHandler := handler.NewFileLibraryHandler(fileLibraryService, backgroundTaskMgr)

	// 初始化 WebSocket Hub 和 Handler (本地模式，兼容单机部署)
	wsHub := websocket.NewHub(log, deviceService)
	go wsHub.Run()
	wsHandler := websocket.NewHandler(wsHub, log, jwtService, deviceService)

	// 创建 Gin 引擎
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()

	// 全局中间件
	engine.Use(
		middleware.RequestID(),
		middleware.Logger(log),
		middleware.Recovery(log),
		middleware.CORS(),
	)

	// 注册路由
	router.Setup(engine, &router.Handlers{
		Auth:          authHandler,
		User:          userHandler,
		Agent:         agentHandler,
		Device:        deviceHandler,
		StreamSession: streamSessionHandler,
		DeviceGroup:   deviceGroupHandler,
		Backup:        backupHandler,
		Billing:       billingHandler,
		Recycle:       recycleHandler,
		Proxy:         proxyHandler,
		Automation:    automationHandler,
		FileLibrary:   fileLibraryHandler,
		AppMarket:     appMarketHandler,
		Notification:  handler.NewNotificationHandler(notificationService),
		APIKey:        handler.NewAPIKeyHandler(apiKeyService),
		Security:      handler.NewSecurityHandler(nil),
	}, jwtService, wsHandler)

	// ==================== Stream Server 分配 API ====================

	// 获取分配的 Stream Server
	engine.GET("/api/v1/stream/assign", func(c *gin.Context) {
		// 验证用户
		token := c.GetHeader("Authorization")
		if token == "" {
			token = c.Query("token")
		}
		if token == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "token required"})
			return
		}

		// 去掉 Bearer 前缀
		if len(token) > 7 && token[:7] == "Bearer " {
			token = token[7:]
		}

		_, err := jwtService.ParseToken(token)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			return
		}

		// 获取设备 ID
		deviceID := c.Query("device_id")
		if deviceID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "device_id required"})
			return
		}

		// 选择一个 Stream Server
		instance := streamLB.Select()
		if instance == nil {
			// 没有可用的 Stream Server，返回本地地址（兼容单机模式）
			c.JSON(http.StatusOK, gin.H{
				"stream_url":   fmt.Sprintf("ws://%s/api/v1/ws/device/%s?token=%s", c.Request.Host, deviceID, token),
				"server_id":    "local",
				"load_balance": false,
			})
			return
		}

		// 返回 Stream Server 地址
		streamURL := fmt.Sprintf("ws://%s/ws/device/%s?token=%s", instance.Address, deviceID, token)

		// 增加连接计数
		streamLB.IncrementConnections(instance.ID)

		c.JSON(http.StatusOK, gin.H{
			"stream_url":   streamURL,
			"server_id":    instance.ID,
			"load_balance": true,
		})
	})

	// 获取所有 Stream Server 状态
	engine.GET("/api/v1/stream/servers", func(c *gin.Context) {
		instances := streamLB.GetAll()
		servers := make([]map[string]interface{}, len(instances))
		for i, inst := range instances {
			servers[i] = map[string]interface{}{
				"id":      inst.ID,
				"address": inst.Address,
			}
		}
		c.JSON(http.StatusOK, gin.H{
			"servers": servers,
			"count":   len(servers),
		})
	})

	// 就绪检查
	engine.GET("/ready", func(c *gin.Context) {
		// 检查数据库连接
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		if err := db.Client.Ping(ctx, nil); err != nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		c.Status(http.StatusOK)
	})

	// 存活检查
	engine.GET("/live", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	// 启动服务器
	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	srv := &http.Server{
		Addr:         addr,
		Handler:      engine,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	// 优雅关闭
	go func() {
		log.Info("Server starting", zap.String("addr", addr))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal("Failed to start server", zap.Error(err))
		}
	}()

	// 等待中断信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info("Shutting down server...")

	// 给 30 秒时间处理未完成的请求
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Error("Server forced to shutdown", zap.Error(err))
	}

	log.Info("Server exited")
}
