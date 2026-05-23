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

// NotificationRepository 通知仓储
type NotificationRepository struct {
	collection *mongo.Collection
}

// NewNotificationRepository 创建通知仓储
func NewNotificationRepository(db *database.MongoDB) *NotificationRepository {
	return &NotificationRepository{
		collection: db.Collection("notifications"),
	}
}

// Create 创建通知
func (r *NotificationRepository) Create(ctx context.Context, notification *model.Notification) error {
	if notification.ID.IsZero() {
		notification.ID = primitive.NewObjectID()
	}
	notification.CreatedAt = time.Now()

	_, err := r.collection.InsertOne(ctx, notification)
	return err
}

// FindByID 根据ID查找通知
func (r *NotificationRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.Notification, error) {
	var notification model.Notification
	err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(&notification)
	if err != nil {
		return nil, err
	}
	return &notification, nil
}

// List 列出通知
func (r *NotificationRepository) List(ctx context.Context, filter bson.M, page, pageSize int64, opts ...*options.FindOptions) ([]*model.Notification, int64, error) {
	// 计算总数
	total, err := r.collection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	// 设置默认选项
	findOpts := options.Find().
		SetSkip((page - 1) * pageSize).
		SetLimit(pageSize).
		SetSort(bson.D{{Key: "created_at", Value: -1}})

	// 查询
	cursor, err := r.collection.Find(ctx, filter, findOpts)
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)

	var notifications []*model.Notification
	if err := cursor.All(ctx, &notifications); err != nil {
		return nil, 0, err
	}

	return notifications, total, nil
}

// CountUnreadByUserID 统计用户未读通知数
func (r *NotificationRepository) CountUnreadByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{
		"user_id": userID,
		"is_read": false,
	})
}

// MarkAsRead 标记为已读
func (r *NotificationRepository) MarkAsRead(ctx context.Context, id primitive.ObjectID) error {
	filter := bson.M{"_id": id}
	update := bson.M{"$set": bson.M{"is_read": true}}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// MarkAllAsReadByUserID 标记用户所有通知为已读
func (r *NotificationRepository) MarkAllAsReadByUserID(ctx context.Context, userID primitive.ObjectID) error {
	filter := bson.M{"user_id": userID}
	update := bson.M{"$set": bson.M{"is_read": true}}

	_, err := r.collection.UpdateMany(ctx, filter, update)
	return err
}

// Delete 删除通知
func (r *NotificationRepository) Delete(ctx context.Context, id primitive.ObjectID) error {
	result, err := r.collection.DeleteOne(ctx, bson.M{"_id": id})
	return checkDeleteResult(result, err)
}

// DeleteOldByUserID 删除用户的旧通知
func (r *NotificationRepository) DeleteOldByUserID(ctx context.Context, userID primitive.ObjectID, before time.Time) (int64, error) {
	filter := bson.M{
		"user_id":    userID,
		"created_at": bson.M{"$lt": before},
		"is_read":    true,
	}

	result, err := r.collection.DeleteMany(ctx, filter)
	if err != nil {
		return 0, err
	}

	return result.DeletedCount, nil
}
