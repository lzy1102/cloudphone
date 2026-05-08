// Package storage 对象存储
package storage

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/cloudphone/api-gateway/internal/config"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// MinIOStorage MinIO 存储
type MinIOStorage struct {
	client           *minio.Client
	presignClient    *minio.Client
	config           *config.MinIOConfig
}

// NewMinIOStorage 创建 MinIO 存储
func NewMinIOStorage(cfg *config.MinIOConfig) (*MinIOStorage, error) {
	client, err := minio.New(cfg.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: cfg.Secure,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create MinIO client: %w", err)
	}

	s := &MinIOStorage{
		client: client,
		config: cfg,
	}

	if cfg.ExternalEndpoint != "" {
		externalHost := stripScheme(cfg.ExternalEndpoint)
		presignClient, err := minio.New(externalHost, &minio.Options{
			Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
			Secure: cfg.Secure,
		})
		if err != nil {
			return nil, fmt.Errorf("failed to create MinIO presign client: %w", err)
		}
		s.presignClient = presignClient
	} else {
		s.presignClient = client
	}

	return s, nil
}

// BucketExists 检查存储桶是否存在
func (s *MinIOStorage) BucketExists(ctx context.Context, bucketName string) (bool, error) {
	return s.client.BucketExists(ctx, bucketName)
}

// CreateBucket 创建存储桶
func (s *MinIOStorage) CreateBucket(ctx context.Context, bucketName string) error {
	exists, err := s.client.BucketExists(ctx, bucketName)
	if err != nil {
		return err
	}
	if !exists {
		return s.client.MakeBucket(ctx, bucketName, minio.MakeBucketOptions{})
	}
	return nil
}

// Upload 上传文件
func (s *MinIOStorage) Upload(ctx context.Context, bucketName, objectName string, reader io.Reader, objectSize int64, contentType string) error {
	_, err := s.client.PutObject(ctx, bucketName, objectName, reader, objectSize, minio.PutObjectOptions{
		ContentType: contentType,
	})
	return err
}

// UploadFromFile 从文件上传
func (s *MinIOStorage) UploadFromFile(ctx context.Context, bucketName, objectName, filePath, contentType string) (int64, error) {
	info, err := s.client.FPutObject(ctx, bucketName, objectName, filePath, minio.PutObjectOptions{
		ContentType: contentType,
	})
	if err != nil {
		return 0, err
	}
	return info.Size, nil
}

// Download 下载文件
func (s *MinIOStorage) Download(ctx context.Context, bucketName, objectName string) (*minio.Object, error) {
	return s.client.GetObject(ctx, bucketName, objectName, minio.GetObjectOptions{})
}

// DownloadToFile 下载到文件
func (s *MinIOStorage) DownloadToFile(ctx context.Context, bucketName, objectName, filePath string) error {
	return s.client.FGetObject(ctx, bucketName, objectName, filePath, minio.GetObjectOptions{})
}

// DeleteObject 删除对象
func (s *MinIOStorage) DeleteObject(ctx context.Context, bucketName, objectName string) error {
	return s.client.RemoveObject(ctx, bucketName, objectName, minio.RemoveObjectOptions{})
}

// DeleteObjects 批量删除对象
func (s *MinIOStorage) DeleteObjects(ctx context.Context, bucketName string, objectNames []string) error {
	objectsCh := make(chan minio.ObjectInfo)
	go func() {
		defer close(objectsCh)
		for _, name := range objectNames {
			objectsCh <- minio.ObjectInfo{Key: name}
		}
	}()

	for err := range s.client.RemoveObjects(ctx, bucketName, objectsCh, minio.RemoveObjectsOptions{}) {
		if err.Err != nil {
			return err.Err
		}
	}
	return nil
}

// ObjectExists 检查对象是否存在
func (s *MinIOStorage) ObjectExists(ctx context.Context, bucketName, objectName string) bool {
	_, err := s.client.StatObject(ctx, bucketName, objectName, minio.StatObjectOptions{})
	return err == nil
}

// GetObjectInfo 获取对象信息
func (s *MinIOStorage) GetObjectInfo(ctx context.Context, bucketName, objectName string) (minio.ObjectInfo, error) {
	return s.client.StatObject(ctx, bucketName, objectName, minio.StatObjectOptions{})
}

// CopyObject 复制对象
func (s *MinIOStorage) CopyObject(ctx context.Context, bucketName, srcObjectName, destObjectName string) error {
	_, err := s.client.CopyObject(ctx, minio.CopyDestOptions{
		Bucket: bucketName,
		Object: destObjectName,
	}, minio.CopySrcOptions{
		Bucket: bucketName,
		Object: srcObjectName,
	})
	return err
}

// ListObjects 列出对象
func (s *MinIOStorage) ListObjects(ctx context.Context, bucketName, prefix string) ([]minio.ObjectInfo, error) {
	var objects []minio.ObjectInfo
	for object := range s.client.ListObjects(ctx, bucketName, minio.ListObjectsOptions{
		Prefix:    prefix,
		Recursive: true,
	}) {
		if object.Err != nil {
			return nil, object.Err
		}
		objects = append(objects, object)
	}
	return objects, nil
}

// GetPresignedURL 获取预签名 URL
func (s *MinIOStorage) GetPresignedURL(ctx context.Context, bucketName, objectName string, expiry time.Duration) (string, error) {
	url, err := s.presignClient.PresignedGetObject(ctx, bucketName, objectName, expiry, nil)
	if err != nil {
		return "", err
	}
	return url.String(), nil
}

// GetPresignedUploadURL 获取上传预签名 URL
func (s *MinIOStorage) GetPresignedUploadURL(ctx context.Context, bucketName, objectName string, expiry time.Duration) (string, error) {
	url, err := s.presignClient.PresignedPutObject(ctx, bucketName, objectName, expiry)
	if err != nil {
		return "", err
	}
	return url.String(), nil
}

// stripScheme 去掉 URL 中的协议前缀，只保留 host:port
func stripScheme(endpoint string) string {
	endpoint = strings.TrimPrefix(endpoint, "https://")
	endpoint = strings.TrimPrefix(endpoint, "http://")
	return endpoint
}

// GetClient 获取原始客户端（用于高级操作）
func (s *MinIOStorage) GetClient() *minio.Client {
	return s.client
}
