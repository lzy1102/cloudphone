// Package websocket WebSocket 连接管理
package websocket

import (
	"context"
	"sync"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"go.uber.org/zap"
)

// Client WebSocket 客户端连接
type Client struct {
	ID         string
	UserID     string
	DeviceID   string
	DeviceName string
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

// AgentConnection Agent 连接
type AgentConnection struct {
	AgentID    string
	Conn       WebSocketConn
	Send       chan []byte
	LastActive time.Time
	Devices    map[string]bool // 该 Agent 管理的设备ID
}

// Hub 连接管理中心
type Hub struct {
	// 设备连接: deviceID -> *Client
	deviceClients sync.Map

	// 用户连接: userID -> map[clientID]*Client
	userClients sync.Map

	// Agent 连接: agentID -> *AgentConnection
	agentConnections sync.Map

	// 设备到 Agent 映射: deviceID -> agentID
	deviceToAgent sync.Map

	// 注册通道
	register chan *Client

	// 注销通道
	unregister chan *Client

	// Agent 注册通道
	agentRegister chan *AgentConnection

	// Agent 注销通道
	agentUnregister chan *AgentConnection

	// 日志
	log *zap.Logger

	// 设备仓库
	deviceRepo DeviceRepository

	// 运行状态
	running bool
}

// DeviceRepository 设备仓库接口
type DeviceRepository interface {
	FindByDeviceID(ctx context.Context, deviceID string) (*model.Device, error)
	Update(ctx context.Context, device *model.Device) error
}

// NewHub 创建 Hub
func NewHub(log *zap.Logger, deviceRepo DeviceRepository) *Hub {
	return &Hub{
		register:        make(chan *Client, 256),
		unregister:      make(chan *Client, 256),
		agentRegister:   make(chan *AgentConnection, 256),
		agentUnregister: make(chan *AgentConnection, 256),
		log:             log,
		deviceRepo:      deviceRepo,
		running:         true,
	}
}

// Run 运行 Hub
func (h *Hub) Run() {
	for h.running {
		select {
		case client := <-h.register:
			h.handleRegister(client)

		case client := <-h.unregister:
			h.handleUnregister(client)

		case agent := <-h.agentRegister:
			h.handleAgentRegister(agent)

		case agent := <-h.agentUnregister:
			h.handleAgentUnregister(agent)
		}
	}
}

// Stop 停止 Hub
func (h *Hub) Stop() {
	h.running = false
}

// handleRegister 处理客户端注册
func (h *Hub) handleRegister(client *Client) {
	// 添加到设备连接
	h.deviceClients.Store(client.DeviceID, client)

	// 添加到用户连接
	userClients, _ := h.userClients.LoadOrStore(client.UserID, &sync.Map{})
	userClients.(*sync.Map).Store(client.ID, client)

	h.log.Info("Client connected",
		zap.String("client_id", client.ID),
		zap.String("user_id", client.UserID),
		zap.String("device_id", client.DeviceID),
	)
}

// handleUnregister 处理客户端断开
func (h *Hub) handleUnregister(client *Client) {
	// 从设备连接中删除
	h.deviceClients.Delete(client.DeviceID)

	// 从用户连接中删除
	if userClients, ok := h.userClients.Load(client.UserID); ok {
		userClients.(*sync.Map).Delete(client.ID)
	}

	h.log.Info("Client disconnected",
		zap.String("client_id", client.ID),
		zap.String("device_id", client.DeviceID),
	)
}

// handleAgentRegister 处理 Agent 注册
func (h *Hub) handleAgentRegister(agent *AgentConnection) {
	h.agentConnections.Store(agent.AgentID, agent)

	// 注册设备映射
	for deviceID := range agent.Devices {
		h.deviceToAgent.Store(deviceID, agent.AgentID)
	}

	h.log.Info("Agent connected",
		zap.String("agent_id", agent.AgentID),
		zap.Int("devices", len(agent.Devices)),
	)
}

// handleAgentUnregister 处理 Agent 断开
func (h *Hub) handleAgentUnregister(agent *AgentConnection) {
	h.agentConnections.Delete(agent.AgentID)

	// 清理设备映射
	for deviceID := range agent.Devices {
		h.deviceToAgent.Delete(deviceID)
	}

	h.log.Info("Agent disconnected",
		zap.String("agent_id", agent.AgentID),
	)
}

// RegisterClient 注册客户端
func (h *Hub) RegisterClient(client *Client) {
	h.register <- client
}

// UnregisterClient 注销客户端
func (h *Hub) UnregisterClient(client *Client) {
	h.unregister <- client
}

// RegisterAgent 注册 Agent
func (h *Hub) RegisterAgent(agent *AgentConnection) {
	h.agentRegister <- agent
}

// UnregisterAgent 注销 Agent
func (h *Hub) UnregisterAgent(agent *AgentConnection) {
	h.agentUnregister <- agent
}

// GetDeviceClient 获取设备客户端
func (h *Hub) GetDeviceClient(deviceID string) (*Client, bool) {
	if v, ok := h.deviceClients.Load(deviceID); ok {
		return v.(*Client), true
	}
	return nil, false
}

// GetAgentConnection 获取 Agent 连接
func (h *Hub) GetAgentConnection(agentID string) (*AgentConnection, bool) {
	if v, ok := h.agentConnections.Load(agentID); ok {
		return v.(*AgentConnection), true
	}
	return nil, false
}

// GetDeviceAgent 获取设备对应的 Agent ID
func (h *Hub) GetDeviceAgent(deviceID string) (string, bool) {
	if v, ok := h.deviceToAgent.Load(deviceID); ok {
		return v.(string), true
	}
	return "", false
}

// BroadcastToDevice 向设备所有查看者广播消息
func (h *Hub) BroadcastToDevice(deviceID string, message []byte) {
	if client, ok := h.GetDeviceClient(deviceID); ok {
		select {
		case client.Send <- message:
		default:
			h.log.Warn("Client send buffer full",
				zap.String("device_id", deviceID),
			)
		}
	}
}

// SendToAgent 向 Agent 发送消息
func (h *Hub) SendToAgent(agentID string, message []byte) bool {
	if agent, ok := h.GetAgentConnection(agentID); ok {
		select {
		case agent.Send <- message:
			return true
		default:
			h.log.Warn("Agent send buffer full",
				zap.String("agent_id", agentID),
			)
		}
	}
	return false
}

// RouteInputEvent 路由输入事件到 Agent
func (h *Hub) RouteInputEvent(deviceID string, eventType string, data []byte) error {
	// 获取设备对应的 Agent
	agentID, ok := h.GetDeviceAgent(deviceID)
	if !ok {
		// 尝试从数据库获取
		ctx := context.Background()
		device, err := h.deviceRepo.FindByDeviceID(ctx, deviceID)
		if err != nil {
			return err
		}
		agentID = device.AgentID
		h.deviceToAgent.Store(deviceID, agentID)
	}

	// 直接发送到 Agent
	if h.SendToAgent(agentID, data) {
		return nil
	}

	return nil
}

// GetStats 获取连接统计
func (h *Hub) GetStats() map[string]interface{} {
	deviceCount := 0
	h.deviceClients.Range(func(_, _ interface{}) bool {
		deviceCount++
		return true
	})

	agentCount := 0
	h.agentConnections.Range(func(_, _ interface{}) bool {
		agentCount++
		return true
	})

	userCount := 0
	h.userClients.Range(func(_, _ interface{}) bool {
		userCount++
		return true
	})

	return map[string]interface{}{
		"device_connections": deviceCount,
		"agent_connections":  agentCount,
		"user_connections":   userCount,
	}
}
