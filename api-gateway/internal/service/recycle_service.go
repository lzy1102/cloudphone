// Package service 业务逻辑层
package service

import (
	"context"
	"fmt"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"github.com/cloudphone/api-gateway/pkg/storage"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// RecycleService 回收站服务
type RecycleService struct {
	recycleRepo RecycleRepository
	deviceRepo  DeviceRepository
	backupRepo  BackupRepository
	storage     storage.Storage
	config      *model.BackupConfig
}

// NewRecycleService 创建回收站服务
func NewRecycleService(
	recycleRepo RecycleRepository,
	deviceRepo DeviceRepository,
	backupRepo BackupRepository,
	minioStorage storage.Storage,
) *RecycleService {
	return &RecycleService{
		recycleRepo: recycleRepo,
		deviceRepo:  deviceRepo,
		backupRepo:  backupRepo,
		storage:     minioStorage,
		config:      &model.DefaultBackupConfig,
	}
}

// RecycleItemListResponse 回收站列表响应
type RecycleItemListResponse struct {
	Items []*RecycleItemDetail `json:"items"`
	Total int64                `json:"total"`
}

// RecycleItemDetail 回收站项详情
type RecycleItemDetail struct {
	ID          primitive.ObjectID `json:"id"`
	Name        string             `json:"name"`
	Type        string             `json:"type"`
	DeletedAt   time.Time          `json:"deleted_at"`
	ExpiresAt   time.Time          `json:"expires_at"`
	StorageSize int64              `json:"storage_size"`
}

// MoveDeviceToRecycle 将设备移入回收站
func (s *RecycleService) MoveDeviceToRecycle(ctx context.Context, userID, deviceID primitive.ObjectID) error {
	// 1. 获取设备完整数据
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, deviceID, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

	// 2. 收集所有关联的存储路径
	storagePaths := []string{
		fmt.Sprintf("%s/%s", userID.Hex(), deviceID.Hex()), // 备份路径
	}

	// 3. 获取关联的备份数据
	backups, _ := s.backupRepo.FindByDeviceID(ctx, deviceID)
	backupData := make([]bson.M, len(backups))
	var totalStorageSize int64 = 0
	for i, backup := range backups {
		backupData[i] = bson.M{
			"backup_id":    backup.BackupID,
			"name":         backup.Name,
			"storage_path": backup.StoragePath,
			"size":         backup.Size,
			"type":         backup.Type,
			"status":       backup.Status,
		}
		totalStorageSize += backup.Size
	}

	// 4. 创建回收站记录
	recycleItem := &model.RecycleItem{
		UserID:             userID,
		OriginalCollection: "devices",
		OriginalID:         deviceID,
		Data: bson.M{
			"device":       device.ToBSON(),
			"backups":      backupData,
			"storage_size": totalStorageSize,
		},
		StoragePaths: storagePaths,
		Name:         device.Name,
		Type:         model.RecycleTypeDevice,
		DeletedAt:    time.Now(),
		ExpiresAt:    time.Now().AddDate(0, 0, s.config.RecycleExpireDays),
	}

	if err := s.recycleRepo.Create(ctx, recycleItem); err != nil {
		return err
	}

	// 5. 标记设备为已删除
	device.Status = model.DeviceStatusDeleted
	if err := s.deviceRepo.Update(ctx, device); err != nil {
		return err
	}

	// 6. 检查回收站数量，执行滚动删除
	return s.enforceRecycleLimit(ctx, userID)
}

// enforceRecycleLimit 确保回收站数量不超过限制
func (s *RecycleService) enforceRecycleLimit(ctx context.Context, userID primitive.ObjectID) error {
	for {
		// 统计当前数量
		count, err := s.recycleRepo.CountByUserID(ctx, userID)
		if err != nil {
			return err
		}

		// 如果不超过限制，结束
		if count <= int64(s.config.MaxRecycleItemsPerUser) {
			break
		}

		// 找到最早的记录
		oldest, err := s.recycleRepo.FindOldestByUserID(ctx, userID)
		if err != nil {
			return err
		}

		// 删除存储桶中的数据
		if err := s.deleteStorageData(ctx, oldest.StoragePaths); err != nil {
			// 记录错误但继续
			fmt.Printf("Failed to delete storage data for recycle item %s: %v\n", oldest.ID.Hex(), err)
		}

		// 删除回收站记录
		if err := s.recycleRepo.DeleteByID(ctx, oldest.ID); err != nil {
			return err
		}
	}

	return nil
}

// deleteStorageData 删除存储数据
func (s *RecycleService) deleteStorageData(ctx context.Context, storagePaths []string) error {
	if s.storage == nil {
		return nil
	}

	for _, path := range storagePaths {
		// 列出该路径下的所有对象
		objects, err := s.storage.ListObjects(ctx, s.config.BackupBucketName, path)
		if err != nil {
			continue
		}

		for _, obj := range objects {
			if err := s.storage.DeleteObject(ctx, s.config.BackupBucketName, obj.Key); err != nil {
				fmt.Printf("Failed to delete object %s: %v\n", obj.Key, err)
			}
		}
	}

	return nil
}

// ListRecycleItems 列出回收站
func (s *RecycleService) ListRecycleItems(ctx context.Context, userID primitive.ObjectID) (*RecycleItemListResponse, error) {
	items, err := s.recycleRepo.FindByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	var details []*RecycleItemDetail
	for _, item := range items {
		// 计算存储大小
		var storageSize int64 = 0
		if size, ok := item.Data["storage_size"].(int64); ok {
			storageSize = size
		}

		details = append(details, &RecycleItemDetail{
			ID:          item.ID,
			Name:        item.Name,
			Type:        item.Type,
			DeletedAt:   item.DeletedAt,
			ExpiresAt:   item.ExpiresAt,
			StorageSize: storageSize,
		})
	}

	count, _ := s.recycleRepo.CountByUserID(ctx, userID)

	return &RecycleItemListResponse{
		Items: details,
		Total: count,
	}, nil
}

// RestoreFromRecycle 从回收站恢复
func (s *RecycleService) RestoreFromRecycle(ctx context.Context, userID, recycleID primitive.ObjectID) error {
	// 1. 获取回收站记录
	item, err := s.recycleRepo.FindByIDAndUserID(ctx, recycleID, userID)
	if err != nil {
		return apperrors.ErrRecycleItemNotFound
	}

	// 2. 恢复数据
	switch item.OriginalCollection {
	case "devices":
		if err := s.restoreDevice(ctx, item); err != nil {
			return apperrors.ErrRecycleRestoreFailed.WithError(err)
		}
	}

	// 3. 删除回收站记录
	return s.recycleRepo.DeleteByID(ctx, recycleID)
}

// restoreDevice 恢复设备
func (s *RecycleService) restoreDevice(ctx context.Context, item *model.RecycleItem) error {
	// 恢复设备
	deviceData, ok := item.Data["device"].(bson.M)
	if !ok {
		return fmt.Errorf("invalid device data in recycle item")
	}

	device := &model.Device{}
	bsonBytes, _ := bson.Marshal(deviceData)
	if err := bson.Unmarshal(bsonBytes, device); err != nil {
		return err
	}

	// 重置设备状态
	device.Status = model.DeviceStatusStopped
	device.ID = item.OriginalID // 恢复原始ID

	// 重新创建设备
	if err := s.deviceRepo.Create(ctx, device); err != nil {
		return err
	}

	// 恢复备份记录
	if backups, ok := item.Data["backups"].(bson.A); ok {
		for _, b := range backups {
			backupMap, ok := b.(bson.M)
			if !ok {
				continue
			}

			backup := &model.Backup{
				BackupID:    backupMap["backup_id"].(string),
				UserID:      item.UserID,
				DeviceID:    device.ID,
				Name:        backupMap["name"].(string),
				StoragePath: backupMap["storage_path"].(string),
				Size:        backupMap["size"].(int64),
				Type:        backupMap["type"].(string),
				Status:      backupMap["status"].(string),
				CreatedAt:   time.Now(),
				UpdatedAt:   time.Now(),
			}
			s.backupRepo.Create(ctx, backup)
		}
	}

	return nil
}

// DeleteFromRecycle 彻底删除
func (s *RecycleService) DeleteFromRecycle(ctx context.Context, userID, recycleID primitive.ObjectID) error {
	// 1. 获取回收站记录
	item, err := s.recycleRepo.FindByIDAndUserID(ctx, recycleID, userID)
	if err != nil {
		return apperrors.ErrRecycleItemNotFound
	}

	// 2. 删除存储桶中的数据
	if err := s.deleteStorageData(ctx, item.StoragePaths); err != nil {
		fmt.Printf("Warning: failed to delete storage data: %v\n", err)
	}

	// 3. 删除回收站记录
	return s.recycleRepo.DeleteByID(ctx, recycleID)
}

// ClearRecycleBin 清空回收站
func (s *RecycleService) ClearRecycleBin(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	// 1. 获取用户所有回收站记录
	items, err := s.recycleRepo.FindByUserID(ctx, userID)
	if err != nil {
		return 0, err
	}

	var deletedCount int64 = 0

	// 2. 逐个删除（包括存储数据）
	for _, item := range items {
		// 删除存储数据
		s.deleteStorageData(ctx, item.StoragePaths)

		// 删除记录
		if err := s.recycleRepo.DeleteByID(ctx, item.ID); err != nil {
			continue
		}
		deletedCount++
	}

	return deletedCount, nil
}

// CleanupExpired 清理过期的回收站数据（定时任务）
func (s *RecycleService) CleanupExpired(ctx context.Context) (int64, error) {
	// 查找过期的记录
	expired, err := s.recycleRepo.FindExpired(ctx)
	if err != nil {
		return 0, err
	}

	var deletedCount int64 = 0

	for _, item := range expired {
		// 删除存储桶中的数据
		s.deleteStorageData(ctx, item.StoragePaths)

		// 删除回收站记录
		if err := s.recycleRepo.DeleteByID(ctx, item.ID); err != nil {
			continue
		}
		deletedCount++
	}

	return deletedCount, nil
}

// GetRecycleItemStats 获取回收站统计
func (s *RecycleService) GetRecycleItemStats(ctx context.Context, userID primitive.ObjectID) (*RecycleStats, error) {
	items, err := s.recycleRepo.FindByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	var totalStorageSize int64 = 0
	typeCount := make(map[string]int)

	for _, item := range items {
		if size, ok := item.Data["storage_size"].(int64); ok {
			totalStorageSize += size
		}
		typeCount[item.Type]++
	}

	return &RecycleStats{
		TotalItems:       len(items),
		TotalStorageSize: totalStorageSize,
		TypeCount:        typeCount,
		MaxItems:         s.config.MaxRecycleItemsPerUser,
	}, nil
}

// RecycleStats 回收站统计
type RecycleStats struct {
	TotalItems       int            `json:"total_items"`
	TotalStorageSize int64          `json:"total_storage_size"`
	TypeCount        map[string]int `json:"type_count"`
	MaxItems         int            `json:"max_items"`
}
