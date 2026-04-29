package service

import (
	"context"
	"fmt"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/repository"
	"github.com/cloudphone/api-gateway/pkg/agent"
	"github.com/cloudphone/api-gateway/pkg/storage"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.uber.org/zap"
)

// AppMarketService 应用市场服务
type AppMarketService struct {
	fileRepo   repository.FileLibraryRepository
	deviceRepo *repository.DeviceRepository
	agentMgr   *agent.Manager
	storage    storage.Storage
	bucketName string
}

// NewAppMarketService 创建应用市场服务
func NewAppMarketService(
	fileRepo repository.FileLibraryRepository,
	deviceRepo *repository.DeviceRepository,
	agentMgr *agent.Manager,
) *AppMarketService {
	return &AppMarketService{
		fileRepo:   fileRepo,
		deviceRepo: deviceRepo,
		agentMgr:   agentMgr,
	}
}

// SetStorage 设置存储
func (s *AppMarketService) SetStorage(st storage.Storage) {
	s.storage = st
}

// SetBucketName 设置存储桶名
func (s *AppMarketService) SetBucketName(name string) {
	s.bucketName = name
}

// InstallAppRequest 安装应用请求
type InstallAppRequest struct {
	DeviceID string `json:"device_id" binding:"required"`
}

// InstallApp 安装应用到设备（使用 MongoDB ObjectID）
func (s *AppMarketService) InstallApp(ctx context.Context, userID primitive.ObjectID, fileID primitive.ObjectID, deviceID primitive.ObjectID) (*agent.AppInstallResponse, error) {
	logger := zap.L()
	logger.Info("[AppMarketService] InstallApp called",
		zap.String("userID", userID.Hex()),
		zap.String("fileID", fileID.Hex()),
		zap.String("deviceID", deviceID.Hex()))

	// 1. 获取文件信息
	item, err := s.fileRepo.FindByID(ctx, fileID)
	if err != nil {
		logger.Error("[AppMarketService] InstallApp fileRepo.FindByID error",
			zap.String("fileID", fileID.Hex()),
			zap.Error(err))
		return nil, apperrors.ErrNotFound
	}
	if item.UserID != userID {
		logger.Warn("[AppMarketService] InstallApp permission denied",
			zap.String("fileUserID", item.UserID.Hex()),
			zap.String("requestUserID", userID.Hex()))
		return nil, apperrors.ErrForbidden
	}
	logger.Info("[AppMarketService] InstallApp file found",
		zap.String("fileID", fileID.Hex()),
		zap.String("fileName", item.FileName),
		zap.Int64("fileSize", item.FileSize))

	// 2. 获取设备信息
	device, err := s.deviceRepo.FindByID(ctx, deviceID)
	if err != nil {
		logger.Error("[AppMarketService] InstallApp deviceRepo.FindByID error",
			zap.String("deviceID", deviceID.Hex()),
			zap.Error(err))
		return nil, apperrors.ErrDeviceNotFound
	}
	if device.Status != "running" {
		logger.Warn("[AppMarketService] InstallApp device not running",
			zap.String("deviceID", deviceID.Hex()),
			zap.String("status", device.Status))
		return nil, apperrors.ErrDeviceNotRunning
	}
	logger.Info("[AppMarketService] InstallApp device found",
		zap.String("deviceID", deviceID.Hex()),
		zap.String("deviceDeviceID", device.DeviceID),
		zap.String("agentID", device.AgentID),
		zap.String("status", device.Status))

	return s.installToDevice(ctx, device, item)
}

