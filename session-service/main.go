// Package main Session Service - 会话管理服务
// 负责会话生命周期、连接管理、计费统计
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/nats-io/nats.go"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.uber.org/zap"
)

// Config 配置
type Config struct {
	ServerPort   string
	MongoURI     string
	RedisAddr    string
	NATSURL      string
	JWTSecret    string
	DatabaseName string
}

// Session 会话
type Session struct {
	ID          primitive.ObjectID `json:"id" bson:"_id,omitempty"`
	UserID      primitive.ObjectID `json:"user_id" bson:"user_id"`
	DeviceID    primitive.ObjectID `json:"device_id" bson:"device_id"`
	Status      string             `json:"status" bson:"status"` // active, paused, ended
	StartedAt   time.Time          `json:"started_at" bson:"started_at"`
	EndedAt     *time.Time         `json:"ended_at,omitempty" bson:"ended_at,omitempty"`
	Duration    int64              `json:"duration" bson:"duration"` // 秒
	AgentID     string             `json:"agent_id" bson:"agent_id"`
	StreamToken string             `json:"-" bson:"-"` // 不存储到数据库
}

// SessionService 会话服务
type SessionService struct {
	config  *Config
	log     *zap.Logger
	db      *mongo.Client
	redis   *redis.Client
	nc      *nats.Conn
	sessions *mongo.Collection
}

// SessionClaims JWT Claims for session token
type SessionClaims struct {
	UserID    string `json:"user_id"`
	DeviceID  string `json:"device_id"`
	SessionID string `json:"session_id"`
	jwt.RegisteredClaims
}

func main() {
	// 初始化日志
	log, _ := zap.NewProduction()
	defer log.Sync()

	// 加载配置
	cfg := loadConfig()

	log.Info("Starting Session Service",
		zap.String("port", cfg.ServerPort),
	)

	// 初始化服务
	svc, err := NewSessionService(cfg, log)
	if err != nil {
		log.Fatal("Failed to initialize service", zap.Error(err))
	}
	defer svc.Close()

	// 启动会话清理协程
	go svc.cleanupExpiredSessions()

	// 启动 NATS 订阅
	go svc.subscribeToEvents()

	// 启动 HTTP 服务器
	svc.startServer()
}

func loadConfig() *Config {
	return &Config{
		ServerPort:   getEnv("SERVER_PORT", "8087"),
		MongoURI:     getEnv("MONGO_URI", "mongodb://localhost:27017"),
		RedisAddr:    getEnv("REDIS_ADDR", "localhost:6379"),
		NATSURL:      getEnv("NATS_URL", "nats://localhost:4222"),
		JWTSecret:    getEnv("JWT_SECRET", "your-secret-key"),
		DatabaseName: getEnv("DATABASE_NAME", "cloudphone"),
	}
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

// NewSessionService 创建会话服务
func NewSessionService(cfg *Config, log *zap.Logger) (*SessionService, error) {
	// 连接 MongoDB
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(cfg.MongoURI))
	if err != nil {
		return nil, fmt.Errorf("failed to connect to MongoDB: %w", err)
	}

	// 连接 Redis
	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: "",
		DB:       0,
	})

	// 连接 NATS
	nc, err := nats.Connect(cfg.NATSURL)
	if err != nil {
		log.Warn("NATS connection failed, running in degraded mode", zap.Error(err))
	}

	return &SessionService{
		config:   cfg,
		log:      log,
		db:       client,
		redis:    rdb,
		nc:       nc,
		sessions: client.Database(cfg.DatabaseName).Collection("sessions"),
	}, nil
}

// Close 关闭连接
func (s *SessionService) Close() {
	if s.db != nil {
		s.db.Disconnect(context.Background())
	}
	if s.redis != nil {
		s.redis.Close()
	}
	if s.nc != nil {
		s.nc.Close()
	}
}

