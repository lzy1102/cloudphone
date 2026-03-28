// Package service 业务逻辑层
package service

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/pkg/agent"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"github.com/cloudphone/api-gateway/pkg/storage"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// BackupRepository 备份仓储接口
type BackupRepository interface {
	Create(ctx context.Context, backup *model.Backup) error
	FindByIDAndUserID(ctx context.Context, id, userID primitive.ObjectID) (*model.Backup, error)
	FindByDeviceIDAndType(ctx context.Context, deviceID primitive.ObjectID, backupType string) (*model.Backup, error)
	FindLatestByDeviceID(ctx context.Context, deviceID primitive.ObjectID) (*model.Backup, error)
	FindStandbyByDeviceID(ctx context.Context, deviceID primitive.ObjectID) (*model.Backup, error)
	DeleteByDeviceIDAndType(ctx context.Context, deviceID primitive.ObjectID, backupType string) error
	DeleteByDeviceID(ctx context.Context, deviceID primitive.ObjectID) error
	UpdateTypeAndStoragePath(ctx context.Context, id primitive.ObjectID, backupType, storagePath string) error
	UpdateStatus(ctx context.Context, id primitive.ObjectID, status string) error
	FindByBackupID(ctx context.Context, backupID string) (*model.Backup, error)
	UpdateStatusAndInfo(ctx context.Context, backupID string, status string, size int64, checksum string) error
	FindByDeviceID(ctx context.Context, deviceID primitive.ObjectID) ([]*model.Backup, error)
	List(ctx context.Context, filter primitive.M, page, pageSize int64) ([]*model.Backup, int64, error)
	GetTotalSizeByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error)
	CountActiveByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error)
	Delete(ctx context.Context, id primitive.ObjectID) error
}

// DeviceRepository 设备仓储接口
type DeviceRepository interface {
	FindByIDAndUserID(ctx context.Context, id, userID primitive.ObjectID) (*model.Device, error)
	Update(ctx context.Context, device *model.Device) error
	Create(ctx context.Context, device *model.Device) error
}

// UserRepository 用户仓储接口（用于配额检查）
type UserRepository interface {
	FindByID(ctx context.Context, id primitive.ObjectID) (*model.User, error)
	IncrementStorageUsage(ctx context.Context, userID primitive.ObjectID, sizeGB float64) error
	DecrementStorageUsage(ctx context.Context, userID primitive.ObjectID, sizeGB float64) error
}

// RecycleRepository 回收站仓储接口
type RecycleRepository interface {
	Create(ctx context.Context, item *model.RecycleItem) error
	FindByIDAndUserID(ctx context.Context, id, userID primitive.ObjectID) (*model.RecycleItem, error)
	FindByUserID(ctx context.Context, userID primitive.ObjectID) ([]*model.RecycleItem, error)
	FindOldestByUserID(ctx context.Context, userID primitive.ObjectID) (*model.RecycleItem, error)
	FindExpired(ctx context.Context) ([]*model.RecycleItem, error)
	DeleteByID(ctx context.Context, id primitive.ObjectID) error
	CountByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error)
}

// MessageQueue 消息队列接口
type MessageQueue interface {
	Publish(ctx context.Context, subject string, data interface{}) error
}

// AgentClient Agent 客户端接口
type AgentClient interface {
	CreateBackup(ctx context.Context, agentID string, req *agent.BackupCreateRequest) (*agent.BackupCreateResponse, error)
	RestoreBackup(ctx context.Context, agentID string, req *agent.BackupRestoreRequest) (*agent.BackupRestoreResponse, error)
}

// BackupService 备份服务
type BackupService struct {
	backupRepo  BackupRepository
	deviceRepo  DeviceRepository
	userRepo    UserRepository
	recycleRepo RecycleRepository
	mq          MessageQueue
	storage     storage.Storage
	config      *model.BackupConfig
	agentClient AgentClient
}

// NewBackupService 创建备份服务
func NewBackupService(
	backupRepo BackupRepository,
	deviceRepo DeviceRepository,
	userRepo UserRepository,
	recycleRepo RecycleRepository,
	mqClient MessageQueue,
	minioStorage storage.Storage,
) *BackupService {
	return &BackupService{
		backupRepo:  backupRepo,
		deviceRepo:  deviceRepo,
		userRepo:    userRepo,
		recycleRepo: recycleRepo,
		mq:          mqClient,
		storage:     minioStorage,
		config:      &model.DefaultBackupConfig,
	}
}

