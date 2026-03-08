// Package main Device Service
// 独立的设备管理服务，处理设备 CRUD、状态管理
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

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.uber.org/zap"

	"github.com/nats-io/nats.go"
)

var (
	Version   = "dev"
	BuildTime = "unknown"
)

// ==================== 配置 ====================

type Config struct {
	ServerPort int
	MongoURI   string
	MongoDB    string
	NATSURL    string
	LogLevel   string
}

func LoadConfig() *Config {
	return &Config{
		ServerPort: getEnvInt("SERVER_PORT", 8086),
		MongoURI:   getEnv("MONGO_URI", "mongodb://localhost:27017"),
		MongoDB:    getEnv("MONGO_DATABASE", "cloudphone"),
		NATSURL:    getEnv("NATS_URL", "nats://localhost:4222"),
		LogLevel:   getEnv("LOG_LEVEL", "info"),
	}
}

// ==================== 模型 ====================

type Device struct {
	ID          primitive.ObjectID `json:"id" bson:"_id"`
	DeviceID    string             `json:"device_id" bson:"device_id"`
	UserID      string             `json:"user_id" bson:"user_id"`
	Name        string             `json:"name" bson:"name"`
	Status      string             `json:"status" bson:"status"`
	AgentID     string             `json:"agent_id" bson:"agent_id"`
	Config      DeviceConfig       `json:"config" bson:"config"`
	CreatedAt   time.Time          `json:"created_at" bson:"created_at"`
	UpdatedAt   time.Time          `json:"updated_at" bson:"updated_at"`
	StartedAt   *time.Time         `json:"started_at,omitempty" bson:"started_at,omitempty"`
	StoppedAt   *time.Time         `json:"stopped_at,omitempty" bson:"stopped_at,omitempty"`
}

type DeviceConfig struct {
	CPU     int    `json:"cpu" bson:"cpu"`
	Memory  int    `json:"memory" bson:"memory"`
	Storage int    `json:"storage" bson:"storage"`
	Width   int    `json:"width" bson:"width"`
	Height  int    `json:"height" bson:"height"`
	DPI     int    `json:"dpi" bson:"dpi"`
	FPS     int    `json:"fps" bson:"fps"`
}

type CreateDeviceRequest struct {
	UserID string       `json:"user_id" binding:"required"`
	Name   string       `json:"name" binding:"required"`
	Config DeviceConfig `json:"config"`
}

type UpdateDeviceRequest struct {
	Name   string       `json:"name"`
	Config DeviceConfig `json:"config"`
}

// ==================== Device Service ====================

type DeviceService struct {
	db  *mongo.Database
	nc  *nats.Conn
	cfg *Config
	log *zap.Logger
}

func NewDeviceService(cfg *Config, log *zap.Logger) (*DeviceService, error) {
	// 连接 MongoDB
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(cfg.MongoURI))
	if err != nil {
		return nil, fmt.Errorf("failed to connect MongoDB: %w", err)
	}

	if err := client.Ping(ctx, nil); err != nil {
		return nil, fmt.Errorf("failed to ping MongoDB: %w", err)
	}

	// 连接 NATS
	nc, err := nats.Connect(cfg.NATSURL, nats.Name("device-service"))
	if err != nil {
		return nil, fmt.Errorf("failed to connect NATS: %w", err)
	}

	// 创建索引
	deviceCollection := client.Database(cfg.MongoDB).Collection("devices")
	indexes := []mongo.IndexModel{
		{Keys: bson.D{{Key: "device_id", Value: 1}}, Options: options.Index().SetUnique(true)},
		{Keys: bson.D{{Key: "user_id", Value: 1}}},
		{Keys: bson.D{{Key: "agent_id", Value: 1}}},
		{Keys: bson.D{{Key: "status", Value: 1}}},
	}
	_, err = deviceCollection.Indexes().CreateMany(ctx, indexes)
	if err != nil {
		log.Warn("Failed to create indexes", zap.Error(err))
	}

	log.Info("Connected to MongoDB", zap.String("database", cfg.MongoDB))
	log.Info("Connected to NATS", zap.String("url", cfg.NATSURL))

	return &DeviceService{
		db:  client.Database(cfg.MongoDB),
		nc:  nc,
		cfg: cfg,
		log: log,
	}, nil
}

// Create 创建设备
func (s *DeviceService) Create(ctx context.Context, req *CreateDeviceRequest) (*Device, error) {
	now := time.Now()
	device := Device{
		ID:        primitive.NewObjectID(),
		DeviceID:  generateDeviceID(),
		UserID:    req.UserID,
		Name:      req.Name,
		Status:    "pending",
		Config:    req.Config,
		CreatedAt: now,
		UpdatedAt: now,
	}

	// 设置默认配置
	if device.Config.CPU == 0 {
		device.Config.CPU = 2
	}
	if device.Config.Memory == 0 {
		device.Config.Memory = 2048
	}
	if device.Config.Storage == 0 {
		device.Config.Storage = 8192
	}
	if device.Config.Width == 0 {
		device.Config.Width = 1080
	}
	if device.Config.Height == 0 {
		device.Config.Height = 2340
	}
	if device.Config.DPI == 0 {
		device.Config.DPI = 443
	}
	if device.Config.FPS == 0 {
		device.Config.FPS = 30
	}

	collection := s.db.Collection("devices")
	_, err := collection.InsertOne(ctx, device)
	if err != nil {
		return nil, fmt.Errorf("failed to create device: %w", err)
	}

	// 发布设备创建事件
	s.publishEvent("device.created", map[string]interface{}{
		"device_id": device.DeviceID,
		"user_id":   device.UserID,
		"name":      device.Name,
	})

	s.log.Info("Device created", zap.String("device_id", device.DeviceID))

	return &device, nil
}