// CreateSession 创建会话
func (s *SessionService) CreateSession(c *gin.Context) {
	var req struct {
		DeviceID string `json:"device_id" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 获取用户 ID (从 JWT 中间件设置)
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	deviceOID, _ := primitive.ObjectIDFromHex(req.DeviceID)
	userOID, _ := primitive.ObjectIDFromHex(userID.(string))

	// 创建会话
	session := &Session{
		UserID:    userOID,
		DeviceID:  deviceOID,
		Status:    "active",
		StartedAt: time.Now(),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	result, err := s.sessions.InsertOne(ctx, session)
	if err != nil {
		s.log.Error("Failed to create session", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create session"})
		return
	}

	session.ID = result.InsertedID.(primitive.ObjectID)

	// 生成 JWT session token
	token, err := s.generateSessionToken(session)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate token"})
		return
	}

	// 缓存会话到 Redis
	s.cacheSession(session)

	// 发布会话创建事件
	s.publishEvent("session.created", session)

	c.JSON(http.StatusCreated, gin.H{
		"session_id":    session.ID.Hex(),
		"session_token": token,
		"status":        session.Status,
		"started_at":    session.StartedAt,
	})
}

// EndSession 结束会话
func (s *SessionService) EndSession(c *gin.Context) {
	sessionID := c.Param("id")

	oid, err := primitive.ObjectIDFromHex(sessionID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid session id"})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	now := time.Now()
	update := bson.M{
		"$set": bson.M{
			"status":   "ended",
			"ended_at": now,
		},
	}

	result, err := s.sessions.UpdateByID(ctx, oid, update)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to end session"})
		return
	}

	if result.MatchedCount == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}

	// 删除 Redis 缓存
	s.redis.Del(ctx, "session:"+sessionID)

	// 发布会话结束事件
	s.publishEvent("session.ended", map[string]interface{}{
		"session_id": sessionID,
		"ended_at":   now,
	})

	c.JSON(http.StatusOK, gin.H{"message": "session ended"})
}

// GetSession 获取会话详情
func (s *SessionService) GetSession(c *gin.Context) {
	sessionID := c.Param("id")

	// 先从 Redis 缓存读取
	ctx := context.Background()
	cached, err := s.redis.Get(ctx, "session:"+sessionID).Result()
	if err == nil {
		var session Session
		if json.Unmarshal([]byte(cached), &session) == nil {
			c.JSON(http.StatusOK, session)
			return
		}
	}

	// 从数据库读取
	oid, _ := primitive.ObjectIDFromHex(sessionID)
	var session Session
	err = s.sessions.FindOne(ctx, bson.M{"_id": oid}).Decode(&session)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}

	c.JSON(http.StatusOK, session)
}

// ListSessions 列出用户会话
func (s *SessionService) ListSessions(c *gin.Context) {
	userID, _ := c.Get("user_id")
	userOID, _ := primitive.ObjectIDFromHex(userID.(string))

	status := c.Query("status")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	skip := (page - 1) * limit

	ctx := context.Background()
	filter := bson.M{"user_id": userOID}
	if status != "" {
		filter["status"] = status
	}

	// 查询总数
	total, _ := s.sessions.CountDocuments(ctx, filter)

	// 查询列表
	opts := options.Find().
		SetSort(bson.D{{Key: "started_at", Value: -1}}).
		SetSkip(int64(skip)).
		SetLimit(int64(limit))

	cursor, err := s.sessions.Find(ctx, filter, opts)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	defer cursor.Close(ctx)

	var sessions []Session
	cursor.All(ctx, &sessions)

	c.JSON(http.StatusOK, gin.H{
		"sessions": sessions,
		"total":    total,
		"page":     page,
		"limit":    limit,
	})
}

// GetActiveSession 获取设备的活跃会话
func (s *SessionService) GetActiveSession(c *gin.Context) {
	deviceID := c.Param("device_id")

	// 从 Redis 查找活跃会话
	ctx := context.Background()
	sessionKey := "device:session:" + deviceID
	sessionID, err := s.redis.Get(ctx, sessionKey).Result()
	if err == nil {
		// 获取会话详情
		cached, err := s.redis.Get(ctx, "session:"+sessionID).Result()
		if err == nil {
			var session Session
			if json.Unmarshal([]byte(cached), &session) == nil {
				c.JSON(http.StatusOK, session)
				return
			}
		}
	}

	// 从数据库查询
	deviceOID, _ := primitive.ObjectIDFromHex(deviceID)
	var session Session
	err = s.sessions.FindOne(ctx, bson.M{
		"device_id": deviceOID,
		"status":    "active",
	}).Decode(&session)

	if err != nil {
		if err == mongo.ErrNoDocuments {
			c.JSON(http.StatusOK, gin.H{"session": nil})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}

	c.JSON(http.StatusOK, session)
}

// generateSessionToken 生成会话 JWT Token
func (s *SessionService) generateSessionToken(session *Session) (string, error) {
	claims := SessionClaims{
		UserID:    session.UserID.Hex(),
		DeviceID:  session.DeviceID.Hex(),
		SessionID: session.ID.Hex(),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "cloudphone-session",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.config.JWTSecret))
}

// cacheSession 缓存会话到 Redis
func (s *SessionService) cacheSession(session *Session) {
	ctx := context.Background()
	data, _ := json.Marshal(session)

	// 缓存会话详情
	s.redis.Set(ctx, "session:"+session.ID.Hex(), data, 24*time.Hour)

	// 缓存设备-会话映射
	s.redis.Set(ctx, "device:session:"+session.DeviceID.Hex(), session.ID.Hex(), 24*time.Hour)
}

// publishEvent 发布事件到 NATS
func (s *SessionService) publishEvent(subject string, data interface{}) {
	if s.nc == nil {
		return
	}

	event := map[string]interface{}{
		"event_id":      primitive.NewObjectID().Hex(),
		"event_type":    subject,
		"data":          data,
		"timestamp":     time.Now(),
		"correlation_id": "",
	}

	payload, _ := json.Marshal(event)
	s.nc.Publish(subject, payload)
}

// subscribeToEvents 订阅 NATS 事件
func (s *SessionService) subscribeToEvents() {
	if s.nc == nil {
		return
	}

	// 订阅设备断开事件，自动结束会话
	s.nc.Subscribe("device.disconnected", func(msg *nats.Msg) {
		var event struct {
			Data struct {
				DeviceID string `json:"device_id"`
			} `json:"data"`
		}

		if err := json.Unmarshal(msg.Data, &event); err != nil {
			return
		}

		// 结束该设备的活跃会话
		ctx := context.Background()
		deviceOID, _ := primitive.ObjectIDFromHex(event.Data.DeviceID)
		now := time.Now()

		s.sessions.UpdateMany(ctx, bson.M{
			"device_id": deviceOID,
			"status":    "active",
		}, bson.M{
			"$set": bson.M{
				"status":   "ended",
				"ended_at": now,
			},
		})
	})
}

// cleanupExpiredSessions 清理过期会话
func (s *SessionService) cleanupExpiredSessions() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		ctx := context.Background()

		// 结束超过 24 小时的活跃会话
		cutoff := time.Now().Add(-24 * time.Hour)
		now := time.Now()

		result, err := s.sessions.UpdateMany(ctx, bson.M{
			"status":     "active",
			"started_at": bson.M{"$lt": cutoff},
		}, bson.M{
			"$set": bson.M{
				"status":   "ended",
				"ended_at": now,
			},
		})

		if err == nil && result.ModifiedCount > 0 {
			s.log.Info("Cleaned up expired sessions",
				zap.Int64("count", result.ModifiedCount),
			)
		}
	}
}

// startServer 启动 HTTP 服务器
func (s *SessionService) startServer() {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())

	// 健康检查
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok", "service": "session"})
	})

	// API 路由
	api := r.Group("/api/v1")
	{
		// 需要认证的路由
		sessions := api.Group("/sessions")
		sessions.Use(s.authMiddleware())
		{
			sessions.POST("", s.CreateSession)
			sessions.GET("", s.ListSessions)
			sessions.GET("/:id", s.GetSession)
			sessions.DELETE("/:id", s.EndSession)
		}

		// 设备活跃会话
		devices := api.Group("/devices")
		devices.Use(s.authMiddleware())
		{
			devices.GET("/:device_id/active-session", s.GetActiveSession)
		}

		// 内部服务调用 (不需要认证)
		internal := api.Group("/internal")
		{
			internal.POST("/validate-token", s.ValidateToken)
		}
	}

	// 优雅关闭
	srv := &http.Server{
		Addr:    ":" + s.config.ServerPort,
		Handler: r,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			s.log.Fatal("Failed to start server", zap.Error(err))
		}
	}()

	s.log.Info("Session Service started", zap.String("port", s.config.ServerPort))

	// 等待中断信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	s.log.Info("Shutting down Session Service...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
}

// authMiddleware JWT 认证中间件
func (s *SessionService) authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := c.GetHeader("Authorization")
		if token == "" {
			token = c.Query("token")
		}

		if token == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "token required"})
			c.Abort()
			return
		}

		// 去掉 Bearer 前缀
		if len(token) > 7 && token[:7] == "Bearer " {
			token = token[7:]
		}

		// 解析 token
		claims, err := s.parseToken(token)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			c.Abort()
			return
		}

		// 设置用户信息
		c.Set("user_id", claims["sub"])
		c.Next()
	}
}

// parseToken 解析 JWT Token
func (s *SessionService) parseToken(tokenString string) (jwt.MapClaims, error) {
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(s.config.JWTSecret), nil
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(jwt.MapClaims); ok && token.Valid {
		return claims, nil
	}

	return nil, fmt.Errorf("invalid token")
}

// ValidateToken 验证会话 Token (内部服务调用)
func (s *SessionService) ValidateToken(c *gin.Context) {
	var req struct {
		Token string `json:"token" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	token, err := jwt.ParseWithClaims(req.Token, &SessionClaims{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(s.config.JWTSecret), nil
	})

	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"valid": false, "error": err.Error()})
		return
	}

	if claims, ok := token.Claims.(*SessionClaims); ok && token.Valid {
		c.JSON(http.StatusOK, gin.H{
			"valid":      true,
			"user_id":    claims.UserID,
			"device_id":  claims.DeviceID,
			"session_id": claims.SessionID,
		})
		return
	}

	c.JSON(http.StatusUnauthorized, gin.H{"valid": false})
}
