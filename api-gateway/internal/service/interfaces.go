package service

import (
	"context"
	"io"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/pkg/agent"
	"github.com/cloudphone/api-gateway/pkg/storage"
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

// AppMarketServiceInterface 应用市场服务接口
type AppMarketServiceInterface interface {
	InstallApp(ctx context.Context, userID primitive.ObjectID, fileID primitive.ObjectID, deviceID primitive.ObjectID) (*agent.AppInstallResponse, error)
	InstallAppByDeviceID(ctx context.Context, userID primitive.ObjectID, fileID primitive.ObjectID, deviceIDStr string) (*agent.AppInstallResponse, error)
	AsyncInstallApp(ctx context.Context, userID primitive.ObjectID, fileID primitive.ObjectID, deviceIDStr string, taskMgr *BackgroundTaskManager) (*BackgroundTask, error)
	UninstallApp(ctx context.Context, userID primitive.ObjectID, deviceID primitive.ObjectID, packageName string) error
	UninstallAppByDeviceID(ctx context.Context, userID primitive.ObjectID, deviceIDStr string, packageName string) error
	ListInstalledApps(ctx context.Context, userID primitive.ObjectID, deviceID primitive.ObjectID) ([]string, error)
	ListInstalledAppsByDeviceID(ctx context.Context, userID primitive.ObjectID, deviceIDStr string) ([]string, error)
	SetStorage(st storage.Storage)
	SetBucketName(name string)
}

var _ AppMarketServiceInterface = (*AppMarketService)(nil)

// FileLibraryServiceInterface 文件库服务接口
type FileLibraryServiceInterface interface {
	Upload(ctx context.Context, userID primitive.ObjectID, fileReader io.Reader, filename string, fileSize int64) (*model.FileLibraryItem, error)
	List(ctx context.Context, userID primitive.ObjectID, req *ListFileLibraryRequest) ([]*model.FileLibraryItem, int64, error)
	Delete(ctx context.Context, userID primitive.ObjectID, id primitive.ObjectID) error
	FindByIDForUser(ctx context.Context, userID primitive.ObjectID, id primitive.ObjectID) (*model.FileLibraryItem, error)
	PushToDevice(ctx context.Context, userID primitive.ObjectID, fileID primitive.ObjectID, deviceID primitive.ObjectID, remotePath string) (map[string]interface{}, error)
	AsyncPushFile(ctx context.Context, userID primitive.ObjectID, fileID primitive.ObjectID, deviceIDStr string, remotePath string, taskMgr *BackgroundTaskManager) (*BackgroundTask, error)
}

var _ FileLibraryServiceInterface = (*FileLibraryService)(nil)