// Get 获取设备
func (s *DeviceService) Get(ctx context.Context, deviceID string) (*Device, error) {
	collection := s.db.Collection("devices")
	var device Device
	err := collection.FindOne(ctx, bson.M{"device_id": deviceID}).Decode(&device)
	if err != nil {
		return nil, fmt.Errorf("device not found")
	}
	return &device, nil
}

// GetByID 通过 ObjectID 获取设备
func (s *DeviceService) GetByID(ctx context.Context, id primitive.ObjectID) (*Device, error) {
	collection := s.db.Collection("devices")
	var device Device
	err := collection.FindOne(ctx, bson.M{"_id": id}).Decode(&device)
	if err != nil {
		return nil, fmt.Errorf("device not found")
	}
	return &device, nil
}

// List 列出设备
func (s *DeviceService) List(ctx context.Context, userID string, page, pageSize int64) ([]Device, int64, error) {
	collection := s.db.Collection("devices")

	filter := bson.M{}
	if userID != "" {
		filter["user_id"] = userID
	}

	// 计算总数
	total, err := collection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	// 分页查询
	opts := options.Find().
		SetSkip((page - 1) * pageSize).
		SetLimit(pageSize).
		SetSort(bson.D{{Key: "created_at", Value: -1}})

	cursor, err := collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)

	var devices []Device
	if err := cursor.All(ctx, &devices); err != nil {
		return nil, 0, err
	}

	return devices, total, nil
}

// Update 更新设备
func (s *DeviceService) Update(ctx context.Context, deviceID string, req *UpdateDeviceRequest) (*Device, error) {
	collection := s.db.Collection("devices")

	update := bson.M{
		"$set": bson.M{
			"updated_at": time.Now(),
		},
	}

	if req.Name != "" {
		update["$set"].(bson.M)["name"] = req.Name
	}
	if req.Config.CPU > 0 {
		update["$set"].(bson.M)["config.cpu"] = req.Config.CPU
	}
	if req.Config.Memory > 0 {
		update["$set"].(bson.M)["config.memory"] = req.Config.Memory
	}

	result, err := collection.UpdateOne(ctx, bson.M{"device_id": deviceID}, update)
	if err != nil {
		return nil, err
	}
	if result.MatchedCount == 0 {
		return nil, fmt.Errorf("device not found")
	}

	return s.Get(ctx, deviceID)
}

// Delete 删除设备
func (s *DeviceService) Delete(ctx context.Context, deviceID string) error {
	collection := s.db.Collection("devices")

	result, err := collection.DeleteOne(ctx, bson.M{"device_id": deviceID})
	if err != nil {
		return err
	}
	if result.DeletedCount == 0 {
		return fmt.Errorf("device not found")
	}

	// 发布设备删除事件
	s.publishEvent("device.deleted", map[string]interface{}{
		"device_id": deviceID,
	})

	s.log.Info("Device deleted", zap.String("device_id", deviceID))

	return nil
}

// UpdateStatus 更新设备状态
func (s *DeviceService) UpdateStatus(ctx context.Context, deviceID, status, agentID string) error {
	collection := s.db.Collection("devices")

	update := bson.M{
		"$set": bson.M{
			"status":     status,
			"updated_at": time.Now(),
		},
	}

	if agentID != "" {
		update["$set"].(bson.M)["agent_id"] = agentID
	}

	now := time.Now()
	switch status {
	case "running":
		update["$set"].(bson.M)["started_at"] = now
	case "stopped":
		update["$set"].(bson.M)["stopped_at"] = now
	}

	_, err := collection.UpdateOne(ctx, bson.M{"device_id": deviceID}, update)
	if err != nil {
		return err
	}

	// 发布状态变更事件
	s.publishEvent("device.status_changed", map[string]interface{}{
		"device_id": deviceID,
		"status":    status,
		"agent_id":  agentID,
	})

	s.log.Info("Device status updated",
		zap.String("device_id", deviceID),
		zap.String("status", status),
	)

	return nil
}

// AssignAgent 分配 Agent
func (s *DeviceService) AssignAgent(ctx context.Context, deviceID, agentID string) error {
	collection := s.db.Collection("devices")

	update := bson.M{
		"$set": bson.M{
			"agent_id":   agentID,
			"updated_at": time.Now(),
		},
	}

	_, err := collection.UpdateOne(ctx, bson.M{"device_id": deviceID}, update)
	return err
}

