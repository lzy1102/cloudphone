// Package websocket WebSocket 连接管理
package websocket

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/cloudphone/api-gateway/internal/service"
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

// UserClient 用户通知 WebSocket 客户端
type UserClient struct {
	ID     string
	UserID string
	Conn   WebSocketConn
	Send   chan []byte
}

// Hub 连接管理中心
type Hub struct {
	// 设备连接: deviceID -> *Client
	deviceClients sync.Map

	// 用户连接: userID -> map[clientID]*Client
	userClients sync.Map

	// 用户通知连接: userID -> map[clientID]*UserClient
	userNotifyClients sync.Map

	// Agent 连接: agentID -> *AgentConnection
	agentConnections sync.Map

	// 设备到 Agent 映射: deviceID -> agentID
	deviceToAgent sync.Map

	// 注册通道
	register chan *Client

	// 注销通道
	unregister chan *Client

	// 用户通知注册通道
	userNotifyRegister chan *UserClient

	// 用户通知注销通道
	userNotifyUnregister chan *UserClient

	// Agent 注册通道
	agentRegister chan *AgentConnection

	// Agent 注销通道
	agentUnregister chan *AgentConnection

	// 日志
	log *zap.Logger

	deviceService service.DeviceServiceInterface

	running bool
}

func NewHub(log *zap.Logger, deviceService service.DeviceServiceInterface) *Hub {
	return &Hub{
		register:             make(chan *Client, 256),
		unregister:           make(chan *Client, 256),
		userNotifyRegister:   make(chan *UserClient, 256),
		userNotifyUnregister: make(chan *UserClient, 256),
		agentRegister:        make(chan *AgentConnection, 256),
		agentUnregister:      make(chan *AgentConnection, 256),
		log:                  log,
		deviceService:        deviceService,
		running:              true,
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

		case uc := <-h.userNotifyRegister:
			h.handleUserNotifyRegister(uc)

		case uc := <-h.userNotifyUnregister:
			h.handleUserNotifyUnregister(uc)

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

// handleUserNotifyRegister 处理用户通知连接注册
func (h *Hub) handleUserNotifyRegister(uc *UserClient) {
	clients, _ := h.userNotifyClients.LoadOrStore(uc.UserID, &sync.Map{})
	clients.(*sync.Map).Store(uc.ID, uc)

	h.log.Info("User notify client connected",
		zap.String("client_id", uc.ID),
		zap.String("user_id", uc.UserID),
	)
}

// handleUserNotifyUnregister 处理用户通知连接断开
func (h *Hub) handleUserNotifyUnregister(uc *UserClient) {
	if clients, ok := h.userNotifyClients.Load(uc.UserID); ok {
		clients.(*sync.Map).Delete(uc.ID)
	}

	h.log.Info("User notify client disconnected",
		zap.String("client_id", uc.ID),
		zap.String("user_id", uc.UserID),
	)
}

// RegisterUserClient 注册用户通知客户端
func (h *Hub) RegisterUserClient(uc *UserClient) {
	h.userNotifyRegister <- uc
}

// UnregisterUserClient 注销用户通知客户端
func (h *Hub) UnregisterUserClient(uc *UserClient) {
	h.userNotifyUnregister <- uc
}

// BroadcastToUser 向用户广播消息
func (h *Hub) BroadcastToUser(userID string, message interface{}) {
	data, err := json.Marshal(message)
	if err != nil {
		h.log.Error("Failed to marshal broadcast message", zap.Error(err))
		return
	}

	if userID == "" {
		h.userNotifyClients.Range(func(_, v interface{}) bool {
			v.(*sync.Map).Range(func(_, cv interface{}) bool {
				uc := cv.(*UserClient)
				select {
				case uc.Send <- data:
				default:
					h.log.Warn("User notify client send buffer full",
						zap.String("client_id", uc.ID),
					)
				}
				return true
			})
			return true
		})
		return
	}

	if clients, ok := h.userNotifyClients.Load(userID); ok {
		clients.(*sync.Map).Range(func(_, cv interface{}) bool {
			uc := cv.(*UserClient)
			select {
			case uc.Send <- data:
			default:
				h.log.Warn("User notify client send buffer full",
					zap.String("client_id", uc.ID),
				)
			}
			return true
		})
	}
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
		device, err := h.deviceService.GetDeviceByDeviceID(ctx, deviceID)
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
