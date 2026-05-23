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

// FileRepository 文件仓储
type FileRepository struct {
	collection *mongo.Collection
}

// NewFileRepository 创建文件仓储
func NewFileRepository(db *database.MongoDB) *FileRepository {
	return &FileRepository{
		collection: db.Collection("device_files"),
	}
}

// Create 创建文件记录
func (r *FileRepository) Create(ctx context.Context, file *model.DeviceFile) error {
	file.ID = primitive.NewObjectID()
	file.CreatedAt = time.Now()

	_, err := r.collection.InsertOne(ctx, file)
	return err
}

// FindByID 根据ID查找文件
func (r *FileRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.DeviceFile, error) {
	var file model.DeviceFile
	err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(&file)
	if err != nil {
		return nil, err
	}
	return &file, nil
}

// ListByDeviceID 列出设备的文件
func (r *FileRepository) ListByDeviceID(ctx context.Context, deviceID primitive.ObjectID) ([]*model.DeviceFile, error) {
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	cursor, err := r.collection.Find(ctx, bson.M{"device_id": deviceID}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var files []*model.DeviceFile
	if err := cursor.All(ctx, &files); err != nil {
		return nil, err
	}

	return files, nil
}

// CountByDeviceID 统计设备文件数
func (r *FileRepository) CountByDeviceID(ctx context.Context, deviceID primitive.ObjectID) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{"device_id": deviceID})
}

// Delete 删除文件
func (r *FileRepository) Delete(ctx context.Context, id primitive.ObjectID) error {
	result, err := r.collection.DeleteOne(ctx, bson.M{"_id": id})
	return checkDeleteResult(result, err)
}

// DeleteByDeviceID 删除设备的所有文件
func (r *FileRepository) DeleteByDeviceID(ctx context.Context, deviceID primitive.ObjectID) error {
	_, err := r.collection.DeleteMany(ctx, bson.M{"device_id": deviceID})
	return err
}