// InstallAppByDeviceID 安装应用到设备（使用 device_id 字符串）
func (s *AppMarketService) InstallAppByDeviceID(ctx context.Context, userID primitive.ObjectID, fileID primitive.ObjectID, deviceIDStr string) (*agent.AppInstallResponse, error) {
	logger := zap.L()
	logger.Info("[AppMarketService] InstallAppByDeviceID called",
		zap.String("userID", userID.Hex()),
		zap.String("fileID", fileID.Hex()),
		zap.String("deviceIDStr", deviceIDStr))

	// 1. 获取文件信息
	item, err := s.fileRepo.FindByID(ctx, fileID)
	if err != nil {
		logger.Error("[AppMarketService] InstallAppByDeviceID fileRepo.FindByID error",
			zap.String("fileID", fileID.Hex()),
			zap.Error(err))
		return nil, apperrors.ErrNotFound
	}
	if item.UserID != userID {
		logger.Warn("[AppMarketService] InstallAppByDeviceID permission denied",
			zap.String("fileUserID", item.UserID.Hex()),
			zap.String("requestUserID", userID.Hex()))
		return nil, apperrors.ErrForbidden
	}
	logger.Info("[AppMarketService] InstallAppByDeviceID file found",
		zap.String("fileID", fileID.Hex()),
		zap.String("fileName", item.FileName),
		zap.Int64("fileSize", item.FileSize))

	// 2. 获取设备信息（通过 device_id 字符串）
	logger.Info("[AppMarketService] InstallAppByDeviceID finding device by device_id string",
		zap.String("deviceIDStr", deviceIDStr))
	device, err := s.deviceRepo.FindByDeviceIDAndUserID(ctx, deviceIDStr, userID)
	if err != nil {
		logger.Error("[AppMarketService] InstallAppByDeviceID deviceRepo.FindByDeviceIDAndUserID error",
			zap.String("deviceIDStr", deviceIDStr),
			zap.Error(err))
		return nil, apperrors.ErrDeviceNotFound
	}
	if device.Status != "running" {
		logger.Warn("[AppMarketService] InstallAppByDeviceID device not running",
			zap.String("deviceIDStr", deviceIDStr),
			zap.String("status", device.Status))
		return nil, apperrors.ErrDeviceNotRunning
	}
	logger.Info("[AppMarketService] InstallAppByDeviceID device found",
		zap.String("deviceIDStr", deviceIDStr),
		zap.String("dbDeviceID", device.DeviceID),
		zap.String("agentID", device.AgentID),
		zap.String("status", device.Status))

	return s.installToDevice(ctx, device, item)
}

// installToDevice 执行安装到指定设备
func (s *AppMarketService) installToDevice(ctx context.Context, device *model.Device, item *model.FileLibraryItem) (*agent.AppInstallResponse, error) {
	logger := zap.L()
	logger.Info("[AppMarketService] installToDevice called",
		zap.String("deviceID", device.DeviceID),
		zap.String("agentID", device.AgentID),
		zap.String("fileName", item.FileName))

	agentID := device.AgentID
	if agentID == "" {
		logger.Error("[AppMarketService] installToDevice device has no agent assigned",
			zap.String("deviceID", device.DeviceID))
		return nil, fmt.Errorf("device has no agent assigned")
	}

	// 生成下载 URL
	if s.storage == nil {
		logger.Error("[AppMarketService] installToDevice storage service not available")
		return nil, fmt.Errorf("storage service not available")
	}

	logger.Info("[AppMarketService] installToDevice generating presigned URL",
		zap.String("bucket", item.BucketName),
		zap.String("object", item.ObjectName))
	downloadURL, err := s.storage.GetPresignedURL(ctx, item.BucketName, item.ObjectName, time.Hour)
	if err != nil {
		logger.Error("[AppMarketService] installToDevice GetPresignedURL error",
			zap.String("bucket", item.BucketName),
			zap.String("object", item.ObjectName),
			zap.Error(err))
		return nil, fmt.Errorf("failed to generate download URL: %w", err)
	}
	logger.Info("[AppMarketService] installToDevice presigned URL generated",
		zap.String("downloadURL", downloadURL[:min(len(downloadURL), 100)]+"..."))

	// 发送安装命令到 Agent
	agentClient := s.agentMgr.Client()
	if agentClient == nil {
		logger.Error("[AppMarketService] installToDevice agent client not available")
		return nil, fmt.Errorf("agent client not available")
	}

	logger.Info("[AppMarketService] installToDevice calling agent InstallApp",
		zap.String("agentID", agentID),
		zap.String("deviceID", device.DeviceID),
		zap.String("fileName", item.FileName))
	resp, err := agentClient.InstallApp(ctx, agentID, &agent.AppInstallRequest{
		DeviceID:    device.DeviceID,
		DownloadURL: downloadURL,
		FileName:    item.FileName,
	})
	if err != nil {
		logger.Error("[AppMarketService] installToDevice agent InstallApp error",
			zap.String("agentID", agentID),
			zap.String("deviceID", device.DeviceID),
			zap.Error(err))
		return nil, fmt.Errorf("failed to install app: %w", err)
	}

	logger.Info("[AppMarketService] installToDevice agent InstallApp success",
		zap.String("agentID", agentID),
		zap.String("deviceID", device.DeviceID),
		zap.Bool("success", resp.Success),
		zap.Strings("installed", resp.Installed),
		zap.Strings("failed", resp.Failed),
		zap.String("error", resp.Error))
	return resp, nil
}

