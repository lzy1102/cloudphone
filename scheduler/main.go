// Package main Scheduler Service
// 独立的调度服务，处理定时任务
// - 设备自动启动/停止
// - 会话超时检查
// - 计费周期处理
// - 过期数据清理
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
	"github.com/robfig/cron/v3"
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
	NATSURL          string
	MongoURI         string
	MongoDB          string
	ServerPort       int
	LogLevel         string
	SessionTimeout   time.Duration // 会话超时时间
	CleanupInterval  time.Duration // 清理间隔
	BillingInterval  time.Duration // 计费间隔
}

func LoadConfig() *Config {
	return &Config{
		NATSURL:         getEnv("NATS_URL", "nats://localhost:4222"),
		MongoURI:        getEnv("MONGO_URI", "mongodb://localhost:27017"),
		MongoDB:         getEnv("MONGO_DATABASE", "cloudphone"),
		ServerPort:      getEnvInt("SERVER_PORT", 8084),
		LogLevel:        getEnv("LOG_LEVEL", "info"),
		SessionTimeout:  time.Duration(getEnvInt("SESSION_TIMEOUT_MINUTES", 30)) * time.Minute,
		CleanupInterval: time.Duration(getEnvInt("CLEANUP_INTERVAL_MINUTES", 60)) * time.Minute,
		BillingInterval: time.Duration(getEnvInt("BILLING_INTERVAL_MINUTES", 5)) * time.Minute,
	}
}

// ==================== 调度器 ====================

type Scheduler struct {
	nc   *nats.Conn
	db   *mongo.Database
	log  *zap.Logger
	cfg  *Config

	// 任务状态
	tasks map[string]*Task
}

type Task struct {
	Name        string
	Interval    time.Duration
	Handler     func(ctx context.Context) error
	LastRun     time.Time
	LastStatus  string
	LastError   string
	RunCount    int64
	ErrorCount  int64
}

func NewScheduler(cfg *Config, log *zap.Logger) (*Scheduler, error) {
	// 连接 NATS
	nc, err := nats.Connect(cfg.NATSURL, nats.Name("scheduler"))
	if err != nil {
		return nil, fmt.Errorf("failed to connect NATS: %w", err)
	}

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

	db := client.Database(cfg.MongoDB)

	log.Info("Connected to MongoDB", zap.String("database", cfg.MongoDB))
	log.Info("Connected to NATS", zap.String("url", cfg.NATSURL))

	return &Scheduler{
		nc:    nc,
		db:    db,
		log:   log,
		cfg:   cfg,
		tasks: make(map[string]*Task),
	}, nil
}

// RegisterTask 注册任务
func (s *Scheduler) RegisterTask(name string, interval time.Duration, handler func(ctx context.Context) error) {
	s.tasks[name] = &Task{
		Name:     name,
		Interval: interval,
		Handler:  handler,
	}
	s.log.Info("Task registered", zap.String("name", name), zap.Duration("interval", interval))
}

// Start 启动调度器
func (s *Scheduler) Start(ctx context.Context) {
	s.log.Info("Scheduler started")

	// 为每个任务启动一个 goroutine
	for name, task := range s.tasks {
		go s.runTask(ctx, name, task)
	}
}

func (s *Scheduler) runTask(ctx context.Context, name string, task *Task) {
	ticker := time.NewTicker(task.Interval)
	defer ticker.Stop()

	s.log.Info("Task started", zap.String("name", name))

	for {
		select {
		case <-ctx.Done():
			s.log.Info("Task stopped", zap.String("name", name))
			return
		case <-ticker.C:
			s.executeTask(ctx, task)
		}
	}
}

