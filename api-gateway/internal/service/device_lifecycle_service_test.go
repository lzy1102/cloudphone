package service

import (
	"context"
	"testing"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/pkg/agent"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// MockDeviceRepositoryForLifecycle 模拟设备仓库
type MockDeviceRepositoryForLifecycle struct {
	mock.Mock
}

func (m *MockDeviceRepositoryForLifecycle) Create(ctx context.Context, device *model.Device) error {
	args := m.Called(ctx, device)
	return args.Error(0)
}

func (m *MockDeviceRepositoryForLifecycle) FindByID(ctx context.Context, id primitive.ObjectID) (*model.Device, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Device), args.Error(1)
}

func (m *MockDeviceRepositoryForLifecycle) FindByIDAndUserID(ctx context.Context, id, userID primitive.ObjectID) (*model.Device, error) {
	args := m.Called(ctx, id, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Device), args.Error(1)
}

func (m *MockDeviceRepositoryForLifecycle) FindByDeviceID(ctx context.Context, deviceID string) (*model.Device, error) {
	args := m.Called(ctx, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Device), args.Error(1)
}

func (m *MockDeviceRepositoryForLifecycle) FindByDeviceIDAndUserID(ctx context.Context, deviceID string, userID primitive.ObjectID) (*model.Device, error) {
	args := m.Called(ctx, deviceID, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Device), args.Error(1)
}

func (m *MockDeviceRepositoryForLifecycle) Update(ctx context.Context, device *model.Device) error {
	args := m.Called(ctx, device)
	return args.Error(0)
}

func (m *MockDeviceRepositoryForLifecycle) Delete(ctx context.Context, id primitive.ObjectID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockDeviceRepositoryForLifecycle) List(ctx context.Context, filter bson.M, page, pageSize int64) ([]*model.Device, int64, error) {
	args := m.Called(ctx, filter, page, pageSize)
	if args.Get(0) == nil {
		return nil, 0, args.Error(2)
	}
	return args.Get(0).([]*model.Device), args.Get(1).(int64), args.Error(2)
}

func (m *MockDeviceRepositoryForLifecycle) CountByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockDeviceRepositoryForLifecycle) CountRunningByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).(int64), args.Error(1)
}

// MockUserRepositoryForLifecycle 模拟用户仓库
type MockUserRepositoryForLifecycle struct {
	mock.Mock
}

func (m *MockUserRepositoryForLifecycle) FindByID(ctx context.Context, id primitive.ObjectID) (*model.User, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.User), args.Error(1)
}

// MockAgentManagerForLifecycle 模拟 Agent 管理器
type MockAgentManagerForLifecycle struct {
	mock.Mock
}

func (m *MockAgentManagerForLifecycle) SelectAgent() (*agent.AgentInfo, error) {
	args := m.Called()
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.AgentInfo), args.Error(1)
}

func (m *MockAgentManagerForLifecycle) Client() agent.AgentClientInterface {
	args := m.Called()
	if args.Get(0) == nil {
		return nil
	}
	return args.Get(0).(agent.AgentClientInterface)
}

// MockAgentClientForLifecycle 模拟 Agent 客户端
type MockAgentClientForLifecycle struct {
	mock.Mock
}

func (m *MockAgentClientForLifecycle) CreateDevice(ctx context.Context, agentID string, req *agent.DeviceRequest) (*agent.DeviceResponse, error) {
	args := m.Called(ctx, agentID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.DeviceResponse), args.Error(1)
}

func (m *MockAgentClientForLifecycle) StartDevice(ctx context.Context, agentID, deviceID string) (*agent.DeviceResponse, error) {
	args := m.Called(ctx, agentID, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.DeviceResponse), args.Error(1)
}

func (m *MockAgentClientForLifecycle) StopDevice(ctx context.Context, agentID, deviceID string) (*agent.DeviceResponse, error) {
	args := m.Called(ctx, agentID, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.DeviceResponse), args.Error(1)
}

func (m *MockAgentClientForLifecycle) RestartDevice(ctx context.Context, agentID, deviceID string) (*agent.DeviceResponse, error) {
	args := m.Called(ctx, agentID, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.DeviceResponse), args.Error(1)
}

