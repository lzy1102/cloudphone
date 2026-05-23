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

// RecycleRepository 回收站仓储
type RecycleRepository struct {
	collection *mongo.Collection
}

// NewRecycleRepository 创建回收站仓储
func NewRecycleRepository(db *database.MongoDB) *RecycleRepository {
	return &RecycleRepository{
		collection: db.Collection(database.CollectionRecycleBin),
	}
}

// Create 创建回收站记录
func (r *RecycleRepository) Create(ctx context.Context, item *model.RecycleItem) error {
	item.ID = primitive.NewObjectID()
	item.DeletedAt = time.Now()

	_, err := r.collection.InsertOne(ctx, item)
	return err
}

// FindByID 根据 ID 查找回收站记录
func (r *RecycleRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.RecycleItem, error) {
	var item model.RecycleItem
	err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(&item)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// FindByIDAndUserID 根据 ID 和用户 ID 查找回收站记录
func (r *RecycleRepository) FindByIDAndUserID(ctx context.Context, id, userID primitive.ObjectID) (*model.RecycleItem, error) {
	var item model.RecycleItem
	err := r.collection.FindOne(ctx, bson.M{
		"_id":     id,
		"user_id": userID,
	}).Decode(&item)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// FindByUserID 查找用户的所有回收站记录
func (r *RecycleRepository) FindByUserID(ctx context.Context, userID primitive.ObjectID) ([]*model.RecycleItem, error) {
	opts := options.Find().SetSort(bson.D{{Key: "deleted_at", Value: -1}})
	cursor, err := r.collection.Find(ctx, bson.M{"user_id": userID}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var items []*model.RecycleItem
	if err := cursor.All(ctx, &items); err != nil {
		return nil, err
	}

	return items, nil
}

// FindOldestByUserID 查找用户最早的回收站记录
func (r *RecycleRepository) FindOldestByUserID(ctx context.Context, userID primitive.ObjectID) (*model.RecycleItem, error) {
	opts := options.FindOne().SetSort(bson.D{{Key: "deleted_at", Value: 1}})
	var item model.RecycleItem
	err := r.collection.FindOne(ctx, bson.M{"user_id": userID}, opts).Decode(&item)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// FindExpired 查找过期的回收站记录
func (r *RecycleRepository) FindExpired(ctx context.Context) ([]*model.RecycleItem, error) {
	opts := options.Find().SetSort(bson.D{{Key: "expires_at", Value: 1}})
	cursor, err := r.collection.Find(ctx, bson.M{
		"expires_at": bson.M{"$lt": time.Now()},
	}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var items []*model.RecycleItem
	if err := cursor.All(ctx, &items); err != nil {
		return nil, err
	}

	return items, nil
}

// Delete 删除回收站记录
func (r *RecycleRepository) Delete(ctx context.Context, id primitive.ObjectID) error {
	result, err := r.collection.DeleteOne(ctx, bson.M{"_id": id})
	return checkDeleteResult(result, err)
}

// DeleteByID 根据 ID 删除回收站记录
func (r *RecycleRepository) DeleteByID(ctx context.Context, id primitive.ObjectID) error {
	return r.Delete(ctx, id)
}

// DeleteByUserID 删除用户的所有回收站记录
func (r *RecycleRepository) DeleteByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	result, err := r.collection.DeleteMany(ctx, bson.M{"user_id": userID})
	if err != nil {
		return 0, err
	}
	return result.DeletedCount, nil
}

// CountByUserID 统计用户回收站数量
func (r *RecycleRepository) CountByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{"user_id": userID})
}

// List 列出回收站记录（分页）
func (r *RecycleRepository) List(ctx context.Context, filter bson.M, page, pageSize int64) ([]*model.RecycleItem, int64, error) {
	total, err := r.collection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	opts := options.Find().
		SetSkip((page - 1) * pageSize).
		SetLimit(pageSize).
		SetSort(bson.D{{Key: "deleted_at", Value: -1}})

	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)

	var items []*model.RecycleItem
	if err := cursor.All(ctx, &items); err != nil {
		return nil, 0, err
	}

	return items, total, nil
}
