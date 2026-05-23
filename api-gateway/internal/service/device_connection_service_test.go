package service

import (
	"context"
	"testing"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/pkg/agent"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// MockDeviceRepositoryForConnection 模拟设备仓库
type MockDeviceRepositoryForConnection struct {
	mock.Mock
}

func (m *MockDeviceRepositoryForConnection) Create(ctx context.Context, device *model.Device) error {
	args := m.Called(ctx, device)
	return args.Error(0)
}

func (m *MockDeviceRepositoryForConnection) FindByID(ctx context.Context, id primitive.ObjectID) (*model.Device, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Device), args.Error(1)
}

func (m *MockDeviceRepositoryForConnection) FindByIDAndUserID(ctx context.Context, id, userID primitive.ObjectID) (*model.Device, error) {
	args := m.Called(ctx, id, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Device), args.Error(1)
}

func (m *MockDeviceRepositoryForConnection) FindByDeviceID(ctx context.Context, deviceID string) (*model.Device, error) {
	args := m.Called(ctx, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Device), args.Error(1)
}

func (m *MockDeviceRepositoryForConnection) FindByDeviceIDAndUserID(ctx context.Context, deviceID string, userID primitive.ObjectID) (*model.Device, error) {
	args := m.Called(ctx, deviceID, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Device), args.Error(1)
}

func (m *MockDeviceRepositoryForConnection) Update(ctx context.Context, device *model.Device) error {
	args := m.Called(ctx, device)
	return args.Error(0)
}

func (m *MockDeviceRepositoryForConnection) Delete(ctx context.Context, id primitive.ObjectID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockDeviceRepositoryForConnection) List(ctx context.Context, filter bson.M, page, pageSize int64) ([]*model.Device, int64, error) {
	args := m.Called(ctx, filter, page, pageSize)
	if args.Get(0) == nil {
		return nil, 0, args.Error(2)
	}
	return args.Get(0).([]*model.Device), args.Get(1).(int64), args.Error(2)
}

func (m *MockDeviceRepositoryForConnection) CountByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockDeviceRepositoryForConnection) CountRunningByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).(int64), args.Error(1)
}

// MockStreamClientForConnection 模拟 Stream 客户端
type MockStreamClientForConnection struct {
	mock.Mock
}

func (m *MockStreamClientForConnection) GenerateSessionTokens(ctx context.Context, deviceID, userID, agentID string, ttl time.Duration) (*SessionTokens, error) {
	args := m.Called(ctx, deviceID, userID, agentID, ttl)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*SessionTokens), args.Error(1)
}

func (m *MockStreamClientForConnection) ReleaseDeviceLock(ctx context.Context, deviceID, sessionID string) error {
	args := m.Called(ctx, deviceID, sessionID)
	return args.Error(0)
}

func (m *MockStreamClientForConnection) RefreshDeviceLock(ctx context.Context, deviceID, sessionID string, ttl time.Duration) error {
	args := m.Called(ctx, deviceID, sessionID, ttl)
	return args.Error(0)
}

// MockAgentManagerForConnection 模拟 Agent 管理器
type MockAgentManagerForConnection struct {
	mock.Mock
}

func (m *MockAgentManagerForConnection) SelectAgent() (*agent.AgentInfo, error) {
	args := m.Called()
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.AgentInfo), args.Error(1)
}

func (m *MockAgentManagerForConnection) Client() agent.AgentClientInterface {
	args := m.Called()
	if args.Get(0) == nil {
		return nil
	}
	return args.Get(0).(agent.AgentClientInterface)
}

// MockAgentClientForConnection 模拟 Agent 客户端
type MockAgentClientForConnection struct {
	mock.Mock
}

func (m *MockAgentClientForConnection) PublishCommand(ctx context.Context, agentID, command string, payload interface{}) error {
	args := m.Called(ctx, agentID, command, payload)
	return args.Error(0)
}

func (m *MockAgentClientForConnection) SendCommand(ctx context.Context, agentID, command string, payload interface{}, response interface{}) error {
	args := m.Called(ctx, agentID, command, payload, response)
	return args.Error(0)
}

