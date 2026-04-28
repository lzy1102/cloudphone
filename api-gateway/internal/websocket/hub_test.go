package websocket

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/stretchr/testify/assert"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.uber.org/zap"
)

type MockDeviceService struct {
	devices map[string]*model.Device
	mu      sync.RWMutex
}

func NewMockDeviceService() *MockDeviceService {
	return &MockDeviceService{
		devices: make(map[string]*model.Device),
	}
}

func (m *MockDeviceService) FindByDeviceID(ctx context.Context, deviceID string) (*model.Device, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if device, ok := m.devices[deviceID]; ok {
		return device, nil
	}
	return nil, nil
}

func (m *MockDeviceService) Update(ctx context.Context, device *model.Device) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.devices[device.DeviceID] = device
	return nil
}

func (m *MockDeviceService) AddDevice(device *model.Device) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.devices[device.DeviceID] = device
}

func (m *MockDeviceService) CreateDevice(ctx context.Context, userID primitive.ObjectID, req *service.CreateDeviceRequest) (*model.Device, error) {
	return nil, nil
}
func (m *MockDeviceService) GetDevice(ctx context.Context, id, userID primitive.ObjectID) (*model.Device, error) {
	return nil, nil
}
func (m *MockDeviceService) UpdateDevice(ctx context.Context, id, userID primitive.ObjectID, req *service.UpdateDeviceRequest) (*model.Device, error) {
	return nil, nil
}
func (m *MockDeviceService) DeleteDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	return nil
}
func (m *MockDeviceService) StartDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	return nil
}
func (m *MockDeviceService) StopDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	return nil
}
func (m *MockDeviceService) RestartDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	return nil
}
func (m *MockDeviceService) ListDevices(ctx context.Context, userID primitive.ObjectID, req *service.ListDevicesRequest) ([]*model.Device, int64, error) {
	return nil, 0, nil
}
func (m *MockDeviceService) ConnectDevice(ctx context.Context, id, userID primitive.ObjectID) (*service.ConnectDeviceResponse, error) {
	return nil, nil
}
func (m *MockDeviceService) DisconnectDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	return nil
}
func (m *MockDeviceService) GetDeviceByDeviceID(ctx context.Context, deviceID string) (*model.Device, error) {
	return m.FindByDeviceID(ctx, deviceID)
}
func (m *MockDeviceService) UpdateDeviceStatus(ctx context.Context, deviceID string, status string) error {
	device, err := m.FindByDeviceID(ctx, deviceID)
	if err != nil {
		return err
	}
	if device == nil {
		return nil
	}
	device.Status = status
	return m.Update(ctx, device)
}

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

func TestHub_ClientConnection(t *testing.T) {
	log := zap.NewNop()
	mockSvc := NewMockDeviceService()
	hub := NewHub(log, mockSvc)

	go hub.Run()
	defer hub.Stop()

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

	registeredClient, ok := hub.GetDeviceClient("device-1")
	assert.True(t, ok)
	assert.Equal(t, client.ID, registeredClient.ID)

	hub.UnregisterClient(client)
	time.Sleep(100 * time.Millisecond)

	_, ok = hub.GetDeviceClient("device-1")
	assert.False(t, ok)
}

func TestHub_AgentConnection(t *testing.T) {
	log := zap.NewNop()
	mockSvc := NewMockDeviceService()
	hub := NewHub(log, mockSvc)

	go hub.Run()
	defer hub.Stop()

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

	hub.RegisterAgent(agent)
	time.Sleep(100 * time.Millisecond)

	registeredAgent, ok := hub.GetAgentConnection("agent-1")
	assert.True(t, ok)
	assert.Equal(t, agent.AgentID, registeredAgent.AgentID)

	agentID, ok := hub.GetDeviceAgent("device-1")
	assert.True(t, ok)
	assert.Equal(t, "agent-1", agentID)

	agentID, ok = hub.GetDeviceAgent("device-2")
	assert.True(t, ok)
	assert.Equal(t, "agent-1", agentID)

	hub.UnregisterAgent(agent)
	time.Sleep(100 * time.Millisecond)

	_, ok = hub.GetAgentConnection("agent-1")
	assert.False(t, ok)

	_, ok = hub.GetDeviceAgent("device-1")
	assert.False(t, ok)
}

func TestHub_BroadcastToDevice(t *testing.T) {
	log := zap.NewNop()
	mockSvc := NewMockDeviceService()
	hub := NewHub(log, mockSvc)

	go hub.Run()
	defer hub.Stop()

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

	testMessage := []byte("test video frame data")
	hub.BroadcastToDevice("device-1", testMessage)

	select {
	case msg := <-client.Send:
		assert.Equal(t, testMessage, msg)
	case <-time.After(time.Second):
		t.Fatal("Expected message not received")
	}
}

