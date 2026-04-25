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
}

func (s *FileLibraryService) Upload(ctx context.Context, userID primitive.ObjectID, file io.Reader, filename string, fileSize int64) (*model.FileLibraryItem, error) {
	if s.storage == nil {
		return nil, fmt.Errorf("storage service not available")
	}

	objectName := fmt.Sprintf("file-library/%s/%d_%s", userID.Hex(), time.Now().Unix(), filepath.Base(filename))
	bucketName := s.bucketName
	if bucketName == "" {
		bucketName = "cloudphone"
	}

	if err := s.storage.Upload(ctx, bucketName, objectName, file, fileSize, "application/octet-stream"); err != nil {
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
		s.storage.DeleteObject(context.Background(), bucketName, objectName)
		return nil, fmt.Errorf("failed to save file record: %w", err)
	}

	return item, nil
}

func (s *FileLibraryService) List(ctx context.Context, userID primitive.ObjectID, req *ListFileLibraryRequest) ([]*model.FileLibraryItem, int64, error) {
	filter := bson.M{"user_id": userID}
	if req.Keyword != "" {
		filter["file_name"] = bson.M{"$regex": req.Keyword, "$options": "i"}
	}

	return s.fileRepo.List(ctx, filter, req.Page, req.PageSize)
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

func (s *FileLibraryService) PushToDevice(ctx context.Context, userID primitive.ObjectID, fileID primitive.ObjectID, deviceID primitive.ObjectID, remotePath string) (map[string]interface{}, error) {
	item, err := s.fileRepo.FindByID(ctx, fileID)
	if err != nil {
		return nil, apperrors.ErrNotFound
	}
	if item.UserID != userID {
		return nil, apperrors.ErrForbidden
	}

	device, err := s.deviceRepo.FindByID(ctx, deviceID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}
	if device.Status != "running" {
		return nil, apperrors.ErrDeviceNotRunning
	}

	agentID := device.AgentID
	if agentID == "" {
		return nil, fmt.Errorf("device has no agent assigned")
	}

	if s.storage == nil {
		return nil, fmt.Errorf("storage service not available")
	}

	downloadURL, err := s.storage.GetPresignedURL(ctx, item.BucketName, item.ObjectName, time.Hour)
	if err != nil {
		return nil, fmt.Errorf("failed to generate download URL: %w", err)
	}

	agentClient := s.agentMgr.Client()
	if agentClient == nil {
		return nil, fmt.Errorf("agent client not available")
	}

	result, err := agentClient.PushFile(ctx, agentID, &agent.FilePushRequest{
		DeviceID:    device.DeviceID,
		DownloadURL: downloadURL,
		RemotePath:  remotePath,
		FileName:    item.FileName,
		Timeout:     300,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to push file to device: %w", err)
	}

	return result, nil
}
