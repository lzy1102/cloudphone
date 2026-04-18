// Package stream WebSocket 流中转服务
// 无状态服务，通过 JWT session_key 验证连接
// 只维护活跃连接，不存储会话元数据
package stream

import (
	"sync"
	"time"

	"github.com/cloudphone/api-gateway/pkg/jwt"
	"go.uber.org/zap"
)

// Session 会话，管理一对连接
// 元数据从 JWT 解析，不在此存储
type Session struct {
	ID            string            // 会话 ID (从 JWT)
	DeviceID      string            // 设备 ID (从 JWT)
	UserID        string            // 用户 ID (从 JWT, 可能为空)
	AgentID       string            // Agent ID (从 JWT, 可能为空)
	UserConn      *UserConnection   // 用户连接（最多一个）
	AgentConn     *AgentConnection  // Agent 连接
	CreatedAt     time.Time         // 创建时间
	ExpiresAt     time.Time         // 过期时间
	UserConnected bool              // 用户是否已连接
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
}

// NewHub 创建 Hub
func NewHub(log *zap.Logger) *Hub {
	return &Hub{
		log:     log,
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

	// ⭐ 关键修复：检查设备是否已有旧会话（可能是残留的），清理后再创建新会话
	if existingSessionID, ok := h.deviceSessions.Load(deviceID); ok {
		if existingSession, ok := h.sessions.Load(existingSessionID); ok {
			s := existingSession.(*Session)
			if s.ID != sessionID {
				// 设备被旧 session 占用，且是不同 session → 清理旧 session
				h.log.Info("Cleaning up stale device session",
					zap.String("device_id", deviceID),
					zap.String("old_session_id", s.ID),
					zap.String("new_session_id", sessionID),
				)
				// 关闭旧连接
				if s.UserConn != nil {
					s.UserConn.Conn.Close()
					s.UserConn = nil
				}
				if s.AgentConn != nil {
					// 通知 Agent 旧会话被清理
					select {
					case s.AgentConn.Send <- []byte(`{"type":"session_replaced"}`):
					default:
					}
					s.AgentConn.Conn.Close()
					s.AgentConn = nil
				}
				h.cleanupSession(s.ID)
			} else if s.UserConnected {
				// 同一 session 但用户已连接 → 拒绝重复连接
				h.log.Warn("Device session already active",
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

	return session
}

// ConnectAgentByJWT 通过 JWT 连接 Agent
// 无状态设计：从 JWT 提取会话信息
func (h *Hub) ConnectAgentByJWT(claims *jwt.SessionClaims, agentConn *AgentConnection) *Session {
	sessionID := claims.SessionID
	deviceID := claims.DeviceID

	// 查找或创建会话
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

// DisconnectUser 用户断开连接
func (h *Hub) DisconnectUser(sessionID string) {
	if session, ok := h.GetSession(sessionID); ok {
		session.UserConnected = false
		if session.UserConn != nil {
			session.UserConn.Conn.Close()
			session.UserConn = nil
		}

		h.log.Info("User disconnected",
			zap.String("session_id", sessionID),
			zap.String("device_id", session.DeviceID),
		)

		// ⭐ 关键修复：通知 Agent 停止推流（防止推流到新设备时旧流仍在推送）
		if session.AgentConn != nil {
			select {
			case session.AgentConn.Send <- []byte(`{"type":"user_disconnected"}`):
				h.log.Info("Sent user_disconnected notification to Agent",
					zap.String("session_id", sessionID),
					zap.String("device_id", session.DeviceID),
				)
			default:
				h.log.Warn("Failed to notify Agent, buffer full",
					zap.String("session_id", sessionID),
				)
			}
		}

		// ⭐ 关键修复：用户断开后，立即清理设备映射和会话（释放设备占用）
		// 原因：用户退出后不应继续占用设备，新用户连接时需要新 session
		// 注意：Agent 连接也会随之断开（因为收到 user_disconnected 后会自动关闭）
		if session.AgentConn != nil {
			// 给 Agent 一点时间处理通知，然后清理
			go func() {
				time.Sleep(500 * time.Millisecond)
				h.cleanupSession(sessionID)
			}()
		} else {
			// Agent 已经断开，立即清理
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
		h.deviceSessions.Delete(s.DeviceID)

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
func (h *Hub) RouteToUser(sessionID string, data []byte) bool {
	if session, ok := h.GetSession(sessionID); ok {
		if session.UserConn != nil {
			select {
			case session.UserConn.Send <- data:
				h.recordBytesSent(len(data))
				return true
			default:
				h.log.Warn("User send buffer full",
					zap.String("session_id", sessionID),
				)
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
		"active_sessions":   sessionCount,
		"total_sessions":    h.stats.totalSessions,
		"bytes_sent":        h.stats.totalBytesSent,
		"bytes_recv":        h.stats.totalBytesRecv,
		"messages_in":       h.stats.totalMessagesIn,
		"messages_out":      h.stats.totalMessagesOut,
	}
}
