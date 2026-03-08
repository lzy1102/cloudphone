package service

import (
	"context"
	"testing"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// MockRecycleRepository 回收站仓储模拟
type MockRecycleRepository struct {
	mock.Mock
	items map[primitive.ObjectID]*model.RecycleItem
}

func NewMockRecycleRepository() *MockRecycleRepository {
	return &MockRecycleRepository{
		items: make(map[primitive.ObjectID]*model.RecycleItem),
	}
}

func (m *MockRecycleRepository) Create(ctx context.Context, item *model.RecycleItem) error {
	args := m.Called(ctx, item)
	if args.Error(0) == nil {
		item.ID = primitive.NewObjectID()
		m.items[item.ID] = item
	}
	return args.Error(0)
}

func (m *MockRecycleRepository) FindByIDAndUserID(ctx context.Context, id, userID primitive.ObjectID) (*model.RecycleItem, error) {
	args := m.Called(ctx, id, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.RecycleItem), args.Error(1)
}

func (m *MockRecycleRepository) FindByUserID(ctx context.Context, userID primitive.ObjectID) ([]*model.RecycleItem, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.RecycleItem), args.Error(1)
}

func (m *MockRecycleRepository) FindOldestByUserID(ctx context.Context, userID primitive.ObjectID) (*model.RecycleItem, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.RecycleItem), args.Error(1)
}

func (m *MockRecycleRepository) FindExpired(ctx context.Context) ([]*model.RecycleItem, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.RecycleItem), args.Error(1)
}

func (m *MockRecycleRepository) DeleteByID(ctx context.Context, id primitive.ObjectID) error {
	args := m.Called(ctx, id)
	delete(m.items, id)
	return args.Error(0)
}

func (m *MockRecycleRepository) CountByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).(int64), args.Error(1)
}

// TestMoveDeviceToRecycle 测试将设备移入回收站
func TestMoveDeviceToRecycle(t *testing.T) {
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()

	mockRecycleRepo := NewMockRecycleRepository()
	mockDeviceRepo := new(MockDeviceRepository)
	mockBackupRepo := new(MockBackupRepository)

	// 设置模拟行为
	device := &model.Device{
		ID:       deviceID,
		DeviceID: "device_001",
		Name:     "测试设备",
		UserID:   userID,
		Status:   model.DeviceStatusStopped,
		Config:   model.DefaultDeviceConfig(),
	}
	mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	mockDeviceRepo.On("Update", mock.Anything, mock.Anything).Return(nil)

	// 模拟设备有两个备份
	backups := []*model.Backup{
		{
			BackupID:    "bkp_latest",
			UserID:      userID,
			DeviceID:    deviceID,
			Type:        model.BackupTypeLatest,
			Status:      model.BackupStatusCompleted,
			StoragePath: userID.Hex() + "/" + deviceID.Hex() + "/latest.tar.gz",
			Size:        1024 * 1024 * 100,
		},
		{
			BackupID:    "bkp_standby",
			UserID:      userID,
			DeviceID:    deviceID,
			Type:        model.BackupTypeStandby,
			Status:      model.BackupStatusCompleted,
			StoragePath: userID.Hex() + "/" + deviceID.Hex() + "/standby.tar.gz",
			Size:        1024 * 1024 * 95,
		},
	}
	mockBackupRepo.On("FindByDeviceID", mock.Anything, deviceID).Return(backups, nil)

	// 创建回收站记录
	mockRecycleRepo.On("Create", mock.Anything, mock.Anything).Return(nil)

	// 回收站数量未超限
	mockRecycleRepo.On("CountByUserID", mock.Anything, userID).Return(int64(5), nil)

	// 创建服务
	service := &RecycleService{
		recycleRepo: mockRecycleRepo,
		deviceRepo:  mockDeviceRepo,
		backupRepo:  mockBackupRepo,
		storage:     nil,
		config:      &model.DefaultBackupConfig,
	}

	// 执行测试
	err := service.MoveDeviceToRecycle(context.Background(), userID, deviceID)

	// 验证结果
	assert.NoError(t, err)

	// 验证模拟调用
	mockDeviceRepo.AssertExpectations(t)
	mockBackupRepo.AssertExpectations(t)
	mockRecycleRepo.AssertExpectations(t)
}

