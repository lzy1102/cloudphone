// Package websocket WebSocket 测试
package websocket

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

// MockDeviceRepository 模拟设备仓库
type MockDeviceRepository struct {
	devices map[string]*model.Device
	mu      sync.RWMutex
}

func NewMockDeviceRepository() *MockDeviceRepository {
	return &MockDeviceRepository{
		devices: make(map[string]*model.Device),
	}
}

func (m *MockDeviceRepository) FindByDeviceID(ctx context.Context, deviceID string) (*model.Device, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if device, ok := m.devices[deviceID]; ok {
		return device, nil
	}
	return nil, nil
}

func (m *MockDeviceRepository) Update(ctx context.Context, device *model.Device) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.devices[device.DeviceID] = device
	return nil
}

func (m *MockDeviceRepository) AddDevice(device *model.Device) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.devices[device.DeviceID] = device
}

// MockWebSocketConn 模拟 WebSocket 连接
type MockWebSocketConn struct {
	readChan  chan []byte
	writeChan chan []byte
	closed    bool
	mu        sync.Mutex
}

func NewMockWebSocketConn() *MockWebSocketConn {
	return &MockWebSocketConn{
		readChan:  make(chan []byte, 10),
		writeChan: make(chan []byte, 10),
		closed:    false,
	}
}

func (m *MockWebSocketConn) ReadMessage() (int, []byte, error) {
	data, ok := <-m.readChan
	if !ok {
		return 0, nil, nil
	}
	return 1, data, nil
}

func (m *MockWebSocketConn) WriteMessage(messageType int, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil
	}
	m.writeChan <- data
	return nil
}

func (m *MockWebSocketConn) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	close(m.readChan)
	close(m.writeChan)
	return nil
}

func (m *MockWebSocketConn) SendToRead(data []byte) {
	m.readChan <- data
}

func (m *MockWebSocketConn) WaitForWrite() []byte {
	select {
	case data := <-m.writeChan:
		return data
	case <-time.After(time.Second):
		return nil
	}
}

// TestHub_ClientConnection 测试客户端连接
func TestHub_ClientConnection(t *testing.T) {
	log := zap.NewNop()
	mockRepo := NewMockDeviceRepository()
	hub := NewHub(log, mockRepo)

	// 启动 Hub
	go hub.Run()
	defer hub.Stop()

	// 创建客户端
	conn := NewMockWebSocketConn()
	client := &Client{
		ID:         "test-client-1",
		UserID:     "user-1",
		DeviceID:   "device-1",
		DeviceName: "Test Device",
		Conn:       conn,
		Send:       make(chan []byte, 256),
		LastActive: time.Now(),
	}

	// 注册客户端
	hub.RegisterClient(client)
	time.Sleep(100 * time.Millisecond)

	// 验证客户端已注册
	registeredClient, ok := hub.GetDeviceClient("device-1")
	assert.True(t, ok)
	assert.Equal(t, client.ID, registeredClient.ID)

	// 注销客户端
	hub.UnregisterClient(client)
	time.Sleep(100 * time.Millisecond)

	// 验证客户端已注销
	_, ok = hub.GetDeviceClient("device-1")
	assert.False(t, ok)
}