func TestHub_SendToAgent(t *testing.T) {
	log := zap.NewNop()
	mockSvc := NewMockDeviceService()
	hub := NewHub(log, mockSvc)

	go hub.Run()
	defer hub.Stop()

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

	testMessage := []byte("test input event")
	result := hub.SendToAgent("agent-1", testMessage)
	assert.True(t, result)

	select {
	case msg := <-agent.Send:
		assert.Equal(t, testMessage, msg)
	case <-time.After(time.Second):
		t.Fatal("Expected message not received")
	}
}

func TestHub_RouteInputEvent(t *testing.T) {
	log := zap.NewNop()
	mockSvc := NewMockDeviceService()

	mockSvc.AddDevice(&model.Device{
		DeviceID: "device-1",
		AgentID:  "agent-1",
	})

	hub := NewHub(log, mockSvc)

	go hub.Run()
	defer hub.Stop()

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

	testEvent := []byte(`{"type":"touch","x":100,"y":200}`)
	err := hub.RouteInputEvent("device-1", "touch", testEvent)
	assert.NoError(t, err)

	select {
	case msg := <-agent.Send:
		assert.Equal(t, testEvent, msg)
	case <-time.After(time.Second):
		t.Fatal("Expected event not received")
	}
}

func TestHub_GetStats(t *testing.T) {
	log := zap.NewNop()
	mockSvc := NewMockDeviceService()
	hub := NewHub(log, mockSvc)

	go hub.Run()
	defer hub.Stop()

	stats := hub.GetStats()
	assert.Equal(t, 0, stats["device_connections"])
	assert.Equal(t, 0, stats["agent_connections"])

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

	agent := &AgentConnection{
		AgentID:    "agent-1",
		Conn:       NewMockWebSocketConn(),
		Send:       make(chan []byte, 1024),
		LastActive: time.Now(),
		Devices:    map[string]bool{},
	}
	hub.RegisterAgent(agent)

	time.Sleep(100 * time.Millisecond)

	stats = hub.GetStats()
	assert.Equal(t, 1, stats["device_connections"])
	assert.Equal(t, 1, stats["agent_connections"])
}

func TestHub_MultipleClients(t *testing.T) {
	log := zap.NewNop()
	mockSvc := NewMockDeviceService()
	hub := NewHub(log, mockSvc)

	go hub.Run()
	defer hub.Stop()

	for i := 1; i <= 5; i++ {
		client := &Client{
			ID:         string(rune('A' + i)),
			UserID:     "user-1",
			DeviceID:   string(rune('a' + i)),
			DeviceName: "Test Device",
			Conn:       NewMockWebSocketConn(),
			Send:       make(chan []byte, 256),
			LastActive: time.Now(),
		}
		hub.RegisterClient(client)
	}

	time.Sleep(100 * time.Millisecond)

	stats := hub.GetStats()
	assert.Equal(t, 5, stats["device_connections"])
}

func TestHub_SameDeviceMultipleClients(t *testing.T) {
	log := zap.NewNop()
	mockSvc := NewMockDeviceService()
	hub := NewHub(log, mockSvc)

	go hub.Run()
	defer hub.Stop()

	for i := 1; i <= 3; i++ {
		client := &Client{
			ID:         string(rune('A' + i)),
			UserID:     "user-1",
			DeviceID:   "device-1",
			DeviceName: "Test Device",
			Conn:       NewMockWebSocketConn(),
			Send:       make(chan []byte, 256),
			LastActive: time.Now(),
		}
		hub.RegisterClient(client)
	}

	time.Sleep(100 * time.Millisecond)

	stats := hub.GetStats()
	assert.Equal(t, 1, stats["device_connections"])

	client, ok := hub.GetDeviceClient("device-1")
	assert.True(t, ok)
	assert.Equal(t, "D", client.ID)
}

func TestMockDeviceService_GetDeviceByDeviceID(t *testing.T) {
	mockSvc := NewMockDeviceService()
	mockSvc.AddDevice(&model.Device{
		DeviceID: "device-1",
		AgentID:  "agent-1",
		Status:   "running",
	})

	device, err := mockSvc.GetDeviceByDeviceID(context.Background(), "device-1")
	assert.NoError(t, err)
	assert.NotNil(t, device)
	assert.Equal(t, "device-1", device.DeviceID)

	device, err = mockSvc.GetDeviceByDeviceID(context.Background(), "nonexistent")
	assert.NoError(t, err)
	assert.Nil(t, device)
}

func TestMockDeviceService_UpdateDeviceStatus(t *testing.T) {
	mockSvc := NewMockDeviceService()
	mockSvc.AddDevice(&model.Device{
		DeviceID: "device-1",
		AgentID:  "agent-1",
		Status:   "running",
	})

	err := mockSvc.UpdateDeviceStatus(context.Background(), "device-1", "stopped")
	assert.NoError(t, err)

	device, _ := mockSvc.GetDeviceByDeviceID(context.Background(), "device-1")
	assert.Equal(t, "stopped", device.Status)
}
