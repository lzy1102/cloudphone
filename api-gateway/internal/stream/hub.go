// Package stream WebSocket 流中转服务
// 无状态服务，通过 JWT session_key 验证连接
// 只维护活跃连接，不存储会话元数据
package stream

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/cloudphone/api-gateway/pkg/jwt"
	"github.com/nats-io/nats.go"
	"go.uber.org/zap"
)

// Session 会话，管理一对连接
// 元数据从 JWT 解析，不在此存储
type Session struct {
	ID            string           // 会话 ID (从 JWT)
	DeviceID      string           // 设备 ID (从 JWT)
	UserID        string           // 用户 ID (从 JWT, 可能为空)
	AgentID       string           // Agent ID (从 JWT, 可能为空)
	UserConn      *UserConnection  // 用户连接（最多一个）
	AgentConn     *AgentConnection // Agent 连接
	CreatedAt     time.Time        // 创建时间
	ExpiresAt     time.Time        // 过期时间
	UserConnected bool             // 用户是否已连接
}

// UserConnection 用户 WebSocket 连接
type UserConnection struct {
	ID         string
	UserID     string
	Conn       WebSocketConn
	Send       chan []byte
	LastActive time.Time
}

// AgentConnection Agent WebSocket 连接
type AgentConnection struct {
	ID         string
	AgentID    string
	Conn       WebSocketConn
	Send       chan []byte
	LastActive time.Time
}

// WebSocketConn WebSocket 连接接口
type WebSocketConn interface {
	ReadMessage() (messageType int, p []byte, err error)
	WriteMessage(messageType int, data []byte) error
	Close() error
}

// Hub 连接管理中心
// 只维护活跃连接，无状态设计
type Hub struct {
	// 会话: sessionID -> *Session
	sessions sync.Map

	// 设备会话映射: deviceID -> sessionID（确保一设备一会话）
	deviceSessions sync.Map

	// NATS 连接（用于通知 Agent 断开）
	nc *nats.Conn

	// 日志
	log *zap.Logger

	// 运行状态
	running bool

	// 统计信息
	stats HubStats
}

// HubStats Hub 统计信息
type HubStats struct {
	mu               sync.Mutex
	totalSessions    int64
	activeSessions   int64
	totalBytesSent   int64
	totalBytesRecv   int64
	totalMessagesIn  int64
	totalMessagesOut int64
	totalDropped     int64 // 缓冲满主动丢弃的消息数
}

// NewHub 创建 Hub
func NewHub(log *zap.Logger, nc *nats.Conn) *Hub {
	return &Hub{
		log:     log,
		nc:      nc,
		running: true,
	}
}

// Run 运行 Hub
func (h *Hub) Run() {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	for h.running {
		select {
		case <-ticker.C:
			// 定期清理空闲连接
			h.cleanupIdleSessions()
		}
	}
}

// Stop 停止 Hub
func (h *Hub) Stop() {
	h.running = false
}

