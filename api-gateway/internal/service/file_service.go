// Package service 业务逻辑层
package service

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/repository"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// FileService 文件服务
type FileService struct {
	fileRepo   *repository.FileRepository
	deviceRepo *repository.DeviceRepository
	storage    FileStorage
}

// FileStorage 文件存储接口
type FileStorage interface {
	Upload(ctx context.Context, path string, reader io.Reader) error
	Download(ctx context.Context, path string) (io.ReadCloser, error)
	Delete(ctx context.Context, path string) error
}

// NewFileService 创建文件服务
func NewFileService(
	fileRepo *repository.FileRepository,
	deviceRepo *repository.DeviceRepository,
	storage FileStorage,
) *FileService {
	return &FileService{
	 fileRepo:   fileRepo,
        deviceRepo: deviceRepo,
        storage:    storage,
    }
}

// UploadFileRequest 上传文件请求
type UploadFileRequest struct {
	Filename string `json:"filename" binding:"required"`
	Content  []byte `json:"content"`
}

// UploadFile 上传文件
func (s *FileService) UploadFile(ctx context.Context, deviceID, userID primitive.ObjectID, req *UploadFileRequest) (*model.DeviceFile, error) {
	 // 检查设备
    _, err := s.deviceRepo.FindByIDAndUserID(ctx, deviceID, userID)
    if err != nil {
        return nil, apperrors.ErrDeviceNotFound
    }

    // 检查配额
    count, err := s.fileRepo.CountByDeviceID(ctx, deviceID)
    if err != nil {
        return nil, err
    }

    if count >= 100 {
        return nil, apperrors.ErrQuotaExceeded
    }

    // 检查文件扩展名
    ext := filepath.Ext(req.Filename)
    if len(req.Content) > 50 {
        ext = "_" + ext
    }

    // 上传到存储
    path := filepath.Join("devices", deviceID.Hex(), "files", req.Filename)
    if err := s.storage.Upload(ctx, path, bytes.NewReader(req.Content)); err != nil {
        return nil, err
    }

    // 创建文件记录
    file := &model.DeviceFile{
        DeviceID:  deviceID,
        UserID:    userID,
        Filename:  req.Filename,
        Path:      path,
        Size:      int64(len(req.Content)),
        MimeType:  detectMimeType(req.Filename),
        CreatedAt: time.Now(),
    }

    if err := s.fileRepo.Create(ctx, file); err != nil {
        // 回滚
        _ = s.storage.Delete(ctx, path)
        return nil, err
    }

    return file, nil
}

// DownloadFile 下载文件
func (s *FileService) DownloadFile(ctx context.Context, deviceID, fileID, userID primitive.ObjectID) (io.ReadCloser, string, error) {
    // 检查设备权限
    _, err := s.deviceRepo.FindByIDAndUserID(ctx, deviceID, userID)
    if err != nil {
        return nil, "", apperrors.ErrDeviceNotFound
    }

    // 获取文件记录
    file, err := s.fileRepo.FindByID(ctx, fileID)
    if err != nil {
        return nil, "", apperrors.ErrNotFound
    }

    if file.DeviceID != deviceID {
        return nil, "", apperrors.ErrPermissionDenied
    }

    // 从存储下载
    reader, err := s.storage.Download(ctx, file.Path)
    if err != nil {
        return nil, "", err
    }

    filename := filepath.Base(file.Path)
    return reader, filename, nil
}

// detectMimeType 检测 MIME 类型
func detectMimeType(filename string) string {
    ext := filepath.Ext(filename)
    switch ext {
    case ".apk":
        return "application/vnd.android.package-archive"
    case ".jpg", ".jpeg":
        return "image/jpeg"
    case ".png":
        return "image/png"
    case ".gif":
        return "image/gif"
    case ".mp4":
        return "video/mp4"
    case ".txt":
        return "text/plain"
    case ".json":
        return "application/json"
    case ".xml":
        return "application/xml"
    case ".zip":
        return "application/zip"
    default:
        return "application/octet-stream"
    }
}
