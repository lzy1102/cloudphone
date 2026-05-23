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

// SessionRepository 会话仓储
type SessionRepository struct {
	collection *mongo.Collection
}

// NewSessionRepository 创建会话仓储
func NewSessionRepository(db *database.MongoDB) *SessionRepository {
	return &SessionRepository{
		collection: db.Collection(database.CollectionUserSessions),
	}
}

// Create 创建会话
func (r *SessionRepository) Create(ctx context.Context, session *model.Session) error {
	session.ID = primitive.NewObjectID()
	session.CreatedAt = time.Now()
	_, err := r.collection.InsertOne(ctx, session)
	return err
}

// FindByID 根据 ID 查找会话
func (r *SessionRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.Session, error) {
	var session model.Session
	err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(&session)
	if err != nil {
		return nil, err
	}
	return &session, nil
}

// FindByToken 根据 Token 查找会话
func (r *SessionRepository) FindByToken(ctx context.Context, token string) (*model.Session, error) {
	var session model.Session
	err := r.collection.FindOne(ctx, bson.M{"token": token}).Decode(&session)
	if err != nil {
		return nil, err
	}
	return &session, nil
}

// FindByUserID 查找用户的所有会话
func (r *SessionRepository) FindByUserID(ctx context.Context, userID primitive.ObjectID) ([]model.Session, error) {
	cursor, err := r.collection.Find(ctx, bson.M{"user_id": userID}, options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var sessions []model.Session
	if err := cursor.All(ctx, &sessions); err != nil {
		return nil, err
	}
	return sessions, nil
}

// UpdateLastUsed 更新最后使用时间
func (r *SessionRepository) UpdateLastUsed(ctx context.Context, id primitive.ObjectID) error {
	result, err := r.collection.UpdateOne(ctx, bson.M{"_id": id}, bson.M{
		"$set": bson.M{"last_used_at": time.Now()},
	})
	return checkUpdateResult(result, err)
}

// Delete 删除会话
func (r *SessionRepository) Delete(ctx context.Context, id primitive.ObjectID) error {
	result, err := r.collection.DeleteOne(ctx, bson.M{"_id": id})
	return checkDeleteResult(result, err)
}

// DeleteByUserID 删除用户的所有会话
func (r *SessionRepository) DeleteByUserID(ctx context.Context, userID primitive.ObjectID) error {
	_, err := r.collection.DeleteMany(ctx, bson.M{"user_id": userID})
	return err
}

// DeleteExpired 删除过期会话
func (r *SessionRepository) DeleteExpired(ctx context.Context) error {
	_, err := r.collection.DeleteMany(ctx, bson.M{"expires_at": bson.M{"$lt": time.Now()}})
	return err
}

// CountByUserID 统计用户会话数量
func (r *SessionRepository) CountByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{"user_id": userID})
}
