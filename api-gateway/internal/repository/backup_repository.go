// Package repository 数据访问层
package repository

import (
	"context"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/pkg/database"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// BackupRepository 备份仓储
type BackupRepository struct {
	collection *mongo.Collection
}

// NewBackupRepository 创建备份仓储
func NewBackupRepository(db *database.MongoDB) *BackupRepository {
	return &BackupRepository{
		collection: db.Collection(database.CollectionBackups),
	}
}

// Create 创建备份
func (r *BackupRepository) Create(ctx context.Context, backup *model.Backup) error {
	backup.ID = primitive.NewObjectID()
	backup.CreatedAt = time.Now()
	backup.UpdatedAt = time.Now()

	_, err := r.collection.InsertOne(ctx, backup)
	return err
}

// FindByID 根据 ID 查找备份
func (r *BackupRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.Backup, error) {
	var backup model.Backup
	err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(&backup)
	if err != nil {
		return nil, err
	}
	return &backup, nil
}

// FindByIDAndUserID 根据 ID 和用户 ID 查找备份
func (r *BackupRepository) FindByIDAndUserID(ctx context.Context, id, userID primitive.ObjectID) (*model.Backup, error) {
	var backup model.Backup
	err := r.collection.FindOne(ctx, bson.M{
		"_id":     id,
		"user_id": userID,
	}).Decode(&backup)
	if err != nil {
		return nil, err
	}
	return &backup, nil
}

// Update 更新备份
func (r *BackupRepository) Update(ctx context.Context, backup *model.Backup) error {
	backup.UpdatedAt = time.Now()

	filter := bson.M{"_id": backup.ID}
	update := bson.M{"$set": backup}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// Delete 删除备份
func (r *BackupRepository) Delete(ctx context.Context, id primitive.ObjectID) error {
	result, err := r.collection.DeleteOne(ctx, bson.M{"_id": id})
	return checkDeleteResult(result, err)
}

// List 列出备份
func (r *BackupRepository) List(ctx context.Context, filter bson.M, page, pageSize int64) ([]*model.Backup, int64, error) {
	total, err := r.collection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	opts := options.Find().
		SetSkip((page - 1) * pageSize).
		SetLimit(pageSize).
		SetSort(bson.D{{Key: "created_at", Value: -1}})

	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)

	var backups []*model.Backup
	if err := cursor.All(ctx, &backups); err != nil {
		return nil, 0, err
	}

	return backups, total, nil
}

// FindByDeviceID 查找设备的所有备份
func (r *BackupRepository) FindByDeviceID(ctx context.Context, deviceID primitive.ObjectID) ([]*model.Backup, error) {
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	cursor, err := r.collection.Find(ctx, bson.M{"device_id": deviceID}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var backups []*model.Backup
	if err := cursor.All(ctx, &backups); err != nil {
		return nil, err
	}

	return backups, nil
}

// FindByUserID 查找用户的所有备份
func (r *BackupRepository) FindByUserID(ctx context.Context, userID primitive.ObjectID) ([]*model.Backup, error) {
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	cursor, err := r.collection.Find(ctx, bson.M{"user_id": userID}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var backups []*model.Backup
	if err := cursor.All(ctx, &backups); err != nil {
		return nil, err
	}

	return backups, nil
}

// UpdateStatus 更新备份状态
func (r *BackupRepository) UpdateStatus(ctx context.Context, id primitive.ObjectID, status string) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$set": bson.M{
			"status":     status,
			"updated_at": time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// UpdateStorageInfo 更新存储信息
func (r *BackupRepository) UpdateStorageInfo(ctx context.Context, id primitive.ObjectID, storagePath string, size int64) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$set": bson.M{
			"storage_path": storagePath,
			"size":         size,
			"status":       model.BackupStatusCompleted,
			"updated_at":   time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// CountByUserID 统计用户备份数量
func (r *BackupRepository) CountByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{"user_id": userID})
}

// CountActiveByUserID 统计用户的有效备份数量（排除已删除的）
func (r *BackupRepository) CountActiveByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	filter := bson.M{
		"user_id": userID,
		"status":  bson.M{"$ne": "deleted"},
	}
	return r.collection.CountDocuments(ctx, filter)
}