// ConnectUserByJWT 通过 JWT 连接用户
// 无状态设计：从 JWT 提取会话信息，不预先创建会话
func (h *Hub) ConnectUserByJWT(claims *jwt.SessionClaims, userConn *UserConnection) *Session {
	sessionID := claims.SessionID
	deviceID := claims.DeviceID

	h.log.Info("ConnectUserByJWT called",
		zap.String("session_id", sessionID),
		zap.String("device_id", deviceID),
		zap.String("user_id", claims.UserID),
	)

	if existingSessionID, ok := h.deviceSessions.Load(deviceID); ok {
		if existingSession, ok := h.sessions.Load(existingSessionID); ok {
			s := existingSession.(*Session)
			h.log.Info("Found existing device session",
				zap.String("device_id", deviceID),
				zap.String("existing_session_id", s.ID),
				zap.String("new_session_id", sessionID),
				zap.Bool("user_connected", s.UserConnected),
				zap.Bool("agent_connected", s.AgentConn != nil),
			)
			if s.ID != sessionID {
				h.log.Info("Reusing existing session for new user connection, preserving Agent",
					zap.String("device_id", deviceID),
					zap.String("existing_session_id", s.ID),
					zap.String("new_session_id", sessionID),
				)

				// 关闭旧的用户连接
				if s.UserConn != nil {
					s.UserConn.Conn.Close()
					// 安全关闭 channel，防止重复关闭导致 panic
					func() {
						defer func() { recover() }()
						close(s.UserConn.Send)
					}()
					s.UserConn = nil
				}

				// 如果 Agent 连接已断开，清理旧会话
				if s.AgentConn == nil {
					h.log.Info("Existing session has no Agent, cleaning up old session",
						zap.String("old_session_id", s.ID),
					)
					h.cleanupSession(s.ID)
					// 继续创建新会话
				} else {
					// Agent 仍在，复用会话
					s.UserConn = userConn
					s.UserConnected = true

					h.log.Info("User reconnected to existing session",
						zap.String("session_id", s.ID),
						zap.String("user_id", claims.UserID),
						zap.String("device_id", deviceID),
						zap.Bool("agent_connected", s.AgentConn != nil),
					)

					h.publishStreamEvent("started", s, nil)
					return s
				}
			} else if s.UserConnected {
				h.log.Warn("Device session already active, rejecting duplicate",
					zap.String("device_id", deviceID),
					zap.String("session_id", sessionID),
				)
				return nil
			}
		}
	}

	// 查找或创建会话
	var session *Session
	if v, ok := h.sessions.Load(sessionID); ok {
		session = v.(*Session)
		session.UserConn = userConn
		session.UserConnected = true
	} else {
		session = &Session{
			ID:            sessionID,
			DeviceID:      deviceID,
			UserID:        claims.UserID,
			AgentID:       claims.AgentID,
			UserConn:      userConn,
			CreatedAt:     time.Now(),
			UserConnected: true,
		}
		h.sessions.Store(sessionID, session)
		h.deviceSessions.Store(deviceID, sessionID)

		h.stats.mu.Lock()
		h.stats.totalSessions++
		h.stats.activeSessions++
		h.stats.mu.Unlock()
	}

	h.log.Info("User connected to session",
		zap.String("session_id", sessionID),
		zap.String("user_id", claims.UserID),
		zap.String("device_id", deviceID),
	)

	h.publishStreamEvent("started", session, nil)
	return session
}

