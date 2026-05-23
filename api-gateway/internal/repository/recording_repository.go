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

// RecordingRepository 录制仓储
type RecordingRepository struct {
	collection *mongo.Collection
}

// NewRecordingRepository 创建录制仓储
func NewRecordingRepository(db *database.MongoDB) *RecordingRepository {
	return &RecordingRepository{
		collection: db.Collection("recordings"),
	}
}

// Create 创建录制记录
func (r *RecordingRepository) Create(ctx context.Context, recording *model.Recording) error {
	recording.ID = primitive.NewObjectID()
	recording.CreatedAt = time.Now()

	_, err := r.collection.InsertOne(ctx, recording)
	return err
}

// FindByID 根据ID查找录制
func (r *RecordingRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.Recording, error) {
	var recording model.Recording
	err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(&recording)
	if err != nil {
		return nil, err
	}
	return &recording, nil
}

// ListByDeviceID 列出设备的录制
func (r *RecordingRepository) ListByDeviceID(ctx context.Context, deviceID primitive.ObjectID, page, pageSize int64) ([]*model.Recording, int64, error) {
	filter := bson.M{"device_id": deviceID}

	// 计算总数
	total, err := r.collection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	// 分页查询
	opts := options.Find().
		SetSkip((page - 1) * pageSize).
		SetLimit(pageSize).
		SetSort(bson.D{{Key: "created_at", Value: -1}})

	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)

	var recordings []*model.Recording
	if err := cursor.All(ctx, &recordings); err != nil {
		return nil, 0, err
	}

	return recordings, total, nil
}

// ListByUserID 列出用户的录制
func (r *RecordingRepository) ListByUserID(ctx context.Context, userID primitive.ObjectID, page, pageSize int64) ([]*model.Recording, int64, error) {
	filter := bson.M{"user_id": userID}

	// 计算总数
	total, err := r.collection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	// 分页查询
	opts := options.Find().
		SetSkip((page - 1) * pageSize).
		SetLimit(pageSize).
		SetSort(bson.D{{Key: "created_at", Value: -1}})

	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)

	var recordings []*model.Recording
	if err := cursor.All(ctx, &recordings); err != nil {
		return nil, 0, err
	}

	return recordings, total, nil
}

// Update 更新录制
func (r *RecordingRepository) Update(ctx context.Context, recording *model.Recording) error {
	filter := bson.M{"_id": recording.ID}
	update := bson.M{"$set": recording}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// Delete 删除录制
func (r *RecordingRepository) Delete(ctx context.Context, id primitive.ObjectID) error {
	result, err := r.collection.DeleteOne(ctx, bson.M{"_id": id})
	return checkDeleteResult(result, err)
}

// DeleteByDeviceID 删除设备的所有录制
func (r *RecordingRepository) DeleteByDeviceID(ctx context.Context, deviceID primitive.ObjectID) error {
	_, err := r.collection.DeleteMany(ctx, bson.M{"device_id": deviceID})
	return err
}

// FindActiveByDeviceID 查找设备的活动录制
func (r *RecordingRepository) FindActiveByDeviceID(ctx context.Context, deviceID primitive.ObjectID) (*model.Recording, error) {
	var recording model.Recording
	err := r.collection.FindOne(ctx, bson.M{
		"device_id": deviceID,
		"status":    model.RecordingStatusRecording,
	}).Decode(&recording)
	if err != nil {
		return nil, err
	}
	return &recording, nil
}