// UninstallApp 卸载应用（使用 MongoDB ObjectID）
func (s *AppMarketService) UninstallApp(ctx context.Context, userID primitive.ObjectID, deviceID primitive.ObjectID, packageName string) error {
	logger := zap.L()
	logger.Info("[AppMarketService] UninstallApp called",
		zap.String("userID", userID.Hex()),
		zap.String("deviceID", deviceID.Hex()),
		zap.String("packageName", packageName))

	device, err := s.deviceRepo.FindByID(ctx, deviceID)
	if err != nil {
		logger.Error("[AppMarketService] UninstallApp deviceRepo.FindByID error",
			zap.String("deviceID", deviceID.Hex()),
			zap.Error(err))
		return apperrors.ErrDeviceNotFound
	}
	if device.Status != "running" {
		logger.Warn("[AppMarketService] UninstallApp device not running",
			zap.String("deviceID", deviceID.Hex()),
			zap.String("status", device.Status))
		return apperrors.ErrDeviceNotRunning
	}

	agentID := device.AgentID
	if agentID == "" {
		logger.Error("[AppMarketService] UninstallApp device has no agent assigned",
			zap.String("deviceID", deviceID.Hex()))
		return fmt.Errorf("device has no agent assigned")
	}

	agentClient := s.agentMgr.Client()
	if agentClient == nil {
		logger.Error("[AppMarketService] UninstallApp agent client not available")
		return fmt.Errorf("agent client not available")
	}

	logger.Info("[AppMarketService] UninstallApp calling agent UninstallApp",
		zap.String("agentID", agentID),
		zap.String("deviceID", device.DeviceID),
		zap.String("packageName", packageName))
	return agentClient.UninstallApp(ctx, agentID, device.DeviceID, packageName)
}