// CountByDeviceID 统计设备备份数量
func (r *BackupRepository) CountByDeviceID(ctx context.Context, deviceID primitive.ObjectID) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{"device_id": deviceID})
}

// DeleteByDeviceID 删除设备的所有备份
func (r *BackupRepository) DeleteByDeviceID(ctx context.Context, deviceID primitive.ObjectID) error {
	_, err := r.collection.DeleteMany(ctx, bson.M{"device_id": deviceID})
	return err
}

// DeleteByUserID 删除用户的所有备份
func (r *BackupRepository) DeleteByUserID(ctx context.Context, userID primitive.ObjectID) error {
	_, err := r.collection.DeleteMany(ctx, bson.M{"user_id": userID})
	return err
}

// GetTotalSizeByUserID 获取用户备份总大小
func (r *BackupRepository) GetTotalSizeByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	pipeline := []bson.M{
		{"$match": bson.M{"user_id": userID}},
		{"$group": bson.M{
			"_id":   nil,
			"total": bson.M{"$sum": "$size"},
		}},
	}

	cursor, err := r.collection.Aggregate(ctx, pipeline)
	if err != nil {
		return 0, err
	}
	defer cursor.Close(ctx)

	var result struct {
		Total int64 `bson:"total"`
	}

	if cursor.Next(ctx) {
		if err := cursor.Decode(&result); err != nil {
			return 0, err
		}
	}

	return result.Total, nil
}

// FindByDeviceIDAndType 根据设备ID和类型查找备份 (latest/standby)
func (r *BackupRepository) FindByDeviceIDAndType(ctx context.Context, deviceID primitive.ObjectID, backupType string) (*model.Backup, error) {
	var backup model.Backup
	err := r.collection.FindOne(ctx, bson.M{
		"device_id": deviceID,
		"type":      backupType,
	}).Decode(&backup)
	if err != nil {
		return nil, err
	}
	return &backup, nil
}

// FindLatestByDeviceID 查找设备的最新备份
func (r *BackupRepository) FindLatestByDeviceID(ctx context.Context, deviceID primitive.ObjectID) (*model.Backup, error) {
	return r.FindByDeviceIDAndType(ctx, deviceID, model.BackupTypeLatest)
}

// FindStandbyByDeviceID 查找设备的备用备份
func (r *BackupRepository) FindStandbyByDeviceID(ctx context.Context, deviceID primitive.ObjectID) (*model.Backup, error) {
	return r.FindByDeviceIDAndType(ctx, deviceID, model.BackupTypeStandby)
}

// DeleteByDeviceIDAndType 删除设备指定类型的备份
func (r *BackupRepository) DeleteByDeviceIDAndType(ctx context.Context, deviceID primitive.ObjectID, backupType string) error {
	_, err := r.collection.DeleteMany(ctx, bson.M{
		"device_id": deviceID,
		"type":      backupType,
	})
	return err
}

// UpdateType 更新备份类型 (用于 latest -> standby 转换)
func (r *BackupRepository) UpdateType(ctx context.Context, id primitive.ObjectID, backupType string) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$set": bson.M{
			"type":       backupType,
			"updated_at": time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// UpdateTypeAndStoragePath 更新备份类型和存储路径
func (r *BackupRepository) UpdateTypeAndStoragePath(ctx context.Context, id primitive.ObjectID, backupType, storagePath string) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$set": bson.M{
			"type":         backupType,
			"storage_path": storagePath,
			"updated_at":   time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// FindByBackupID 根据 BackupID 查找备份
func (r *BackupRepository) FindByBackupID(ctx context.Context, backupID string) (*model.Backup, error) {
	var backup model.Backup
	err := r.collection.FindOne(ctx, bson.M{"backup_id": backupID}).Decode(&backup)
	if err != nil {
		return nil, err
	}
	return &backup, nil
}

// UpdateStatusAndInfo 更新备份状态和存储信息
func (r *BackupRepository) UpdateStatusAndInfo(ctx context.Context, backupID string, status string, size int64, checksum string) error {
	filter := bson.M{"backup_id": backupID}
	update := bson.M{
		"$set": bson.M{
			"status":     status,
			"size":       size,
			"checksum":   checksum,
			"updated_at": time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}
