// Package main Event Processor Service
// 独立的事件处理服务，订阅 NATS 事件并处理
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

// ==================== 事件定义 ====================

// Event 统一事件格式
type Event struct {
	EventID       string                 `json:"event_id"`
	EventType     string                 `json:"event_type"`
	AggregateType string                 `json:"aggregate_type"`
	AggregateID   string                 `json:"aggregate_id"`
	Version       int64                  `json:"version"`
	Timestamp     time.Time              `json:"timestamp"`
	Actor         string                 `json:"actor"`
	Payload       map[string]interface{} `json:"payload"`
	Metadata      Metadata               `json:"metadata"`
}

// Metadata 事件元数据
type Metadata struct {
	CorrelationID string            `json:"correlation_id,omitempty"`
	CausationID   string            `json:"causation_id,omitempty"`
	Source        string            `json:"source,omitempty"`
	Labels        map[string]string `json:"labels,omitempty"`
}

// 事件类型常量
const (
	// 设备事件
	EventDeviceCreated   = "device.created"
	EventDeviceStarted   = "device.started"
	EventDeviceStopped   = "device.stopped"
	EventDeviceDeleted   = "device.deleted"
	EventDeviceError     = "device.error"

	// Agent 事件
	EventAgentRegistered   = "agent.registered"
	EventAgentUnregistered = "agent.unregistered"
	EventAgentHeartbeat    = "agent.heartbeat"

	// 流事件
	EventStreamStarted = "stream.started"
	EventStreamStopped = "stream.stopped"

	// 会话计费
	EventSessionBilled = "billing.session_billed"
)

// ==================== 配置 ====================

type Config struct {
	NATSURL    string
	MongoURI   string
	MongoDB    string
	ServerPort int
	LogLevel   string
}

func LoadConfig() *Config {
	return &Config{
		NATSURL:    getEnv("NATS_URL", "nats://localhost:4222"),
		MongoURI:   getEnv("MONGO_URI", "mongodb://localhost:27017"),
		MongoDB:    getEnv("MONGO_DATABASE", "cloudphone"),
		ServerPort: getEnvInt("SERVER_PORT", 8083),
		LogLevel:   getEnv("LOG_LEVEL", "info"),
	}
}

// ==================== 事件处理器 ====================

type EventProcessor struct {
	nc  *nats.Conn
	js  nats.JetStreamContext
	db  *mongo.Database
	log *zap.Logger
}

func NewEventProcessor(cfg *Config, log *zap.Logger) (*EventProcessor, error) {
	// 连接 NATS
	nc, err := nats.Connect(cfg.NATSURL, nats.Name("event-processor"))
	if err != nil {
		return nil, fmt.Errorf("failed to connect NATS: %w", err)
	}

	js, err := nc.JetStream()
	if err != nil {
		return nil, fmt.Errorf("failed to get JetStream: %w", err)
	}

	// 确保 EVENTS 流存在
	streamConfig := &nats.StreamConfig{
		Name:     "EVENTS",
		Subjects: []string{"event.>"},
		Storage:  nats.FileStorage,
		MaxAge:   7 * 24 * time.Hour,
	}
	_, err = js.AddStream(streamConfig)
	if err != nil && !isStreamExistsError(err) {
		log.Warn("Failed to create EVENTS stream", zap.Error(err))
	}

	// 确保 AGENTS 流存在 (用于 agent.* 主题)
	agentStreamConfig := &nats.StreamConfig{
		Name:     "AGENTS",
		Subjects: []string{"agent.>"},
		Storage:  nats.FileStorage,
		MaxAge:   3 * 24 * time.Hour,
	}
	_, err = js.AddStream(agentStreamConfig)
	if err != nil && !isStreamExistsError(err) {
		log.Warn("Failed to create AGENTS stream", zap.Error(err))
	}

	// 连接 MongoDB
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(cfg.MongoURI))
	if err != nil {
		return nil, fmt.Errorf("failed to connect MongoDB: %w", err)
	}

	// 测试连接
	if err := client.Ping(ctx, nil); err != nil {
		return nil, fmt.Errorf("failed to ping MongoDB: %w", err)
	}

	db := client.Database(cfg.MongoDB)

	log.Info("Connected to MongoDB", zap.String("database", cfg.MongoDB))
	log.Info("Connected to NATS", zap.String("url", cfg.NATSURL))

	return &EventProcessor{
		nc:  nc,
		js:  js,
		db:  db,
		log: log,
	}, nil
}

