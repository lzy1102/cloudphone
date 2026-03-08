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

// AuditLogRepository 审计日志仓储
type AuditLogRepository struct {
	collection *mongo.Collection
}

// NewAuditLogRepository 创建审计日志仓储
func NewAuditLogRepository(db *database.MongoDB) *AuditLogRepository {
	return &AuditLogRepository{
		collection: db.Collection("audit_logs"),
	}
}

// Create 创建审计日志
func (r *AuditLogRepository) Create(ctx context.Context, log *model.AuditLog) error {
	if log.ID.IsZero() {
		log.ID = primitive.NewObjectID()
	}
	log.CreatedAt = time.Now()

	_, err := r.collection.InsertOne(ctx, log)
	return err
}

// FindByID 根据ID查找日志
func (r *AuditLogRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.AuditLog, error) {
	var log model.AuditLog
	err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(&log)
	if err != nil {
		return nil, err
	}
	return &log, nil
}

// List 列出日志
func (r *AuditLogRepository) List(ctx context.Context, filter bson.M, page, pageSize int64) ([]*model.AuditLog, int64, error) {
	// 计算总数
	total, err := r.collection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	// 设置选项
	opts := options.Find().
		SetSkip((page - 1) * pageSize).
		SetLimit(pageSize).
		SetSort(bson.D{{Key: "created_at", Value: -1}})

	// 查询
	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)

	var logs []*model.AuditLog
	if err := cursor.All(ctx, &logs); err != nil {
		return nil, 0, err
	}

	return logs, total, nil
}

// ListByUserID 列出用户的日志
func (r *AuditLogRepository) ListByUserID(ctx context.Context, userID primitive.ObjectID, page, pageSize int64) ([]*model.AuditLog, int64, error) {
	filter := bson.M{"user_id": userID}
	return r.List(ctx, filter, page, pageSize)
}

// DeleteBefore 删除指定时间之前的日志
func (r *AuditLogRepository) DeleteBefore(ctx context.Context, before time.Time) (int64, error) {
	filter := bson.M{"created_at": bson.M{"$lt": before}}
	result, err := r.collection.DeleteMany(ctx, filter)
	if err != nil {
		return 0, err
	}
	return result.DeletedCount, nil
}

// CountByUserID 统计用户日志数
func (r *AuditLogRepository) CountByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{"user_id": userID})
}

// AggregateByAction 按动作聚合统计
func (r *AuditLogRepository) AggregateByAction(ctx context.Context, userID primitive.ObjectID, startDate, endDate time.Time) (map[string]int64, error) {
	pipeline := []bson.M{
		{
			"$match": bson.M{
				"user_id": userID,
				"created_at": bson.M{
					"$gte": startDate,
					"$lte": endDate,
				},
			},
		},
		{
			"$group": bson.M{
				"_id": "$action",
				"count": bson.M{"$sum": 1},
			},
		},
	}

	cursor, err := r.collection.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	result := make(map[string]int64)
	for cursor.Next(ctx) {
		var doc struct {
			ID    string `bson:"_id"`
			Count int64  `bson:"count"`
		}
		if err := cursor.Decode(&doc); err != nil {
			continue
		}
		result[doc.ID] = doc.Count
	}

	return result, nil
}
