// Package main Stream Server 主入口
// 独立的 WebSocket 中转服务，可横向扩展
// 无状态设计：通过 JWT session_key 验证连接，无需预创建会话
package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cloudphone/api-gateway/internal/config"
	"github.com/cloudphone/api-gateway/internal/stream"
	"github.com/cloudphone/api-gateway/pkg/logger"
	"github.com/cloudphone/api-gateway/pkg/registry"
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

	log.Info("Starting Stream Server",
		zap.String("version", Version),
		zap.String("build_time", BuildTime),
	)

	// JWT 密钥 (与 API Gateway 共享)
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		jwtSecret = cfg.JWT.Secret
	}
	if jwtSecret == "" {
		jwtSecret = "cloudphone-jwt-secret-change-in-production"
		log.Warn("Using default JWT secret, please set JWT_SECRET environment variable")
	}

	// 连接 NATS (用于 WebRTC 信令)
	var nc *nats.Conn
	var err error
	if cfg.NATS.URL != "" {
		nc, err = nats.Connect(cfg.NATS.URL,
			nats.Name("stream-server-"+fmt.Sprintf("%d", time.Now().UnixNano())),
			nats.ReconnectWait(2*time.Second),
			nats.MaxReconnects(5),
		)
		if err != nil {
			log.Warn("Failed to connect to NATS, WebRTC signaling will be disabled", zap.Error(err))
		} else {
			log.Info("Connected to NATS", zap.String("url", cfg.NATS.URL))
		}
	}

	// 创建 Stream Hub（无状态设计）
	hub := stream.NewHub(log, nc)

	// 创建 Stream Handler (带 JWT 验证)
	handler := stream.NewHandler(hub, log, jwtSecret)

	// 创建 WebRTC Handler
	webrtcHandler := stream.NewWebRTCHandler(hub, log, jwtSecret, nc)

	// 服务注册
	serverID := os.Getenv("SERVER_ID")
	if serverID == "" {
		serverID = fmt.Sprintf("stream-%d", time.Now().UnixNano())
	}

	// ADVERTISE_HOST: 外部访问地址 (用于注册到 NATS)
	// SERVER_HOST: 内部监听地址 (默认 0.0.0.0)
	advertiseHost := os.Getenv("ADVERTISE_HOST")
	if advertiseHost == "" {
		advertiseHost = os.Getenv("SERVER_HOST")
	}
	if advertiseHost == "" {
		advertiseHost = getLocalIP()
	}
	serverPort := cfg.Server.Port
	publicAddr := fmt.Sprintf("%s:%d", advertiseHost, serverPort)

	// 注册到服务发现
	reg := registry.NewRegistry(cfg.NATS.URL, log)
	ctx := context.Background()
	if err := reg.Register(ctx, &registry.ServiceInstance{
		ID:       serverID,
		Name:     "stream-server",
		Address:  publicAddr,
		Metadata: map[string]string{"version": Version},
	}); err != nil {
		log.Warn("Failed to register service", zap.Error(err))
	}
	defer reg.Deregister(ctx, serverID)

	log.Info("Registered to service discovery",
		zap.String("id", serverID),
		zap.String("address", publicAddr),
	)

	// 启动 Hub
	go hub.Run()

	// 创建 Gin 引擎
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()

	// 全局中间件
	engine.Use(
		gin.Recovery(),
		func(c *gin.Context) {
			start := time.Now()
			c.Next()
			log.Debug("Request",
				zap.String("method", c.Request.Method),
				zap.String("path", c.FullPath()),
				zap.Int("status", c.Writer.Status()),
				zap.Duration("latency", time.Since(start)),
			)
		},
	)

	// ==================== 公开路由 ====================

	// 健康检查
	engine.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":    "healthy",
			"version":   Version,
			"server_id": serverID,
			"timestamp": time.Now().Format(time.RFC3339),
		})
	})

	// 统计信息
	engine.GET("/stats", func(c *gin.Context) {
		stats := hub.GetStats()
		// 添加 WebRTC 统计
		if webrtcStats := webrtcHandler.GetStats(); webrtcStats != nil {
			stats["webrtc"] = webrtcStats
		}
		c.JSON(http.StatusOK, stats)
	})

	// WebSocket 路由（用户和 Agent 连接）
	// 用户连接: /ws/user?session_key=xxx (JWT token)
	// Agent 连接: /ws/agent?session_key=xxx (JWT token)
	engine.GET("/ws/user", handler.HandleUserConnect)
	engine.GET("/ws/agent", handler.HandleAgentConnect)

	// ==================== WebRTC 信令 API ====================

	webrtc := engine.Group("/api/webrtc")
	{
		// 创建 WebRTC Offer
		webrtc.POST("/offer", webrtcHandler.HandleCreateOffer)

		// 处理 WebRTC Answer
		webrtc.POST("/answer", webrtcHandler.HandleAnswer)

		// 处理 ICE Candidate
		webrtc.POST("/ice", webrtcHandler.HandleICECandidate)

		// 获取 Peer 状态
		webrtc.GET("/peer/:peer_id", webrtcHandler.HandleGetPeerStatus)

		// 断开 Peer 连接
		webrtc.DELETE("/peer/:peer_id", webrtcHandler.HandleDisconnect)
	}

	// ==================== 内部 API（供 API Gateway 调用）====================

	internal := engine.Group("/internal")
	{
		// 获取会话状态
		internal.GET("/session/:id", handler.HandleGetSession)

		// 关闭会话
		internal.DELETE("/session/:id", handler.HandleCloseSession)

		// 检查设备是否被占用
		internal.GET("/device/:device_id/occupied", func(c *gin.Context) {
			deviceID := c.Param("device_id")
			c.JSON(http.StatusOK, gin.H{
				"device_id": deviceID,
				"occupied":  hub.IsDeviceOccupied(deviceID),
			})
		})
	}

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
		log.Info("Stream Server starting", zap.String("addr", addr))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal("Failed to start server", zap.Error(err))
		}
	}()

	// 等待中断信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info("Shutting down Stream Server...")

	// 给 30 秒时间处理未完成的连接
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("Server forced to shutdown", zap.Error(err))
	}

	// 关闭 NATS 连接
	if nc != nil {
		nc.Close()
	}

	hub.Stop()

	log.Info("Stream Server exited")
}

// getLocalIP 获取本机 IP
func getLocalIP() string {
	// 尝试获取本机 IP
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "127.0.0.1"
	}

	for _, addr := range addrs {
		if ipnet, ok := addr.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ipnet.IP.To4() != nil {
				return ipnet.IP.String()
			}
		}
	}
	return "127.0.0.1"
}
