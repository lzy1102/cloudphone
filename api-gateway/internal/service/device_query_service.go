// Package service 业务逻辑层
package service

import (
	"context"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// DeviceQueryService 设备查询服务（查询、列表、更新、标签/分组管理）
type DeviceQueryService struct {
	deviceRepo DeviceRepositoryInterface
}

// NewDeviceQueryService 创建设备查询服务
func NewDeviceQueryService(deviceRepo DeviceRepositoryInterface) *DeviceQueryService {
	return &DeviceQueryService{deviceRepo: deviceRepo}
}

// UpdateDeviceRequest 更新设备请求
type UpdateDeviceRequest struct {
	Name     string              `json:"name,omitempty"`
	GroupID  *primitive.ObjectID `json:"group_id,omitempty"`
	Platform string              `json:"platform,omitempty" binding:"omitempty,oneof=android ios"`
	Config   *model.DeviceConfig `json:"config,omitempty"`
	Proxy    *model.DeviceProxy  `json:"proxy,omitempty"`
	Tags     []string            `json:"tags,omitempty"`
}

// ListDevicesRequest 列出设备请求
type ListDevicesRequest struct {
	Status   string              `form:"status"`
	Platform string              `form:"platform"`
	GroupID  *primitive.ObjectID `form:"group_id"`
	Tags     []string            `form:"tags"`
	Search   string              `form:"search"`
	Page     int64               `form:"page"`
	PageSize int64               `form:"page_size"`
}

// GetDevice 获取设备
func (s *DeviceQueryService) GetDevice(ctx context.Context, id, userID primitive.ObjectID) (*model.Device, error) {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}
	return device, nil
}

// UpdateDevice 更新设备
func (s *DeviceQueryService) UpdateDevice(ctx context.Context, id, userID primitive.ObjectID, req *UpdateDeviceRequest) (*model.Device, error) {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}

	if req.Name != "" {
		device.Name = req.Name
	}
	if req.Platform != "" {
		device.Platform = req.Platform
	}
	if req.GroupID != nil {
		device.GroupID = *req.GroupID
	}
	if req.Config != nil {
		device.Config = req.Config
	}
	if req.Proxy != nil {
		device.Proxy = req.Proxy
	}
	if req.Tags != nil {
		device.Tags = req.Tags
	}
	device.UpdatedAt = time.Now()

	if err := s.deviceRepo.Update(ctx, device); err != nil {
		return nil, err
	}
	return device, nil
}

// ListDevices 列出设备
func (s *DeviceQueryService) ListDevices(ctx context.Context, userID primitive.ObjectID, req *ListDevicesRequest) ([]*model.Device, int64, error) {
	filter := bson.M{"user_id": userID}

	if req.Status != "" {
		filter["status"] = req.Status
	}
	if req.Platform != "" {
		filter["platform"] = req.Platform
	}
	if req.GroupID != nil {
		filter["group_id"] = req.GroupID
	}
	if len(req.Tags) > 0 {
		filter["tags"] = bson.M{"$all": req.Tags}
	}
	if req.Search != "" {
		filter["$or"] = bson.A{
			bson.M{"name": bson.M{"$regex": req.Search, "$options": "i"}},
			bson.M{"device_id": bson.M{"$regex": req.Search, "$options": "i"}},
		}
	}

	return s.deviceRepo.List(ctx, filter, req.Page, req.PageSize)
}

// GetDeviceByDeviceID 通过设备ID字符串获取设备
func (s *DeviceQueryService) GetDeviceByDeviceID(ctx context.Context, deviceID string) (*model.Device, error) {
	return s.deviceRepo.FindByDeviceID(ctx, deviceID)
}

// UpdateDeviceStatus 更新设备状态
func (s *DeviceQueryService) UpdateDeviceStatus(ctx context.Context, deviceID string, status string) error {
	device, err := s.deviceRepo.FindByDeviceID(ctx, deviceID)
	if err != nil {
		return err
	}
	device.Status = status
	return s.deviceRepo.Update(ctx, device)
}

func (s *DeviceQueryService) UpdateDeviceStatusWithContainer(ctx context.Context, deviceID, status, containerID string, adbPort, streamPort int) error {
	device, err := s.deviceRepo.FindByDeviceID(ctx, deviceID)
	if err != nil {
		return err
	}
	device.Status = status
	if containerID != "" {
		device.ContainerID = containerID
	}
	if adbPort > 0 {
		device.ADBPort = adbPort
	}
	if streamPort > 0 {
		device.StreamPort = streamPort
	}
	device.UpdatedAt = time.Now()
	return s.deviceRepo.Update(ctx, device)
}

// BatchMoveToGroup 批量移动到分组
func (s *DeviceQueryService) BatchMoveToGroup(ctx context.Context, userID primitive.ObjectID, deviceIDs []primitive.ObjectID, groupID primitive.ObjectID) error {
	for _, id := range deviceIDs {
		device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
		if err != nil {
			continue
		}
		device.GroupID = groupID
		device.UpdatedAt = time.Now()
		_ = s.deviceRepo.Update(ctx, device)
	}
	return nil
}

// BatchAddTags 批量添加标签
func (s *DeviceQueryService) BatchAddTags(ctx context.Context, userID primitive.ObjectID, deviceIDs []primitive.ObjectID, tags []string) error {
	for _, id := range deviceIDs {
		device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
		if err != nil {
			continue
		}
		device.Tags = append(device.Tags, tags...)
		device.UpdatedAt = time.Now()
		_ = s.deviceRepo.Update(ctx, device)
	}
	return nil
}

// Clone 克隆设备
func (s *DeviceQueryService) Clone(ctx context.Context, id, userID primitive.ObjectID, name string) (*model.Device, error) {
	// TODO: Implement device cloning
	return nil, apperrors.ErrBadRequest
}