// UninstallAppByDeviceID 卸载应用（使用 device_id 字符串）
func (s *AppMarketService) UninstallAppByDeviceID(ctx context.Context, userID primitive.ObjectID, deviceIDStr string, packageName string) error {
	logger := zap.L()
	logger.Info("[AppMarketService] UninstallAppByDeviceID called",
		zap.String("userID", userID.Hex()),
		zap.String("deviceIDStr", deviceIDStr),
		zap.String("packageName", packageName))

	logger.Info("[AppMarketService] UninstallAppByDeviceID finding device by device_id string",
		zap.String("deviceIDStr", deviceIDStr))
	device, err := s.deviceRepo.FindByDeviceIDAndUserID(ctx, deviceIDStr, userID)
	if err != nil {
		logger.Error("[AppMarketService] UninstallAppByDeviceID deviceRepo.FindByDeviceIDAndUserID error",
			zap.String("deviceIDStr", deviceIDStr),
			zap.Error(err))
		return apperrors.ErrDeviceNotFound
	}
	if device.Status != "running" {
		logger.Warn("[AppMarketService] UninstallAppByDeviceID device not running",
			zap.String("deviceIDStr", deviceIDStr),
			zap.String("status", device.Status))
		return apperrors.ErrDeviceNotRunning
	}
	logger.Info("[AppMarketService] UninstallAppByDeviceID device found",
		zap.String("deviceIDStr", deviceIDStr),
		zap.String("dbDeviceID", device.DeviceID),
		zap.String("agentID", device.AgentID))

	agentID := device.AgentID
	if agentID == "" {
		logger.Error("[AppMarketService] UninstallAppByDeviceID device has no agent assigned",
			zap.String("deviceIDStr", deviceIDStr))
		return fmt.Errorf("device has no agent assigned")
	}

	agentClient := s.agentMgr.Client()
	if agentClient == nil {
		logger.Error("[AppMarketService] UninstallAppByDeviceID agent client not available")
		return fmt.Errorf("agent client not available")
	}

	logger.Info("[AppMarketService] UninstallAppByDeviceID calling agent UninstallApp",
		zap.String("agentID", agentID),
		zap.String("deviceID", device.DeviceID),
		zap.String("packageName", packageName))
	return agentClient.UninstallApp(ctx, agentID, device.DeviceID, packageName)
}

// ListInstalledApps 列出已安装应用（使用 MongoDB ObjectID）
func (s *AppMarketService) ListInstalledApps(ctx context.Context, userID primitive.ObjectID, deviceID primitive.ObjectID) ([]string, error) {
	logger := zap.L()
	logger.Info("[AppMarketService] ListInstalledApps called",
		zap.String("userID", userID.Hex()),
		zap.String("deviceID", deviceID.Hex()))

	device, err := s.deviceRepo.FindByID(ctx, deviceID)
	if err != nil {
		logger.Error("[AppMarketService] ListInstalledApps deviceRepo.FindByID error",
			zap.String("deviceID", deviceID.Hex()),
			zap.Error(err))
		return nil, apperrors.ErrDeviceNotFound
	}
	if device.Status != "running" {
		logger.Warn("[AppMarketService] ListInstalledApps device not running",
			zap.String("deviceID", deviceID.Hex()),
			zap.String("status", device.Status))
		return nil, apperrors.ErrDeviceNotRunning
	}

	agentID := device.AgentID
	if agentID == "" {
		logger.Error("[AppMarketService] ListInstalledApps device has no agent assigned",
			zap.String("deviceID", deviceID.Hex()))
		return nil, fmt.Errorf("device has no agent assigned")
	}

	agentClient := s.agentMgr.Client()
	if agentClient == nil {
		logger.Error("[AppMarketService] ListInstalledApps agent client not available")
		return nil, fmt.Errorf("agent client not available")
	}

	logger.Info("[AppMarketService] ListInstalledApps calling agent ListApps",
		zap.String("agentID", agentID),
		zap.String("deviceID", device.DeviceID))
	resp, err := agentClient.ListApps(ctx, agentID, device.DeviceID)
	if err != nil {
		logger.Error("[AppMarketService] ListInstalledApps agent ListApps error",
			zap.String("agentID", agentID),
			zap.String("deviceID", device.DeviceID),
			zap.Error(err))
		return nil, err
	}

	packages, _ := resp["packages"].([]string)
	logger.Info("[AppMarketService] ListInstalledApps success",
		zap.String("deviceID", device.DeviceID),
		zap.Int("packagesCount", len(packages)))
	return packages, nil
}

