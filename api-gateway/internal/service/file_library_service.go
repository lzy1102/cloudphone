package service

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/repository"
	"github.com/cloudphone/api-gateway/pkg/agent"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"github.com/cloudphone/api-gateway/pkg/storage"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.uber.org/zap"
)

type FileLibraryService struct {
	fileRepo    repository.FileLibraryRepository
	deviceRepo  *repository.DeviceRepository
	userRepo    *repository.UserRepository
	agentMgr    *agent.Manager
	storage     storage.Storage
	bucketName  string
}

func NewFileLibraryService(
	fileRepo repository.FileLibraryRepository,
	deviceRepo *repository.DeviceRepository,
	userRepo *repository.UserRepository,
	agentMgr *agent.Manager,
) *FileLibraryService {
	return &FileLibraryService{
		fileRepo:   fileRepo,
		deviceRepo: deviceRepo,
		userRepo:   userRepo,
		agentMgr:   agentMgr,
	}
}

func (s *FileLibraryService) SetStorage(st storage.Storage) {
	s.storage = st
}

func (s *FileLibraryService) SetBucketName(name string) {
	s.bucketName = name
}

type ListFileLibraryRequest struct {
	Page     int64  `form:"page"`
	PageSize int64  `form:"page_size"`
	Keyword  string `form:"keyword"`
	Category string `form:"category"`
}

func (s *FileLibraryService) Upload(ctx context.Context, userID primitive.ObjectID, file io.Reader, filename string, fileSize int64) (*model.FileLibraryItem, error) {
	logger := zap.L()
	logger.Info("[FileLibraryService] Upload called",
		zap.String("userID", userID.Hex()),
		zap.String("filename", filename),
		zap.Int64("fileSize", fileSize))

	if s.storage == nil {
		logger.Error("[FileLibraryService] Upload storage not available")
		return nil, fmt.Errorf("storage service not available")
	}

	objectName := fmt.Sprintf("file-library/%s/%d_%s", userID.Hex(), time.Now().Unix(), filepath.Base(filename))
	bucketName := s.bucketName
	if bucketName == "" {
		bucketName = "cloudphone"
	}

	logger.Info("[FileLibraryService] Uploading to storage",
		zap.String("bucket", bucketName),
		zap.String("objectName", objectName))

	if err := s.storage.Upload(ctx, bucketName, objectName, file, fileSize, "application/octet-stream"); err != nil {
		logger.Error("[FileLibraryService] Upload storage.Upload error", zap.Error(err))
		return nil, fmt.Errorf("failed to upload file to storage: %w", err)
	}

	item := &model.FileLibraryItem{
		UserID:     userID,
		FileName:   filename,
		ObjectName: objectName,
		FileSize:   fileSize,
		BucketName: bucketName,
	}

	if err := s.fileRepo.Create(ctx, item); err != nil {
		logger.Error("[FileLibraryService] Upload fileRepo.Create error", zap.Error(err))
		s.storage.DeleteObject(context.Background(), bucketName, objectName)
		return nil, fmt.Errorf("failed to save file record: %w", err)
	}

	logger.Info("[FileLibraryService] Upload success",
		zap.String("fileID", item.ID.Hex()),
		zap.String("objectName", objectName))
	return item, nil
}

func (s *FileLibraryService) List(ctx context.Context, userID primitive.ObjectID, req *ListFileLibraryRequest) ([]*model.FileLibraryItem, int64, error) {
	filter := bson.M{"user_id": userID}
	if req.Keyword != "" {
		filter["file_name"] = bson.M{"$regex": req.Keyword, "$options": "i"}
	}

	return s.fileRepo.List(ctx, filter, req.Page, req.PageSize)
}

func (s *FileLibraryService) ListAll(ctx context.Context, req *ListFileLibraryRequest) ([]*model.FileLibraryItem, int64, error) {
	conditions := []bson.M{
		{"file_type": "app"},
		{"file_name": bson.M{"$regex": "\\.(apk|zip|xapk)$", "$options": "i"}},
	}
	if req.Keyword != "" {
		conditions = append(conditions, bson.M{"file_name": bson.M{"$regex": req.Keyword, "$options": "i"}})
	}
	if req.Category != "" && req.Category != "all" {
		conditions = append(conditions, bson.M{"category": req.Category})
	}

	filter := bson.M{"$and": conditions}
	return s.fileRepo.ListAll(ctx, filter, req.Page, req.PageSize)
}

func (s *FileLibraryService) Delete(ctx context.Context, userID primitive.ObjectID, id primitive.ObjectID) error {
	item, err := s.fileRepo.FindByID(ctx, id)
	if err != nil {
		return apperrors.ErrNotFound
	}
	if item.UserID != userID {
		return apperrors.ErrForbidden
	}

	if s.storage != nil {
		s.storage.DeleteObject(ctx, item.BucketName, item.ObjectName)
	}

	return s.fileRepo.Delete(ctx, id)
}