func isStreamExistsError(err error) bool {
	return err != nil && (err.Error() == "stream name already in use" ||
		err.Error() == "stream already exists")
}

func (p *EventProcessor) Start(ctx context.Context) error {
	// 索引兜底：init.js 未被 compose 挂载，既有库靠启动时补建（失败只告警）。
	// sessions：scheduler 按 status 扫活跃会话、upsert/查询按 session_id、
	//   计费页按 user_id+started_at 查；billing_transactions：event_id 幂等唯一。
	indexes := []struct {
		coll  string
		model mongo.IndexModel
	}{
		{"billing_transactions", mongo.IndexModel{
			Keys:    bson.M{"event_id": 1},
			Options: options.Index().SetUnique(true).SetName("uniq_event_id"),
		}},
		{"billing_transactions", mongo.IndexModel{
			Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "created_at", Value: -1}},
			Options: options.Index().SetName("billing_user_time"),
		}},
		{"sessions", mongo.IndexModel{
			Keys:    bson.M{"session_id": 1},
			Options: options.Index().SetUnique(true).SetName("uniq_session_id"),
		}},
		{"sessions", mongo.IndexModel{
			Keys:    bson.M{"status": 1},
			Options: options.Index().SetName("idx_status"),
		}},
		{"sessions", mongo.IndexModel{
			Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "started_at", Value: -1}},
			Options: options.Index().SetName("idx_user_started"),
		}},
	}
	for _, idx := range indexes {
		if _, err := p.db.Collection(idx.coll).Indexes().CreateOne(ctx, idx.model); err != nil {
			p.log.Warn("Failed to ensure index",
				zap.String("collection", idx.coll),
				zap.Error(err))
		}
	}

	// 清理僵尸索引：sessions.session_key_1 是旧 token 会话时代的唯一索引，
	// 现在 sessions 存的是流会话（无 session_key 字段），多个 null 触发
	// E11000，导致 stream.started 消费 Nak 无限重投（曾把 Mongo 干到 99%）。
	// 已确认无代码再按 session_key 查 sessions 表。
	if _, err := p.db.Collection("sessions").Indexes().DropOne(ctx, "session_key_1"); err != nil {
		p.log.Debug("No stale session_key index to drop (ok)",
			zap.Error(err))
	} else {
		p.log.Info("Dropped stale sessions.session_key_1 unique index")
	}

	// 订阅所有事件
	subscriptions := []struct {
		subject string
		durable string
		handler nats.MsgHandler
	}{
		{"event.device.*", "device-events-processor", p.handleDeviceEvent},
		{"event.agent.*", "agent-events-processor", p.handleAgentEvent},
		{"agent.*", "agent-direct-processor", p.handleAgentDirectEvent}, // 兼容 Agent 直接发布的消息
		{"event.stream.*", "stream-events-processor", p.handleStreamEvent},
		{"event.billing.*", "billing-events-processor", p.handleBillingEvent},
	}

	for _, sub := range subscriptions {
		_, err := p.js.Subscribe(sub.subject, sub.handler,
			nats.Durable(sub.durable),
			nats.ManualAck(),
			nats.DeliverAll(),
		)
		if err != nil {
			return fmt.Errorf("failed to subscribe %s: %w", sub.subject, err)
		}
		p.log.Info("Subscribed to events", zap.String("subject", sub.subject))
	}

	p.log.Info("Event processor started")
	return nil
}