// ConnectAgentByJWT 通过 JWT 连接 Agent
// 无状态设计：从 JWT 提取会话信息
func (h *Hub) ConnectAgentByJWT(claims *jwt.SessionClaims, agentConn *AgentConnection) *Session {
	sessionID := claims.SessionID
	deviceID := claims.DeviceID

	h.log.Info("ConnectAgentByJWT called",
		zap.String("session_id", sessionID),
		zap.String("device_id", deviceID),
		zap.String("agent_id", claims.AgentID),
	)

	if existingSessionID, ok := h.deviceSessions.Load(deviceID); ok {
		if existingSession, ok := h.sessions.Load(existingSessionID); ok {
			s := existingSession.(*Session)
			if s.ID != sessionID && s.UserConnected {
				h.log.Info("Reusing existing session for new Agent connection, preserving User",
					zap.String("device_id", deviceID),
					zap.String("existing_session_id", s.ID),
					zap.String("new_session_id", sessionID),
				)

				// 关闭旧的 Agent 连接
				if s.AgentConn != nil {
					s.AgentConn.Conn.Close()
					// 安全关闭 channel，防止重复关闭导致 panic
					func() {
						defer func() { recover() }()
						close(s.AgentConn.Send)
					}()
					s.AgentConn = nil
				}

				// 如果用户连接已断开，清理旧会话
				if !s.UserConnected {
					h.log.Info("Existing session has no User, cleaning up old session",
						zap.String("old_session_id", s.ID),
					)
					h.cleanupSession(s.ID)
					// 继续创建新会话
				} else {
					// 用户仍在，复用会话
					s.AgentConn = agentConn
					if s.AgentID == "" {
						s.AgentID = claims.AgentID
					}

					h.log.Info("Agent reconnected to existing session",
						zap.String("session_id", s.ID),
						zap.String("agent_id", claims.AgentID),
						zap.String("device_id", deviceID),
						zap.Bool("user_connected", s.UserConnected),
					)

					return s
				}
			}
		}
	}

	var session *Session
	if v, ok := h.sessions.Load(sessionID); ok {
		session = v.(*Session)
		session.AgentConn = agentConn
		if session.AgentID == "" {
			session.AgentID = claims.AgentID
		}
	} else {
		session = &Session{
			ID:        sessionID,
			DeviceID:  deviceID,
			UserID:    claims.UserID,
			AgentID:   claims.AgentID,
			AgentConn: agentConn,
			CreatedAt: time.Now(),
		}
		h.sessions.Store(sessionID, session)
		h.deviceSessions.Store(deviceID, sessionID)

		h.stats.mu.Lock()
		h.stats.totalSessions++
		h.stats.activeSessions++
		h.stats.mu.Unlock()
	}

	h.log.Info("Agent connected to session",
		zap.String("session_id", sessionID),
		zap.String("agent_id", claims.AgentID),
		zap.String("device_id", deviceID),
	)

	return session
}

// GetSession 获取会话
func (h *Hub) GetSession(sessionID string) (*Session, bool) {
	if v, ok := h.sessions.Load(sessionID); ok {
		return v.(*Session), true
	}
	return nil, false
}

// GetDeviceSession 获取设备的当前会话
func (h *Hub) GetDeviceSession(deviceID string) (*Session, bool) {
	if sessionID, ok := h.deviceSessions.Load(deviceID); ok {
		return h.GetSession(sessionID.(string))
	}
	return nil, false
}

// GetAgentSession 获取 Agent 的会话
func (h *Hub) GetAgentSession(agentID string) (*Session, bool) {
	var foundSession *Session
	h.sessions.Range(func(_, value interface{}) bool {
		session := value.(*Session)
		if session.AgentID == agentID {
			foundSession = session
			return false
		}
		return true
	})
	return foundSession, foundSession != nil
}

// IsDeviceOccupied 检查设备是否被占用
func (h *Hub) IsDeviceOccupied(deviceID string) bool {
	if sessionID, ok := h.deviceSessions.Load(deviceID); ok {
		if session, ok := h.GetSession(sessionID.(string)); ok {
			return session.UserConnected
		}
	}
	return false
}

// buildStreamEvent 构造流生命周期事件（纯函数，可单测）
//
// payload 约定：device_id / user_id（用户 ObjectID hex，计费扣减用）/
// agent_id，消费端 event-processor.handleStreamEvent 落 sessions 表。
func buildStreamEvent(eventType string, session *Session, extra map[string]interface{}) map[string]interface{} {
	payload := map[string]interface{}{
		"device_id": session.DeviceID,
		"user_id":   session.UserID,
		"agent_id":  session.AgentID,
	}
	for k, v := range extra {
		payload[k] = v
	}
	return map[string]interface{}{
		"event_id":       jwt.GenerateSessionID(),
		"event_type":     "stream." + eventType,
		"aggregate_type": "session",
		"aggregate_id":   session.ID,
		"timestamp":      time.Now().UTC(),
		"actor":          "stream-server",
		"payload":        payload,
	}
}