func (m *MockAgentClientForConnection) CreateDevice(ctx context.Context, agentID string, req *agent.DeviceRequest) (*agent.DeviceResponse, error) {
	args := m.Called(ctx, agentID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.DeviceResponse), args.Error(1)
}

func (m *MockAgentClientForConnection) StartDevice(ctx context.Context, agentID, deviceID string) (*agent.DeviceResponse, error) {
	args := m.Called(ctx, agentID, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.DeviceResponse), args.Error(1)
}

func (m *MockAgentClientForConnection) StopDevice(ctx context.Context, agentID, deviceID string) (*agent.DeviceResponse, error) {
	args := m.Called(ctx, agentID, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.DeviceResponse), args.Error(1)
}

func (m *MockAgentClientForConnection) RestartDevice(ctx context.Context, agentID, deviceID string) (*agent.DeviceResponse, error) {
	args := m.Called(ctx, agentID, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.DeviceResponse), args.Error(1)
}

func (m *MockAgentClientForConnection) DeleteDevice(ctx context.Context, agentID, deviceID string) error {
	args := m.Called(ctx, agentID, deviceID)
	return args.Error(0)
}

func (m *MockAgentClientForConnection) ConnectStream(ctx context.Context, agentID string, req *agent.StreamConnectRequest) error {
	args := m.Called(ctx, agentID, req)
	return args.Error(0)
}

func (m *MockAgentClientForConnection) DisconnectStream(ctx context.Context, agentID, deviceID string) error {
	args := m.Called(ctx, agentID, deviceID)
	return args.Error(0)
}

func (m *MockAgentClientForConnection) GetMetrics(ctx context.Context, agentID, deviceID string) (*agent.MetricsResponse, error) {
	args := m.Called(ctx, agentID, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.MetricsResponse), args.Error(1)
}

func (m *MockAgentClientForConnection) GetScreenshot(ctx context.Context, agentID, deviceID string) (*agent.ScreenshotResponse, error) {
	args := m.Called(ctx, agentID, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.ScreenshotResponse), args.Error(1)
}

func (m *MockAgentClientForConnection) Tap(ctx context.Context, agentID, deviceID string, x, y int) error {
	args := m.Called(ctx, agentID, deviceID, x, y)
	return args.Error(0)
}

func (m *MockAgentClientForConnection) Swipe(ctx context.Context, agentID, deviceID string, x1, y1, x2, y2, duration int) error {
	args := m.Called(ctx, agentID, deviceID, x1, y1, x2, y2, duration)
	return args.Error(0)
}

func (m *MockAgentClientForConnection) InputText(ctx context.Context, agentID, deviceID, text string) error {
	args := m.Called(ctx, agentID, deviceID, text)
	return args.Error(0)
}

func (m *MockAgentClientForConnection) KeyEvent(ctx context.Context, agentID, deviceID string, keyCode int) error {
	args := m.Called(ctx, agentID, deviceID, keyCode)
	return args.Error(0)
}

func (m *MockAgentClientForConnection) PickColor(ctx context.Context, agentID, deviceID string, x, y int) (*agent.PickColorResponse, error) {
	args := m.Called(ctx, agentID, deviceID, x, y)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.PickColorResponse), args.Error(1)
}

func (m *MockAgentClientForConnection) PickColors(ctx context.Context, agentID, deviceID string, points []map[string]int) (*agent.PickColorsResponse, error) {
	args := m.Called(ctx, agentID, deviceID, points)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.PickColorsResponse), args.Error(1)
}

func (m *MockAgentClientForConnection) FindMultiColor(ctx context.Context, agentID, deviceID, firstColor, offsetColors string, region []int, threshold float64, colorTolerance int) (*agent.FindMultiColorResponse, error) {
	args := m.Called(ctx, agentID, deviceID, firstColor, offsetColors, region, threshold, colorTolerance)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.FindMultiColorResponse), args.Error(1)
}

func (m *MockAgentClientForConnection) PushFile(ctx context.Context, agentID string, req *agent.FilePushRequest) (map[string]interface{}, error) {
	args := m.Called(ctx, agentID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]interface{}), args.Error(1)
}