func (p *EventProcessor) handleDeviceEvent(msg *nats.Msg) {
	ctx := context.Background()
	event, err := parseEvent(msg.Data)
	if err != nil {
		// 解析失败的消息永远也处理不了，直接 Ack 丢弃，
		// 否则 Nak 会触发 JetStream 无限重投打满 CPU。
		p.log.Warn("Dropping unparsable device event", zap.Error(err))
		msg.Ack()
		return
	}

	p.log.Debug("Processing device event",
		zap.String("event_type", event.EventType),
		zap.String("device_id", event.AggregateID),
	)

	collection := p.db.Collection("devices")
	filter := bson.M{"device_id": event.AggregateID}

	switch event.EventType {
	case EventDeviceCreated:
		_, err = collection.UpdateOne(ctx, filter,
			bson.M{"$set": bson.M{
				"status":     "created",
				"created_at": event.Timestamp,
				"updated_at": time.Now(),
			}},
			options.Update().SetUpsert(true))

	case EventDeviceStarted:
		_, err = collection.UpdateOne(ctx, filter,
			bson.M{"$set": bson.M{
				"status":     "running",
				"started_at": event.Timestamp,
				"updated_at": time.Now(),
			}})

	case EventDeviceStopped:
		_, err = collection.UpdateOne(ctx, filter,
			bson.M{"$set": bson.M{
				"status":     "stopped",
				"stopped_at": event.Timestamp,
				"updated_at": time.Now(),
			}})

	case EventDeviceDeleted:
		_, err = collection.DeleteOne(ctx, filter)

	case EventDeviceError:
		errorMsg := ""
		if v, ok := event.Payload["error"]; ok {
			errorMsg = fmt.Sprint(v)
		}
		_, err = collection.UpdateOne(ctx, filter,
			bson.M{"$set": bson.M{
				"status":        "error",
				"error_message": errorMsg,
				"updated_at":    time.Now(),
			}})
	}

	if err != nil {
		p.log.Error("Failed to handle device event",
			zap.String("event_type", event.EventType),
			zap.Error(err),
		)
		msg.Nak()
		return
	}

	// 存储事件日志
	p.storeEvent(ctx, event)
	msg.Ack()
}

func (p *EventProcessor) handleAgentEvent(msg *nats.Msg) {
	ctx := context.Background()
	event, err := parseEvent(msg.Data)
	if err != nil {
		// 解析失败的消息永远也处理不了，直接 Ack 丢弃，
		// 否则 Nak 会触发 JetStream 无限重投打满 CPU。
		p.log.Warn("Dropping unparsable agent event", zap.Error(err))
		msg.Ack()
		return
	}

	p.log.Debug("Processing agent event",
		zap.String("event_type", event.EventType),
		zap.String("agent_id", event.AggregateID),
	)

	collection := p.db.Collection("agents")
	filter := bson.M{"agent_id": event.AggregateID}

	switch event.EventType {
	case EventAgentRegistered:
		// 从 payload 获取信息
		name, _ := event.Payload["name"].(string)
		host, _ := event.Payload["host"].(string)
		port, _ := event.Payload["port"].(float64)
		maxDevices, _ := event.Payload["max_devices"].(float64)

		_, err = collection.UpdateOne(ctx, filter,
			bson.M{"$set": bson.M{
				"name":          name,
				"host":          host,
				"port":          int(port),
				"max_devices":   int(maxDevices),
				"status":        "online",
				"registered_at": event.Timestamp,
				"last_heartbeat": time.Now(),
			}},
			options.Update().SetUpsert(true))

	case EventAgentUnregistered:
		_, err = collection.UpdateOne(ctx, filter,
			bson.M{"$set": bson.M{
				"status":        "offline",
				"unregistered_at": event.Timestamp,
			}})

	case EventAgentHeartbeat:
		deviceCount, _ := event.Payload["device_count"].(float64)
		runningCount, _ := event.Payload["running_count"].(float64)
		resources, _ := event.Payload["resources"].(map[string]interface{})

		_, err = collection.UpdateOne(ctx, filter,
			bson.M{"$set": bson.M{
				"status":         "online",
				"device_count":   int(deviceCount),
				"running_count":  int(runningCount),
				"resources":      resources,
				"last_heartbeat": time.Now(),
			}})
	}

	if err != nil {
		p.log.Error("Failed to handle agent event",
			zap.String("event_type", event.EventType),
			zap.Error(err),
		)
		msg.Nak()
		return
	}

	p.storeEvent(ctx, event)
	msg.Ack()
}

