// Package storage 对象存储适配器
package storage

import (
	"context"
	"time"
)

// BackupStorage 备份存储接口（供 backup_service 使用）
type BackupStorage interface {
	ObjectExists(ctx context.Context, bucketName, objectName string) bool
	DeleteObject(ctx context.Context, bucketName, objectName string) error
	CopyObject(ctx context.Context, bucketName, srcObjectName, destObjectName string) error
	ListObjects(ctx context.Context, bucketName, prefix string) ([]BackupObjectInfo, error)
	GetPresignedURL(ctx context.Context, bucketName, objectName string, expiry time.Duration) (string, error)
	GetObjectInfo(ctx context.Context, bucketName, objectName string) (BackupObjectInfo, error)
}

// BackupObjectInfo 备份对象信息
type BackupObjectInfo struct {
	Key  string
	Size int64
}

// MinIOStorageAdapter MinIO 存储适配器
type MinIOStorageAdapter struct {
	client *MinIOStorage
}

// NewMinIOStorageAdapter 创建 MinIO 存储适配器
func NewMinIOStorageAdapter(client *MinIOStorage) *MinIOStorageAdapter {
	return &MinIOStorageAdapter{client: client}
}

// ObjectExists 检查对象是否存在
func (a *MinIOStorageAdapter) ObjectExists(ctx context.Context, bucketName, objectName string) bool {
	return a.client.ObjectExists(ctx, bucketName, objectName)
}

// DeleteObject 删除对象
func (a *MinIOStorageAdapter) DeleteObject(ctx context.Context, bucketName, objectName string) error {
	return a.client.DeleteObject(ctx, bucketName, objectName)
}

// CopyObject 复制对象
func (a *MinIOStorageAdapter) CopyObject(ctx context.Context, bucketName, srcObjectName, destObjectName string) error {
	return a.client.CopyObject(ctx, bucketName, srcObjectName, destObjectName)
}

// ListObjects 列出对象
func (a *MinIOStorageAdapter) ListObjects(ctx context.Context, bucketName, prefix string) ([]BackupObjectInfo, error) {
	objects, err := a.client.ListObjects(ctx, bucketName, prefix)
	if err != nil {
		return nil, err
	}

	result := make([]BackupObjectInfo, len(objects))
	for i, obj := range objects {
		result[i] = BackupObjectInfo{
			Key:  obj.Key,
			Size: obj.Size,
		}
	}
	return result, nil
}

// GetPresignedURL 获取预签名 URL
func (a *MinIOStorageAdapter) GetPresignedURL(ctx context.Context, bucketName, objectName string, expiry time.Duration) (string, error) {
	return a.client.GetPresignedURL(ctx, bucketName, objectName, expiry)
}

// GetObjectInfo 获取对象信息
func (a *MinIOStorageAdapter) GetObjectInfo(ctx context.Context, bucketName, objectName string) (BackupObjectInfo, error) {
	info, err := a.client.GetObjectInfo(ctx, bucketName, objectName)
	if err != nil {
		return BackupObjectInfo{}, err
	}
	return BackupObjectInfo{
		Key:  info.Key,
		Size: info.Size,
	}, nil
}

// Ensure MinIOStorageAdapter implements BackupStorage
var _ BackupStorage = (*MinIOStorageAdapter)(nil)

// ============ 旧接口兼容 (用于 backup_service.go 的 Storage 接口) ============

// Storage 旧存储接口（兼容 backup_service.go 中的定义）
type Storage interface {
	ObjectExists(ctx context.Context, bucketName, objectName string) bool
	DeleteObject(ctx context.Context, bucketName, objectName string) error
	CopyObject(ctx context.Context, bucketName, srcObjectName, destObjectName string) error
	ListObjects(ctx context.Context, bucketName, prefix string) ([]ObjectInfo, error)
	GetPresignedURL(ctx context.Context, bucketName, objectName string, expiry time.Duration) (string, error)
	GetPresignedUploadURL(ctx context.Context, bucketName, objectName string, expiry time.Duration) (string, error)
	GetObjectInfo(ctx context.Context, bucketName, objectName string) (ObjectInfo, error)
}

// ObjectInfo 对象信息（兼容 backup_service.go 中的定义）
type ObjectInfo struct {
	Key  string
	Size int64
}

// StorageAdapter 存储适配器（实现 backup_service.go 中的 Storage 接口）
type StorageAdapter struct {
	client *MinIOStorage
}

// NewStorageAdapter 创建存储适配器
func NewStorageAdapter(client *MinIOStorage) *StorageAdapter {
	return &StorageAdapter{client: client}
}

// ObjectExists 检查对象是否存在
func (a *StorageAdapter) ObjectExists(ctx context.Context, bucketName, objectName string) bool {
	return a.client.ObjectExists(ctx, bucketName, objectName)
}

// DeleteObject 删除对象
func (a *StorageAdapter) DeleteObject(ctx context.Context, bucketName, objectName string) error {
	return a.client.DeleteObject(ctx, bucketName, objectName)
}

// CopyObject 复制对象
func (a *StorageAdapter) CopyObject(ctx context.Context, bucketName, srcObjectName, destObjectName string) error {
	return a.client.CopyObject(ctx, bucketName, srcObjectName, destObjectName)
}

// ListObjects 列出对象
func (a *StorageAdapter) ListObjects(ctx context.Context, bucketName, prefix string) ([]ObjectInfo, error) {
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

// GetPresignedURL 获取预签名 URL
func (a *StorageAdapter) GetPresignedURL(ctx context.Context, bucketName, objectName string, expiry time.Duration) (string, error) {
	return a.client.GetPresignedURL(ctx, bucketName, objectName, expiry)
}

// GetPresignedUploadURL 获取上传预签名 URL
func (a *StorageAdapter) GetPresignedUploadURL(ctx context.Context, bucketName, objectName string, expiry time.Duration) (string, error) {
	return a.client.GetPresignedUploadURL(ctx, bucketName, objectName, expiry)
}

// GetObjectInfo 获取对象信息
func (a *StorageAdapter) GetObjectInfo(ctx context.Context, bucketName, objectName string) (ObjectInfo, error) {
	info, err := a.client.GetObjectInfo(ctx, bucketName, objectName)
	if err != nil {
		return ObjectInfo{}, err
	}
	return ObjectInfo{
		Key:  info.Key,
		Size: info.Size,
	}, nil
}

// Ensure StorageAdapter implements Storage
var _ Storage = (*StorageAdapter)(nil)

// ============ MinIO 初始化辅助函数 ============

// InitializeBucket 初始化存储桶
func InitializeBucket(ctx context.Context, client *MinIOStorage, bucketName string) error {
	// 检查桶是否存在
	exists, err := client.BucketExists(ctx, bucketName)
	if err != nil {
		return err
	}

	// 不存在则创建
	if !exists {
		if err := client.CreateBucket(ctx, bucketName); err != nil {
			return err
		}
	}

	return nil
}
