package service

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/pkg/storage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// MockBackupRepository 备份仓储模拟
type MockBackupRepository struct {
	mock.Mock
	backups map[string]*model.Backup
}

func NewMockBackupRepository() *MockBackupRepository {
	return &MockBackupRepository{
		backups: make(map[string]*model.Backup),
	}
}

func (m *MockBackupRepository) Create(ctx context.Context, backup *model.Backup) error {
	args := m.Called(ctx, backup)
	if args.Error(0) == nil {
		backup.ID = primitive.NewObjectID()
		m.backups[backup.BackupID] = backup
	}
	return args.Error(0)
}

func (m *MockBackupRepository) FindByIDAndUserID(ctx context.Context, id, userID primitive.ObjectID) (*model.Backup, error) {
	args := m.Called(ctx, id, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Backup), args.Error(1)
}

func (m *MockBackupRepository) FindByDeviceIDAndType(ctx context.Context, deviceID primitive.ObjectID, backupType string) (*model.Backup, error) {
	args := m.Called(ctx, deviceID, backupType)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Backup), args.Error(1)
}

func (m *MockBackupRepository) FindLatestByDeviceID(ctx context.Context, deviceID primitive.ObjectID) (*model.Backup, error) {
	args := m.Called(ctx, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Backup), args.Error(1)
}

func (m *MockBackupRepository) DeleteByDeviceIDAndType(ctx context.Context, deviceID primitive.ObjectID, backupType string) error {
	args := m.Called(ctx, deviceID, backupType)
	return args.Error(0)
}

func (m *MockBackupRepository) UpdateTypeAndStoragePath(ctx context.Context, id primitive.ObjectID, backupType, storagePath string) error {
	args := m.Called(ctx, id, backupType, storagePath)
	return args.Error(0)
}

func (m *MockBackupRepository) UpdateStatus(ctx context.Context, id primitive.ObjectID, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

func (m *MockBackupRepository) FindByBackupID(ctx context.Context, backupID string) (*model.Backup, error) {
	args := m.Called(ctx, backupID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Backup), args.Error(1)
}

func (m *MockBackupRepository) UpdateStatusAndInfo(ctx context.Context, backupID string, status string, size int64, checksum string) error {
	args := m.Called(ctx, backupID, status, size, checksum)
	return args.Error(0)
}

func (m *MockBackupRepository) FindByDeviceID(ctx context.Context, deviceID primitive.ObjectID) ([]*model.Backup, error) {
	args := m.Called(ctx, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.Backup), args.Error(1)
}

func (m *MockBackupRepository) List(ctx context.Context, filter primitive.M, page, pageSize int64) ([]*model.Backup, int64, error) {
	args := m.Called(ctx, filter, page, pageSize)
	if args.Get(0) == nil {
		return nil, 0, args.Error(2)
	}
	return args.Get(0).([]*model.Backup), args.Get(1).(int64), args.Error(2)
}

func (m *MockBackupRepository) FindStandbyByDeviceID(ctx context.Context, deviceID primitive.ObjectID) (*model.Backup, error) {
	args := m.Called(ctx, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Backup), args.Error(1)
}

func (m *MockBackupRepository) DeleteByDeviceID(ctx context.Context, deviceID primitive.ObjectID) error {
	args := m.Called(ctx, deviceID)
	return args.Error(0)
}

func (m *MockBackupRepository) GetTotalSizeByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockBackupRepository) CountActiveByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockBackupRepository) Delete(ctx context.Context, id primitive.ObjectID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

// MockDeviceRepository 设备仓储模拟
type MockDeviceRepository struct {
	mock.Mock
}

func (m *MockDeviceRepository) FindByIDAndUserID(ctx context.Context, id, userID primitive.ObjectID) (*model.Device, error) {
	args := m.Called(ctx, id, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Device), args.Error(1)
}

func (m *MockDeviceRepository) Update(ctx context.Context, device *model.Device) error {
	args := m.Called(ctx, device)
	return args.Error(0)
}

func (m *MockDeviceRepository) Create(ctx context.Context, device *model.Device) error {
	args := m.Called(ctx, device)
	return args.Error(0)
}

// MockStorage 存储模拟
type MockStorage struct {
	mock.Mock
	objects map[string]bool
}

func NewMockStorage() *MockStorage {
	return &MockStorage{
		objects: make(map[string]bool),
	}
}

func (m *MockStorage) ObjectExists(ctx context.Context, bucketName, objectName string) bool {
	args := m.Called(ctx, bucketName, objectName)
	return args.Bool(0)
}

func (m *MockStorage) DeleteObject(ctx context.Context, bucketName, objectName string) error {
	args := m.Called(ctx, bucketName, objectName)
	delete(m.objects, objectName)
	return args.Error(0)
}

func (m *MockStorage) CopyObject(ctx context.Context, bucketName, srcObjectName, destObjectName string) error {
	args := m.Called(ctx, bucketName, srcObjectName, destObjectName)
	return args.Error(0)
}

func (m *MockStorage) ListObjects(ctx context.Context, bucketName, prefix string) ([]storage.ObjectInfo, error) {
	args := m.Called(ctx, bucketName, prefix)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]storage.ObjectInfo), args.Error(1)
}