// handleAgentDirectEvent 处理 Agent 直接发布的消息（兼容模式）
// Agent 发布到 agent.register, agent.heartbeat 等主题
func (p *EventProcessor) handleAgentDirectEvent(msg *nats.Msg) {
	ctx := context.Background()

	// 解析原始消息（坏 JSON 永远处理不了，直接 Ack，见上）
	var rawEvent map[string]interface{}
	if err := json.Unmarshal(msg.Data, &rawEvent); err != nil {
		p.log.Warn("Dropping unparsable agent direct event", zap.Error(err))
		msg.Ack()
		return
	}

	agentID, _ := rawEvent["agent_id"].(string)
	if agentID == "" {
		p.log.Warn("Dropping agent direct event without agent_id")
		msg.Ack()
		return
	}

	// 根据消息主题确定事件类型
	subject := msg.Subject
	var eventType string
	switch subject {
	case "agent.register":
		eventType = EventAgentRegistered
	case "agent.unregister":
		eventType = EventAgentUnregistered
	case "agent.heartbeat":
		eventType = EventAgentHeartbeat
	default:
		p.log.Warn("Unknown agent direct event subject", zap.String("subject", subject))
		msg.Ack() // 确认消息，避免重复处理
		return
	}

	p.log.Info("Processing agent direct event",
		zap.String("subject", subject),
		zap.String("event_type", eventType),
		zap.String("agent_id", agentID),
	)

	// 转换为标准事件格式
	event := &Event{
		EventID:     fmt.Sprintf("agent-direct-%d", time.Now().UnixNano()),
		EventType:   eventType,
		AggregateID: agentID,
		Payload:     rawEvent,
		Timestamp:   time.Now(),
	}

	// 复用现有处理逻辑
	collection := p.db.Collection("agents")
	filter := bson.M{"agent_id": agentID}
	var err error

	switch eventType {
	case EventAgentRegistered:
		name, _ := rawEvent["name"].(string)
		host, _ := rawEvent["host"].(string)
		port, _ := rawEvent["port"].(float64)
		maxDevices, _ := rawEvent["max_devices"].(float64)
		version, _ := rawEvent["version"].(string)
		labels, _ := rawEvent["labels"].(map[string]interface{})

		update := bson.M{
			"name":          name,
			"host":          host,
			"port":          int(port),
			"max_devices":   int(maxDevices),
			"version":       version,
			"labels":        labels,
			"status":        "online",
			"last_heartbeat": time.Now(),
			"updated_at":    time.Now(),
		}

		_, err = collection.UpdateOne(ctx, filter,
			bson.M{"$set": update},
			options.Update().SetUpsert(true))

	case EventAgentUnregistered:
		_, err = collection.UpdateOne(ctx, filter,
			bson.M{"$set": bson.M{
				"status":     "offline",
				"updated_at": time.Now(),
			}})

	case EventAgentHeartbeat:
		deviceCount, _ := rawEvent["device_count"].(float64)
		runningCount, _ := rawEvent["running_count"].(float64)
		resources, _ := rawEvent["resources"].(map[string]interface{})

		_, err = collection.UpdateOne(ctx, filter,
			bson.M{"$set": bson.M{
				"status":         "online",
				"device_count":   int(deviceCount),
				"running_count":  int(runningCount),
				"resources":      resources,
				"last_heartbeat": time.Now(),
				"updated_at":     time.Now(),
			}})
	}

	if err != nil {
		p.log.Error("Failed to handle agent direct event",
			zap.String("event_type", eventType),
			zap.Error(err),
		)
		msg.Nak()
		return
	}

	p.log.Info("Agent direct event processed",
		zap.String("event_type", eventType),
		zap.String("agent_id", agentID),
	)

	// 存储事件日志
	p.storeEvent(ctx, event)
	msg.Ack()
}