func (m *MockAgentClientForLifecycle) DeleteDevice(ctx context.Context, agentID, deviceID string) error {
	args := m.Called(ctx, agentID, deviceID)
	return args.Error(0)
}

func (m *MockAgentClientForLifecycle) PublishCommand(ctx context.Context, agentID, command string, payload interface{}) error {
	args := m.Called(ctx, agentID, command, payload)
	return args.Error(0)
}

func (m *MockAgentClientForLifecycle) SendCommand(ctx context.Context, agentID, command string, payload interface{}, response interface{}) error {
	args := m.Called(ctx, agentID, command, payload, response)
	return args.Error(0)
}

func (m *MockAgentClientForLifecycle) Tap(ctx context.Context, agentID, deviceID string, x, y int) error {
	args := m.Called(ctx, agentID, deviceID, x, y)
	return args.Error(0)
}

func (m *MockAgentClientForLifecycle) Swipe(ctx context.Context, agentID, deviceID string, x1, y1, x2, y2, duration int) error {
	args := m.Called(ctx, agentID, deviceID, x1, y1, x2, y2, duration)
	return args.Error(0)
}

func (m *MockAgentClientForLifecycle) InputText(ctx context.Context, agentID, deviceID, text string) error {
	args := m.Called(ctx, agentID, deviceID, text)
	return args.Error(0)
}

func (m *MockAgentClientForLifecycle) KeyEvent(ctx context.Context, agentID, deviceID string, keyCode int) error {
	args := m.Called(ctx, agentID, deviceID, keyCode)
	return args.Error(0)
}

func (m *MockAgentClientForLifecycle) GetScreenshot(ctx context.Context, agentID, deviceID string) (*agent.ScreenshotResponse, error) {
	args := m.Called(ctx, agentID, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.ScreenshotResponse), args.Error(1)
}

func (m *MockAgentClientForLifecycle) PickColor(ctx context.Context, agentID, deviceID string, x, y int) (*agent.PickColorResponse, error) {
	args := m.Called(ctx, agentID, deviceID, x, y)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.PickColorResponse), args.Error(1)
}

func (m *MockAgentClientForLifecycle) PickColors(ctx context.Context, agentID, deviceID string, points []map[string]int) (*agent.PickColorsResponse, error) {
	args := m.Called(ctx, agentID, deviceID, points)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.PickColorsResponse), args.Error(1)
}

func (m *MockAgentClientForLifecycle) FindMultiColor(ctx context.Context, agentID, deviceID, firstColor, offsetColors string, region []int, threshold float64, colorTolerance int) (*agent.FindMultiColorResponse, error) {
	args := m.Called(ctx, agentID, deviceID, firstColor, offsetColors, region, threshold, colorTolerance)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.FindMultiColorResponse), args.Error(1)
}

func (m *MockAgentClientForLifecycle) GetMetrics(ctx context.Context, agentID, deviceID string) (*agent.MetricsResponse, error) {
	args := m.Called(ctx, agentID, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.MetricsResponse), args.Error(1)
}

func (m *MockAgentClientForLifecycle) ConnectStream(ctx context.Context, agentID string, req *agent.StreamConnectRequest) error {
	args := m.Called(ctx, agentID, req)
	return args.Error(0)
}

func (m *MockAgentClientForLifecycle) DisconnectStream(ctx context.Context, agentID, deviceID string) error {
	args := m.Called(ctx, agentID, deviceID)
	return args.Error(0)
}

func (m *MockAgentClientForLifecycle) PushFile(ctx context.Context, agentID string, req *agent.FilePushRequest) (map[string]interface{}, error) {
	args := m.Called(ctx, agentID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]interface{}), args.Error(1)
}

func (m *MockAgentClientForLifecycle) ListFiles(ctx context.Context, agentID string, req *agent.FileListRequest) (map[string]interface{}, error) {
	args := m.Called(ctx, agentID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]interface{}), args.Error(1)
}

func (m *MockAgentClientForLifecycle) DeleteFile(ctx context.Context, agentID string, req *agent.FileDeleteRequest) (map[string]interface{}, error) {
	args := m.Called(ctx, agentID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]interface{}), args.Error(1)
}