// publishEvent 发布事件
func (s *DeviceService) publishEvent(eventType string, payload map[string]interface{}) {
	event := map[string]interface{}{
		"event_id":   generateID(),
		"event_type": eventType,
		"timestamp":  time.Now().UTC(),
		"source":     "device-service",
		"payload":    payload,
	}
	data, _ := json.Marshal(event)
	s.nc.Publish("event."+eventType, data)
}

// ==================== HTTP Handlers ====================

type Handler struct {
	service *DeviceService
}

func NewHandler(service *DeviceService) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Create(c *gin.Context) {
	var req CreateDeviceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	device, err := h.service.Create(c.Request.Context(), &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, device)
}

func (h *Handler) Get(c *gin.Context) {
	deviceID := c.Param("id")
	device, err := h.service.Get(c.Request.Context(), deviceID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, device)
}

func (h *Handler) List(c *gin.Context) {
	userID := c.Query("user_id")
	page := int64(1)
	pageSize := int64(20)

	if p := c.Query("page"); p != "" {
		fmt.Sscanf(p, "%d", &page)
	}
	if ps := c.Query("page_size"); ps != "" {
		fmt.Sscanf(ps, "%d", &pageSize)
	}

	devices, total, err := h.service.List(c.Request.Context(), userID, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"devices":   devices,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

func (h *Handler) Update(c *gin.Context) {
	deviceID := c.Param("id")

	var req UpdateDeviceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	device, err := h.service.Update(c.Request.Context(), deviceID, &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, device)
}

func (h *Handler) Delete(c *gin.Context) {
	deviceID := c.Param("id")

	if err := h.service.Delete(c.Request.Context(), deviceID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "device deleted"})
}

func (h *Handler) UpdateStatus(c *gin.Context) {
	deviceID := c.Param("id")

	var req struct {
		Status  string `json:"status" binding:"required"`
		AgentID string `json:"agent_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.service.UpdateStatus(c.Request.Context(), deviceID, req.Status, req.AgentID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "status updated"})
}

// ==================== 主函数 ====================

func main() {
	cfg := LoadConfig()

	// 初始化日志
	log := initLogger(cfg.LogLevel)
	defer log.Sync()

	log.Info("Starting Device Service",
		zap.String("version", Version),
		zap.String("build_time", BuildTime),
	)

	// 创建服务
	service, err := NewDeviceService(cfg, log)
	if err != nil {
		log.Fatal("Failed to create device service", zap.Error(err))
	}

	// 创建 HTTP 服务
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	engine.Use(gin.Recovery())

	// CORS
	engine.Use(func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	})

	// 创建 Handler
	handler := NewHandler(service)

	// 公开路由
	engine.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":    "healthy",
			"version":   Version,
			"timestamp": time.Now().Format(time.RFC3339),
		})
	})

	devices := engine.Group("/devices")
	{
		devices.POST("", handler.Create)
		devices.GET("", handler.List)
		devices.GET("/:id", handler.Get)
		devices.PUT("/:id", handler.Update)
		devices.DELETE("/:id", handler.Delete)
		devices.PUT("/:id/status", handler.UpdateStatus)
	}

	// 内部 API (供其他服务调用)
	internal := engine.Group("/internal")
	{
		internal.POST("/devices", handler.Create)
		internal.GET("/devices/:id", handler.Get)
		internal.PUT("/devices/:id/status", handler.UpdateStatus)
		internal.PUT("/devices/:id/agent", func(c *gin.Context) {
			deviceID := c.Param("id")
			var req struct {
				AgentID string `json:"agent_id" binding:"required"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			if err := service.AssignAgent(c.Request.Context(), deviceID, req.AgentID); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"message": "agent assigned"})
		})
	}

	// 启动服务
	go func() {
		addr := fmt.Sprintf(":%d", cfg.ServerPort)
		log.Info("HTTP server starting", zap.String("addr", addr))
		if err := engine.Run(addr); err != nil {
			log.Error("HTTP server error", zap.Error(err))
		}
	}()

	// 等待中断信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info("Shutting down device service...")
}

func initLogger(level string) *zap.Logger {
	config := zap.NewProductionConfig()
	config.Level = zap.NewAtomicLevelAt(zap.InfoLevel)

	switch level {
	case "debug":
		config.Level = zap.NewAtomicLevelAt(zap.DebugLevel)
	case "warn":
		config.Level = zap.NewAtomicLevelAt(zap.WarnLevel)
	case "error":
		config.Level = zap.NewAtomicLevelAt(zap.ErrorLevel)
	}

	logger, _ := config.Build()
	return logger
}

func generateID() string {
	return fmt.Sprintf("id_%d", time.Now().UnixNano())
}

func generateDeviceID() string {
	return fmt.Sprintf("D%d", time.Now().UnixNano()%100000000)
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		var intVal int
		fmt.Sscanf(value, "%d", &intVal)
		return intVal
	}
	return defaultValue
}
