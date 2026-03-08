// Package events 统一事件格式
// 所有事件遵循统一格式，支持事件溯源和分布式追踪
package events

import (
	"crypto/rand"
	"encoding/json"
	"time"
)

// Event 统一事件格式
type Event struct {
	// 事件 ID (UUID)
	EventID string `json:"event_id"`
	// 事件类型 (如 device.created, device.started, screenshot.captured)
	EventType string `json:"event_type"`
	// 聚合类型 (如 device, agent, user, backup)
	AggregateType string `json:"aggregate_type"`
	// 聚合 ID (如 device_id, agent_id)
	AggregateID string `json:"aggregate_id"`
	// 事件版本 (用于乐观锁)
	Version int64 `json:"version"`
	// 事件时间戳
	Timestamp time.Time `json:"timestamp"`
	// 触发者 (user_id 或 system)
	Actor string `json:"actor"`
	// 事件负载
	Payload map[string]interface{} `json:"payload"`
	// 元数据 (用于追踪和关联)
	Metadata Metadata `json:"metadata"`
}

// Metadata 事件元数据
type Metadata struct {
	// 关联 ID (用于关联多个事件)
	CorrelationID string `json:"correlation_id,omitempty"`
	// 因果 ID (导致此事件的事件 ID)
	CausationID string `json:"causation_id,omitempty"`
	// 来源服务
	Source string `json:"source,omitempty"`
	// 来源 IP
	SourceIP string `json:"source_ip,omitempty"`
	// User Agent
	UserAgent string `json:"user_agent,omitempty"`
	// 自定义标签
	Labels map[string]string `json:"labels,omitempty"`
}

// EventOption 事件选项
type EventOption func(*Event)

// WithCorrelationID 设置关联 ID
func WithCorrelationID(id string) EventOption {
	return func(e *Event) {
		e.Metadata.CorrelationID = id
	}
}

// WithCausationID 设置因果 ID
func WithCausationID(id string) EventOption {
	return func(e *Event) {
		e.Metadata.CausationID = id
	}
}

// WithSource 设置来源服务
func WithSource(source string) EventOption {
	return func(e *Event) {
		e.Metadata.Source = source
	}
}

// WithSourceIP 设置来源 IP
func WithSourceIP(ip string) EventOption {
	return func(e *Event) {
		e.Metadata.SourceIP = ip
	}
}

// WithUserAgent 设置 User Agent
func WithUserAgent(ua string) EventOption {
	return func(e *Event) {
		e.Metadata.UserAgent = ua
	}
}

// WithLabel 设置标签
func WithLabel(key, value string) EventOption {
	return func(e *Event) {
		if e.Metadata.Labels == nil {
			e.Metadata.Labels = make(map[string]string)
		}
		e.Metadata.Labels[key] = value
	}
}

// NewEvent 创建新事件
func NewEvent(
	eventType string,
	aggregateType string,
	aggregateID string,
	actor string,
	payload map[string]interface{},
	opts ...EventOption,
) *Event {
	event := &Event{
		EventID:       generateEventID(),
		EventType:     eventType,
		AggregateType: aggregateType,
		AggregateID:   aggregateID,
		Version:       time.Now().UnixNano(),
		Timestamp:     time.Now().UTC(),
		Actor:         actor,
		Payload:       payload,
		Metadata: Metadata{
			Source: "api-gateway",
		},
	}

	for _, opt := range opts {
		opt(event)
	}

	return event
}

// ToJSON 序列化为 JSON
func (e *Event) ToJSON() ([]byte, error) {
	return json.Marshal(e)
}

// FromJSON 从 JSON 反序列化
func FromJSON(data []byte) (*Event, error) {
	var event Event
	if err := json.Unmarshal(data, &event); err != nil {
		return nil, err
	}
	return &event, nil
}

// generateEventID 生成事件 ID
func generateEventID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return "evt_" + encodeBase62(b)
}

// encodeBase62 编码为 base62
func encodeBase62(b []byte) string {
	const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	result := make([]byte, len(b)*2)
	for i, v := range b {
		result[i*2] = alphabet[v>>2]
		result[i*2+1] = alphabet[(v&0x03)<<4|(v>>4)&0x0f]
	}
	return string(result)
}

// ==================== 预定义事件类型 ====================

const (
	// 设备事件
	EventTypeDeviceCreated   = "device.created"
	EventTypeDeviceStarted   = "device.started"
	EventTypeDeviceStopped   = "device.stopped"
	EventTypeDeviceRestarted = "device.restarted"
	EventTypeDeviceDeleted   = "device.deleted"
	EventTypeDeviceError     = "device.error"

	// Agent 事件
	EventTypeAgentRegistered   = "agent.registered"
	EventTypeAgentUnregistered = "agent.unregistered"
	EventTypeAgentHeartbeat    = "agent.heartbeat"

	// 流事件
	EventTypeStreamStarted = "stream.started"
	EventTypeStreamStopped = "stream.stopped"

	// 截图事件
	EventTypeScreenshotCaptured = "screenshot.captured"

	// 录像事件
	EventTypeRecordingStarted = "recording.started"
	EventTypeRecordingStopped = "recording.stopped"

	// 备份事件
	EventTypeBackupCreated = "backup.created"
	EventTypeBackupRestored = "backup.restored"

	// 用户事件
	EventTypeUserRegistered = "user.registered"
	EventTypeUserLoggedIn   = "user.logged_in"
	EventTypeUserLoggedOut  = "user.logged_out"

	// 计费事件
	EventTypeBalanceChanged = "billing.balance_changed"
	EventTypeSessionBilled  = "billing.session_billed"
)

// 聚合类型
const (
	AggregateTypeDevice  = "device"
	AggregateTypeAgent   = "agent"
	AggregateTypeUser    = "user"
	AggregateTypeSession = "session"
	AggregateTypeBackup  = "backup"
)