func (m *MockStorage) GetPresignedURL(ctx context.Context, bucketName, objectName string, expiry time.Duration) (string, error) {
	args := m.Called(ctx, bucketName, objectName, expiry)
	return args.String(0), args.Error(1)
}

func (m *MockStorage) GetPresignedUploadURL(ctx context.Context, bucketName, objectName string, expiry time.Duration) (string, error) {
	args := m.Called(ctx, bucketName, objectName, expiry)
	return args.String(0), args.Error(1)
}

func (m *MockStorage) GetObjectInfo(ctx context.Context, bucketName, objectName string) (storage.ObjectInfo, error) {
	args := m.Called(ctx, bucketName, objectName)
	if args.Get(0) == nil {
		return storage.ObjectInfo{}, args.Error(1)
	}
	return args.Get(0).(storage.ObjectInfo), args.Error(1)
}

func (m *MockStorage) Upload(ctx context.Context, bucketName, objectName string, reader io.Reader, objectSize int64, contentType string) error {
	args := m.Called(ctx, bucketName, objectName, reader, objectSize, contentType)
	return args.Error(0)
}

// TestCreateBackup_FirstBackup 测试首次创建备份
func TestCreateBackup_FirstBackup(t *testing.T) {
	// 准备测试数据
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()

	mockBackupRepo := NewMockBackupRepository()
	mockDeviceRepo := new(MockDeviceRepository)
	mockRecycleRepo := new(MockRecycleRepository)
	mockStorage := NewMockStorage()

	// 设置模拟行为
	device := &model.Device{
		ID:       deviceID,
		DeviceID: "device_001",
		Name:     "测试设备",
		UserID:   userID,
		Status:   model.DeviceStatusStopped,
	}
	mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)

	// 首次备份，没有 existing backup
	mockBackupRepo.On("FindLatestByDeviceID", mock.Anything, deviceID).Return(nil, nil)

	// 存储中没有 existing backup
	mockStorage.On("ObjectExists", mock.Anything, mock.Anything, mock.Anything).Return(false)
	mockStorage.On("GetPresignedUploadURL", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return("https://minio.example.com/upload", nil)

	// 创建备份记录
	mockBackupRepo.On("Create", mock.Anything, mock.Anything).Return(nil)

	// 创建服务
	service := &BackupService{
		backupRepo:  mockBackupRepo,
		deviceRepo:  mockDeviceRepo,
		recycleRepo: mockRecycleRepo,
		storage:     mockStorage,
		config:      &model.DefaultBackupConfig,
	}

	// 执行测试
	req := &CreateBackupRequest{
		DeviceID:    deviceID,
		Name:        "首次备份",
		Description: "测试首次备份",
	}

	backup, err := service.CreateBackup(context.Background(), userID, req)

	// 验证结果
	assert.NoError(t, err)
	assert.NotNil(t, backup)
	assert.Equal(t, model.BackupTypeLatest, backup.Type)
	assert.Equal(t, model.BackupStatusCreating, backup.Status)
	assert.Equal(t, "首次备份", backup.Name)

	// 验证模拟调用
	mockDeviceRepo.AssertExpectations(t)
	mockBackupRepo.AssertExpectations(t)
}