// ListInstalledAppsByDeviceID 列出已安装应用（使用 device_id 字符串）
func (s *AppMarketService) ListInstalledAppsByDeviceID(ctx context.Context, userID primitive.ObjectID, deviceIDStr string) ([]string, error) {
	logger := zap.L()
	logger.Info("[AppMarketService] ListInstalledAppsByDeviceID called",
		zap.String("userID", userID.Hex()),
		zap.String("deviceIDStr", deviceIDStr))

	logger.Info("[AppMarketService] ListInstalledAppsByDeviceID finding device by device_id string",
		zap.String("deviceIDStr", deviceIDStr))
	device, err := s.deviceRepo.FindByDeviceIDAndUserID(ctx, deviceIDStr, userID)
	if err != nil {
		logger.Error("[AppMarketService] ListInstalledAppsByDeviceID deviceRepo.FindByDeviceIDAndUserID error",
			zap.String("deviceIDStr", deviceIDStr),
			zap.Error(err))
		return nil, apperrors.ErrDeviceNotFound
	}
	if device.Status != "running" {
		logger.Warn("[AppMarketService] ListInstalledAppsByDeviceID device not running",
			zap.String("deviceIDStr", deviceIDStr),
			zap.String("status", device.Status))
		return nil, apperrors.ErrDeviceNotRunning
	}
	logger.Info("[AppMarketService] ListInstalledAppsByDeviceID device found",
		zap.String("deviceIDStr", deviceIDStr),
		zap.String("dbDeviceID", device.DeviceID),
		zap.String("agentID", device.AgentID))

	agentID := device.AgentID
	if agentID == "" {
		logger.Error("[AppMarketService] ListInstalledAppsByDeviceID device has no agent assigned",
			zap.String("deviceIDStr", deviceIDStr))
		return nil, fmt.Errorf("device has no agent assigned")
	}

	agentClient := s.agentMgr.Client()
	if agentClient == nil {
		logger.Error("[AppMarketService] ListInstalledAppsByDeviceID agent client not available")
		return nil, fmt.Errorf("agent client not available")
	}

	logger.Info("[AppMarketService] ListInstalledAppsByDeviceID calling agent ListApps",
		zap.String("agentID", agentID),
		zap.String("deviceID", device.DeviceID))
	resp, err := agentClient.ListApps(ctx, agentID, device.DeviceID)
	if err != nil {
		logger.Error("[AppMarketService] ListInstalledAppsByDeviceID agent ListApps error",
			zap.String("agentID", agentID),
			zap.String("deviceID", device.DeviceID),
			zap.Error(err))
		return nil, err
	}

	packages, _ := resp["packages"].([]string)
	logger.Info("[AppMarketService] ListInstalledAppsByDeviceID success",
		zap.String("deviceID", device.DeviceID),
		zap.Int("packagesCount", len(packages)))
	return packages, nil
}

// UploadApp 上传应用到文件库
func (s *AppMarketService) UploadApp(ctx context.Context, userID primitive.ObjectID, fileReader interface{}, filename string, fileSize int64) (*model.FileLibraryItem, error) {
	logger := zap.L()
	logger.Info("[AppMarketService] UploadApp called",
		zap.String("userID", userID.Hex()),
		zap.String("filename", filename),
		zap.Int64("fileSize", fileSize))

	if s.storage == nil {
		logger.Error("[AppMarketService] UploadApp storage service not available")
		return nil, fmt.Errorf("storage service not available")
	}

	objectName := fmt.Sprintf("app-market/%s/%d_%s", userID.Hex(), time.Now().Unix(), filename)
	bucketName := s.bucketName
	if bucketName == "" {
		bucketName = "cloudphone"
	}

	logger.Info("[AppMarketService] UploadApp params",
		zap.String("objectName", objectName),
		zap.String("bucketName", bucketName))

	// 注意: fileReader 需要是 io.Reader 类型
	// 实际调用时从 handler 传入
	_ = objectName
	_ = bucketName

	// 这里简化处理，实际上传逻辑在 handler 中直接调用 storage
	logger.Warn("[AppMarketService] UploadApp not implemented: use file library upload instead")
	return nil, fmt.Errorf("not implemented: use file library upload instead")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