// TestMoveDeviceToRecycle_RollingDeletion 测试回收站滚动删除
func TestMoveDeviceToRecycle_RollingDeletion(t *testing.T) {
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	oldestID := primitive.NewObjectID()

	mockRecycleRepo := NewMockRecycleRepository()
	mockDeviceRepo := new(MockDeviceRepository)
	mockBackupRepo := new(MockBackupRepository)

	// 设置模拟行为
	device := &model.Device{
		ID:       deviceID,
		DeviceID: "device_new",
		Name:     "新设备",
		UserID:   userID,
		Status:   model.DeviceStatusStopped,
	}
	mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	mockDeviceRepo.On("Update", mock.Anything, mock.Anything).Return(nil)
	mockBackupRepo.On("FindByDeviceID", mock.Anything, deviceID).Return([]*model.Backup{}, nil)

	// 创建回收站记录
	mockRecycleRepo.On("Create", mock.Anything, mock.Anything).Return(nil)

	// 回收站数量超限（第一次返回 11，删除后返回 10）
	mockRecycleRepo.On("CountByUserID", mock.Anything, userID).Return(int64(11), nil).Once()
	mockRecycleRepo.On("CountByUserID", mock.Anything, userID).Return(int64(10), nil).Once()

	// 最旧的回收站记录
	oldestItem := &model.RecycleItem{
		ID:           oldestID,
		UserID:       userID,
		Name:         "最旧设备",
		Type:         model.RecycleTypeDevice,
		StoragePaths: []string{"old_user/old_device"},
		DeletedAt:    time.Now().Add(-30 * 24 * time.Hour),
	}
	mockRecycleRepo.On("FindOldestByUserID", mock.Anything, userID).Return(oldestItem, nil)
	mockRecycleRepo.On("DeleteByID", mock.Anything, oldestID).Return(nil)

	// 创建服务
	service := &RecycleService{
		recycleRepo: mockRecycleRepo,
		deviceRepo:  mockDeviceRepo,
		backupRepo:  mockBackupRepo,
		storage:     nil,
		config:      &model.DefaultBackupConfig,
	}

	// 执行测试
	err := service.MoveDeviceToRecycle(context.Background(), userID, deviceID)

	// 验证结果
	assert.NoError(t, err)

	// 验证模拟调用
	mockRecycleRepo.AssertExpectations(t)
}

// TestListRecycleItems 测试列出回收站
func TestListRecycleItems(t *testing.T) {
	userID := primitive.NewObjectID()

	mockRecycleRepo := NewMockRecycleRepository()

	// 模拟回收站数据
	items := []*model.RecycleItem{
		{
			ID:        primitive.NewObjectID(),
			UserID:    userID,
			Name:      "设备1",
			Type:      model.RecycleTypeDevice,
			DeletedAt: time.Now().Add(-2 * 24 * time.Hour),
			ExpiresAt: time.Now().Add(28 * 24 * time.Hour),
			Data: bson.M{
				"storage_size": int64(1024 * 1024 * 200),
			},
		},
		{
			ID:        primitive.NewObjectID(),
			UserID:    userID,
			Name:      "设备2",
			Type:      model.RecycleTypeDevice,
			DeletedAt: time.Now().Add(-5 * 24 * time.Hour),
			ExpiresAt: time.Now().Add(25 * 24 * time.Hour),
			Data: bson.M{
				"storage_size": int64(1024 * 1024 * 150),
			},
		},
	}

	mockRecycleRepo.On("FindByUserID", mock.Anything, userID).Return(items, nil)
	mockRecycleRepo.On("CountByUserID", mock.Anything, userID).Return(int64(2), nil)

	// 创建服务
	service := &RecycleService{
		recycleRepo: mockRecycleRepo,
		config:      &model.DefaultBackupConfig,
	}

	// 执行测试
	result, err := service.ListRecycleItems(context.Background(), userID)

	// 验证结果
	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, 2, len(result.Items))
	assert.Equal(t, int64(2), result.Total)

	// 验证模拟调用
	mockRecycleRepo.AssertExpectations(t)
}