func (m *MockAgentClientForConnection) ListFiles(ctx context.Context, agentID string, req *agent.FileListRequest) (map[string]interface{}, error) {
	args := m.Called(ctx, agentID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]interface{}), args.Error(1)
}

func (m *MockAgentClientForConnection) DeleteFile(ctx context.Context, agentID string, req *agent.FileDeleteRequest) (map[string]interface{}, error) {
	args := m.Called(ctx, agentID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]interface{}), args.Error(1)
}

func (m *MockAgentClientForConnection) SetClipboard(ctx context.Context, agentID, deviceID, text string, paste bool) error {
	args := m.Called(ctx, agentID, deviceID, text, paste)
	return args.Error(0)
}

func (m *MockAgentClientForConnection) GetClipboard(ctx context.Context, agentID, deviceID string) error {
	args := m.Called(ctx, agentID, deviceID)
	return args.Error(0)
}

func (m *MockAgentClientForConnection) RotateDevice(ctx context.Context, agentID, deviceID string) error {
	args := m.Called(ctx, agentID, deviceID)
	return args.Error(0)
}

func (m *MockAgentClientForConnection) MockLocation(ctx context.Context, agentID, deviceID string, latitude, longitude float64) error {
	args := m.Called(ctx, agentID, deviceID, latitude, longitude)
	return args.Error(0)
}

func (m *MockAgentClientForConnection) InstallApp(ctx context.Context, agentID string, req *agent.AppInstallRequest) (*agent.AppInstallResponse, error) {
	args := m.Called(ctx, agentID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.AppInstallResponse), args.Error(1)
}

func (m *MockAgentClientForConnection) UninstallApp(ctx context.Context, agentID, deviceID, packageName string) error {
	args := m.Called(ctx, agentID, deviceID, packageName)
	return args.Error(0)
}

func (m *MockAgentClientForConnection) ListApps(ctx context.Context, agentID, deviceID string) (map[string]interface{}, error) {
	args := m.Called(ctx, agentID, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]interface{}), args.Error(1)
}

func TestDeviceConnectionService_ConnectDevice(t *testing.T) {
	mockDeviceRepo := new(MockDeviceRepositoryForConnection)
	mockAgentMgr := new(MockAgentManagerForConnection)
	mockStreamClient := new(MockStreamClientForConnection)
	mockAgentClient := new(MockAgentClientForConnection)

	svc := NewDeviceConnectionService(mockDeviceRepo, mockAgentMgr, mockStreamClient)

	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		UserID:   userID,
		DeviceID: "device-001",
		Status:   model.DeviceStatusRunning,
		AgentID:  "agent-001",
	}

	tokens := &SessionTokens{
		SessionID:  "session-001",
		UserToken:  "user-token",
		UserWSURL:  "wss://example.com/ws",
		AgentToken: "agent-token",
		StreamURL:  "wss://stream.example.com",
		ExpiresAt:  time.Now().Add(5 * time.Minute).Unix(),
	}

	mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	mockStreamClient.On("GenerateSessionTokens", mock.Anything, "device-001", userID.Hex(), "agent-001", mock.Anything).Return(tokens, nil)
	mockAgentMgr.On("Client").Return(mockAgentClient)
	mockAgentClient.On("ConnectStream", mock.Anything, "agent-001", mock.Anything).Return(nil)

	result, err := svc.ConnectDevice(context.Background(), deviceID, userID)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, "session-001", result.SessionID)
	mockDeviceRepo.AssertExpectations(t)
	mockStreamClient.AssertExpectations(t)
}

func TestDeviceConnectionService_ConnectDevice_NotRunning(t *testing.T) {
	mockDeviceRepo := new(MockDeviceRepositoryForConnection)
	mockAgentMgr := new(MockAgentManagerForConnection)
	mockStreamClient := new(MockStreamClientForConnection)

	svc := NewDeviceConnectionService(mockDeviceRepo, mockAgentMgr, mockStreamClient)

	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		UserID:   userID,
		DeviceID: "device-001",
		Status:   model.DeviceStatusStopped,
	}

	mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)

	result, err := svc.ConnectDevice(context.Background(), deviceID, userID)

	assert.Error(t, err)
	assert.Nil(t, result)
	mockDeviceRepo.AssertExpectations(t)
}

