// Package stream WebSocket 处理器
// 无状态服务，通过 JWT session_key 验证连接
package stream

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/cloudphone/api-gateway/pkg/jwt"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  64 * 1024, // 64KB - 优化后，减少延迟
	WriteBufferSize: 64 * 1024, // 64KB - 优化后，减少延迟
	CheckOrigin: func(r *http.Request) bool {
		return true // 允许所有来源
	},
	// 启用压缩（可选，根据网络情况决定）
	// EnableCompression: true,
}

// Handler WebSocket 处理器
type Handler struct {
	hub          *Hub
	log          *zap.Logger
	sessionMgr   *jwt.SessionManager
}

// NewHandler 创建 WebSocket 处理器
func NewHandler(hub *Hub, log *zap.Logger, sessionSecret string) *Handler {
	return &Handler{
		hub:        hub,
		log:        log,
		sessionMgr: jwt.NewSessionManager(sessionSecret, "cloudphone-stream", 30*time.Minute),
	}
}

// HandleUserConnect 处理用户连接
// 用户通过 JWT session_key 连接，验证后建立会话
// GET /ws/user?session_key=xxx
func (h *Handler) HandleUserConnect(c *gin.Context) {
	sessionKey := c.Query("session_key")
	if sessionKey == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session_key required"})
		return
	}

	// 验证 JWT session_key
	claims, err := h.sessionMgr.ValidateSession(sessionKey)
	if err != nil {
		h.log.Warn("Invalid session key", zap.Error(err))
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired session_key"})
		return
	}

	// 检查是否是用户 token (必须包含 user_id)
	if claims.UserID == "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "not a user session token"})
		return
	}

	// 升级为 WebSocket
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		h.log.Error("WebSocket upgrade failed", zap.Error(err))
		return
	}

	// 创建用户连接
	// Send 缓冲 64（约 2s 视频）：再大只是堆积延迟，平滑追帧会丢旧帧兜底
	userConn := &UserConnection{
		ID:         generateConnID("user"),
		UserID:     claims.UserID,
		Conn:       &wsConnWrapper{conn: conn},
		Send:       make(chan []byte, 64),
		LastActive: time.Now(),
	}

	// 连接到会话 (使用 JWT 中的信息)
	session := h.hub.ConnectUserByJWT(claims, userConn)
	if session == nil {
		conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"error","message":"device is occupied"}`))
		conn.Close()
		return
	}

	h.log.Info("User WebSocket connected",
		zap.String("session_id", claims.SessionID),
		zap.String("user_id", claims.UserID),
		zap.String("device_id", claims.DeviceID),
	)

	// 启动读写协程
	go h.userWritePump(session, userConn)
	h.userReadPump(session, userConn)
}

// HandleAgentConnect 处理 Agent 连接
// Agent 通过 JWT session_key 连接，验证后建立会话
// GET /ws/agent?session_key=xxx
func (h *Handler) HandleAgentConnect(c *gin.Context) {
	sessionKey := c.Query("session_key")

	if sessionKey == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session_key required"})
		return
	}

	// 验证 JWT session_key
	claims, err := h.sessionMgr.ValidateSession(sessionKey)
	if err != nil {
		h.log.Warn("Invalid agent session key", zap.Error(err))
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired session_key"})
		return
	}

	// 检查是否是 Agent token (必须包含 agent_id)
	if claims.AgentID == "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "not an agent session token"})
		return
	}

	// 升级为 WebSocket
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		h.log.Error("Agent WebSocket upgrade failed", zap.Error(err))
		return
	}

	// 创建 Agent 连接
	agentConn := &AgentConnection{
		ID:         generateConnID("agent"),
		AgentID:    claims.AgentID,
		Conn:       &wsConnWrapper{conn: conn},
		Send:       make(chan []byte, 64),
		LastActive: time.Now(),
	}

	// 连接到会话 (使用 JWT 中的信息)
	session := h.hub.ConnectAgentByJWT(claims, agentConn)

	h.log.Info("Agent WebSocket connected",
		zap.String("session_id", claims.SessionID),
		zap.String("agent_id", claims.AgentID),
		zap.String("device_id", claims.DeviceID),
	)

	// 启动读写协程
	go h.agentWritePump(session, agentConn)
	h.agentReadPump(session, agentConn)
}

// HandleGetSession 获取会话状态
// GET /internal/session/:id
func (h *Handler) HandleGetSession(c *gin.Context) {
	sessionID := c.Param("id")

	session, ok := h.hub.GetSession(sessionID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"session_id":      session.ID,
		"device_id":       session.DeviceID,
		"user_connected":  session.UserConnected,
		"agent_connected": session.AgentConn != nil,
		"expires_at":      session.ExpiresAt.Unix(),
	})
}

// HandleCloseSession 关闭会话
// DELETE /internal/session/:id
func (h *Handler) HandleCloseSession(c *gin.Context) {
	sessionID := c.Param("id")
	h.hub.CloseSession(sessionID)
	c.JSON(http.StatusOK, gin.H{"message": "session closed"})
}

// userReadPump 读取用户消息，转发到 Agent
func (h *Handler) userReadPump(session *Session, userConn *UserConnection) {
	defer func() {
		h.hub.DisconnectUser(session.ID)
		userConn.Conn.Close()
	}()

	conn := userConn.Conn.(*wsConnWrapper).conn

	conn.SetReadLimit(512 * 1024)
	conn.SetReadDeadline(time.Now().Add(120 * time.Second))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(120 * time.Second))
		return nil
	})

	for {
		messageType, data, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				h.log.Error("User read error", zap.Error(err))
			}
			break
		}

		userConn.LastActive = time.Now()
		h.hub.RecordBytesReceived(len(data))

		var rawMsg map[string]interface{}
		if err := json.Unmarshal(data, &rawMsg); err != nil {
			h.log.Warn("Invalid user message format", zap.Error(err))
			continue
		}

		msgType, _ := rawMsg["type"].(string)
		if msgType != "ping" {
			h.log.Info("User message received",
				zap.String("type", msgType),
				zap.String("session_id", session.ID),
				zap.String("device_id", session.DeviceID),
			)
		}

		rawMsg["device_id"] = session.DeviceID
		data, _ = json.Marshal(rawMsg)

		if !h.hub.RouteToAgent(session.ID, data) {
			h.sendToUser(userConn, &Message{Type: "error", Data: map[string]interface{}{"message": "agent not connected"}})
		}

		_ = messageType
	}
}

// userWritePump 发送消息到用户
func (h *Handler) userWritePump(session *Session, userConn *UserConnection) {
	conn := userConn.Conn.(*wsConnWrapper).conn
	ticker := time.NewTicker(20 * time.Second)
	defer func() {
		ticker.Stop()
		conn.Close()
	}()

	for {
		select {
		case message, ok := <-userConn.Send:
			conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			if err := conn.WriteMessage(websocket.BinaryMessage, message); err != nil {
				h.log.Error("User write error", zap.Error(err))
				return
			}

		case <-ticker.C:
			conn.SetWriteDeadline(time.Now().Add(60 * time.Second))
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// agentReadPump 读取 Agent 消息，转发到用户
func (h *Handler) agentReadPump(session *Session, agentConn *AgentConnection) {
	defer func() {
		h.hub.DisconnectAgent(session.ID)
		agentConn.Conn.Close()
	}()

	conn := agentConn.Conn.(*wsConnWrapper).conn

	for {
		messageType, data, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				h.log.Error("Agent read error", zap.Error(err))
			}
			break
		}

		agentConn.LastActive = time.Now()
		h.hub.RecordBytesReceived(len(data))

		// 直接转发到用户（视频帧等二进制数据）
		if !h.hub.RouteToUser(session.ID, data) {
			// 用户未连接，可以缓存或丢弃
			h.log.Debug("No user connected, dropping message",
				zap.String("session_id", session.ID),
				zap.Int("size", len(data)),
			)
		}

		_ = messageType
	}
}

// agentWritePump 发送消息到 Agent
func (h *Handler) agentWritePump(session *Session, agentConn *AgentConnection) {
	conn := agentConn.Conn.(*wsConnWrapper).conn
	ticker := time.NewTicker(30 * time.Second)
	defer func() {
		ticker.Stop()
		conn.Close()
	}()

	for {
		select {
		case message, ok := <-agentConn.Send:
			conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			if err := conn.WriteMessage(websocket.TextMessage, message); err != nil {
				h.log.Error("Agent write error", zap.Error(err))
				return
			}

		case <-ticker.C:
			conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// sendToUser 发送消息到用户
func (h *Handler) sendToUser(userConn *UserConnection, msg *Message) {
	data, _ := json.Marshal(msg)
	select {
	case userConn.Send <- data:
	default:
	}
}

// wsConnWrapper WebSocket 连接包装器
type wsConnWrapper struct {
	conn *websocket.Conn
}

func (w *wsConnWrapper) ReadMessage() (int, []byte, error) {
	return w.conn.ReadMessage()
}

func (w *wsConnWrapper) WriteMessage(messageType int, data []byte) error {
	return w.conn.WriteMessage(messageType, data)
}

func (w *wsConnWrapper) Close() error {
	return w.conn.Close()
}

// Message 消息结构
type Message struct {
	Type     string                 `json:"type"`
	DeviceID string                 `json:"device_id,omitempty"`
	Data     map[string]interface{} `json:"data,omitempty"`
}

// generateConnID 生成连接 ID
func generateConnID(prefix string) string {
	return prefix + "_" + time.Now().Format("20060102150405") + randomString(8)
}

// randomString 生成随机字符串
func randomString(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = letters[time.Now().Nanosecond()%len(letters)]
	}
	return string(b)
}