// TestHub_AgentConnection 测试 Agent 连接
func TestHub_AgentConnection(t *testing.T) {
	log := zap.NewNop()
	mockRepo := NewMockDeviceRepository()
	hub := NewHub(log, mockRepo)

	go hub.Run()
	defer hub.Stop()

	// 创建 Agent 连接
	conn := NewMockWebSocketConn()
	agent := &AgentConnection{
		AgentID:    "agent-1",
		Conn:       conn,
		Send:       make(chan []byte, 1024),
		LastActive: time.Now(),
		Devices: map[string]bool{
			"device-1": true,
			"device-2": true,
		},
	}

	// 注册 Agent
	hub.RegisterAgent(agent)
	time.Sleep(100 * time.Millisecond)

	// 验证 Agent 已注册
	registeredAgent, ok := hub.GetAgentConnection("agent-1")
	assert.True(t, ok)
	assert.Equal(t, agent.AgentID, registeredAgent.AgentID)

	// 验证设备映射
	agentID, ok := hub.GetDeviceAgent("device-1")
	assert.True(t, ok)
	assert.Equal(t, "agent-1", agentID)

	agentID, ok = hub.GetDeviceAgent("device-2")
	assert.True(t, ok)
	assert.Equal(t, "agent-1", agentID)

	// 注销 Agent
	hub.UnregisterAgent(agent)
	time.Sleep(100 * time.Millisecond)

	// 验证 Agent 已注销
	_, ok = hub.GetAgentConnection("agent-1")
	assert.False(t, ok)

	// 验证设备映射已清理
	_, ok = hub.GetDeviceAgent("device-1")
	assert.False(t, ok)
}

// TestHub_BroadcastToDevice 测试向设备广播消息
func TestHub_BroadcastToDevice(t *testing.T) {
	log := zap.NewNop()
	mockRepo := NewMockDeviceRepository()
	hub := NewHub(log, mockRepo)

	go hub.Run()
	defer hub.Stop()

	// 创建客户端
	conn := NewMockWebSocketConn()
	client := &Client{
		ID:         "test-client-1",
		UserID:     "user-1",
		DeviceID:   "device-1",
		DeviceName: "Test Device",
		Conn:       conn,
		Send:       make(chan []byte, 256),
		LastActive: time.Now(),
	}

	hub.RegisterClient(client)
	time.Sleep(100 * time.Millisecond)

	// 广播消息
	testMessage := []byte("test video frame data")
	hub.BroadcastToDevice("device-1", testMessage)

	// 验证消息发送到客户端
	select {
	case msg := <-client.Send:
		assert.Equal(t, testMessage, msg)
	case <-time.After(time.Second):
		t.Fatal("Expected message not received")
	}
}

// TestHub_SendToAgent 测试向 Agent 发送消息
func TestHub_SendToAgent(t *testing.T) {
	log := zap.NewNop()
	mockRepo := NewMockDeviceRepository()
	hub := NewHub(log, mockRepo)

	go hub.Run()
	defer hub.Stop()

	// 创建 Agent
	conn := NewMockWebSocketConn()
	agent := &AgentConnection{
		AgentID:    "agent-1",
		Conn:       conn,
		Send:       make(chan []byte, 1024),
		LastActive: time.Now(),
		Devices:    make(map[string]bool),
	}

	hub.RegisterAgent(agent)
	time.Sleep(100 * time.Millisecond)

	// 发送消息
	testMessage := []byte("test input event")
	result := hub.SendToAgent("agent-1", testMessage)
	assert.True(t, result)

	// 验证消息发送到 Agent
	select {
	case msg := <-agent.Send:
		assert.Equal(t, testMessage, msg)
	case <-time.After(time.Second):
		t.Fatal("Expected message not received")
	}
}

// TestHub_RouteInputEvent 测试输入事件路由
func TestHub_RouteInputEvent(t *testing.T) {
	log := zap.NewNop()
	mockRepo := NewMockDeviceRepository()

	// 添加测试设备
	mockRepo.AddDevice(&model.Device{
		DeviceID: "device-1",
		AgentID:  "agent-1",
	})

	hub := NewHub(log, mockRepo)

	go hub.Run()
	defer hub.Stop()

	// 创建 Agent
	agentConn := NewMockWebSocketConn()
	agent := &AgentConnection{
		AgentID:    "agent-1",
		Conn:       agentConn,
		Send:       make(chan []byte, 1024),
		LastActive: time.Now(),
		Devices:    map[string]bool{"device-1": true},
	}

	hub.RegisterAgent(agent)
	time.Sleep(100 * time.Millisecond)

	// 路由输入事件
	testEvent := []byte(`{"type":"touch","x":100,"y":200}`)
	err := hub.RouteInputEvent("device-1", "touch", testEvent)
	assert.NoError(t, err)

	// 验证事件发送到 Agent
	select {
	case msg := <-agent.Send:
		assert.Equal(t, testEvent, msg)
	case <-time.After(time.Second):
		t.Fatal("Expected event not received")
	}
}

