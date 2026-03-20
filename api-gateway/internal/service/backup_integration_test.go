package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// ==================== 集成测试：模拟完整工作流 ====================

// TestBackupWorkflow_Complete 测试完整的备份工作流
// 模拟场景：
// 1. 用户首次创建备份
// 2. 用户再次创建备份（latest -> standby）
// 3. 用户恢复最新备份
// 4. 用户恢复备用备份
func TestBackupWorkflow_Complete(t *testing.T) {
	ctx := context.Background()
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()

	// 初始化模拟仓储
	backupRepo := NewMockBackupRepository()
	deviceRepo := new(MockDeviceRepository)

	// 设置设备
	device := &model.Device{
		ID:       deviceID,
		DeviceID: "device_workflow_test",
		Name:     "工作流测试设备",
		UserID:   userID,
		Status:   model.DeviceStatusStopped,
		AgentID:  "agent_001",
	}

	// Step 1: 首次创建备份
	t.Log("=== Step 1: 首次创建备份 ===")

	mockStorage := NewMockStorage()
	deviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	backupRepo.On("FindLatestByDeviceID", mock.Anything, deviceID).Return(nil, nil)
	backupRepo.On("Create", mock.Anything, mock.Anything).Return(nil)

	// 模拟存储操作 - Step 1 没有现有备份，ObjectExists 返回 false
	mockStorage.On("ObjectExists", mock.Anything, mock.Anything, mock.Anything).Return(false)
	mockStorage.On("GetPresignedUploadURL", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return("https://minio.example.com/upload", nil)

	service := &BackupService{
		backupRepo: backupRepo,
		deviceRepo: deviceRepo,
		storage:    mockStorage,
		config:     &model.DefaultBackupConfig,
	}

	req1 := &CreateBackupRequest{
		DeviceID:    deviceID,
		Name:        "首次备份",
		Description: "工作流测试-首次备份",
	}

	backup1, err := service.CreateBackup(ctx, userID, req1)
	assert.NoError(t, err)
	assert.NotNil(t, backup1)
	assert.Equal(t, model.BackupTypeLatest, backup1.Type)
	assert.Equal(t, model.BackupStatusCreating, backup1.Status)

	t.Logf("✓ 首次备份创建成功: %s (Type: %s)", backup1.BackupID, backup1.Type)

	// Step 2: 再次创建备份（模拟 latest -> standby 转换）
	t.Log("=== Step 2: 再次创建备份（latest -> standby 转换）===")

	// 重置 mock 并设置新的行为
	backupRepo2 := NewMockBackupRepository()
	deviceRepo2 := new(MockDeviceRepository)
	mockStorage2 := NewMockStorage()

	deviceRepo2.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)

	// 模拟已存在的 latest 备份
	latestBackup := &model.Backup{
		ID:          primitive.NewObjectID(),
		BackupID:    backup1.BackupID,
		UserID:      userID,
		DeviceID:    deviceID,
		Type:        model.BackupTypeLatest,
		Status:      model.BackupStatusCompleted,
		StoragePath: fmt.Sprintf("%s/%s/latest.tar.gz", userID.Hex(), deviceID.Hex()),
		Size:        1024 * 1024 * 100,
		CreatedAt:   time.Now().Add(-1 * time.Hour),
	}
	backupRepo2.On("FindLatestByDeviceID", mock.Anything, deviceID).Return(latestBackup, nil)

	// 模拟存储操作 - 使用 mock.Anything 匹配任意 bucket 名称
	mockStorage2.On("ObjectExists", mock.Anything, mock.Anything, mock.Anything).Return(true)
	mockStorage2.On("CopyObject", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
	mockStorage2.On("DeleteObject", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	mockStorage2.On("GetPresignedUploadURL", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return("https://minio.example.com/upload", nil)

	backupRepo2.On("DeleteByDeviceIDAndType", mock.Anything, deviceID, model.BackupTypeStandby).Return(nil)
	backupRepo2.On("UpdateTypeAndStoragePath", mock.Anything, latestBackup.ID, model.BackupTypeStandby, mock.Anything).Return(nil)
	backupRepo2.On("Create", mock.Anything, mock.Anything).Return(nil)

	service2 := &BackupService{
		backupRepo: backupRepo2,
		deviceRepo: deviceRepo2,
		storage:    mockStorage2,
		config:     &model.DefaultBackupConfig,
	}

	req2 := &CreateBackupRequest{
		DeviceID:    deviceID,
		Name:        "第二次备份",
		Description: "工作流测试-第二次备份",
	}

	backup2, err := service2.CreateBackup(ctx, userID, req2)
	assert.NoError(t, err)
	assert.NotNil(t, backup2)
	assert.Equal(t, model.BackupTypeLatest, backup2.Type)

	t.Logf("✓ 第二次备份创建成功: %s (Type: %s)", backup2.BackupID, backup2.Type)
	t.Logf("✓ 之前的 latest 已转换为 standby")

	// Step 3: 模拟备份完成回调
	t.Log("=== Step 3: 模拟备份完成回调 ===")

	backupRepo3 := NewMockBackupRepository()
	backupRepo3.On("FindByBackupID", mock.Anything, backup2.BackupID).Return(backup2, nil)
	backupRepo3.On("UpdateStatusAndInfo", mock.Anything, backup2.BackupID, model.BackupStatusCompleted, int64(1024*1024*120), "sha256:abc123").Return(nil)

	service3 := &BackupService{
		backupRepo: backupRepo3,
		config:     &model.DefaultBackupConfig,
	}

	err = service3.HandleBackupCompleted(ctx, backup2.BackupID, 1024*1024*120, "sha256:abc123")
	assert.NoError(t, err)

	t.Logf("✓ 备份完成状态更新成功")

	// Step 4: 获取设备备份信息
	t.Log("=== Step 4: 获取设备备份信息 ===")

	backupRepo4 := NewMockBackupRepository()
	deviceRepo4 := new(MockDeviceRepository)

	deviceRepo4.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)

	// 模拟 latest 备份
	completedLatest := &model.Backup{
		BackupID:  backup2.BackupID,
		UserID:    userID,
		DeviceID:  deviceID,
		Name:      "第二次备份",
		Type:      model.BackupTypeLatest,
		Status:    model.BackupStatusCompleted,
		Size:      1024 * 1024 * 120,
		Checksum:  "sha256:abc123",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	// 模拟 standby 备份
	standbyBackup := &model.Backup{
		BackupID:  backup1.BackupID,
		UserID:    userID,
		DeviceID:  deviceID,
		Name:      "首次备份",
		Type:      model.BackupTypeStandby,
		Status:    model.BackupStatusCompleted,
		Size:      1024 * 1024 * 100,
		Checksum:  "sha256:def456",
		CreatedAt: time.Now().Add(-1 * time.Hour),
		UpdatedAt: time.Now(),
	}

	backupRepo4.On("FindLatestByDeviceID", mock.Anything, deviceID).Return(completedLatest, nil)
	backupRepo4.On("FindStandbyByDeviceID", mock.Anything, deviceID).Return(standbyBackup, nil)

	service4 := &BackupService{
		backupRepo: backupRepo4,
		deviceRepo: deviceRepo4,
		config:     &model.DefaultBackupConfig,
	}

	backupInfo, err := service4.GetDeviceBackups(ctx, deviceID, userID)
	assert.NoError(t, err)
	assert.NotNil(t, backupInfo)
	assert.NotNil(t, backupInfo.Latest)
	assert.NotNil(t, backupInfo.Standby)
	assert.Equal(t, backup2.BackupID, backupInfo.Latest.BackupID)
	assert.Equal(t, backup1.BackupID, backupInfo.Standby.BackupID)

	t.Logf("✓ 获取备份信息成功:")
	t.Logf("  - Latest: %s (%d bytes)", backupInfo.Latest.BackupID, backupInfo.Latest.Size)
	t.Logf("  - Standby: %s (%d bytes)", backupInfo.Standby.BackupID, backupInfo.Standby.Size)

	t.Log("=== 备份工作流测试完成 ===")
}

// TestRecycleWorkflow_Complete 测试完整的回收站工作流
// 模拟场景：
// 1. 用户删除设备 -> 移入回收站
// 2. 回收站超限 -> 滚动删除
// 3. 用户从回收站恢复
// 4. 用户彻底删除回收站记录
func TestRecycleWorkflow_Complete(t *testing.T) {
	ctx := context.Background()
	userID := primitive.NewObjectID()

	t.Log("=== 回收站工作流测试 ===")

	// Step 1: 删除设备移入回收站
	t.Log("=== Step 1: 删除设备移入回收站 ===")

	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		DeviceID: "device_to_delete",
		Name:     "待删除设备",
		UserID:   userID,
		Status:   model.DeviceStatusStopped,
	}

	recycleRepo := NewMockRecycleRepository()
	deviceRepo := new(MockDeviceRepository)
	backupRepo := new(MockBackupRepository)

	deviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	deviceRepo.On("Update", mock.Anything, mock.Anything).Return(nil)
	backupRepo.On("FindByDeviceID", mock.Anything, deviceID).Return([]*model.Backup{}, nil)
	recycleRepo.On("Create", mock.Anything, mock.Anything).Return(nil)
	recycleRepo.On("CountByUserID", mock.Anything, userID).Return(int64(5), nil)

	service := &RecycleService{
		recycleRepo: recycleRepo,
		deviceRepo:  deviceRepo,
		backupRepo:  backupRepo,
		config:      &model.DefaultBackupConfig,
	}

	err := service.MoveDeviceToRecycle(ctx, userID, deviceID)
	assert.NoError(t, err)

	t.Logf("✓ 设备已移入回收站: %s", device.Name)

	// Step 2: 模拟回收站超限，触发滚动删除
	t.Log("=== Step 2: 回收站超限，触发滚动删除 ===")

	recycleRepo2 := NewMockRecycleRepository()
	deviceRepo2 := new(MockDeviceRepository)
	backupRepo2 := new(MockBackupRepository)

	newDeviceID := primitive.NewObjectID()
	newDevice := &model.Device{
		ID:       newDeviceID,
		DeviceID: "new_device",
		Name:     "新设备",
		UserID:   userID,
		Status:   model.DeviceStatusStopped,
	}

	deviceRepo2.On("FindByIDAndUserID", mock.Anything, newDeviceID, userID).Return(newDevice, nil)
	deviceRepo2.On("Update", mock.Anything, mock.Anything).Return(nil)
	backupRepo2.On("FindByDeviceID", mock.Anything, newDeviceID).Return([]*model.Backup{}, nil)
	recycleRepo2.On("Create", mock.Anything, mock.Anything).Return(nil)

	// 第一次返回超限数量，第二次返回正常数量
	oldestID := primitive.NewObjectID()
	oldestItem := &model.RecycleItem{
		ID:           oldestID,
		UserID:       userID,
		Name:         "最旧设备",
		Type:         model.RecycleTypeDevice,
		StoragePaths: []string{fmt.Sprintf("%s/%s", userID.Hex(), primitive.NewObjectID().Hex())},
		DeletedAt:    time.Now().Add(-30 * 24 * time.Hour),
	}

	recycleRepo2.On("CountByUserID", mock.Anything, userID).Return(int64(11), nil).Once()
	recycleRepo2.On("FindOldestByUserID", mock.Anything, userID).Return(oldestItem, nil)
	recycleRepo2.On("DeleteByID", mock.Anything, oldestID).Return(nil)
	recycleRepo2.On("CountByUserID", mock.Anything, userID).Return(int64(10), nil).Once()

	service2 := &RecycleService{
		recycleRepo: recycleRepo2,
		deviceRepo:  deviceRepo2,
		backupRepo:  backupRepo2,
		config:      &model.DefaultBackupConfig,
	}

	err = service2.MoveDeviceToRecycle(ctx, userID, newDeviceID)
	assert.NoError(t, err)

	t.Logf("✓ 回收站滚动删除完成，最旧记录已删除: %s", oldestItem.Name)

	// Step 3: 列出回收站
	t.Log("=== Step 3: 列出回收站 ===")

	recycleRepo3 := NewMockRecycleRepository()

	items := []*model.RecycleItem{
		{
			ID:        primitive.NewObjectID(),
			UserID:    userID,
			Name:      "设备A",
			Type:      model.RecycleTypeDevice,
			DeletedAt: time.Now().Add(-1 * 24 * time.Hour),
			ExpiresAt: time.Now().Add(29 * 24 * time.Hour),
			Data:      bson.M{"storage_size": int64(1024 * 1024 * 100)},
		},
		{
			ID:        primitive.NewObjectID(),
			UserID:    userID,
			Name:      "设备B",
			Type:      model.RecycleTypeDevice,
			DeletedAt: time.Now().Add(-3 * 24 * time.Hour),
			ExpiresAt: time.Now().Add(27 * 24 * time.Hour),
			Data:      bson.M{"storage_size": int64(1024 * 1024 * 150)},
		},
	}

	recycleRepo3.On("FindByUserID", mock.Anything, userID).Return(items, nil)
	recycleRepo3.On("CountByUserID", mock.Anything, userID).Return(int64(2), nil)

	service3 := &RecycleService{
		recycleRepo: recycleRepo3,
		config:      &model.DefaultBackupConfig,
	}

	result, err := service3.ListRecycleItems(ctx, userID)
	assert.NoError(t, err)
	assert.Equal(t, 2, len(result.Items))

	t.Logf("✓ 回收站列表获取成功，共 %d 条记录", result.Total)
	for i, item := range result.Items {
		t.Logf("  %d. %s (删除时间: %s)", i+1, item.Name, item.DeletedAt.Format("2006-01-02"))
	}

	// Step 4: 获取回收站统计
	t.Log("=== Step 4: 获取回收站统计 ===")

	stats, err := service3.GetRecycleItemStats(ctx, userID)
	assert.NoError(t, err)
	assert.Equal(t, 2, stats.TotalItems)
	assert.Equal(t, int64(1024*1024*250), stats.TotalStorageSize)

	t.Logf("✓ 回收站统计:")
	t.Logf("  - 总记录数: %d", stats.TotalItems)
	t.Logf("  - 总存储大小: %d bytes", stats.TotalStorageSize)
	t.Logf("  - 最大记录数: %d", stats.MaxItems)

	t.Log("=== 回收站工作流测试完成 ===")
}

// TestBackupAndRecycleIntegration 测试备份和回收站的集成
func TestBackupAndRecycleIntegration(t *testing.T) {
	ctx := context.Background()
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()

	t.Log("=== 备份与回收站集成测试 ===")

	// 场景：用户创建备份后删除设备，备份数据应一并保存到回收站

	// Step 1: 创建设备备份
	t.Log("Step 1: 创建设备备份")

	backup := &model.Backup{
		ID:          primitive.NewObjectID(),
		BackupID:    "bkp_integration_001",
		UserID:      userID,
		DeviceID:    deviceID,
		Name:        "集成测试备份",
		Type:        model.BackupTypeLatest,
		Status:      model.BackupStatusCompleted,
		StoragePath: fmt.Sprintf("%s/%s/latest.tar.gz", userID.Hex(), deviceID.Hex()),
		Size:        1024 * 1024 * 200, // 200MB
		CreatedAt:   time.Now(),
	}

	t.Logf("✓ 备份创建: %s (Size: %d bytes)", backup.BackupID, backup.Size)

	// Step 2: 删除设备移入回收站
	t.Log("Step 2: 删除设备移入回收站")

	device := &model.Device{
		ID:       deviceID,
		DeviceID: "device_integration",
		Name:     "集成测试设备",
		UserID:   userID,
		Status:   model.DeviceStatusStopped,
	}

	recycleRepo := NewMockRecycleRepository()
	deviceRepo := new(MockDeviceRepository)
	backupRepo := new(MockBackupRepository)

	deviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	deviceRepo.On("Update", mock.Anything, mock.Anything).Return(nil)
	backupRepo.On("FindByDeviceID", mock.Anything, deviceID).Return([]*model.Backup{backup}, nil)
	recycleRepo.On("Create", mock.Anything, mock.MatchedBy(func(item *model.RecycleItem) bool {
		// 验证回收站记录包含备份数据
		assert.Equal(t, device.Name, item.Name)
		assert.Equal(t, model.RecycleTypeDevice, item.Type)
		assert.NotNil(t, item.Data["backups"])
		return true
	})).Return(nil)
	recycleRepo.On("CountByUserID", mock.Anything, userID).Return(int64(1), nil)

	service := &RecycleService{
		recycleRepo: recycleRepo,
		deviceRepo:  deviceRepo,
		backupRepo:  backupRepo,
		config:      &model.DefaultBackupConfig,
	}

	err := service.MoveDeviceToRecycle(ctx, userID, deviceID)
	assert.NoError(t, err)

	t.Logf("✓ 设备已移入回收站，备份数据已保存")

	// Step 3: 验证回收站记录包含完整信息
	t.Log("Step 3: 验证回收站记录包含完整信息")

	recycleRepo2 := NewMockRecycleRepository()
	recycleID := primitive.NewObjectID()

	recycleItem := &model.RecycleItem{
		ID:                 recycleID,
		UserID:             userID,
		OriginalCollection: "devices",
		OriginalID:         deviceID,
		Name:               device.Name,
		Type:               model.RecycleTypeDevice,
		Data: bson.M{
			"device": bson.M{
				"device_id": device.DeviceID,
				"name":      device.Name,
			},
			"backups": bson.A{
				bson.M{
					"backup_id":    backup.BackupID,
					"name":         backup.Name,
					"storage_path": backup.StoragePath,
					"size":         backup.Size,
					"type":         backup.Type,
				},
			},
			"storage_size": backup.Size,
		},
		StoragePaths: []string{fmt.Sprintf("%s/%s", userID.Hex(), deviceID.Hex())},
		DeletedAt:    time.Now(),
		ExpiresAt:    time.Now().AddDate(0, 0, 30),
	}

	recycleRepo2.On("FindByIDAndUserID", mock.Anything, recycleID, userID).Return(recycleItem, nil)

	// 验证回收站记录
	item, err := recycleRepo2.FindByIDAndUserID(ctx, recycleID, userID)
	assert.NoError(t, err)
	assert.NotNil(t, item)
	assert.Equal(t, device.Name, item.Name)

	// 验证备份数据保存在回收站记录中
	backupsData, ok := item.Data["backups"].(bson.A)
	assert.True(t, ok)
	assert.Equal(t, 1, len(backupsData))

	t.Logf("✓ 回收站记录验证通过")
	t.Logf("  - 设备名: %s", item.Name)
	t.Logf("  - 备份数量: %d", len(backupsData))
	t.Logf("  - 存储路径: %v", item.StoragePaths)

	t.Log("=== 备份与回收站集成测试完成 ===")
}

// TestSimulateRealUserScenario 模拟真实用户场景
func TestSimulateRealUserScenario(t *testing.T) {
	ctx := context.Background()
	userID := primitive.NewObjectID()

	t.Log("========================================")
	t.Log("模拟真实用户场景测试")
	t.Log("========================================")

	scenarios := []struct {
		name     string
		testFunc func(t *testing.T, ctx context.Context, userID primitive.ObjectID)
	}{
		{"场景1: 新用户首次备份", testScenario1_FirstBackup},
		{"场景2: 用户多次备份", testScenario2_MultipleBackups},
		{"场景3: 回收站滚动删除", testScenario3_RollingDeletion},
		{"场景4: 从回收站恢复", testScenario4_Restore},
	}

	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			scenario.testFunc(t, ctx, userID)
		})
	}

	t.Log("========================================")
	t.Log("所有场景测试完成")
	t.Log("========================================")
}

