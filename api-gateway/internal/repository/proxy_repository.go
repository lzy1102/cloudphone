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

// ProxyRepository 代理仓库
type ProxyRepository struct {
	collection *mongo.Collection
}

// NewProxyRepository 创建代理仓库
func NewProxyRepository(db *database.MongoDB) *ProxyRepository {
	return &ProxyRepository{
		collection: db.Collection("proxies"),
	}
}

// Create 创建代理
func (r *ProxyRepository) Create(ctx context.Context, proxy *model.Proxy) error {
	if proxy.ID.IsZero() {
		proxy.ID = primitive.NewObjectID()
	}
	now := time.Now()
	proxy.CreatedAt = now
	proxy.UpdatedAt = now
	proxy.Status = "active"
	proxy.IsUsed = false

	_, err := r.collection.InsertOne(ctx, proxy)
	return err
}

// CreateBatch 批量创建代理
func (r *ProxyRepository) CreateBatch(ctx context.Context, proxies []*model.Proxy) error {
	if len(proxies) == 0 {
		return nil
	}

	now := time.Now()
	documents := make([]interface{}, len(proxies))
	for i, proxy := range proxies {
		if proxy.ID.IsZero() {
			proxy.ID = primitive.NewObjectID()
		}
		proxy.CreatedAt = now
		proxy.UpdatedAt = now
		proxy.Status = "active"
		proxy.IsUsed = false
		documents[i] = proxy
	}

	_, err := r.collection.InsertMany(ctx, documents)
	return err
}

// FindByID 根据 ID 查找代理
func (r *ProxyRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.Proxy, error) {
	var proxy model.Proxy
	err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(&proxy)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, nil
		}
		return nil, err
	}
	return &proxy, nil
}

// FindByUserID 根据用户 ID 查找所有代理
func (r *ProxyRepository) FindByUserID(ctx context.Context, userID primitive.ObjectID) ([]*model.Proxy, error) {
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	cursor, err := r.collection.Find(ctx, bson.M{"user_id": userID}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var proxies []*model.Proxy
	if err := cursor.All(ctx, &proxies); err != nil {
		return nil, err
	}

	return proxies, nil
}

// Update 更新代理
func (r *ProxyRepository) Update(ctx context.Context, proxy *model.Proxy) error {
	proxy.UpdatedAt = time.Now()

	update := bson.M{
		"$set": bson.M{
			"name":        proxy.Name,
			"type":        proxy.Type,
			"host":        proxy.Host,
			"port":        proxy.Port,
			"username":    proxy.Username,
			"password":    proxy.Password,
			"url":         proxy.URL,
			"dns":         proxy.DNS,
			"region":      proxy.Region,
			"status":      proxy.Status,
			"latency":     proxy.Latency,
			"is_used":     proxy.IsUsed,
			"device_id":   proxy.DeviceID,
			"device_name": proxy.DeviceName,
			"updated_at":  proxy.UpdatedAt,
		},
	}

	result, err := r.collection.UpdateByID(ctx, proxy.ID, update)
	return checkUpdateResult(result, err)
}

// Delete 删除代理
func (r *ProxyRepository) Delete(ctx context.Context, id primitive.ObjectID) error {
	result, err := r.collection.DeleteOne(ctx, bson.M{"_id": id})
	return checkDeleteResult(result, err)
}

// DeleteByUserID 删除用户的所有代理
func (r *ProxyRepository) DeleteByUserID(ctx context.Context, userID primitive.ObjectID) error {
	_, err := r.collection.DeleteMany(ctx, bson.M{"user_id": userID})
	return err
}

// UpdateUsageStatus 更新代理使用状态
func (r *ProxyRepository) UpdateUsageStatus(ctx context.Context, id primitive.ObjectID, isUsed bool, deviceID *primitive.ObjectID, deviceName string) error {
	update := bson.M{
		"$set": bson.M{
			"is_used":     isUsed,
			"device_id":   deviceID,
			"device_name": deviceName,
			"updated_at":  time.Now(),
		},
	}

	result, err := r.collection.UpdateByID(ctx, id, update)
	return checkUpdateResult(result, err)
}

// FindUnusedByUserID 查找用户未使用的代理
func (r *ProxyRepository) FindUnusedByUserID(ctx context.Context, userID primitive.ObjectID) ([]*model.Proxy, error) {
	filter := bson.M{
		"user_id": userID,
		"is_used": false,
	}

	opts := options.Find().SetSort(bson.D{{Key: "latency", Value: 1}})
	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var proxies []*model.Proxy
	if err := cursor.All(ctx, &proxies); err != nil {
		return nil, err
	}

	return proxies, nil
}

// CountByUserID 统计用户的代理数量
func (r *ProxyRepository) CountByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{"user_id": userID})
}

// FindByDeviceID 根据设备 ID 查找代理
func (r *ProxyRepository) FindByDeviceID(ctx context.Context, deviceID primitive.ObjectID) (*model.Proxy, error) {
	var proxy model.Proxy
	err := r.collection.FindOne(ctx, bson.M{"device_id": deviceID}).Decode(&proxy)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, nil
		}
		return nil, err
	}
	return &proxy, nil
}