// TestHub_GetStats 测试获取统计信息
func TestHub_GetStats(t *testing.T) {
	log := zap.NewNop()
	mockRepo := NewMockDeviceRepository()
	hub := NewHub(log, mockRepo)

	go hub.Run()
	defer hub.Stop()

	// 初始统计
	stats := hub.GetStats()
	assert.Equal(t, 0, stats["device_connections"])
	assert.Equal(t, 0, stats["agent_connections"])

	// 添加客户端
	client := &Client{
		ID:         "client-1",
		UserID:     "user-1",
		DeviceID:   "device-1",
		DeviceName: "Test",
		Conn:       NewMockWebSocketConn(),
		Send:       make(chan []byte, 256),
		LastActive: time.Now(),
	}
	hub.RegisterClient(client)

	// 添加 Agent
	agent := &AgentConnection{
		AgentID:    "agent-1",
		Conn:       NewMockWebSocketConn(),
		Send:       make(chan []byte, 1024),
		LastActive: time.Now(),
		Devices:    map[string]bool{},
	}
	hub.RegisterAgent(agent)

	time.Sleep(100 * time.Millisecond)

	// 验证统计
	stats = hub.GetStats()
	assert.Equal(t, 1, stats["device_connections"])
	assert.Equal(t, 1, stats["agent_connections"])
}

// TestHub_MultipleClients 测试多个客户端（不同设备）
func TestHub_MultipleClients(t *testing.T) {
	log := zap.NewNop()
	mockRepo := NewMockDeviceRepository()
	hub := NewHub(log, mockRepo)

	go hub.Run()
	defer hub.Stop()

	// 创建多个客户端（不同设备）
	for i := 1; i <= 5; i++ {
		client := &Client{
			ID:         string(rune('A' + i)),
			UserID:     "user-1",
			DeviceID:   string(rune('a' + i)), // 不同设备 ID
			DeviceName: "Test Device",
			Conn:       NewMockWebSocketConn(),
			Send:       make(chan []byte, 256),
			LastActive: time.Now(),
		}
		hub.RegisterClient(client)
	}

	time.Sleep(100 * time.Millisecond)

	// 验证统计
	stats := hub.GetStats()
	assert.Equal(t, 5, stats["device_connections"])
}

// TestHub_SameDeviceMultipleClients 测试同一设备的多个客户端
func TestHub_SameDeviceMultipleClients(t *testing.T) {
	log := zap.NewNop()
	mockRepo := NewMockDeviceRepository()
	hub := NewHub(log, mockRepo)

	go hub.Run()
	defer hub.Stop()

	// 创建多个客户端（同一设备）
	for i := 1; i <= 3; i++ {
		client := &Client{
			ID:         string(rune('A' + i)),
			UserID:     "user-1",
			DeviceID:   "device-1", // 相同设备 ID
			DeviceName: "Test Device",
			Conn:       NewMockWebSocketConn(),
			Send:       make(chan []byte, 256),
			LastActive: time.Now(),
		}
		hub.RegisterClient(client)
	}

	time.Sleep(100 * time.Millisecond)

	// 验证统计 - 同一设备只保留最后一个连接
	stats := hub.GetStats()
	assert.Equal(t, 1, stats["device_connections"])

	// 验证最后一个客户端被保留
	client, ok := hub.GetDeviceClient("device-1")
	assert.True(t, ok)
	assert.Equal(t, "D", client.ID) // 最后注册的是 i=3: 'A'+3='D'
}
