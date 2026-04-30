package service

import (
	"context"
	"testing"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// MockDeviceRepositoryForQuery 模拟设备仓库
type MockDeviceRepositoryForQuery struct {
	mock.Mock
}

func (m *MockDeviceRepositoryForQuery) Create(ctx context.Context, device *model.Device) error {
	args := m.Called(ctx, device)
	return args.Error(0)
}

func (m *MockDeviceRepositoryForQuery) FindByID(ctx context.Context, id primitive.ObjectID) (*model.Device, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Device), args.Error(1)
}

func (m *MockDeviceRepositoryForQuery) FindByIDAndUserID(ctx context.Context, id, userID primitive.ObjectID) (*model.Device, error) {
	args := m.Called(ctx, id, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Device), args.Error(1)
}

func (m *MockDeviceRepositoryForQuery) FindByDeviceID(ctx context.Context, deviceID string) (*model.Device, error) {
	args := m.Called(ctx, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Device), args.Error(1)
}

func (m *MockDeviceRepositoryForQuery) FindByDeviceIDAndUserID(ctx context.Context, deviceID string, userID primitive.ObjectID) (*model.Device, error) {
	args := m.Called(ctx, deviceID, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Device), args.Error(1)
}

func (m *MockDeviceRepositoryForQuery) Update(ctx context.Context, device *model.Device) error {
	args := m.Called(ctx, device)
	return args.Error(0)
}

func (m *MockDeviceRepositoryForQuery) Delete(ctx context.Context, id primitive.ObjectID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockDeviceRepositoryForQuery) List(ctx context.Context, filter bson.M, page, pageSize int64) ([]*model.Device, int64, error) {
	args := m.Called(ctx, filter, page, pageSize)
	if args.Get(0) == nil {
		return nil, 0, args.Error(2)
	}
	return args.Get(0).([]*model.Device), args.Get(1).(int64), args.Error(2)
}

func (m *MockDeviceRepositoryForQuery) CountByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockDeviceRepositoryForQuery) CountRunningByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).(int64), args.Error(1)
}

func TestDeviceQueryService_GetDevice(t *testing.T) {
	mockRepo := new(MockDeviceRepositoryForQuery)
	svc := NewDeviceQueryService(mockRepo)

	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		UserID:   userID,
		DeviceID: "device-001",
		Name:     "TestDevice",
	}

	mockRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)

	result, err := svc.GetDevice(context.Background(), deviceID, userID)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, "TestDevice", result.Name)
	mockRepo.AssertExpectations(t)
}

func TestDeviceQueryService_GetDevice_NotFound(t *testing.T) {
	mockRepo := new(MockDeviceRepositoryForQuery)
	svc := NewDeviceQueryService(mockRepo)

	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()

	mockRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(nil, assert.AnError)

	result, err := svc.GetDevice(context.Background(), deviceID, userID)

	assert.Error(t, err)
	assert.Nil(t, result)
	mockRepo.AssertExpectations(t)
}

func TestDeviceQueryService_UpdateDevice(t *testing.T) {
	mockRepo := new(MockDeviceRepositoryForQuery)
	svc := NewDeviceQueryService(mockRepo)

	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		UserID:   userID,
		DeviceID: "device-001",
		Name:     "OldName",
	}

	mockRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	mockRepo.On("Update", mock.Anything, mock.Anything).Return(nil)

	req := &UpdateDeviceRequest{Name: "NewName"}
	result, err := svc.UpdateDevice(context.Background(), deviceID, userID, req)

	assert.NoError(t, err)
	assert.Equal(t, "NewName", result.Name)
	mockRepo.AssertExpectations(t)
}

func TestDeviceQueryService_ListDevices(t *testing.T) {
	mockRepo := new(MockDeviceRepositoryForQuery)
	svc := NewDeviceQueryService(mockRepo)

	userID := primitive.NewObjectID()
	devices := []*model.Device{
		{ID: primitive.NewObjectID(), UserID: userID, Name: "Device1"},
		{ID: primitive.NewObjectID(), UserID: userID, Name: "Device2"},
	}

	mockRepo.On("List", mock.Anything, mock.Anything, int64(1), int64(20)).Return(devices, int64(2), nil)

	req := &ListDevicesRequest{Page: 1, PageSize: 20}
	result, total, err := svc.ListDevices(context.Background(), userID, req)

	assert.NoError(t, err)
	assert.Equal(t, 2, len(result))
	assert.Equal(t, int64(2), total)
	mockRepo.AssertExpectations(t)
}

func TestDeviceQueryService_GetDeviceByDeviceID(t *testing.T) {
	mockRepo := new(MockDeviceRepositoryForQuery)
	svc := NewDeviceQueryService(mockRepo)

	device := &model.Device{
		ID:       primitive.NewObjectID(),
		DeviceID: "device-001",
		Name:     "TestDevice",
	}

	mockRepo.On("FindByDeviceID", mock.Anything, "device-001").Return(device, nil)

	result, err := svc.GetDeviceByDeviceID(context.Background(), "device-001")

	assert.NoError(t, err)
	assert.Equal(t, "TestDevice", result.Name)
	mockRepo.AssertExpectations(t)
}

func TestDeviceQueryService_UpdateDeviceStatus(t *testing.T) {
	mockRepo := new(MockDeviceRepositoryForQuery)
	svc := NewDeviceQueryService(mockRepo)

	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		DeviceID: "device-001",
		Status:   "stopped",
	}

	mockRepo.On("FindByDeviceID", mock.Anything, "device-001").Return(device, nil)
	mockRepo.On("Update", mock.Anything, mock.Anything).Return(nil)

	err := svc.UpdateDeviceStatus(context.Background(), "device-001", "running")

	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
}

func TestDeviceQueryService_BatchMoveToGroup(t *testing.T) {
	mockRepo := new(MockDeviceRepositoryForQuery)
	svc := NewDeviceQueryService(mockRepo)

	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	groupID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		UserID:   userID,
		DeviceID: "device-001",
		GroupID:  primitive.NilObjectID,
	}

	mockRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	mockRepo.On("Update", mock.Anything, mock.Anything).Return(nil)

	err := svc.BatchMoveToGroup(context.Background(), userID, []primitive.ObjectID{deviceID}, groupID)

	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
}

func TestDeviceQueryService_BatchAddTags(t *testing.T) {
	mockRepo := new(MockDeviceRepositoryForQuery)
	svc := NewDeviceQueryService(mockRepo)

	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		UserID:   userID,
		DeviceID: "device-001",
		Tags:     []string{"tag1"},
	}

	mockRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	mockRepo.On("Update", mock.Anything, mock.Anything).Return(nil)

	err := svc.BatchAddTags(context.Background(), userID, []primitive.ObjectID{deviceID}, []string{"tag2"})

	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
}