func (s *Scheduler) executeTask(ctx context.Context, task *Task) {
	start := time.Now()
	task.LastRun = start

	err := task.Handler(ctx)
	task.RunCount++

	if err != nil {
		task.LastStatus = "error"
		task.LastError = err.Error()
		task.ErrorCount++
		s.log.Error("Task failed",
			zap.String("task", task.Name),
			zap.Error(err),
			zap.Duration("duration", time.Since(start)),
		)
	} else {
		task.LastStatus = "success"
		task.LastError = ""
		s.log.Info("Task completed",
			zap.String("task", task.Name),
			zap.Duration("duration", time.Since(start)),
		)
	}
}

// GetTaskStatus 获取任务状态
func (s *Scheduler) GetTaskStatus() map[string]interface{} {
	status := make(map[string]interface{})
	for name, task := range s.tasks {
		status[name] = map[string]interface{}{
			"name":        task.Name,
			"interval":    task.Interval.String(),
			"last_run":    task.LastRun.Format(time.RFC3339),
			"last_status": task.LastStatus,
			"last_error":  task.LastError,
			"run_count":   task.RunCount,
			"error_count": task.ErrorCount,
		}
	}
	return status
}

// ==================== 任务处理器 ====================

// CheckSessionTimeout 检查会话超时
func (s *Scheduler) CheckSessionTimeout(ctx context.Context) error {
	cutoff := time.Now().Add(-s.cfg.SessionTimeout)

	// 查找超时的活跃会话
	filter := bson.M{
		"status":     "active",
		"started_at": bson.M{"$lt": cutoff},
	}

	collection := s.db.Collection("sessions")
	cursor, err := collection.Find(ctx, filter)
	if err != nil {
		return err
	}
	defer cursor.Close(ctx)

	var expiredCount int
	for cursor.Next(ctx) {
		var session struct {
			SessionID string `bson:"session_id"`
			DeviceID  string `bson:"device_id"`
			UserID    string `bson:"user_id"`
		}
		if err := cursor.Decode(&session); err != nil {
			continue
		}

		// 发送超时事件
		event := map[string]interface{}{
			"event_id":       generateID(),
			"event_type":     "session.timeout",
			"aggregate_type": "session",
			"aggregate_id":   session.SessionID,
			"timestamp":      time.Now().UTC(),
			"actor":          "system",
			"payload": map[string]interface{}{
				"device_id": session.DeviceID,
				"user_id":   session.UserID,
				"reason":    "timeout",
			},
		}
		eventData, _ := json.Marshal(event)
		s.nc.Publish("event.session.timeout", eventData)

		// 更新会话状态
		collection.UpdateOne(ctx,
			bson.M{"session_id": session.SessionID},
			bson.M{"$set": bson.M{
				"status":     "timeout",
				"ended_at":   time.Now(),
				"end_reason": "timeout",
			}})

		expiredCount++
	}

	if expiredCount > 0 {
		s.log.Info("Expired sessions", zap.Int("count", expiredCount))
	}

	return nil
}

