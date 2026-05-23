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

// DeviceRepository 设备仓储
type DeviceRepository struct {
	collection *mongo.Collection
}

// NewDeviceRepository 创建设备仓储
func NewDeviceRepository(db *database.MongoDB) *DeviceRepository {
	return &DeviceRepository{
		collection: db.Collection(database.CollectionDevices),
	}
}

// Create 创建设备
func (r *DeviceRepository) Create(ctx context.Context, device *model.Device) error {
	device.ID = primitive.NewObjectID()
	device.CreatedAt = time.Now()
	device.UpdatedAt = time.Now()

	_, err := r.collection.InsertOne(ctx, device)
	return err
}

// FindByID 根据 ID 查找设备
func (r *DeviceRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.Device, error) {
	var device model.Device
	err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(&device)
	if err != nil {
		return nil, err
	}
	return &device, nil
}

// FindByIDAndUserID 根据 ID 和用户 ID 查找设备
func (r *DeviceRepository) FindByIDAndUserID(ctx context.Context, id, userID primitive.ObjectID) (*model.Device, error) {
	var device model.Device
	err := r.collection.FindOne(ctx, bson.M{
		"_id":     id,
		"user_id": userID,
	}).Decode(&device)
	if err != nil {
		return nil, err
	}
	return &device, nil
}

// Update 更新设备
func (r *DeviceRepository) Update(ctx context.Context, device *model.Device) error {
	device.UpdatedAt = time.Now()

	filter := bson.M{"_id": device.ID}
	update := bson.M{"$set": device}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// Delete 删除设备
func (r *DeviceRepository) Delete(ctx context.Context, id primitive.ObjectID) error {
	result, err := r.collection.DeleteOne(ctx, bson.M{"_id": id})
	return checkDeleteResult(result, err)
}

// DeleteByUserID 删除用户的所有设备
func (r *DeviceRepository) DeleteByUserID(ctx context.Context, userID primitive.ObjectID) error {
	_, err := r.collection.DeleteMany(ctx, bson.M{"user_id": userID})
	return err
}

// List 列出设备
func (r *DeviceRepository) List(ctx context.Context, filter bson.M, page, pageSize int64) ([]*model.Device, int64, error) {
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

	var devices []*model.Device
	if err := cursor.All(ctx, &devices); err != nil {
		return nil, 0, err
	}

	return devices, total, nil
}

// ListByPlatform 列出指定平台的设备
func (r *DeviceRepository) ListByPlatform(ctx context.Context, userID primitive.ObjectID, platform string, page, pageSize int64) ([]*model.Device, int64, error) {
	filter := bson.M{
		"user_id":  userID,
		"platform": platform,
	}
	return r.List(ctx, filter, page, pageSize)
}

// FindByUserID 查找用户的所有设备
func (r *DeviceRepository) FindByUserID(ctx context.Context, userID primitive.ObjectID) ([]*model.Device, error) {
	cursor, err := r.collection.Find(ctx, bson.M{"user_id": userID})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var devices []*model.Device
	if err := cursor.All(ctx, &devices); err != nil {
		return nil, err
	}

	return devices, nil
}

// FindRunningByUserID 查找用户正在运行的设备
func (r *DeviceRepository) FindRunningByUserID(ctx context.Context, userID primitive.ObjectID) ([]*model.Device, error) {
	filter := bson.M{
		"user_id": userID,
		"status":  model.DeviceStatusRunning,
	}

	cursor, err := r.collection.Find(ctx, filter)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var devices []*model.Device
	if err := cursor.All(ctx, &devices); err != nil {
		return nil, err
	}

	return devices, nil
}

// CountByUserID 统计用户设备数量
func (r *DeviceRepository) CountByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{"user_id": userID})
}

// CountRunningByUserID 统计用户运行中的设备数量
func (r *DeviceRepository) CountRunningByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{
		"user_id": userID,
		"status":  model.DeviceStatusRunning,
	})
}

