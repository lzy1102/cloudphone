// Package websocket WebSocket 处理器
package websocket

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/cloudphone/api-gateway/pkg/jwt"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.uber.org/zap"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024 * 1024,  // 1MB
	WriteBufferSize: 1024 * 1024,  // 1MB
	CheckOrigin: func(r *http.Request) bool {
		return true // 允许所有来源，生产环境应限制
	},
}

// Handler WebSocket 处理器
type Handler struct {
	hub           *Hub
	log           *zap.Logger
	jwtService    *jwt.JWTService
	deviceService service.DeviceServiceInterface

	clients sync.Map

	deviceToDeviceID sync.Map
}

func NewHandler(hub *Hub, log *zap.Logger, jwtService *jwt.JWTService, deviceService service.DeviceServiceInterface) *Handler {
	return &Handler{
		hub:           hub,
		log:           log,
		jwtService:    jwtService,
		deviceService: deviceService,
	}
}

// HandleDeviceStream 处理设备流连接（用户端）
func (h *Handler) HandleDeviceStream(c *gin.Context) {
	// 1. 验证 JWT Token
	token := c.Query("token")
	if token == "" {
		// 尝试从 Header 获取
		token = c.GetHeader("Sec-WebSocket-Protocol")
		if token == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "token required"})
			return
		}
	}

	claims, err := h.jwtService.ParseToken(token)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
		return
	}

	// 2. 获取设备 ID
	deviceIDStr := c.Param("id")
	deviceID, err := primitive.ObjectIDFromHex(deviceIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid device id"})
		return
	}

	userID, err := primitive.ObjectIDFromHex(claims.UserID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user id"})
		return
	}

	// 3. 验证设备归属
	ctx := context.Background()
	device, err := h.deviceService.GetDevice(ctx, deviceID, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
		return
	}

	// 4. 检查设备状态
	if device.Status != model.DeviceStatusRunning {
		c.JSON(http.StatusBadRequest, gin.H{"error": "device not running"})
		return
	}

	// 5. 升级为 WebSocket
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		h.log.Error("WebSocket upgrade failed", zap.Error(err))
		return
	}

	// 6. 创建客户端
	client := &Client{
		ID:         generateClientID(),
		UserID:     userID.Hex(),
		DeviceID:   device.DeviceID,
		DeviceName: device.Name,
		Conn:       &wsConnWrapper{conn: conn},
		Send:       make(chan []byte, 256),
		LastActive: time.Now(),
	}

	// 7. 注册到 Hub
	h.hub.RegisterClient(client)
	h.clients.Store(client.ID, client)
	h.deviceToDeviceID.Store(deviceID.Hex(), device.DeviceID)

	// 8. 启动读写协程
	go h.writePump(client)
	go h.readPump(client, device)

	h.log.Info("Device stream connected",
		zap.String("client_id", client.ID),
		zap.String("device_id", device.DeviceID),
		zap.String("agent_id", device.AgentID),
	)
}

// HandleAgentConnection 处理 Agent 连接
func (h *Handler) HandleAgentConnection(c *gin.Context) {
	// 1. 验证 Agent Token
	agentID := c.Query("agent_id")
	agentToken := c.Query("token")

	if agentID == "" || agentToken == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "agent_id and token required"})
		return
	}

	// TODO: 验证 agentToken

	// 2. 升级为 WebSocket
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		h.log.Error("Agent WebSocket upgrade failed", zap.Error(err))
		return
	}

	// 3. 创建 Agent 连接
	agent := &AgentConnection{
		AgentID:    agentID,
		Conn:       &wsConnWrapper{conn: conn},
		Send:       make(chan []byte, 1024),
		LastActive: time.Now(),
		Devices:    make(map[string]bool),
	}

	// 4. 注册到 Hub
	h.hub.RegisterAgent(agent)

	// 5. 启动读写协程
	go h.agentWritePump(agent)
	go h.agentReadPump(agent)

	h.log.Info("Agent connected", zap.String("agent_id", agentID))
}

// readPump 读取客户端消息
func (h *Handler) readPump(client *Client, device *model.Device) {
	defer func() {
		h.hub.UnregisterClient(client)
		h.clients.Delete(client.ID)
		client.Conn.Close()
	}()

	conn := client.Conn.(*wsConnWrapper).conn

	for {
		messageType, data, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				h.log.Error("Read error", zap.Error(err))
			}
			break
		}

		client.LastActive = time.Now()

		// 解析消息
		var msg Message
		if err := json.Unmarshal(data, &msg); err != nil {
			h.log.Warn("Invalid message format", zap.Error(err))
			continue
		}

		// 处理不同类型的消息
		switch msg.Type {
		case "touch":
			h.handleTouchEvent(client, device, msg)
		case "key":
			h.handleKeyEvent(client, device, msg)
		case "text":
			h.handleTextEvent(client, device, msg)
		case "scroll":
			h.handleScrollEvent(client, device, msg)
		case "ping":
			// 响应心跳
			h.sendMessage(client, &Message{Type: "pong"})
		default:
			h.log.Warn("Unknown message type", zap.String("type", msg.Type))
		}

		_ = messageType
	}
}