func TestDeviceConnectionService_DisconnectDevice(t *testing.T) {
	mockDeviceRepo := new(MockDeviceRepositoryForConnection)
	mockAgentMgr := new(MockAgentManagerForConnection)
	mockStreamClient := new(MockStreamClientForConnection)
	mockAgentClient := new(MockAgentClientForConnection)

	svc := NewDeviceConnectionService(mockDeviceRepo, mockAgentMgr, mockStreamClient)

	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		UserID:   userID,
		DeviceID: "device-001",
		AgentID:  "agent-001",
	}

	mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	mockAgentMgr.On("Client").Return(mockAgentClient)
	mockAgentClient.On("DisconnectStream", mock.Anything, "agent-001", "device-001").Return(nil)

	err := svc.DisconnectDevice(context.Background(), deviceID, userID)

	assert.NoError(t, err)
	mockDeviceRepo.AssertExpectations(t)
}

func TestDeviceConnectionService_GetScreenshot(t *testing.T) {
	mockDeviceRepo := new(MockDeviceRepositoryForConnection)
	mockAgentMgr := new(MockAgentManagerForConnection)
	mockStreamClient := new(MockStreamClientForConnection)
	mockAgentClient := new(MockAgentClientForConnection)

	svc := NewDeviceConnectionService(mockDeviceRepo, mockAgentMgr, mockStreamClient)

	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		UserID:   userID,
		DeviceID: "device-001",
		Status:   model.DeviceStatusRunning,
		AgentID:  "agent-001",
	}

	mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	mockAgentMgr.On("Client").Return(mockAgentClient)
	mockAgentClient.On("GetScreenshot", mock.Anything, "agent-001", "device-001").Return(&agent.ScreenshotResponse{
		Success: true,
		Data:    []byte("fake-image-data"),
	}, nil)

	result, err := svc.GetScreenshot(context.Background(), deviceID, userID)

	assert.NoError(t, err)
	assert.Equal(t, []byte("fake-image-data"), result)
	mockDeviceRepo.AssertExpectations(t)
}

func TestDeviceConnectionService_Tap(t *testing.T) {
	mockDeviceRepo := new(MockDeviceRepositoryForConnection)
	mockAgentMgr := new(MockAgentManagerForConnection)
	mockStreamClient := new(MockStreamClientForConnection)
	mockAgentClient := new(MockAgentClientForConnection)

	svc := NewDeviceConnectionService(mockDeviceRepo, mockAgentMgr, mockStreamClient)

	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		UserID:   userID,
		DeviceID: "device-001",
		Status:   model.DeviceStatusRunning,
		AgentID:  "agent-001",
	}

	mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	mockAgentMgr.On("Client").Return(mockAgentClient)
	mockAgentClient.On("Tap", mock.Anything, "agent-001", "device-001", 100, 200).Return(nil)

	err := svc.Tap(context.Background(), deviceID, userID, 100, 200)

	assert.NoError(t, err)
	mockDeviceRepo.AssertExpectations(t)
}

func TestDeviceConnectionService_Swipe(t *testing.T) {
	mockDeviceRepo := new(MockDeviceRepositoryForConnection)
	mockAgentMgr := new(MockAgentManagerForConnection)
	mockStreamClient := new(MockStreamClientForConnection)
	mockAgentClient := new(MockAgentClientForConnection)

	svc := NewDeviceConnectionService(mockDeviceRepo, mockAgentMgr, mockStreamClient)

	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		UserID:   userID,
		DeviceID: "device-001",
		Status:   model.DeviceStatusRunning,
		AgentID:  "agent-001",
	}

	mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	mockAgentMgr.On("Client").Return(mockAgentClient)
	mockAgentClient.On("Swipe", mock.Anything, "agent-001", "device-001", 100, 200, 300, 400, 500).Return(nil)

	err := svc.Swipe(context.Background(), deviceID, userID, 100, 200, 300, 400, 500)

	assert.NoError(t, err)
	mockDeviceRepo.AssertExpectations(t)
}