func (p *EventProcessor) handleStreamEvent(msg *nats.Msg) {
	ctx := context.Background()
	event, err := parseEvent(msg.Data)
	if err != nil {
		// 解析失败的消息永远也处理不了，直接 Ack 丢弃，
		// 否则 Nak 会触发 JetStream 无限重投打满 CPU。
		p.log.Warn("Dropping unparsable stream event", zap.Error(err))
		msg.Ack()
		return
	}

	p.log.Debug("Processing stream event",
		zap.String("event_type", event.EventType),
		zap.String("session_id", event.AggregateID),
	)

	collection := p.db.Collection("sessions")

	switch event.EventType {
	case EventStreamStarted:
		deviceID, _ := event.Payload["device_id"].(string)
		userID, _ := event.Payload["user_id"].(string)
		agentID, _ := event.Payload["agent_id"].(string)

		// upsert：用户重连/复用会话会重发 started，按 session_id 幂等落库；
		// started_at 只在首次插入时写（重连不回拨，避免计费基准漂移）
		_, err = collection.UpdateOne(ctx,
			bson.M{"session_id": event.AggregateID},
			bson.M{
				"$set": bson.M{
					"device_id": deviceID,
					"user_id":   userID,
					"agent_id":  agentID,
					"status":    "active",
				},
				"$setOnInsert": bson.M{
					"session_id": event.AggregateID,
					"started_at": event.Timestamp,
				},
			},
			options.Update().SetUpsert(true))

	case EventStreamStopped:
		duration, _ := event.Payload["duration"].(float64)
		_, err = collection.UpdateOne(ctx,
			bson.M{"session_id": event.AggregateID},
			bson.M{"$set": bson.M{
				"status":     "ended",
				"ended_at":   event.Timestamp,
				"duration":   int(duration),
			}})
	}

	if err != nil {
		// 唯一键冲突视为已处理（并发重投/历史脏数据），直接 Ack，
		// 否则 Nak 会触发 JetStream 无限重投把 Mongo 打满（曾致 CPU 99%）。
		if isDuplicateKeyError(err) {
			p.log.Warn("Stream event already recorded, acked",
				zap.String("event_type", event.EventType),
				zap.String("session_id", event.AggregateID),
			)
		} else {
			p.log.Error("Failed to handle stream event",
				zap.String("event_type", event.EventType),
				zap.Error(err),
			)
			msg.Nak()
			return
		}
	}

	p.storeEvent(ctx, event)
	msg.Ack()
}

func (p *EventProcessor) handleBillingEvent(msg *nats.Msg) {
	ctx := context.Background()
	event, err := parseEvent(msg.Data)
	if err != nil {
		// 解析失败的消息永远也处理不了，直接 Ack 丢弃，
		// 否则 Nak 会触发 JetStream 无限重投打满 CPU。
		p.log.Warn("Dropping unparsable billing event", zap.Error(err))
		msg.Ack()
		return
	}

	p.log.Debug("Processing billing event",
		zap.String("event_type", event.EventType),
	)

	collection := p.db.Collection("billing_transactions")

	switch event.EventType {
	case EventSessionBilled:
		if !p.applySessionBilled(ctx, collection, event) {
			msg.Nak()
			return
		}
	}

	p.storeEvent(ctx, event)
	msg.Ack()
}

// applySessionBilled 落账一笔周期扣费，返回 false 表示暂态失败需 Nak 重试。
//
// 口径（与 scheduler.ProcessBilling 对齐）：
//   - 按 event_id 幂等：重投直接跳过；
//   - 用户按 users._id 精确匹配，balance.minutes 原子扣减，
//     余额不足不透支（记 insufficient），毒消息（坏 user_id）记账后 Ack 不重投。
func (p *EventProcessor) applySessionBilled(
	ctx context.Context,
	collection *mongo.Collection,
	event *Event,
) bool {
	userIDStr, _ := event.Payload["user_id"].(string)
	minutes := toInt64(event.Payload["minutes"])
	deviceID, _ := event.Payload["device_id"].(string)

	// 幂等：同一 event_id 只落一次账
	var existing bson.M
	if err := collection.FindOne(ctx, bson.M{"event_id": event.EventID}).Decode(&existing); err == nil {
		p.log.Debug("Duplicate billing event, skipped",
			zap.String("event_id", event.EventID))
		return true
	}

	if minutes < 1 {
		// 无可扣分钟（兼容旧事件）：只记账，不扣减
		_, err := collection.InsertOne(ctx, bson.M{
			"event_id":   event.EventID,
			"user_id":    userIDStr,
			"session_id": event.AggregateID,
			"device_id":  deviceID,
			"minutes":    0,
			"type":       "session_billing",
			"skipped":    "no_billable_minutes",
			"created_at": event.Timestamp,
		})
		return err == nil
	}

	uid, err := primitive.ObjectIDFromHex(userIDStr)
	if err != nil {
		// 毒消息：user_id 非法，重试也好不了，记账后 Ack
		p.log.Error("Invalid user_id in billing event, recorded without deduction",
			zap.String("event_id", event.EventID),
			zap.String("user_id", userIDStr))
		_, iErr := collection.InsertOne(ctx, bson.M{
			"event_id":   event.EventID,
			"user_id":    userIDStr,
			"session_id": event.AggregateID,
			"device_id":  deviceID,
			"minutes":    minutes,
			"type":       "session_billing",
			"error":      "invalid_user_id",
			"created_at": event.Timestamp,
		})
		return iErr == nil
	}

	// 原子扣减：余额不足不透支
	res, err := p.db.Collection("users").UpdateOne(ctx,
		bson.M{"_id": uid, "balance.minutes": bson.M{"$gte": minutes}},
		bson.M{
			"$inc": bson.M{"balance.minutes": -minutes, "balance.total_used": minutes},
			"$set": bson.M{"updated_at": time.Now(), "balance.last_deduct_time": time.Now()},
		})
	if err != nil {
		p.log.Error("Failed to deduct balance", zap.Error(err))
		return false
	}

	doc := bson.M{
		"event_id":   event.EventID,
		"user_id":    userIDStr,
		"session_id": event.AggregateID,
		"device_id":  deviceID,
		"minutes":    minutes,
		"type":       "session_billing",
		"created_at": event.Timestamp,
	}
	if res.MatchedCount == 0 {
		// 余额不足（或用户不存在）：记账标记，不 Nak
		doc["insufficient"] = true
		p.log.Warn("Insufficient balance, recorded without deduction",
			zap.String("user_id", userIDStr),
			zap.Int64("minutes", minutes))
	}
	if _, err := collection.InsertOne(ctx, doc); err != nil {
		if isDuplicateKeyError(err) {
			return true // 并发重投已落账，视为成功
		}
		p.log.Error("Failed to insert billing record", zap.Error(err))
		return false
	}
	return true
}