func (m *MockAgentClientForLifecycle) SetClipboard(ctx context.Context, agentID, deviceID, text string, paste bool) error {
	args := m.Called(ctx, agentID, deviceID, text, paste)
	return args.Error(0)
}

func (m *MockAgentClientForLifecycle) GetClipboard(ctx context.Context, agentID, deviceID string) error {
	args := m.Called(ctx, agentID, deviceID)
	return args.Error(0)
}

func (m *MockAgentClientForLifecycle) RotateDevice(ctx context.Context, agentID, deviceID string) error {
	args := m.Called(ctx, agentID, deviceID)
	return args.Error(0)
}

func (m *MockAgentClientForLifecycle) MockLocation(ctx context.Context, agentID, deviceID string, latitude, longitude float64) error {
	args := m.Called(ctx, agentID, deviceID, latitude, longitude)
	return args.Error(0)
}

func (m *MockAgentClientForLifecycle) InstallApp(ctx context.Context, agentID string, req *agent.AppInstallRequest) (*agent.AppInstallResponse, error) {
	args := m.Called(ctx, agentID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.AppInstallResponse), args.Error(1)
}

func (m *MockAgentClientForLifecycle) UninstallApp(ctx context.Context, agentID, deviceID, packageName string) error {
	args := m.Called(ctx, agentID, deviceID, packageName)
	return args.Error(0)
}

func (m *MockAgentClientForLifecycle) ListApps(ctx context.Context, agentID, deviceID string) (map[string]interface{}, error) {
	args := m.Called(ctx, agentID, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]interface{}), args.Error(1)
}

func TestDeviceLifecycleService_CreateDevice(t *testing.T) {
	mockDeviceRepo := new(MockDeviceRepositoryForLifecycle)
	mockUserRepo := new(MockUserRepositoryForLifecycle)
	mockAgentMgr := new(MockAgentManagerForLifecycle)
	mockAgentClient := new(MockAgentClientForLifecycle)

	svc := NewDeviceLifecycleService(mockDeviceRepo, mockUserRepo, nil, mockAgentMgr)

	userID := primitive.NewObjectID()
	user := &model.User{
		ID:      userID,
		Quota:   &model.UserQuota{MaxDevices: 10, MaxRunningDevices: 5},
		Balance: &model.UserBalance{Minutes: 100},
	}

	mockUserRepo.On("FindByID", mock.Anything, userID).Return(user, nil)
	mockDeviceRepo.On("CountByUserID", mock.Anything, userID).Return(int64(2), nil)
	mockDeviceRepo.On("Create", mock.Anything, mock.Anything).Return(nil)
	mockDeviceRepo.On("Update", mock.Anything, mock.Anything).Return(nil)
	mockAgentMgr.On("SelectAgent").Return(&agent.AgentInfo{AgentID: "agent-001", Host: "192.168.1.1"}, nil)
	mockAgentMgr.On("Client").Return(mockAgentClient)
	mockAgentClient.On("CreateDevice", mock.Anything, "agent-001", mock.Anything).Return(&agent.DeviceResponse{
		ContainerID: "container-001",
		ADBPort:     5555,
		StreamPort:  8080,
	}, nil)

	req := &CreateDeviceRequest{
		Name:     "TestDevice",
		Platform: "android",
		Config:   model.DeviceConfig{CPU: 4, Memory: 4096},
	}

	device, err := svc.CreateDevice(context.Background(), userID, req)

	assert.NoError(t, err)
	assert.NotNil(t, device)
	assert.Equal(t, "TestDevice", device.Name)
	assert.Equal(t, "agent-001", device.AgentID)

	mockUserRepo.AssertExpectations(t)
	mockDeviceRepo.AssertExpectations(t)
	mockAgentMgr.AssertExpectations(t)
	mockAgentClient.AssertExpectations(t)
}