// publishStreamEvent 发布流生命周期事件（sessions 表与周期计费的输入）
// nc 为 nil（单测/未接 NATS）时静默跳过
func (h *Hub) publishStreamEvent(eventType string, session *Session, extra map[string]interface{}) {
	if h.nc == nil || session == nil {
		return
	}
	data, err := json.Marshal(buildStreamEvent(eventType, session, extra))
	if err != nil {
		h.log.Warn("Failed to marshal stream event", zap.Error(err))
		return
	}
	if err := h.nc.Publish("event.stream."+eventType, data); err != nil {
		h.log.Warn("Failed to publish stream event",
			zap.String("event_type", eventType),
			zap.String("session_id", session.ID),
			zap.Error(err))
	}
}

// DisconnectUser 用户断开连接
func (h *Hub) DisconnectUser(sessionID string) {
	if session, ok := h.GetSession(sessionID); ok {
		h.log.Info("DisconnectUser called",
			zap.String("session_id", sessionID),
			zap.String("device_id", session.DeviceID),
			zap.Bool("agent_connected", session.AgentConn != nil),
		)
		// 只有 true->false 的 transition 才发 stopped，避免重复调用发重
		wasConnected := session.UserConnected
		session.UserConnected = false
		if session.UserConn != nil {
			session.UserConn.Conn.Close()
			session.UserConn = nil
		}

		h.log.Info("User disconnected",
			zap.String("session_id", sessionID),
			zap.String("device_id", session.DeviceID),
		)

		if wasConnected {
			h.publishStreamEvent("stopped", session, map[string]interface{}{
				"duration": int(time.Since(session.CreatedAt).Seconds()),
			})
		}

		if session.AgentConn == nil {
			h.cleanupSession(sessionID)
		}
	}
}

// DisconnectAgent Agent 断开连接
func (h *Hub) DisconnectAgent(sessionID string) {
	if session, ok := h.GetSession(sessionID); ok {
		if session.AgentConn != nil {
			session.AgentConn.Conn.Close()
			session.AgentConn = nil
		}

		h.log.Info("Agent disconnected",
			zap.String("session_id", sessionID),
			zap.String("device_id", session.DeviceID),
		)

		// 通知用户 Agent 断开
		if session.UserConn != nil {
			select {
			case session.UserConn.Send <- []byte(`{"type":"agent_disconnected"}`):
			default:
			}
		}

		// 如果用户也断开了，清理会话
		if !session.UserConnected {
			h.cleanupSession(sessionID)
		}
	}
}

// cleanupSession 清理会话
func (h *Hub) cleanupSession(sessionID string) {
	if session, ok := h.sessions.Load(sessionID); ok {
		s := session.(*Session)
		h.sessions.Delete(sessionID)
		// 使用 CompareAndDelete 防止 TOCTOU 竞态：
		// 只有当 deviceSessions[deviceID] 仍然指向当前 sessionID 时才删除，
		// 避免误删 ConnectUserByJWT 刚创建的新 session 的设备映射
		h.deviceSessions.CompareAndDelete(s.DeviceID, sessionID)

		h.stats.mu.Lock()
		h.stats.activeSessions--
		h.stats.mu.Unlock()

		h.log.Info("Session cleaned up",
			zap.String("session_id", sessionID),
			zap.String("device_id", s.DeviceID),
		)
	}
}

// CloseSession 关闭会话
func (h *Hub) CloseSession(sessionID string) {
	if session, ok := h.GetSession(sessionID); ok {
		// 关闭所有连接
		if session.UserConn != nil {
			session.UserConn.Conn.Close()
		}
		if session.AgentConn != nil {
			session.AgentConn.Conn.Close()
		}

		h.cleanupSession(sessionID)
	}
}

// RouteToAgent 路由消息到 Agent
func (h *Hub) RouteToAgent(sessionID string, data []byte) bool {
	if session, ok := h.GetSession(sessionID); ok {
		if session.AgentConn != nil {
			select {
			case session.AgentConn.Send <- data:
				h.recordBytesSent(len(data))
				return true
			default:
				h.log.Warn("Agent send buffer full",
					zap.String("session_id", sessionID),
				)
			}
		}
	}
	return false
}

