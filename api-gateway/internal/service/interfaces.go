package service

import (
	"context"

	"github.com/cloudphone/api-gateway/internal/model"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type DeviceServiceInterface interface {
	CreateDevice(ctx context.Context, userID primitive.ObjectID, req *CreateDeviceRequest) (*model.Device, error)
	GetDevice(ctx context.Context, id, userID primitive.ObjectID) (*model.Device, error)
	UpdateDevice(ctx context.Context, id, userID primitive.ObjectID, req *UpdateDeviceRequest) (*model.Device, error)
	DeleteDevice(ctx context.Context, id, userID primitive.ObjectID) error
	StartDevice(ctx context.Context, id, userID primitive.ObjectID) error
	StopDevice(ctx context.Context, id, userID primitive.ObjectID) error
	RestartDevice(ctx context.Context, id, userID primitive.ObjectID) error
	ListDevices(ctx context.Context, userID primitive.ObjectID, req *ListDevicesRequest) ([]*model.Device, int64, error)
	ConnectDevice(ctx context.Context, id, userID primitive.ObjectID) (*ConnectDeviceResponse, error)
	DisconnectDevice(ctx context.Context, id, userID primitive.ObjectID) error
	GetDeviceByDeviceID(ctx context.Context, deviceID string) (*model.Device, error)
	UpdateDeviceStatus(ctx context.Context, deviceID string, status string) error
}

var _ DeviceServiceInterface = (*DeviceService)(nil)