// NewBackupServiceSimple 创建备份服务（简化版本，用于向后兼容）
func NewBackupServiceSimple(
	backupRepo BackupRepository,
	deviceRepo DeviceRepository,
) *BackupService {
	return &BackupService{
		backupRepo:  backupRepo,
		deviceRepo:  deviceRepo,
		userRepo:    nil,
		recycleRepo: nil,
		mq:          nil,
		storage:     nil,
		config:      &model.DefaultBackupConfig,
	}
}

// SetUserRepository 设置用户仓储
func (s *BackupService) SetUserRepository(userRepo UserRepository) {
	s.userRepo = userRepo
}

// SetBucketName 设置存储桶名称
func (s *BackupService) SetBucketName(bucketName string) {
	s.config.BackupBucketName = bucketName
}

// SetStorage 设置存储服务
func (s *BackupService) SetStorage(stg storage.Storage) {
	s.storage = stg
}

// SetMessageQueue 设置消息队列
func (s *BackupService) SetMessageQueue(mq MessageQueue) {
	s.mq = mq
}

// SetAgentClient 设置 Agent 客户端
func (s *BackupService) SetAgentClient(client AgentClient) {
	s.agentClient = client
}

// CreateBackupRequest 创建备份请求
type CreateBackupRequest struct {
	DeviceID    primitive.ObjectID `json:"device_id" binding:"required"`
	Name        string             `json:"name" binding:"required"`
	Description string             `json:"description"`
}

// BackupInfoResponse 备份信息响应
type BackupInfoResponse struct {
	Latest  *BackupDetail `json:"latest"`
	Standby *BackupDetail `json:"standby"`
}