// ProcessBilling 处理计费（增量幂等）
//
// 口径：每轮只结算自上次结算（last_billed_at，无则 StartedAt）以来的
// 完整分钟数，不足 1 分钟累积到下轮。先更新 last_billed_at 认领周期
// 再发事件：崩溃最多丢单轮（少扣），绝不多扣。消费端按 event_id 去重。
func (s *Scheduler) ProcessBilling(ctx context.Context) error {
	// 查找活跃会话
	filter := bson.M{"status": "active"}
	collection := s.db.Collection("sessions")

	cursor, err := collection.Find(ctx, filter)
	if err != nil {
		return err
	}
	defer cursor.Close(ctx)

	now := time.Now()
	var billedCount int
	for cursor.Next(ctx) {
		var session struct {
			SessionID    string     `bson:"session_id"`
			DeviceID     string     `bson:"device_id"`
			UserID       string     `bson:"user_id"`
			StartedAt    time.Time  `bson:"started_at"`
			LastBilledAt *time.Time `bson:"last_billed_at"`
		}
		if err := cursor.Decode(&session); err != nil {
			continue
		}

		last := session.StartedAt
		if session.LastBilledAt != nil && session.LastBilledAt.After(last) {
			last = *session.LastBilledAt
		}
		minutes := int64(now.Sub(last).Minutes()) // 向下取整，不足1分钟下轮累积
		if minutes < 1 {
			continue
		}
		if session.UserID == "" {
			s.log.Warn("Skip billing: empty user_id",
				zap.String("session_id", session.SessionID))
			continue
		}

		// 获取设备计费费率（从 devices 表，仅记账参考）
		var device struct {
			HourlyRate float64 `bson:"hourly_rate"`
		}
		deviceCollection := s.db.Collection("devices")
		deviceCollection.FindOne(ctx, bson.M{"device_id": session.DeviceID}).Decode(&device)

		if device.HourlyRate == 0 {
			device.HourlyRate = 0.1 // 默认费率
		}

		// 先认领周期，再发事件（publish 失败则本轮少扣，不多扣）
		if _, err := collection.UpdateOne(ctx,
			bson.M{"session_id": session.SessionID},
			bson.M{"$set": bson.M{"last_billed_at": now}}); err != nil {
			s.log.Warn("Failed to claim billing period",
				zap.String("session_id", session.SessionID),
				zap.Error(err))
			continue
		}

		// 发送计费事件（增量分钟 + 幂等 event_id）
		event := map[string]interface{}{
			"event_id":       generateID(),
			"event_type":     "billing.session_billed",
			"aggregate_type": "session",
			"aggregate_id":   session.SessionID,
			"timestamp":      now.UTC(),
			"actor":          "system",
			"payload": map[string]interface{}{
				"user_id":      session.UserID,
				"device_id":    session.DeviceID,
				"minutes":      minutes,
				"period_start": last.UTC(),
				"period_end":   now.UTC(),
				"hourly_rate":  device.HourlyRate,
			},
		}
		eventData, _ := json.Marshal(event)
		if err := s.nc.Publish("event.billing.session_billed", eventData); err != nil {
			s.log.Warn("Failed to publish billing event (period already claimed, under-billed)",
				zap.String("session_id", session.SessionID),
				zap.Error(err))
			continue
		}

		billedCount++
	}

	if billedCount > 0 {
		s.log.Debug("Billing processed", zap.Int("sessions", billedCount))
	}

	return nil
}

// CleanupOldData 清理过期数据
func (s *Scheduler) CleanupOldData(ctx context.Context) error {
	// 清理 7 天前的已结束会话
	sessionCutoff := time.Now().AddDate(0, 0, -7)
	sessionResult, err := s.db.Collection("sessions").DeleteMany(ctx, bson.M{
		"status":    bson.M{"$in": []string{"ended", "timeout"}},
		"ended_at":  bson.M{"$lt": sessionCutoff},
	})
	if err != nil {
		return err
	}

	// 清理 30 天前的事件日志
	eventCutoff := time.Now().AddDate(0, 0, -30)
	eventResult, err := s.db.Collection("event_log").DeleteMany(ctx, bson.M{
		"timestamp": bson.M{"$lt": eventCutoff},
	})
	if err != nil {
		return err
	}

	// 清理 1 天前的临时文件记录
	tempCutoff := time.Now().AddDate(0, 0, -1)
	s.db.Collection("temp_files").DeleteMany(ctx, bson.M{
		"created_at": bson.M{"$lt": tempCutoff},
	})

	s.log.Info("Cleanup completed",
		zap.Int64("sessions_deleted", sessionResult.DeletedCount),
		zap.Int64("events_deleted", eventResult.DeletedCount),
	)

	return nil
}