func TestDeviceLifecycleService_CreateDevice_QuotaExceeded(t *testing.T) {
	mockDeviceRepo := new(MockDeviceRepositoryForLifecycle)
	mockUserRepo := new(MockUserRepositoryForLifecycle)
	mockAgentMgr := new(MockAgentManagerForLifecycle)

	svc := NewDeviceLifecycleService(mockDeviceRepo, mockUserRepo, nil, mockAgentMgr)

	userID := primitive.NewObjectID()
	user := &model.User{
		ID:    userID,
		Quota: &model.UserQuota{MaxDevices: 2, MaxRunningDevices: 1},
	}

	mockUserRepo.On("FindByID", mock.Anything, userID).Return(user, nil)
	mockDeviceRepo.On("CountByUserID", mock.Anything, userID).Return(int64(2), nil)

	req := &CreateDeviceRequest{Name: "TestDevice"}
	device, err := svc.CreateDevice(context.Background(), userID, req)

	assert.Error(t, err)
	assert.Nil(t, device)
	mockUserRepo.AssertExpectations(t)
	mockDeviceRepo.AssertExpectations(t)
}

func TestDeviceLifecycleService_StartDevice(t *testing.T) {
	mockDeviceRepo := new(MockDeviceRepositoryForLifecycle)
	mockUserRepo := new(MockUserRepositoryForLifecycle)
	mockAgentMgr := new(MockAgentManagerForLifecycle)
	mockAgentClient := new(MockAgentClientForLifecycle)

	svc := NewDeviceLifecycleService(mockDeviceRepo, mockUserRepo, nil, mockAgentMgr)

	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		UserID:   userID,
		DeviceID: "device-001",
		Status:   model.DeviceStatusStopped,
		AgentID:  "agent-001",
	}
	user := &model.User{
		ID:      userID,
		Balance: &model.UserBalance{Minutes: 100},
		Quota:   &model.UserQuota{MaxRunningDevices: 5},
	}

	mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	mockUserRepo.On("FindByID", mock.Anything, userID).Return(user, nil)
	mockDeviceRepo.On("CountRunningByUserID", mock.Anything, userID).Return(int64(1), nil)
	mockAgentMgr.On("Client").Return(mockAgentClient)
	mockAgentClient.On("StartDevice", mock.Anything, "agent-001", "device-001").Return(&agent.DeviceResponse{}, nil)
	mockDeviceRepo.On("Update", mock.Anything, mock.Anything).Return(nil)

	err := svc.StartDevice(context.Background(), deviceID, userID)

	assert.NoError(t, err)
	mockDeviceRepo.AssertExpectations(t)
	mockUserRepo.AssertExpectations(t)
	mockAgentMgr.AssertExpectations(t)
}

func TestDeviceLifecycleService_StartDevice_AlreadyRunning(t *testing.T) {
	mockDeviceRepo := new(MockDeviceRepositoryForLifecycle)
	mockUserRepo := new(MockUserRepositoryForLifecycle)
	mockAgentMgr := new(MockAgentManagerForLifecycle)

	svc := NewDeviceLifecycleService(mockDeviceRepo, mockUserRepo, nil, mockAgentMgr)

	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		UserID:   userID,
		DeviceID: "device-001",
		Status:   model.DeviceStatusRunning,
	}

	mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)

	err := svc.StartDevice(context.Background(), deviceID, userID)

	assert.Error(t, err)
	mockDeviceRepo.AssertExpectations(t)
}

func TestDeviceLifecycleService_StopDevice(t *testing.T) {
	mockDeviceRepo := new(MockDeviceRepositoryForLifecycle)
	mockUserRepo := new(MockUserRepositoryForLifecycle)
	mockAgentMgr := new(MockAgentManagerForLifecycle)
	mockAgentClient := new(MockAgentClientForLifecycle)

	svc := NewDeviceLifecycleService(mockDeviceRepo, mockUserRepo, nil, mockAgentMgr)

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
	mockAgentClient.On("StopDevice", mock.Anything, "agent-001", "device-001").Return(&agent.DeviceResponse{}, nil)
	mockDeviceRepo.On("Update", mock.Anything, mock.Anything).Return(nil)

	err := svc.StopDevice(context.Background(), deviceID, userID)

	assert.NoError(t, err)
	mockDeviceRepo.AssertExpectations(t)
	mockAgentMgr.AssertExpectations(t)
}