func TestDeviceConnectionService_InputText(t *testing.T) {
	mockDeviceRepo := new(MockDeviceRepositoryForConnection)
	mockAgentMgr := new(MockAgentManagerForConnection)
	mockStreamClient := new(MockStreamClientForConnection)
	mockAgentClient := new(MockAgentClientForConnection)

	svc := NewDeviceConnectionService(mockDeviceRepo, mockAgentMgr, mockStreamClient)

	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		UserID:   userID,
		DeviceID: "device-001",
		Status:   model.DeviceStatusRunning,
		AgentID:  "agent-001",
	}

	mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	mockAgentMgr.On("Client").Return(mockAgentClient)
	mockAgentClient.On("InputText", mock.Anything, "agent-001", "device-001", "hello").Return(nil)

	err := svc.InputText(context.Background(), deviceID, userID, "hello")

	assert.NoError(t, err)
	mockDeviceRepo.AssertExpectations(t)
}

func TestDeviceConnectionService_KeyEvent(t *testing.T) {
	mockDeviceRepo := new(MockDeviceRepositoryForConnection)
	mockAgentMgr := new(MockAgentManagerForConnection)
	mockStreamClient := new(MockStreamClientForConnection)
	mockAgentClient := new(MockAgentClientForConnection)

	svc := NewDeviceConnectionService(mockDeviceRepo, mockAgentMgr, mockStreamClient)

	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		UserID:   userID,
		DeviceID: "device-001",
		Status:   model.DeviceStatusRunning,
		AgentID:  "agent-001",
	}

	mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	mockAgentMgr.On("Client").Return(mockAgentClient)
	mockAgentClient.On("KeyEvent", mock.Anything, "agent-001", "device-001", 4).Return(nil)

	err := svc.KeyEvent(context.Background(), deviceID, userID, 4)

	assert.NoError(t, err)
	mockDeviceRepo.AssertExpectations(t)
}

func TestDeviceConnectionService_PickColor(t *testing.T) {
	mockDeviceRepo := new(MockDeviceRepositoryForConnection)
	mockAgentMgr := new(MockAgentManagerForConnection)
	mockStreamClient := new(MockStreamClientForConnection)
	mockAgentClient := new(MockAgentClientForConnection)

	svc := NewDeviceConnectionService(mockDeviceRepo, mockAgentMgr, mockStreamClient)

	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		UserID:   userID,
		DeviceID: "device-001",
		Status:   model.DeviceStatusRunning,
		AgentID:  "agent-001",
	}

	mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	mockAgentMgr.On("Client").Return(mockAgentClient)
	mockAgentClient.On("PickColor", mock.Anything, "agent-001", "device-001", 100, 200).Return(&agent.PickColorResponse{
		Success: true,
		Color:   &agent.ColorInfo{Hex: "#FF5733", RGB: []int{255, 87, 51}, X: 100, Y: 200},
	}, nil)

	result, err := svc.PickColor(context.Background(), deviceID, userID, 100, 200)

	assert.NoError(t, err)
	assert.Equal(t, "#FF5733", result.Color.Hex)
	mockDeviceRepo.AssertExpectations(t)
}

func TestDeviceConnectionService_BatchControl(t *testing.T) {
	mockDeviceRepo := new(MockDeviceRepositoryForConnection)
	mockAgentMgr := new(MockAgentManagerForConnection)
	mockStreamClient := new(MockStreamClientForConnection)
	mockAgentClient := new(MockAgentClientForConnection)

	svc := NewDeviceConnectionService(mockDeviceRepo, mockAgentMgr, mockStreamClient)

	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		UserID:   userID,
		DeviceID: "device-001",
		Status:   model.DeviceStatusRunning,
		AgentID:  "agent-001",
	}

	mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	mockAgentMgr.On("Client").Return(mockAgentClient)
	mockAgentClient.On("Tap", mock.Anything, "agent-001", "device-001", 100, 200).Return(nil)

	req := &BatchControlRequest{
		DeviceIDs:   []string{deviceID.Hex()},
		ControlType: "touch",
		X:           100,
		Y:           200,
	}

	result, err := svc.BatchControl(context.Background(), userID, req)

	assert.NoError(t, err)
	assert.Equal(t, "success", result.Results[deviceID.Hex()])
	mockDeviceRepo.AssertExpectations(t)
}