// CheckScheduledTasks 检查定时任务
func (s *Scheduler) CheckScheduledTasks(ctx context.Context) error {
	now := time.Now()

	filter := bson.M{
		"enabled": true,
		"next_run_at": bson.M{"$lte": now},
	}

	collection := s.db.Collection("task_schedules")
	cursor, err := collection.Find(ctx, filter)
	if err != nil {
		return err
	}
	defer cursor.Close(ctx)

	for cursor.Next(ctx) {
		var schedule struct {
			ID       primitive.ObjectID `bson:"_id"`
			DeviceID primitive.ObjectID `bson:"device_id"`
			Type     string             `bson:"type"`
			Cron     string             `bson:"cron"`
			ScriptID primitive.ObjectID `bson:"script_id"`
			UserID   primitive.ObjectID `bson:"user_id"`
		}
		if err := cursor.Decode(&schedule); err != nil {
			continue
		}

		event := map[string]interface{}{
			"event_id":       generateID(),
			"event_type":     "schedule.execute",
			"aggregate_type": "schedule",
			"aggregate_id":   schedule.ID.Hex(),
			"timestamp":      now.UTC(),
			"actor":          "scheduler",
			"payload": map[string]interface{}{
				"schedule_id": schedule.ID.Hex(),
				"device_id":   schedule.DeviceID.Hex(),
				"script_id":   schedule.ScriptID.Hex(),
				"user_id":     schedule.UserID.Hex(),
				"type":        schedule.Type,
			},
		}
		eventData, _ := json.Marshal(event)
		s.nc.Publish("event.schedule.execute", eventData)

		nextRun, err := calcNextRun(schedule.Cron, now)
		if err != nil {
			s.log.Error("Invalid cron expression, disabling schedule",
				zap.String("schedule_id", schedule.ID.Hex()),
				zap.String("cron", schedule.Cron),
				zap.Error(err),
			)
			collection.UpdateOne(ctx,
				bson.M{"_id": schedule.ID},
				bson.M{"$set": bson.M{"enabled": false}},
			)
			continue
		}

		collection.UpdateOne(ctx,
			bson.M{"_id": schedule.ID},
			bson.M{"$set": bson.M{
				"next_run_at": nextRun,
				"last_run_at": now,
			}},
		)
	}

	return nil
}

func calcNextRun(cronExpr string, from time.Time) (time.Time, error) {
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	sched, err := parser.Parse(cronExpr)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid cron expression %q: %w", cronExpr, err)
	}
	return sched.Next(from), nil
}

// ==================== 主函数 ====================

func main() {
	cfg := LoadConfig()

	// 初始化日志
	log := initLogger(cfg.LogLevel)
	defer log.Sync()

	log.Info("Starting Scheduler",
		zap.String("version", Version),
		zap.String("build_time", BuildTime),
	)

	// 创建调度器
	scheduler, err := NewScheduler(cfg, log)
	if err != nil {
		log.Fatal("Failed to create scheduler", zap.Error(err))
	}

	// 注册任务
	scheduler.RegisterTask("session_timeout", 1*time.Minute, scheduler.CheckSessionTimeout)
	scheduler.RegisterTask("billing", cfg.BillingInterval, scheduler.ProcessBilling)
	scheduler.RegisterTask("cleanup", cfg.CleanupInterval, scheduler.CleanupOldData)
	scheduler.RegisterTask("scheduled_tasks", 1*time.Minute, scheduler.CheckScheduledTasks)

	// 启动调度器
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	scheduler.Start(ctx)

	// HTTP 服务
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	engine.Use(gin.Recovery())

	engine.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":    "healthy",
			"version":   Version,
			"timestamp": time.Now().Format(time.RFC3339),
		})
	})

	engine.GET("/ready", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	engine.GET("/tasks", func(c *gin.Context) {
		c.JSON(http.StatusOK, scheduler.GetTaskStatus())
	})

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

	log.Info("Shutting down scheduler...")
	cancel()
}

func initLogger(level string) *zap.Logger {
	config := zap.NewProductionConfig()
	config.Level = zap.NewAtomicLevelAt(zap.InfoLevel)

	switch level {
	case "debug":
		config.Level = zap.NewAtomicLevelAt(zap.DebugLevel)
	case "info":
		config.Level = zap.NewAtomicLevelAt(zap.InfoLevel)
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