// writePump 发送消息到客户端
func (h *Handler) writePump(client *Client) {
	conn := client.Conn.(*wsConnWrapper).conn
	ticker := time.NewTicker(30 * time.Second)
	defer func() {
		ticker.Stop()
		conn.Close()
	}()

	for {
		select {
		case message, ok := <-client.Send:
			conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			if err := conn.WriteMessage(websocket.BinaryMessage, message); err != nil {
				h.log.Error("Write error", zap.Error(err))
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

// agentReadPump 读取 Agent 消息
func (h *Handler) agentReadPump(agent *AgentConnection) {
	defer func() {
		h.hub.UnregisterAgent(agent)
		agent.Conn.Close()
	}()

	conn := agent.Conn.(*wsConnWrapper).conn

	for {
		messageType, data, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				h.log.Error("Agent read error", zap.Error(err))
			}
			break
		}

		agent.LastActive = time.Now()

		// 解析消息
		var msg AgentMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			// 可能是二进制视频帧
			if messageType == websocket.BinaryMessage {
				// 转发视频帧到设备客户端
				if client, ok := h.hub.GetDeviceClient(msg.DeviceID); ok {
					select {
					case client.Send <- data:
					default:
					}
				}
			}
			continue
		}

		// 处理不同类型的消息
		switch msg.Type {
		case "video_frame":
			// 转发视频帧到设备客户端
			h.hub.BroadcastToDevice(msg.DeviceID, data)
		case "device_status":
			// 处理设备状态变更
			h.handleDeviceStatus(agent, msg)
		case "screenshot":
			// 转发截图
			h.hub.BroadcastToDevice(msg.DeviceID, data)
		default:
			h.log.Warn("Unknown agent message type", zap.String("type", msg.Type))
		}
	}
}

// agentWritePump 发送消息到 Agent
func (h *Handler) agentWritePump(agent *AgentConnection) {
	conn := agent.Conn.(*wsConnWrapper).conn
	ticker := time.NewTicker(30 * time.Second)
	defer func() {
		ticker.Stop()
		conn.Close()
	}()

	for {
		select {
		case message, ok := <-agent.Send:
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

// handleTouchEvent 处理触摸事件
func (h *Handler) handleTouchEvent(client *Client, device *model.Device, msg Message) {
	// 构建触摸事件
	event := map[string]interface{}{
		"type":      "touch",
		"device_id": device.DeviceID,
		"action":    msg.Data["action"],
		"x":         msg.Data["x"],
		"y":         msg.Data["y"],
		"pointer":   msg.Data["pointer"],
		"timestamp": time.Now().UnixNano(),
	}

	data, _ := json.Marshal(event)

	// 路由到 Agent
	if err := h.hub.RouteInputEvent(device.DeviceID, "touch", data); err != nil {
		h.log.Error("Route touch event failed", zap.Error(err))
	}
}

// handleKeyEvent 处理按键事件
func (h *Handler) handleKeyEvent(client *Client, device *model.Device, msg Message) {
	event := map[string]interface{}{
		"type":      "key",
		"device_id": device.DeviceID,
		"keycode":   msg.Data["keycode"],
		"action":    msg.Data["action"],
		"timestamp": time.Now().UnixNano(),
	}

	data, _ := json.Marshal(event)

	if err := h.hub.RouteInputEvent(device.DeviceID, "key", data); err != nil {
		h.log.Error("Route key event failed", zap.Error(err))
	}
}

// handleTextEvent 处理文本输入事件
func (h *Handler) handleTextEvent(client *Client, device *model.Device, msg Message) {
	event := map[string]interface{}{
		"type":      "text",
		"device_id": device.DeviceID,
		"text":      msg.Data["text"],
		"timestamp": time.Now().UnixNano(),
	}

	data, _ := json.Marshal(event)

	if err := h.hub.RouteInputEvent(device.DeviceID, "text", data); err != nil {
		h.log.Error("Route text event failed", zap.Error(err))
	}
}

// handleScrollEvent 处理滚动事件
func (h *Handler) handleScrollEvent(client *Client, device *model.Device, msg Message) {
	event := map[string]interface{}{
		"type":       "scroll",
		"device_id":  device.DeviceID,
		"start_x":    msg.Data["start_x"],
		"start_y":    msg.Data["start_y"],
		"end_x":      msg.Data["end_x"],
		"end_y":      msg.Data["end_y"],
		"duration":   msg.Data["duration"],
		"timestamp":  time.Now().UnixNano(),
	}

	data, _ := json.Marshal(event)

	if err := h.hub.RouteInputEvent(device.DeviceID, "scroll", data); err != nil {
		h.log.Error("Route scroll event failed", zap.Error(err))
	}
}

// handleDeviceStatus 处理设备状态变更
func (h *Handler) handleDeviceStatus(agent *AgentConnection, msg AgentMessage) {
	ctx := context.Background()

	status, ok := msg.Data["status"].(string)
	if !ok {
		return
	}

	deviceID, _ := msg.Data["device_id"].(string)
	if deviceID == "" {
		return
	}

	devices, _ := h.deviceService.GetDeviceByDeviceID(ctx, deviceID)
	if devices == nil {
		return
	}

	containerID, _ := msg.Data["container_id"].(string)
	adbPort := 0
	streamPort := 0
	if v, ok := msg.Data["adb_port"].(float64); ok {
		adbPort = int(v)
	}
	if v, ok := msg.Data["stream_port"].(float64); ok {
		streamPort = int(v)
	}

	if containerID != "" || adbPort > 0 || streamPort > 0 {
		h.deviceService.UpdateDeviceStatusWithContainer(ctx, deviceID, status, containerID, adbPort, streamPort)
	} else {
		h.deviceService.UpdateDeviceStatus(ctx, deviceID, status)
	}

	h.log.Info("Device status updated",
		zap.String("device_id", deviceID),
		zap.String("status", status),
	)
}

// sendMessage 发送消息到客户端
func (h *Handler) sendMessage(client *Client, msg *Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}

	select {
	case client.Send <- data:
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
	Type string                 `json:"type"`
	Data map[string]interface{} `json:"data,omitempty"`
}

// AgentMessage Agent 消息结构
type AgentMessage struct {
	Type     string                 `json:"type"`
	DeviceID string                 `json:"device_id"`
	Data     map[string]interface{} `json:"data,omitempty"`
}

// generateClientID 生成客户端 ID
func generateClientID() string {
	return fmt.Sprintf("client_%d", time.Now().UnixNano())
}

// GetStats 获取 WebSocket 统计信息
func (h *Handler) GetStats() map[string]interface{} {
	return h.hub.GetStats()
}

// HandleGetStats 获取统计信息 API
func (h *Handler) HandleGetStats(c *gin.Context) {
	c.JSON(http.StatusOK, h.GetStats())
}

// HandleUserNotify 处理用户通知 WebSocket 连接
func (h *Handler) HandleUserNotify(c *gin.Context) {
	token := c.Query("token")
	if token == "" {
		token = c.GetHeader("Sec-WebSocket-Protocol")
		if token == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "token required"})
			return
		}
	}

	claims, err := h.jwtService.ParseToken(token)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
		return
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		h.log.Error("User notify WebSocket upgrade failed", zap.Error(err))
		return
	}

	uc := &UserClient{
		ID:     fmt.Sprintf("user_notify_%d", time.Now().UnixNano()),
		UserID: claims.UserID,
		Conn:   &wsConnWrapper{conn: conn},
		Send:   make(chan []byte, 256),
	}

	h.hub.RegisterUserClient(uc)

	go h.userNotifyWritePump(uc, conn)
	go h.userNotifyReadPump(uc, conn)
}

// userNotifyReadPump 读取用户通知客户端消息
func (h *Handler) userNotifyReadPump(uc *UserClient, conn *websocket.Conn) {
	defer func() {
		h.hub.UnregisterUserClient(uc)
		conn.Close()
	}()

	conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})

	for {
		_, _, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				h.log.Error("User notify read error", zap.Error(err))
			}
			break
		}
	}
}

// userNotifyWritePump 发送消息到用户通知客户端
func (h *Handler) userNotifyWritePump(uc *UserClient, conn *websocket.Conn) {
	ticker := time.NewTicker(30 * time.Second)
	defer func() {
		ticker.Stop()
		conn.Close()
	}()

	for {
		select {
		case message, ok := <-uc.Send:
			conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			if err := conn.WriteMessage(websocket.TextMessage, message); err != nil {
				h.log.Error("User notify write error", zap.Error(err))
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