func TestDeviceLifecycleService_DeleteDevice(t *testing.T) {
	mockDeviceRepo := new(MockDeviceRepositoryForLifecycle)
	mockUserRepo := new(MockUserRepositoryForLifecycle)
	mockAgentMgr := new(MockAgentManagerForLifecycle)
	mockAgentClient := new(MockAgentClientForLifecycle)

	svc := NewDeviceLifecycleService(mockDeviceRepo, mockUserRepo, nil, mockAgentMgr)

	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		UserID:   userID,
		DeviceID: "device-001",
		Status:   model.DeviceStatusStopped,
		AgentID:  "agent-001",
	}

	mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	mockAgentMgr.On("Client").Return(mockAgentClient)
	mockAgentClient.On("DeleteDevice", mock.Anything, "agent-001", "device-001").Return(nil)
	mockDeviceRepo.On("Delete", mock.Anything, deviceID).Return(nil)

	err := svc.DeleteDevice(context.Background(), deviceID, userID)

	assert.NoError(t, err)
	mockDeviceRepo.AssertExpectations(t)
	mockAgentMgr.AssertExpectations(t)
}

func TestDeviceLifecycleService_RestartDevice(t *testing.T) {
	mockDeviceRepo := new(MockDeviceRepositoryForLifecycle)
	mockUserRepo := new(MockUserRepositoryForLifecycle)
	mockAgentMgr := new(MockAgentManagerForLifecycle)
	mockAgentClient := new(MockAgentClientForLifecycle)

	svc := NewDeviceLifecycleService(mockDeviceRepo, mockUserRepo, nil, mockAgentMgr)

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
	mockAgentClient.On("RestartDevice", mock.Anything, "agent-001", "device-001").Return(&agent.DeviceResponse{}, nil)
	mockDeviceRepo.On("Update", mock.Anything, mock.Anything).Return(nil)

	err := svc.RestartDevice(context.Background(), deviceID, userID)

	assert.NoError(t, err)
	mockDeviceRepo.AssertExpectations(t)
}

func TestDeviceLifecycleService_BatchStart(t *testing.T) {
	mockDeviceRepo := new(MockDeviceRepositoryForLifecycle)
	mockUserRepo := new(MockUserRepositoryForLifecycle)
	mockAgentMgr := new(MockAgentManagerForLifecycle)
	mockAgentClient := new(MockAgentClientForLifecycle)

	svc := NewDeviceLifecycleService(mockDeviceRepo, mockUserRepo, nil, mockAgentMgr)

	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		UserID:   userID,
		DeviceID: "device-001",
		Status:   model.DeviceStatusStopped,
		AgentID:  "agent-001",
	}
	user := &model.User{
		ID:      userID,
		Balance: &model.UserBalance{Minutes: 100},
		Quota:   &model.UserQuota{MaxRunningDevices: 5},
	}

	mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	mockUserRepo.On("FindByID", mock.Anything, userID).Return(user, nil)
	mockDeviceRepo.On("CountRunningByUserID", mock.Anything, userID).Return(int64(0), nil)
	mockAgentMgr.On("Client").Return(mockAgentClient)
	mockAgentClient.On("StartDevice", mock.Anything, "agent-001", "device-001").Return(&agent.DeviceResponse{}, nil)
	mockDeviceRepo.On("Update", mock.Anything, mock.Anything).Return(nil)

	err := svc.BatchStart(context.Background(), userID, []primitive.ObjectID{deviceID})

	assert.NoError(t, err)
	mockDeviceRepo.AssertExpectations(t)
}

func TestDeviceLifecycleService_BatchStop(t *testing.T) {
	mockDeviceRepo := new(MockDeviceRepositoryForLifecycle)
	mockUserRepo := new(MockUserRepositoryForLifecycle)
	mockAgentMgr := new(MockAgentManagerForLifecycle)
	mockAgentClient := new(MockAgentClientForLifecycle)

	svc := NewDeviceLifecycleService(mockDeviceRepo, mockUserRepo, nil, mockAgentMgr)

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
	mockAgentClient.On("StopDevice", mock.Anything, "agent-001", "device-001").Return(&agent.DeviceResponse{}, nil)
	mockDeviceRepo.On("Update", mock.Anything, mock.Anything).Return(nil)

	err := svc.BatchStop(context.Background(), userID, []primitive.ObjectID{deviceID})

	assert.NoError(t, err)
	mockDeviceRepo.AssertExpectations(t)
}