// UpdateStatus 更新设备状态
func (r *DeviceRepository) UpdateStatus(ctx context.Context, id primitive.ObjectID, status string) error {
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

// UpdateAgentInfo 更新 Agent 信息
func (r *DeviceRepository) UpdateAgentInfo(ctx context.Context, id primitive.ObjectID, agentURL string) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$set": bson.M{
			"agent_url":  agentURL,
			"updated_at": time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// AddTag 添加标签
func (r *DeviceRepository) AddTag(ctx context.Context, id primitive.ObjectID, tag string) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$addToSet": bson.M{"tags": tag},
		"$set":      bson.M{"updated_at": time.Now()},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// RemoveTag 移除标签
func (r *DeviceRepository) RemoveTag(ctx context.Context, id primitive.ObjectID, tag string) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$pull": bson.M{"tags": tag},
		"$set":  bson.M{"updated_at": time.Now()},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// MoveToGroup 移动到分组
func (r *DeviceRepository) MoveToGroup(ctx context.Context, id primitive.ObjectID, groupID primitive.ObjectID) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$set": bson.M{
			"group_id":   groupID,
			"updated_at": time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// BatchUpdateStatus 批量更新状态
func (r *DeviceRepository) BatchUpdateStatus(ctx context.Context, ids []primitive.ObjectID, status string) error {
	filter := bson.M{"_id": bson.M{"$in": ids}}
	update := bson.M{
		"$set": bson.M{
			"status":     status,
			"updated_at": time.Now(),
		},
	}

	_, err := r.collection.UpdateMany(ctx, filter, update)
	return err
}

// BatchDelete 批量删除
func (r *DeviceRepository) BatchDelete(ctx context.Context, ids []primitive.ObjectID) error {
	filter := bson.M{"_id": bson.M{"$in": ids}}
	_, err := r.collection.DeleteMany(ctx, filter)
	return err
}

// FindByGroupID 查找分组下的设备
func (r *DeviceRepository) FindByGroupID(ctx context.Context, groupID primitive.ObjectID) ([]*model.Device, error) {
	cursor, err := r.collection.Find(ctx, bson.M{"group_id": groupID})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var devices []*model.Device
	if err := cursor.All(ctx, &devices); err != nil {
		return nil, err
	}

	return devices, nil
}

// CreateGroup 创建设备分组
func (r *DeviceRepository) CreateGroup(ctx context.Context, group *model.DeviceGroup) error {
	group.ID = primitive.NewObjectID()
	group.CreatedAt = time.Now()
	group.UpdatedAt = time.Now()

	_, err := r.collection.Database().Collection(database.CollectionDeviceGroups).InsertOne(ctx, group)
	return err
}

// FindGroupByID 查找分组
func (r *DeviceRepository) FindGroupByID(ctx context.Context, id primitive.ObjectID) (*model.DeviceGroup, error) {
	var group model.DeviceGroup
	err := r.collection.Database().Collection(database.CollectionDeviceGroups).FindOne(ctx, bson.M{"_id": id}).Decode(&group)
	if err != nil {
		return nil, err
	}
	return &group, nil
}

// FindGroupsByUserID 查找用户的分组
func (r *DeviceRepository) FindGroupsByUserID(ctx context.Context, userID primitive.ObjectID) ([]*model.DeviceGroup, error) {
	cursor, err := r.collection.Database().Collection(database.CollectionDeviceGroups).Find(ctx, bson.M{"user_id": userID})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var groups []*model.DeviceGroup
	if err := cursor.All(ctx, &groups); err != nil {
		return nil, err
	}

	return groups, nil
}

// UpdateGroup 更新分组
func (r *DeviceRepository) UpdateGroup(ctx context.Context, group *model.DeviceGroup) error {
	group.UpdatedAt = time.Now()

	filter := bson.M{"_id": group.ID}
	update := bson.M{"$set": group}

	result, err := r.collection.Database().Collection(database.CollectionDeviceGroups).UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// DeleteGroup 删除分组
func (r *DeviceRepository) DeleteGroup(ctx context.Context, id primitive.ObjectID) error {
	result, err := r.collection.Database().Collection(database.CollectionDeviceGroups).DeleteOne(ctx, bson.M{"_id": id})
	return checkDeleteResult(result, err)
}

// CountByGroupID 统计分组下的设备数量
func (r *DeviceRepository) CountByGroupID(ctx context.Context, groupID primitive.ObjectID) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{"group_id": groupID})
}

// FindByDeviceID 根据 device_id 字符串查找设备
func (r *DeviceRepository) FindByDeviceID(ctx context.Context, deviceID string) (*model.Device, error) {
	var device model.Device
	err := r.collection.FindOne(ctx, bson.M{"device_id": deviceID}).Decode(&device)
	if err != nil {
		return nil, err
	}
	return &device, nil
}

// FindByDeviceIDAndUserID 根据 device_id 和 user_id 查找设备
func (r *DeviceRepository) FindByDeviceIDAndUserID(ctx context.Context, deviceID string, userID primitive.ObjectID) (*model.Device, error) {
	var device model.Device
	err := r.collection.FindOne(ctx, bson.M{"device_id": deviceID, "user_id": userID}).Decode(&device)
	if err != nil {
		return nil, err
	}
	return &device, nil
}