// BackupDetail 备份详情
type BackupDetail struct {
	BackupID    string    `json:"backup_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Size        int64     `json:"size"`
	Status      string    `json:"status"`
	Checksum    string    `json:"checksum"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// CreateBackup 创建备份（latest/standby 策略）
func (s *BackupService) CreateBackup(ctx context.Context, userID primitive.ObjectID, req *CreateBackupRequest) (*model.Backup, error) {
	// 1. 验证设备
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, req.DeviceID, userID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}

	// 2. 检查是否有正在进行的备份任务
	existingBackup, _ := s.backupRepo.FindLatestByDeviceID(ctx, req.DeviceID)
	if existingBackup != nil && existingBackup.Status == model.BackupStatusCreating {
		return nil, apperrors.ErrBackupInProgress
	}

	// 3. 【配额检查】检查存储配额和备份数量限制
	if s.userRepo != nil {
		user, err := s.userRepo.FindByID(ctx, userID)
		if err != nil {
			return nil, err
		}

		// 检查备份数量限制
		backupCount, err := s.backupRepo.CountActiveByUserID(ctx, userID)
		if err != nil {
			return nil, err
		}
		if backupCount >= int64(user.Quota.MaxBackups) {
			return nil, apperrors.ErrBackupLimitReached
		}

		// 检查存储空间配额
		usedBytes, err := s.backupRepo.GetTotalSizeByUserID(ctx, userID)
		if err != nil {
			return nil, err
		}
		usedGB := usedBytes / (1024 * 1024 * 1024)
		if usedGB >= int64(user.Quota.MaxStorageGB) {
			return nil, apperrors.ErrStorageFull.WithMessage("存储空间不足，请删除旧备份或购买更多空间")
		}
	}

	// 3. 构建存储路径
	basePath := fmt.Sprintf("%s/%s", userID.Hex(), req.DeviceID.Hex())
	latestPath := fmt.Sprintf("%s/latest.tar.gz", basePath)
	standbyPath := fmt.Sprintf("%s/standby.tar.gz", basePath)

	// 4. 如果存在 latest，将其移动到 standby
	if s.storage != nil && s.storage.ObjectExists(ctx, s.config.BackupBucketName, latestPath) {
		// 删除旧的 standby（如果存在）
		if s.storage.ObjectExists(ctx, s.config.BackupBucketName, standbyPath) {
			s.storage.DeleteObject(ctx, s.config.BackupBucketName, standbyPath)

			// 删除数据库中的 standby 记录
			s.backupRepo.DeleteByDeviceIDAndType(ctx, req.DeviceID, model.BackupTypeStandby)
		}

		// 将 latest 复制到 standby
		if err := s.storage.CopyObject(ctx, s.config.BackupBucketName, latestPath, standbyPath); err != nil {
			return nil, apperrors.ErrBackupFailed.WithError(err)
		}

		// 更新数据库：将 latest 记录改为 standby
		if existingBackup != nil {
			existingBackup.Type = model.BackupTypeStandby
			existingBackup.StoragePath = standbyPath
			s.backupRepo.UpdateTypeAndStoragePath(ctx, existingBackup.ID, model.BackupTypeStandby, standbyPath)
		}
	} else if existingBackup != nil {
		// 没有存储但数据库有记录，将 latest 记录改为 standby
		existingBackup.Type = model.BackupTypeStandby
		existingBackup.StoragePath = standbyPath
		s.backupRepo.UpdateTypeAndStoragePath(ctx, existingBackup.ID, model.BackupTypeStandby, standbyPath)
	}

	// 5. 生成备份ID
	backupID := generateBackupID()

	// 6. 创建新的备份记录
	backup := &model.Backup{
		BackupID:    backupID,
		UserID:      userID,
		DeviceID:    req.DeviceID,
		DeviceName:  device.Name,
		Name:        req.Name,
		Description: req.Description,
		Type:        model.BackupTypeLatest,
		Status:      model.BackupStatusCreating,
		StoragePath: latestPath,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	if err := s.backupRepo.Create(ctx, backup); err != nil {
		return nil, err
	}

	// 7. 生成预签名上传 URL
	uploadURL, err := s.storage.GetPresignedUploadURL(ctx, s.config.BackupBucketName, latestPath, time.Hour)
	if err != nil {
		return nil, apperrors.ErrInternal.WithError(err)
	}

	// 8. 发送备份命令到 Agent
	if s.agentClient != nil {
		_, err = s.agentClient.CreateBackup(ctx, device.AgentID, &agent.BackupCreateRequest{
			DeviceID:      device.DeviceID,
			BackupID:      backup.BackupID,
			UploadURL:     uploadURL,
			UploadHeaders: map[string]string{"Content-Type": "application/octet-stream"},
			Timeout:       600,
		})
		if err != nil {
			// 记录错误但不失败，Agent 会重试
			fmt.Printf("Failed to send backup command to agent: %v\n", err)
		}
	} else if s.mq != nil {
		// 兼容旧的消息队列方式（不推荐）
		s.mq.Publish(ctx, "backup.task.create", map[string]interface{}{
			"backup_id":    backup.BackupID,
			"device_id":    device.DeviceID,
			"agent_id":     device.AgentID,
			"storage_path": latestPath,
			"bucket":       s.config.BackupBucketName,
		})
	}

	return backup, nil
}

// RestoreBackup 恢复备份
// targetAgentID 可选，用于设备迁移到指定 Agent 节点
func (s *BackupService) RestoreBackup(ctx context.Context, userID, deviceID primitive.ObjectID, backupType string, targetAgentID string) error {
	// 1. 验证设备
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, deviceID, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

	// 2. 查找备份
	backup, err := s.backupRepo.FindByDeviceIDAndType(ctx, deviceID, backupType)
	if err != nil {
		return apperrors.ErrBackupNotFound
	}

	// 3. 验证备份文件存在
	if !s.storage.ObjectExists(ctx, s.config.BackupBucketName, backup.StoragePath) {
		return apperrors.ErrBackupFileNotFound
	}

	// 4. 确定目标 Agent (用于设备迁移)
	agentID := device.AgentID
	if targetAgentID != "" {
		// 使用目标 Agent 进行迁移
		agentID = targetAgentID
	}

	// 5. 更新备份状态
	s.backupRepo.UpdateStatus(ctx, backup.ID, model.BackupStatusRestoring)

	// 6. 生成预签名下载 URL
	downloadURL, err := s.storage.GetPresignedURL(ctx, s.config.BackupBucketName, backup.StoragePath, time.Hour)
	if err != nil {
		return apperrors.ErrInternal.WithError(err)
	}

	// 7. 发送恢复命令到 Agent
	if s.agentClient != nil {
		_, err = s.agentClient.RestoreBackup(ctx, agentID, &agent.BackupRestoreRequest{
			DeviceID:        device.DeviceID,
			BackupID:        backup.BackupID,
			DownloadURL:     downloadURL,
			DownloadHeaders: map[string]string{"Accept": "application/octet-stream"},
			Timeout:         600,
		})
		if err != nil {
			// 记录错误但不失败，Agent 会重试
			fmt.Printf("Failed to send restore command to agent: %v\n", err)
		}

		// 8. 如果指定了目标 Agent，更新设备的 AgentID (迁移)
		if targetAgentID != "" && targetAgentID != device.AgentID {
			device.AgentID = targetAgentID
			device.UpdatedAt = time.Now()
			s.deviceRepo.Update(ctx, device)
		}
	} else if s.mq != nil {
		// 兼容旧的消息队列方式（不推荐）
		s.mq.Publish(ctx, "backup.task.restore", map[string]interface{}{
			"backup_id":       backup.BackupID,
			"device_id":       device.DeviceID,
			"agent_id":        agentID,
			"target_agent_id": targetAgentID,
			"storage_path":    backup.StoragePath,
			"bucket":          s.config.BackupBucketName,
			"download_url":    downloadURL,
		})
	}

	return nil
}

// GetDeviceBackups 获取设备备份信息（latest/standby）
func (s *BackupService) GetDeviceBackups(ctx context.Context, deviceID, userID primitive.ObjectID) (*BackupInfoResponse, error) {
	// 验证设备
	_, err := s.deviceRepo.FindByIDAndUserID(ctx, deviceID, userID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}

	response := &BackupInfoResponse{}

	// 获取最新备份
	latest, err := s.backupRepo.FindLatestByDeviceID(ctx, deviceID)
	if err == nil && latest != nil {
		response.Latest = &BackupDetail{
			BackupID:    latest.BackupID,
			Name:        latest.Name,
			Description: latest.Description,
			Size:        latest.Size,
			Status:      latest.Status,
			Checksum:    latest.Checksum,
			CreatedAt:   latest.CreatedAt,
			UpdatedAt:   latest.UpdatedAt,
		}
	}

	// 获取备用备份
	standby, err := s.backupRepo.FindStandbyByDeviceID(ctx, deviceID)
	if err == nil && standby != nil {
		response.Standby = &BackupDetail{
			BackupID:    standby.BackupID,
			Name:        standby.Name,
			Description: standby.Description,
			Size:        standby.Size,
			Status:      standby.Status,
			Checksum:    standby.Checksum,
			CreatedAt:   standby.CreatedAt,
			UpdatedAt:   standby.UpdatedAt,
		}
	}

	return response, nil
}

// DownloadBackup 获取下载链接
func (s *BackupService) DownloadBackup(ctx context.Context, userID, backupID primitive.ObjectID) (string, error) {
	backup, err := s.backupRepo.FindByIDAndUserID(ctx, backupID, userID)
	if err != nil {
		return "", apperrors.ErrBackupNotFound
	}

	if backup.Status != model.BackupStatusCompleted {
		return "", apperrors.ErrBackupNotCompleted
	}

	// 生成预签名 URL（1小时有效）
	url, err := s.storage.GetPresignedURL(ctx, s.config.BackupBucketName, backup.StoragePath, time.Hour)
	if err != nil {
		return "", apperrors.ErrInternal.WithError(err)
	}

	return url, nil
}

// VerifyBackup 验证备份
func (s *BackupService) VerifyBackup(ctx context.Context, userID, backupID primitive.ObjectID) (bool, error) {
	backup, err := s.backupRepo.FindByIDAndUserID(ctx, backupID, userID)
	if err != nil {
		return false, apperrors.ErrBackupNotFound
	}

	// 检查文件是否存在
	if !s.storage.ObjectExists(ctx, s.config.BackupBucketName, backup.StoragePath) {
		return false, nil
	}

	// 获取文件信息验证大小
	info, err := s.storage.GetObjectInfo(ctx, s.config.BackupBucketName, backup.StoragePath)
	if err != nil {
		return false, nil
	}

	// 验证大小是否匹配
	return info.Size == backup.Size, nil
}

// HandleBackupCompleted 处理备份完成事件
func (s *BackupService) HandleBackupCompleted(ctx context.Context, backupID string, size int64, checksum string) error {
	backup, err := s.backupRepo.FindByBackupID(ctx, backupID)
	if err != nil {
		return err
	}

	// 更新备份状态
	err = s.backupRepo.UpdateStatusAndInfo(ctx, backupID, model.BackupStatusCompleted, size, checksum)
	if err != nil {
		return err
	}

	// 更新用户存储使用量
	if s.userRepo != nil && size > 0 {
		sizeGB := float64(size) / (1024 * 1024 * 1024)
		err = s.userRepo.IncrementStorageUsage(ctx, backup.UserID, sizeGB)
		if err != nil {
			log.Printf("WARN: failed to update storage usage for user %s: %v", backup.UserID.Hex(), err)
		}
	}

	return nil
}

// HandleBackupFailed 处理备份失败事件
func (s *BackupService) HandleBackupFailed(ctx context.Context, backupID string, errMsg string) error {
	return s.backupRepo.UpdateStatusAndInfo(ctx, backupID, model.BackupStatusFailed, 0, "")
}

// DeleteBackup 删除单个备份（释放存储配额）
func (s *BackupService) DeleteBackup(ctx context.Context, backupID string, userID primitive.ObjectID) error {
	backup, err := s.backupRepo.FindByBackupID(ctx, backupID)
	if err != nil {
		return apperrors.ErrBackupNotFound
	}

	// 验证所有权
	if backup.UserID != userID {
		return apperrors.ErrForbidden
	}

	// 删除存储文件
	if s.storage != nil && backup.StoragePath != "" {
		if err := s.storage.DeleteObject(ctx, s.config.BackupBucketName, backup.StoragePath); err != nil {
			log.Printf("WARN: failed to delete backup file %s: %v", backup.StoragePath, err)
		}
	}

	// 释放存储空间配额
	if s.userRepo != nil && backup.Size > 0 {
		sizeGB := float64(backup.Size) / (1024 * 1024 * 1024)
		if err := s.userRepo.DecrementStorageUsage(ctx, userID, sizeGB); err != nil {
			log.Printf("WARN: failed to release storage quota for user %s: %v", userID.Hex(), err)
		}
	}

	// 删除备份记录
	return s.backupRepo.Delete(ctx, backup.ID)
}

// DeleteBackupsByDevice 删除设备的所有备份
func (s *BackupService) DeleteBackupsByDevice(ctx context.Context, userID, deviceID primitive.ObjectID) error {
	// 获取设备的所有备份以释放配额
	backups, err := s.backupRepo.FindByDeviceID(ctx, deviceID)
	if err != nil {
		return err
	}

	basePath := fmt.Sprintf("%s/%s", userID.Hex(), deviceID.Hex())

	// 删除 MinIO 中的所有备份文件
	if s.storage != nil {
		objects, err := s.storage.ListObjects(ctx, s.config.BackupBucketName, basePath)
		if err == nil {
			for _, obj := range objects {
				s.storage.DeleteObject(ctx, s.config.BackupBucketName, obj.Key)
			}
		}
	}

	// 释放存储配额
	if s.userRepo != nil {
		var totalSizeGB float64
		for _, backup := range backups {
			if backup.Size > 0 {
				totalSizeGB += float64(backup.Size) / (1024 * 1024 * 1024)
			}
		}
		if totalSizeGB > 0 {
			if err := s.userRepo.DecrementStorageUsage(ctx, userID, totalSizeGB); err != nil {
				log.Printf("WARN: failed to release storage quota for user %s: %v", userID.Hex(), err)
			}
		}
	}

	// 删除数据库记录
	return s.backupRepo.DeleteByDeviceID(ctx, deviceID)
}

// ListBackupsRequest 列出备份请求
type ListBackupsRequest struct {
	Page     int64  `form:"page" binding:"min=1"`
	PageSize int64  `form:"page_size" binding:"min=1,max=100"`
	DeviceID string `form:"device_id"`
	Status   string `form:"status"`
}

// List 列出备份
func (s *BackupService) List(ctx context.Context, userID primitive.ObjectID, req *ListBackupsRequest) ([]*model.Backup, int64, error) {
	filter := bson.M{"user_id": userID}

	if req.DeviceID != "" {
		if deviceID, err := primitive.ObjectIDFromHex(req.DeviceID); err == nil {
			filter["device_id"] = deviceID
		}
	}
	if req.Status != "" {
		filter["status"] = req.Status
	}

	return s.backupRepo.List(ctx, filter, req.Page, req.PageSize)
}

// generateBackupID 生成备份ID
func generateBackupID() string {
	return fmt.Sprintf("bkp_%d", time.Now().UnixNano())
}