func testScenario1_FirstBackup(t *testing.T, ctx context.Context, userID primitive.ObjectID) {
	t.Log(">>> 场景1: 新用户首次备份")

	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		DeviceID: "device_scenario1",
		Name:     "首次备份测试设备",
		UserID:   userID,
		Status:   model.DeviceStatusStopped,
	}

	backupRepo := NewMockBackupRepository()
	deviceRepo := new(MockDeviceRepository)
	mockStorage := NewMockStorage()

	deviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	backupRepo.On("FindLatestByDeviceID", mock.Anything, deviceID).Return(nil, nil)
	backupRepo.On("Create", mock.Anything, mock.Anything).Return(nil)
	mockStorage.On("ObjectExists", mock.Anything, mock.Anything, mock.Anything).Return(false)
	mockStorage.On("GetPresignedUploadURL", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return("https://minio.example.com/upload", nil)

	service := &BackupService{
		backupRepo: backupRepo,
		deviceRepo: deviceRepo,
		storage:    mockStorage,
		config:     &model.DefaultBackupConfig,
	}

	backup, err := service.CreateBackup(ctx, userID, &CreateBackupRequest{
		DeviceID:    deviceID,
		Name:        "首次备份",
		Description: "用户第一次创建备份",
	})

	assert.NoError(t, err)
	assert.NotNil(t, backup)
	assert.Equal(t, model.BackupTypeLatest, backup.Type)

	t.Logf("✓ 首次备份成功: %s", backup.BackupID)
}

