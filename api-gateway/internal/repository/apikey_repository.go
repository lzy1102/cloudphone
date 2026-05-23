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

// APIKeyRepository API Key 仓储
type APIKeyRepository struct {
	collection *mongo.Collection
}

// NewAPIKeyRepository 创建 API Key 仓储
func NewAPIKeyRepository(db *database.MongoDB) *APIKeyRepository {
	return &APIKeyRepository{
		collection: db.Collection("api_keys"),
	}
}

// Create 创建 API Key
func (r *APIKeyRepository) Create(ctx context.Context, apiKey *model.APIKey) error {
	if apiKey.ID.IsZero() {
		apiKey.ID = primitive.NewObjectID()
	}
	apiKey.CreatedAt = time.Now()

	_, err := r.collection.InsertOne(ctx, apiKey)
	return err
}

// FindByID 根据ID查找 API Key
func (r *APIKeyRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.APIKey, error) {
	var apiKey model.APIKey
	err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(&apiKey)
	if err != nil {
		return nil, err
	}
	return &apiKey, nil
}

// FindByKeyID 根据 Key ID 查找 API Key
func (r *APIKeyRepository) FindByKeyID(ctx context.Context, keyID string) (*model.APIKey, error) {
	var apiKey model.APIKey
	err := r.collection.FindOne(ctx, bson.M{"key_id": keyID}).Decode(&apiKey)
	if err != nil {
		return nil, err
	}
	return &apiKey, nil
}

// ListByUserID 列出用户的 API Keys
func (r *APIKeyRepository) ListByUserID(ctx context.Context, userID primitive.ObjectID) ([]*model.APIKey, error) {
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	cursor, err := r.collection.Find(ctx, bson.M{"user_id": userID}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var apiKeys []*model.APIKey
	if err := cursor.All(ctx, &apiKeys); err != nil {
		return nil, err
	}

	return apiKeys, nil
}

// CountByUserID 统计用户的 API Key 数量
func (r *APIKeyRepository) CountByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{"user_id": userID})
}

// Update 更新 API Key
func (r *APIKeyRepository) Update(ctx context.Context, apiKey *model.APIKey) error {
	filter := bson.M{"_id": apiKey.ID}
	update := bson.M{"$set": apiKey}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// Delete 删除 API Key
func (r *APIKeyRepository) Delete(ctx context.Context, id primitive.ObjectID) error {
	result, err := r.collection.DeleteOne(ctx, bson.M{"_id": id})
	return checkDeleteResult(result, err)
}

// DeleteByUserID 删除用户的所有 API Keys
func (r *APIKeyRepository) DeleteByUserID(ctx context.Context, userID primitive.ObjectID) error {
	_, err := r.collection.DeleteMany(ctx, bson.M{"user_id": userID})
	return err
}
