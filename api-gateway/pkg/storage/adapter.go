package storage

import (
	"context"
	"io"
	"time"
)

type ObjectInfo struct {
	Key  string
	Size int64
}

type Storage interface {
	ObjectExists(ctx context.Context, bucketName, objectName string) bool
	DeleteObject(ctx context.Context, bucketName, objectName string) error
	CopyObject(ctx context.Context, bucketName, srcObjectName, destObjectName string) error
	ListObjects(ctx context.Context, bucketName, prefix string) ([]ObjectInfo, error)
	GetPresignedURL(ctx context.Context, bucketName, objectName string, expiry time.Duration) (string, error)
	GetPresignedUploadURL(ctx context.Context, bucketName, objectName string, expiry time.Duration) (string, error)
	GetObjectInfo(ctx context.Context, bucketName, objectName string) (ObjectInfo, error)
	Upload(ctx context.Context, bucketName, objectName string, reader io.Reader, objectSize int64, contentType string) error
}

type MinIOStorageAdapter struct {
	client *MinIOStorage
}

func NewMinIOStorageAdapter(client *MinIOStorage) *MinIOStorageAdapter {
	return &MinIOStorageAdapter{client: client}
}

func (a *MinIOStorageAdapter) ObjectExists(ctx context.Context, bucketName, objectName string) bool {
	return a.client.ObjectExists(ctx, bucketName, objectName)
}

func (a *MinIOStorageAdapter) DeleteObject(ctx context.Context, bucketName, objectName string) error {
	return a.client.DeleteObject(ctx, bucketName, objectName)
}

func (a *MinIOStorageAdapter) CopyObject(ctx context.Context, bucketName, srcObjectName, destObjectName string) error {
	return a.client.CopyObject(ctx, bucketName, srcObjectName, destObjectName)
}

func (a *MinIOStorageAdapter) ListObjects(ctx context.Context, bucketName, prefix string) ([]ObjectInfo, error) {
	objects, err := a.client.ListObjects(ctx, bucketName, prefix)
	if err != nil {
		return nil, err
	}

	result := make([]ObjectInfo, len(objects))
	for i, obj := range objects {
		result[i] = ObjectInfo{
			Key:  obj.Key,
			Size: obj.Size,
		}
	}
	return result, nil
}

func (a *MinIOStorageAdapter) GetPresignedURL(ctx context.Context, bucketName, objectName string, expiry time.Duration) (string, error) {
	return a.client.GetPresignedURL(ctx, bucketName, objectName, expiry)
}

func (a *MinIOStorageAdapter) GetPresignedUploadURL(ctx context.Context, bucketName, objectName string, expiry time.Duration) (string, error) {
	return a.client.GetPresignedUploadURL(ctx, bucketName, objectName, expiry)
}

func (a *MinIOStorageAdapter) GetObjectInfo(ctx context.Context, bucketName, objectName string) (ObjectInfo, error) {
	info, err := a.client.GetObjectInfo(ctx, bucketName, objectName)
	if err != nil {
		return ObjectInfo{}, err
	}
	return ObjectInfo{
		Key:  info.Key,
		Size: info.Size,
	}, nil
}

func (a *MinIOStorageAdapter) Upload(ctx context.Context, bucketName, objectName string, reader io.Reader, objectSize int64, contentType string) error {
	return a.client.Upload(ctx, bucketName, objectName, reader, objectSize, contentType)
}

var _ Storage = (*MinIOStorageAdapter)(nil)

func InitializeBucket(ctx context.Context, client *MinIOStorage, bucketName string) error {
	exists, err := client.BucketExists(ctx, bucketName)
	if err != nil {
		return err
	}

	if !exists {
		if err := client.CreateBucket(ctx, bucketName); err != nil {
			return err
		}
	}

	return nil
}