func (s *FileLibraryService) DeleteAny(ctx context.Context, id primitive.ObjectID) error {
	item, err := s.fileRepo.FindByID(ctx, id)
	if err != nil {
		return apperrors.ErrNotFound
	}

	if s.storage != nil {
		s.storage.DeleteObject(ctx, item.BucketName, item.ObjectName)
	}

	return s.fileRepo.Delete(ctx, id)
}

func (s *FileLibraryService) FindByIDForUser(ctx context.Context, userID primitive.ObjectID, id primitive.ObjectID) (*model.FileLibraryItem, error) {
	item, err := s.fileRepo.FindByID(ctx, id)
	if err != nil {
		return nil, apperrors.ErrNotFound
	}
	if item.UserID != userID {
		return nil, apperrors.ErrForbidden
	}
	return item, nil
}

func (s *FileLibraryService) UpdateCategory(ctx context.Context, userID primitive.ObjectID, id primitive.ObjectID, category string) error {
	item, err := s.fileRepo.FindByID(ctx, id)
	if err != nil {
		return apperrors.ErrNotFound
	}
	if item.UserID != userID {
		return apperrors.ErrForbidden
	}
	return s.fileRepo.UpdateCategory(ctx, id, category)
}

func (s *FileLibraryService) UpdateCategoryAny(ctx context.Context, id primitive.ObjectID, category string) error {
	_, err := s.fileRepo.FindByID(ctx, id)
	if err != nil {
		return apperrors.ErrNotFound
	}
	return s.fileRepo.UpdateCategory(ctx, id, category)
}

func (s *FileLibraryService) UpdateFileType(ctx context.Context, id primitive.ObjectID, fileType string) error {
	return s.fileRepo.UpdateFileType(ctx, id, fileType)
}

func (s *FileLibraryService) PushToDevice(ctx context.Context, userID primitive.ObjectID, fileID primitive.ObjectID, deviceID primitive.ObjectID, remotePath string) (map[string]interface{}, error) {
	logger := zap.L()
	logger.Info("[FileLibraryService] PushToDevice called",
		zap.String("userID", userID.Hex()),
		zap.String("fileID", fileID.Hex()),
		zap.String("deviceID", deviceID.Hex()),
		zap.String("remotePath", remotePath))

	item, err := s.fileRepo.FindByID(ctx, fileID)
	if err != nil {
		logger.Error("[FileLibraryService] PushToDevice fileRepo.FindByID error", zap.Error(err))
		return nil, apperrors.ErrNotFound
	}
	if item.UserID != userID {
		logger.Warn("[FileLibraryService] PushToDevice permission denied",
			zap.String("fileUserID", item.UserID.Hex()),
			zap.String("requestUserID", userID.Hex()))
		return nil, apperrors.ErrForbidden
	}

	device, err := s.deviceRepo.FindByID(ctx, deviceID)
	if err != nil {
		logger.Error("[FileLibraryService] PushToDevice deviceRepo.FindByID error", zap.Error(err))
		return nil, apperrors.ErrDeviceNotFound
	}
	if device.Status != "running" {
		logger.Warn("[FileLibraryService] PushToDevice device not running",
			zap.String("deviceID", deviceID.Hex()),
			zap.String("status", device.Status))
		return nil, apperrors.ErrDeviceNotRunning
	}

	agentID := device.AgentID
	if agentID == "" {
		logger.Error("[FileLibraryService] PushToDevice device has no agent assigned",
			zap.String("deviceID", deviceID.Hex()))
		return nil, fmt.Errorf("device has no agent assigned")
	}

	if s.storage == nil {
		logger.Error("[FileLibraryService] PushToDevice storage not available")
		return nil, fmt.Errorf("storage service not available")
	}

	downloadURL, err := s.storage.GetPresignedURL(ctx, item.BucketName, item.ObjectName, time.Hour)
	if err != nil {
		logger.Error("[FileLibraryService] PushToDevice GetPresignedURL error", zap.Error(err))
		return nil, fmt.Errorf("failed to generate download URL: %w", err)
	}

	agentClient := s.agentMgr.Client()
	if agentClient == nil {
		logger.Error("[FileLibraryService] PushToDevice agent client not available")
		return nil, fmt.Errorf("agent client not available")
	}

	logger.Info("[FileLibraryService] PushToDevice sending PushFile to agent",
		zap.String("agentID", agentID),
		zap.String("deviceID", device.DeviceID),
		zap.String("fileName", item.FileName))

	result, err := agentClient.PushFile(ctx, agentID, &agent.FilePushRequest{
		DeviceID:    device.DeviceID,
		DownloadURL: downloadURL,
		RemotePath:  remotePath,
		FileName:    item.FileName,
		Timeout:     300,
	})
	if err != nil {
		logger.Error("[FileLibraryService] PushToDevice agentClient.PushFile error",
			zap.String("agentID", agentID),
			zap.Error(err))
		return nil, fmt.Errorf("failed to push file to device: %w", err)
	}

	logger.Info("[FileLibraryService] PushToDevice success",
		zap.String("deviceID", device.DeviceID),
		zap.String("fileName", item.FileName))
	return result, nil
}