// TestRestoreFromRecycle 测试从回收站恢复
func TestRestoreFromRecycle(t *testing.T) {
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	recycleID := primitive.NewObjectID()

	mockRecycleRepo := NewMockRecycleRepository()
	mockDeviceRepo := new(MockDeviceRepository)
	mockBackupRepo := new(MockBackupRepository)

	// 模拟回收站记录
	recycleItem := &model.RecycleItem{
		ID:                 recycleID,
		UserID:             userID,
		OriginalCollection: "devices",
		OriginalID:         deviceID,
		Name:               "恢复的设备",
		Type:               model.RecycleTypeDevice,
		Data: bson.M{
			"device": bson.M{
				"device_id": "device_restored",
				"name":      "恢复的设备",
				"status":    model.DeviceStatusDeleted,
			},
			"backups": bson.A{},
		},
	}
	mockRecycleRepo.On("FindByIDAndUserID", mock.Anything, recycleID, userID).Return(recycleItem, nil)

	// 模拟设备创建
	mockDeviceRepo.On("Create", mock.Anything, mock.Anything).Return(nil)

	// 模拟删除回收站记录
	mockRecycleRepo.On("DeleteByID", mock.Anything, recycleID).Return(nil)

	// 创建服务
	service := &RecycleService{
		recycleRepo: mockRecycleRepo,
		deviceRepo:  mockDeviceRepo,
		backupRepo:  mockBackupRepo,
		config:      &model.DefaultBackupConfig,
	}

	// 执行测试
	err := service.RestoreFromRecycle(context.Background(), userID, recycleID)

	// 验证结果
	assert.NoError(t, err)

	// 验证模拟调用
	mockRecycleRepo.AssertExpectations(t)
	mockDeviceRepo.AssertExpectations(t)
}

// TestDeleteFromRecycle 测试彻底删除回收站记录
func TestDeleteFromRecycle(t *testing.T) {
	userID := primitive.NewObjectID()
	recycleID := primitive.NewObjectID()

	mockRecycleRepo := NewMockRecycleRepository()

	// 模拟回收站记录
	recycleItem := &model.RecycleItem{
		ID:           recycleID,
		UserID:       userID,
		Name:         "要删除的设备",
		Type:         model.RecycleTypeDevice,
		StoragePaths: []string{"user_id/device_id"},
	}
	mockRecycleRepo.On("FindByIDAndUserID", mock.Anything, recycleID, userID).Return(recycleItem, nil)
	mockRecycleRepo.On("DeleteByID", mock.Anything, recycleID).Return(nil)

	// 创建服务
	service := &RecycleService{
		recycleRepo: mockRecycleRepo,
		storage:     nil,
		config:      &model.DefaultBackupConfig,
	}

	// 执行测试
	err := service.DeleteFromRecycle(context.Background(), userID, recycleID)

	// 验证结果
	assert.NoError(t, err)

	// 验证模拟调用
	mockRecycleRepo.AssertExpectations(t)
}