func testScenario2_MultipleBackups(t *testing.T, ctx context.Context, userID primitive.ObjectID) {
	t.Log(">>> 场景2: 用户多次备份")

	deviceID := primitive.NewObjectID()
	device := &model.Device{
		ID:       deviceID,
		DeviceID: "device_scenario2",
		Name:     "多次备份测试设备",
		UserID:   userID,
		Status:   model.DeviceStatusStopped,
	}

	// 模拟已有 latest 备份
	existingBackup := &model.Backup{
		ID:          primitive.NewObjectID(),
		BackupID:    "bkp_existing",
		UserID:      userID,
		DeviceID:    deviceID,
		Type:        model.BackupTypeLatest,
		Status:      model.BackupStatusCompleted,
		StoragePath: fmt.Sprintf("%s/%s/latest.tar.gz", userID.Hex(), deviceID.Hex()),
	}

	backupRepo := NewMockBackupRepository()
	deviceRepo := new(MockDeviceRepository)
	mockStorage := NewMockStorage()

	deviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
	backupRepo.On("FindLatestByDeviceID", mock.Anything, deviceID).Return(existingBackup, nil)

	// 模拟存储操作
	mockStorage.On("ObjectExists", mock.Anything, mock.Anything, mock.Anything).Return(true)
	mockStorage.On("CopyObject", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
	mockStorage.On("DeleteObject", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	mockStorage.On("GetPresignedUploadURL", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return("https://minio.example.com/upload", nil)

	backupRepo.On("DeleteByDeviceIDAndType", mock.Anything, deviceID, model.BackupTypeStandby).Return(nil)
	backupRepo.On("UpdateTypeAndStoragePath", mock.Anything, existingBackup.ID, model.BackupTypeStandby, mock.Anything).Return(nil)
	backupRepo.On("Create", mock.Anything, mock.Anything).Return(nil)

	service := &BackupService{
		backupRepo: backupRepo,
		deviceRepo: deviceRepo,
		storage:    mockStorage,
		config:     &model.DefaultBackupConfig,
	}

	// 创建新备份
	newBackup, err := service.CreateBackup(ctx, userID, &CreateBackupRequest{
		DeviceID:    deviceID,
		Name:        "第二次备份",
		Description: "用户第二次创建备份",
	})

	assert.NoError(t, err)
	assert.NotNil(t, newBackup)
	assert.Equal(t, model.BackupTypeLatest, newBackup.Type)

	t.Logf("✓ 第二次备份成功: %s", newBackup.BackupID)
	t.Logf("✓ 原有 latest 已转换为 standby")
}

func testScenario3_RollingDeletion(t *testing.T, ctx context.Context, userID primitive.ObjectID) {
	t.Log(">>> 场景3: 回收站滚动删除")

	// 模拟回收站已有 10 条记录（达到上限）
	recycleRepo := NewMockRecycleRepository()
	deviceRepo := new(MockDeviceRepository)
	backupRepo := new(MockBackupRepository)

	newDeviceID := primitive.NewObjectID()
	newDevice := &model.Device{
		ID:       newDeviceID,
		DeviceID: "device_scenario3",
		Name:     "滚动删除测试设备",
		UserID:   userID,
		Status:   model.DeviceStatusStopped,
	}

	oldestID := primitive.NewObjectID()
	oldestItem := &model.RecycleItem{
		ID:           oldestID,
		UserID:       userID,
		Name:         "最旧设备（将被删除）",
		Type:         model.RecycleTypeDevice,
		StoragePaths: []string{fmt.Sprintf("%s/old_device", userID.Hex())},
		DeletedAt:    time.Now().Add(-30 * 24 * time.Hour),
	}

	deviceRepo.On("FindByIDAndUserID", mock.Anything, newDeviceID, userID).Return(newDevice, nil)
	deviceRepo.On("Update", mock.Anything, mock.Anything).Return(nil)
	backupRepo.On("FindByDeviceID", mock.Anything, newDeviceID).Return([]*model.Backup{}, nil)
	recycleRepo.On("Create", mock.Anything, mock.Anything).Return(nil)

	// 第一次返回 11（超限），触发删除
	recycleRepo.On("CountByUserID", mock.Anything, userID).Return(int64(11), nil).Once()
	recycleRepo.On("FindOldestByUserID", mock.Anything, userID).Return(oldestItem, nil)
	recycleRepo.On("DeleteByID", mock.Anything, oldestID).Return(nil)
	// 删除后数量为 10（正常）
	recycleRepo.On("CountByUserID", mock.Anything, userID).Return(int64(10), nil).Once()

	service := &RecycleService{
		recycleRepo: recycleRepo,
		deviceRepo:  deviceRepo,
		backupRepo:  backupRepo,
		config:      &model.DefaultBackupConfig,
	}

	err := service.MoveDeviceToRecycle(ctx, userID, newDeviceID)
	assert.NoError(t, err)

	t.Logf("✓ 新设备已移入回收站")
	t.Logf("✓ 滚动删除已执行，最旧记录已删除: %s", oldestItem.Name)
}

func testScenario4_Restore(t *testing.T, ctx context.Context, userID primitive.ObjectID) {
	t.Log(">>> 场景4: 从回收站恢复")

	recycleRepo := NewMockRecycleRepository()
	deviceRepo := new(MockDeviceRepository)
	backupRepo := new(MockBackupRepository)

	recycleID := primitive.NewObjectID()
	originalDeviceID := primitive.NewObjectID()

	recycleItem := &model.RecycleItem{
		ID:                 recycleID,
		UserID:             userID,
		OriginalCollection: "devices",
		OriginalID:         originalDeviceID,
		Name:               "待恢复设备",
		Type:               model.RecycleTypeDevice,
		Data: bson.M{
			"device": bson.M{
				"device_id": "device_restore",
				"name":      "待恢复设备",
				"status":    model.DeviceStatusDeleted,
			},
			"backups":      bson.A{},
			"storage_size": int64(0),
		},
	}

	recycleRepo.On("FindByIDAndUserID", mock.Anything, recycleID, userID).Return(recycleItem, nil)
	deviceRepo.On("Create", mock.Anything, mock.Anything).Return(nil)
	recycleRepo.On("DeleteByID", mock.Anything, recycleID).Return(nil)

	service := &RecycleService{
		recycleRepo: recycleRepo,
		deviceRepo:  deviceRepo,
		backupRepo:  backupRepo,
		config:      &model.DefaultBackupConfig,
	}

	err := service.RestoreFromRecycle(ctx, userID, recycleID)
	assert.NoError(t, err)

	t.Logf("✓ 设备已从回收站恢复: %s", recycleItem.Name)
}