// TestCreateBackup_WithExistingLatest 测试已有最新备份时创建新备份
func TestCreateBackup_WithExistingLatest(t *testing.T) {
	// 准备测试数据
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	existingBackupID := primitive.NewObjectID()

	mockBackupRepo := NewMockBackupRepository()
	mockDeviceRepo := new(MockDeviceRepository)
	mockStorage := NewMockStorage()

	// 设置模拟行为
	device := &model.Device{
		ID:       deviceID,
		DeviceID: "device_001",
		Name:     "测试设备",
		UserID:   userID,
		Status:   model.DeviceStatusStopped,
	}
	mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)

	// 已有 latest 备份
	existingBackup := &model.Backup{
		ID:          existingBackupID,
		BackupID:    "bkp_existing",
		UserID:      userID,
		DeviceID:    deviceID,
		Type:        model.BackupTypeLatest,
		Status:      model.BackupStatusCompleted,
		StoragePath: userID.Hex() + "/" + deviceID.Hex() + "/latest.tar.gz",
	}
	mockBackupRepo.On("FindLatestByDeviceID", mock.Anything, deviceID).Return(existingBackup, nil)

	// 存储中存在 latest
	mockStorage.On("ObjectExists", mock.Anything, mock.Anything, mock.Anything).Return(true)
	mockStorage.On("CopyObject", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
	mockStorage.On("DeleteObject", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	mockStorage.On("GetPresignedUploadURL", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return("https://minio.example.com/upload", nil)
	mockBackupRepo.On("UpdateTypeAndStoragePath", mock.Anything, existingBackupID, model.BackupTypeStandby, mock.Anything).Return(nil)
	mockBackupRepo.On("DeleteByDeviceIDAndType", mock.Anything, deviceID, model.BackupTypeStandby).Return(nil)

	// 创建新备份记录
	mockBackupRepo.On("Create", mock.Anything, mock.Anything).Return(nil)

	// 创建服务
	service := &BackupService{
		backupRepo:  mockBackupRepo,
		deviceRepo:  mockDeviceRepo,
		recycleRepo: nil,
		storage:     mockStorage,
		config:      &model.DefaultBackupConfig,
	}

	// 执行测试
	req := &CreateBackupRequest{
		DeviceID:    deviceID,
		Name:        "新备份",
		Description: "测试有历史备份的情况",
	}

	backup, err := service.CreateBackup(context.Background(), userID, req)

	// 验证结果
	assert.NoError(t, err)
	assert.NotNil(t, backup)
	assert.Equal(t, model.BackupTypeLatest, backup.Type)
	assert.Equal(t, "新备份", backup.Name)

	// 验证模拟调用
	mockDeviceRepo.AssertExpectations(t)
	mockBackupRepo.AssertExpectations(t)
}

// TestGetDeviceBackups 测试获取设备备份信息
func TestGetDeviceBackups(t *testing.T) {
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()

	mockBackupRepo := NewMockBackupRepository()
	mockDeviceRepo := new(MockDeviceRepository)

	// 设置模拟行为
	device := &model.Device{
		ID:     deviceID,
		Name:   "测试设备",
		UserID: userID,
	}
	mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)

	// 模拟 latest 和 standby 备份
	latestBackup := &model.Backup{
		BackupID:  "bkp_latest",
		UserID:    userID,
		DeviceID:  deviceID,
		Name:      "最新备份",
		Type:      model.BackupTypeLatest,
		Status:    model.BackupStatusCompleted,
		Size:      1024 * 1024 * 100, // 100MB
		CreatedAt: time.Now(),
	}
	standbyBackup := &model.Backup{
		BackupID:  "bkp_standby",
		UserID:    userID,
		DeviceID:  deviceID,
		Name:      "备用备份",
		Type:      model.BackupTypeStandby,
		Status:    model.BackupStatusCompleted,
		Size:      1024 * 1024 * 95, // 95MB
		CreatedAt: time.Now().Add(-24 * time.Hour),
	}

	mockBackupRepo.On("FindLatestByDeviceID", mock.Anything, deviceID).Return(latestBackup, nil)
	mockBackupRepo.On("FindStandbyByDeviceID", mock.Anything, deviceID).Return(standbyBackup, nil)

	// 创建服务
	service := &BackupService{
		backupRepo: mockBackupRepo,
		deviceRepo: mockDeviceRepo,
		config:     &model.DefaultBackupConfig,
	}

	// 执行测试
	result, err := service.GetDeviceBackups(context.Background(), deviceID, userID)

	// 验证结果
	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.NotNil(t, result.Latest)
	assert.NotNil(t, result.Standby)
	assert.Equal(t, "bkp_latest", result.Latest.BackupID)
	assert.Equal(t, "bkp_standby", result.Standby.BackupID)
	assert.Equal(t, int64(1024*1024*100), result.Latest.Size)

	// 验证模拟调用
	mockDeviceRepo.AssertExpectations(t)
	mockBackupRepo.AssertExpectations(t)
}

// TestHandleBackupCompleted 测试处理备份完成事件
func TestHandleBackupCompleted(t *testing.T) {
	backupID := "bkp_test_001"

	mockBackupRepo := NewMockBackupRepository()

	// 模拟备份记录
	backup := &model.Backup{
		BackupID: backupID,
		Status:   model.BackupStatusCreating,
	}
	mockBackupRepo.On("FindByBackupID", mock.Anything, backupID).Return(backup, nil)
	mockBackupRepo.On("UpdateStatusAndInfo", mock.Anything, backupID, model.BackupStatusCompleted, int64(1024), "checksum123").Return(nil)

	// 创建服务
	service := &BackupService{
		backupRepo: mockBackupRepo,
		config:     &model.DefaultBackupConfig,
	}

	// 执行测试
	err := service.HandleBackupCompleted(context.Background(), backupID, 1024, "checksum123")

	// 验证结果
	assert.NoError(t, err)

	// 验证模拟调用
	mockBackupRepo.AssertExpectations(t)
}