// TestClearRecycleBin 测试清空回收站
func TestClearRecycleBin(t *testing.T) {
	userID := primitive.NewObjectID()

	mockRecycleRepo := NewMockRecycleRepository()

	// 模拟回收站数据
	items := []*model.RecycleItem{
		{
			ID:           primitive.NewObjectID(),
			UserID:       userID,
			Name:         "设备1",
			Type:         model.RecycleTypeDevice,
			StoragePaths: []string{"user1/device1"},
		},
		{
			ID:           primitive.NewObjectID(),
			UserID:       userID,
			Name:         "设备2",
			Type:         model.RecycleTypeDevice,
			StoragePaths: []string{"user1/device2"},
		},
	}

	mockRecycleRepo.On("FindByUserID", mock.Anything, userID).Return(items, nil)

	// 模拟删除每条记录
	for _, item := range items {
		mockRecycleRepo.On("DeleteByID", mock.Anything, item.ID).Return(nil)
	}

	// 创建服务
	service := &RecycleService{
		recycleRepo: mockRecycleRepo,
		storage:     nil,
		config:      &model.DefaultBackupConfig,
	}

	// 执行测试
	deletedCount, err := service.ClearRecycleBin(context.Background(), userID)

	// 验证结果
	assert.NoError(t, err)
	assert.Equal(t, int64(2), deletedCount)

	// 验证模拟调用
	mockRecycleRepo.AssertExpectations(t)
}

// TestCleanupExpired 测试清理过期回收站数据
func TestCleanupExpired(t *testing.T) {
	mockRecycleRepo := NewMockRecycleRepository()

	// 模拟过期的回收站记录
	expiredItems := []*model.RecycleItem{
		{
			ID:           primitive.NewObjectID(),
			Name:         "过期设备1",
			Type:         model.RecycleTypeDevice,
			StoragePaths: []string{"user1/expired1"},
			ExpiresAt:    time.Now().Add(-24 * time.Hour), // 已过期
		},
		{
			ID:           primitive.NewObjectID(),
			Name:         "过期设备2",
			Type:         model.RecycleTypeDevice,
			StoragePaths: []string{"user1/expired2"},
			ExpiresAt:    time.Now().Add(-48 * time.Hour), // 已过期
		},
	}

	mockRecycleRepo.On("FindExpired", mock.Anything).Return(expiredItems, nil)

	// 模拟删除每条记录
	for _, item := range expiredItems {
		mockRecycleRepo.On("DeleteByID", mock.Anything, item.ID).Return(nil)
	}

	// 创建服务
	service := &RecycleService{
		recycleRepo: mockRecycleRepo,
		storage:     nil,
		config:      &model.DefaultBackupConfig,
	}

	// 执行测试
	deletedCount, err := service.CleanupExpired(context.Background())

	// 验证结果
	assert.NoError(t, err)
	assert.Equal(t, int64(2), deletedCount)

	// 验证模拟调用
	mockRecycleRepo.AssertExpectations(t)
}

// TestGetRecycleItemStats 测试获取回收站统计
func TestGetRecycleItemStats(t *testing.T) {
	userID := primitive.NewObjectID()

	mockRecycleRepo := NewMockRecycleRepository()

	// 模拟回收站数据
	items := []*model.RecycleItem{
		{
			ID:     primitive.NewObjectID(),
			UserID: userID,
			Name:   "设备1",
			Type:   model.RecycleTypeDevice,
			Data: bson.M{
				"storage_size": int64(1024 * 1024 * 100), // 100MB
			},
		},
		{
			ID:     primitive.NewObjectID(),
			UserID: userID,
			Name:   "脚本1",
			Type:   model.RecycleTypeScript,
			Data: bson.M{
				"storage_size": int64(1024 * 10), // 10KB
			},
		},
	}

	mockRecycleRepo.On("FindByUserID", mock.Anything, userID).Return(items, nil)

	// 创建服务
	service := &RecycleService{
		recycleRepo: mockRecycleRepo,
		config:      &model.DefaultBackupConfig,
	}

	// 执行测试
	stats, err := service.GetRecycleItemStats(context.Background(), userID)

	// 验证结果
	assert.NoError(t, err)
	assert.NotNil(t, stats)
	assert.Equal(t, 2, stats.TotalItems)
	assert.Equal(t, int64(1024*1024*100+1024*10), stats.TotalStorageSize)
	assert.Equal(t, 10, stats.MaxItems)
	assert.Equal(t, 1, stats.TypeCount[model.RecycleTypeDevice])
	assert.Equal(t, 1, stats.TypeCount[model.RecycleTypeScript])

	// 验证模拟调用
	mockRecycleRepo.AssertExpectations(t)
}