// toInt64 兼容 JSON number（float64）与 int 的 payload 取值
func toInt64(v interface{}) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case float32:
		return int64(n)
	case int:
		return int64(n)
	case int64:
		return n
	case int32:
		return int64(n)
	default:
		return 0
	}
}

// isDuplicateKeyError 是否唯一键冲突（并发重投时视为已处理）
func isDuplicateKeyError(err error) bool {
	if we, ok := err.(mongo.WriteException); ok {
		for _, e := range we.WriteErrors {
			if e.Code == 11000 {
				return true
			}
		}
	}
	return false
}

func (p *EventProcessor) storeEvent(ctx context.Context, event *Event) {
	collection := p.db.Collection("event_log")
	doc := bson.M{
		"event_id":       event.EventID,
		"event_type":     event.EventType,
		"aggregate_type": event.AggregateType,
		"aggregate_id":   event.AggregateID,
		"version":        event.Version,
		"timestamp":      event.Timestamp,
		"actor":          event.Actor,
		"payload":        event.Payload,
		"metadata":       event.Metadata,
		"processed_at":   time.Now(),
	}

	_, err := collection.InsertOne(ctx, doc)
	if err != nil {
		p.log.Error("Failed to store event", zap.Error(err))
	}
}

func (p *EventProcessor) Stop() {
	if p.nc != nil {
		p.nc.Close()
	}
}

func parseEvent(data []byte) (*Event, error) {
	var event Event
	if err := json.Unmarshal(data, &event); err != nil {
		return nil, err
	}
	return &event, nil
}

// ==================== 主函数 ====================

func main() {
	cfg := LoadConfig()

	// 初始化日志
	log := initLogger(cfg.LogLevel)
	defer log.Sync()

	log.Info("Starting Event Processor",
		zap.String("version", Version),
		zap.String("build_time", BuildTime),
	)

	// 创建事件处理器
	processor, err := NewEventProcessor(cfg, log)
	if err != nil {
		log.Fatal("Failed to create event processor", zap.Error(err))
	}
	defer processor.Stop()

	// 启动事件处理
	ctx := context.Background()
	if err := processor.Start(ctx); err != nil {
		log.Fatal("Failed to start event processor", zap.Error(err))
	}

	// HTTP 健康检查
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

	engine.GET("/stats", func(c *gin.Context) {
		// 统计信息
		c.JSON(http.StatusOK, gin.H{
			"status": "running",
		})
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

	log.Info("Shutting down event processor...")
}

func initLogger(level string) *zap.Logger {
	var config zap.Config
	config = zap.NewProductionConfig()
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