// RouteToUser 路由消息到用户
// 缓冲满时平滑追帧：只丢弃最旧帧、保留最新的若干帧，
// 避免原来一次性清空整个队列导致的画面跳跃
func (h *Hub) RouteToUser(sessionID string, data []byte) bool {
	if session, ok := h.GetSession(sessionID); ok {
		if session.UserConn != nil {
			select {
			case session.UserConn.Send <- data:
				h.recordBytesSent(len(data))
				return true
			default:
				// keepLatest 必须小于缓冲容量，否则腾位后仍放不下新帧
				keepLatest := 2
				if c := cap(session.UserConn.Send); c-1 < keepLatest {
					keepLatest = c - 1
				}
				if keepLatest < 0 {
					keepLatest = 0
				}
				// 取出积压的旧帧，只保留最新的 keepLatest 帧
				var queued [][]byte
				drained := 0
				for {
					select {
					case m := <-session.UserConn.Send:
						queued = append(queued, m)
						drained++
					default:
						goto compact
					}
				}
			compact:
				start := len(queued) - keepLatest
				if start < 0 {
					start = 0
				}
				dropped := start
				for _, m := range queued[start:] {
					session.UserConn.Send <- m // 刚腾空，必定成功
				}
				if dropped > 0 {
					h.recordDropped(dropped)
				}
				select {
				case session.UserConn.Send <- data:
					h.recordBytesSent(len(data))
					if drained > keepLatest {
						h.log.Debug("User catch-up: dropped stale frames",
							zap.String("session_id", sessionID),
							zap.Int("dropped", dropped),
							zap.Int("kept", len(queued)-start),
						)
					}
					return true
				default:
					h.log.Warn("User send buffer full after compact",
						zap.String("session_id", sessionID),
						zap.Int("drained", drained),
					)
				}
			}
		}
	}
	return false
}

// RecordBytesReceived 记录接收的字节数
func (h *Hub) RecordBytesReceived(n int) {
	h.stats.mu.Lock()
	h.stats.totalBytesRecv += int64(n)
	h.stats.totalMessagesIn++
	h.stats.mu.Unlock()
}

func (h *Hub) recordBytesSent(n int) {
	h.stats.mu.Lock()
	h.stats.totalBytesSent += int64(n)
	h.stats.totalMessagesOut++
	h.stats.mu.Unlock()
}

func (h *Hub) recordDropped(n int) {
	h.stats.mu.Lock()
	h.stats.totalDropped += int64(n)
	h.stats.mu.Unlock()
}

// cleanupIdleSessions 清理空闲会话
func (h *Hub) cleanupIdleSessions() {
	now := time.Now()
	h.sessions.Range(func(key, value interface{}) bool {
		session := value.(*Session)
		// 如果用户和 Agent 都断开了，清理会话
		if !session.UserConnected && session.AgentConn == nil {
			h.cleanupSession(session.ID)
		}
		// 超过 30 分钟的会话也清理
		if now.Sub(session.CreatedAt) > 30*time.Minute {
			h.cleanupSession(session.ID)
		}
		return true
	})
}

// GetStats 获取统计信息
func (h *Hub) GetStats() map[string]interface{} {
	sessionCount := 0
	h.sessions.Range(func(_, _ interface{}) bool {
		sessionCount++
		return true
	})

	h.stats.mu.Lock()
	defer h.stats.mu.Unlock()

	return map[string]interface{}{
		"active_sessions": sessionCount,
		"total_sessions":  h.stats.totalSessions,
		"bytes_sent":      h.stats.totalBytesSent,
		"bytes_recv":      h.stats.totalBytesRecv,
		"messages_in":     h.stats.totalMessagesIn,
		"messages_out":    h.stats.totalMessagesOut,
		"dropped":         h.stats.totalDropped,
	}
}
