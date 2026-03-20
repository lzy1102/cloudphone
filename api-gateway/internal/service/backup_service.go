// Package service 业务逻辑层
package service

import (
	"context"
	"fmt"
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
}

// DeviceRepository 设备仓储接口
type DeviceRepository interface {
	FindByIDAndUserID(ctx context.Context, id, userID primitive.ObjectID) (*model.Device, error)
	Update(ctx context.Context, device *model.Device) error
	Create(ctx context.Context, device *model.Device) error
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
	recycleRepo RecycleRepository,
	mqClient MessageQueue,
	minioStorage storage.Storage,
) *BackupService {
	return &BackupService{
		backupRepo:  backupRepo,
		deviceRepo:  deviceRepo,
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
		recycleRepo: nil,
		mq:          nil,
		storage:     nil,
		config:      &model.DefaultBackupConfig,
	}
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
func (s *BackupService) RestoreBackup(ctx context.Context, userID, deviceID primitive.ObjectID, backupType string) error {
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

	// 4. 更新备份状态
	s.backupRepo.UpdateStatus(ctx, backup.ID, model.BackupStatusRestoring)

	// 5. 生成预签名下载 URL
	downloadURL, err := s.storage.GetPresignedURL(ctx, s.config.BackupBucketName, backup.StoragePath, time.Hour)
	if err != nil {
		return apperrors.ErrInternal.WithError(err)
	}

	// 6. 发送恢复命令到 Agent
	if s.agentClient != nil {
		_, err = s.agentClient.RestoreBackup(ctx, device.AgentID, &agent.BackupRestoreRequest{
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
	} else if s.mq != nil {
		// 兼容旧的消息队列方式（不推荐）
		s.mq.Publish(ctx, "backup.task.restore", map[string]interface{}{
			"backup_id":    backup.BackupID,
			"device_id":    device.DeviceID,
			"agent_id":     device.AgentID,
			"storage_path": backup.StoragePath,
			"bucket":       s.config.BackupBucketName,
			"download_url": downloadURL,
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
	_, err := s.backupRepo.FindByBackupID(ctx, backupID)
	if err != nil {
		return err
	}

	return s.backupRepo.UpdateStatusAndInfo(ctx, backupID, model.BackupStatusCompleted, size, checksum)
}

// HandleBackupFailed 处理备份失败事件
func (s *BackupService) HandleBackupFailed(ctx context.Context, backupID string, errMsg string) error {
	return s.backupRepo.UpdateStatusAndInfo(ctx, backupID, model.BackupStatusFailed, 0, "")
}

// DeleteBackupsByDevice 删除设备的所有备份
func (s *BackupService) DeleteBackupsByDevice(ctx context.Context, userID, deviceID primitive.ObjectID) error {
	basePath := fmt.Sprintf("%s/%s", userID.Hex(), deviceID.Hex())

	// 删除 MinIO 中的所有备份文件
	objects, err := s.storage.ListObjects(ctx, s.config.BackupBucketName, basePath)
	if err == nil {
		for _, obj := range objects {
			s.storage.DeleteObject(ctx, s.config.BackupBucketName, obj.Key)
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
