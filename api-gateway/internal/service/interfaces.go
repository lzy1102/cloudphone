package service

import (
	"context"
	"io"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/pkg/agent"
	"github.com/cloudphone/api-gateway/pkg/storage"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// DeviceLifecycleServiceInterface 设备生命周期服务接口
type DeviceLifecycleServiceInterface interface {
	CreateDevice(ctx context.Context, userID primitive.ObjectID, req *CreateDeviceRequest) (*model.Device, error)
	DeleteDevice(ctx context.Context, id, userID primitive.ObjectID) error
	StartDevice(ctx context.Context, id, userID primitive.ObjectID) error
	StopDevice(ctx context.Context, id, userID primitive.ObjectID) error
	RestartDevice(ctx context.Context, id, userID primitive.ObjectID) error
	BatchStart(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) error
	BatchStop(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) error
	BatchDelete(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) error
	BatchRestart(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) error
}

var _ DeviceLifecycleServiceInterface = (*DeviceLifecycleService)(nil)

// DeviceQueryServiceInterface 设备查询服务接口
type DeviceQueryServiceInterface interface {
	GetDevice(ctx context.Context, id, userID primitive.ObjectID) (*model.Device, error)
	UpdateDevice(ctx context.Context, id, userID primitive.ObjectID, req *UpdateDeviceRequest) (*model.Device, error)
	ListDevices(ctx context.Context, userID primitive.ObjectID, req *ListDevicesRequest) ([]*model.Device, int64, error)
	GetDeviceByDeviceID(ctx context.Context, deviceID string) (*model.Device, error)
	UpdateDeviceStatus(ctx context.Context, deviceID string, status string) error
	UpdateDeviceStatusWithContainer(ctx context.Context, deviceID, status, containerID string, adbPort, streamPort int) error
	BatchMoveToGroup(ctx context.Context, userID primitive.ObjectID, deviceIDs []primitive.ObjectID, groupID primitive.ObjectID) error
	BatchAddTags(ctx context.Context, userID primitive.ObjectID, deviceIDs []primitive.ObjectID, tags []string) error
	Clone(ctx context.Context, id, userID primitive.ObjectID, name string) (*model.Device, error)
}

var _ DeviceQueryServiceInterface = (*DeviceQueryService)(nil)

// DeviceConnectionServiceInterface 设备连接服务接口
type DeviceConnectionServiceInterface interface {
	ConnectDevice(ctx context.Context, id, userID primitive.ObjectID) (*ConnectDeviceResponse, error)
	DisconnectDevice(ctx context.Context, id, userID primitive.ObjectID) error
	GetMetrics(ctx context.Context, id, userID primitive.ObjectID) (*model.DeviceMetrics, error)
	GetScreenshot(ctx context.Context, id, userID primitive.ObjectID) ([]byte, error)
	BatchCapture(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) (map[string]string, error)
	PickColor(ctx context.Context, id, userID primitive.ObjectID, x, y int) (*agent.PickColorResponse, error)
	PickColors(ctx context.Context, id, userID primitive.ObjectID, points []map[string]int) (*agent.PickColorsResponse, error)
	FindMultiColor(ctx context.Context, id, userID primitive.ObjectID, firstColor, offsetColors string, region []int, threshold float64, colorTolerance int) (*agent.FindMultiColorResponse, error)
	Tap(ctx context.Context, id, userID primitive.ObjectID, x, y int) error
	Swipe(ctx context.Context, id, userID primitive.ObjectID, x1, y1, x2, y2, duration int) error
	InputText(ctx context.Context, id, userID primitive.ObjectID, text string) error
	KeyEvent(ctx context.Context, id, userID primitive.ObjectID, keyCode int) error
	BatchControl(ctx context.Context, userID primitive.ObjectID, req *BatchControlRequest) (*BatchControlResponse, error)
	SetClipboard(ctx context.Context, id, userID primitive.ObjectID, text string, paste bool) error
	GetClipboard(ctx context.Context, id, userID primitive.ObjectID) error
	RotateDevice(ctx context.Context, id, userID primitive.ObjectID) error
	MockLocation(ctx context.Context, id, userID primitive.ObjectID, latitude, longitude float64) error
	UploadFile(ctx context.Context, deviceID, userID primitive.ObjectID, file io.Reader, filename string, fileSize int64, remotePath string) (map[string]interface{}, error)
	ListFiles(ctx context.Context, deviceID, userID primitive.ObjectID, dir string) ([]*model.FileInfo, error)
	DeleteFile(ctx context.Context, deviceID, userID primitive.ObjectID, filePath string) error
}

var _ DeviceConnectionServiceInterface = (*DeviceConnectionService)(nil)

// DeviceServiceInterface 设备服务接口（组合接口，向后兼容）
type DeviceServiceInterface interface {
	DeviceLifecycleServiceInterface
	DeviceQueryServiceInterface
	DeviceConnectionServiceInterface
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
	ListAll(ctx context.Context, req *ListFileLibraryRequest) ([]*model.FileLibraryItem, int64, error)
	Delete(ctx context.Context, userID primitive.ObjectID, id primitive.ObjectID) error
	DeleteAny(ctx context.Context, id primitive.ObjectID) error
	FindByIDForUser(ctx context.Context, userID primitive.ObjectID, id primitive.ObjectID) (*model.FileLibraryItem, error)
	PushToDevice(ctx context.Context, userID primitive.ObjectID, fileID primitive.ObjectID, deviceID primitive.ObjectID, remotePath string) (map[string]interface{}, error)
	AsyncPushFile(ctx context.Context, userID primitive.ObjectID, fileID primitive.ObjectID, deviceIDStr string, remotePath string, taskMgr *BackgroundTaskManager) (*BackgroundTask, error)
	UpdateCategory(ctx context.Context, userID primitive.ObjectID, id primitive.ObjectID, category string) error
	UpdateCategoryAny(ctx context.Context, id primitive.ObjectID, category string) error
	UpdateFileType(ctx context.Context, id primitive.ObjectID, fileType string) error
}

var _ FileLibraryServiceInterface = (*FileLibraryService)(nil)

// DeviceRepositoryInterface 设备仓库接口
type DeviceRepositoryInterface interface {
	Create(ctx context.Context, device *model.Device) error
	FindByID(ctx context.Context, id primitive.ObjectID) (*model.Device, error)
	FindByIDAndUserID(ctx context.Context, id, userID primitive.ObjectID) (*model.Device, error)
	FindByDeviceID(ctx context.Context, deviceID string) (*model.Device, error)
	FindByDeviceIDAndUserID(ctx context.Context, deviceID string, userID primitive.ObjectID) (*model.Device, error)
	Update(ctx context.Context, device *model.Device) error
	Delete(ctx context.Context, id primitive.ObjectID) error
	List(ctx context.Context, filter bson.M, page, pageSize int64) ([]*model.Device, int64, error)
	CountByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error)
	CountRunningByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error)
}

// AgentManagerInterface Agent 管理器接口
type AgentManagerInterface interface {
	SelectAgent() (*agent.AgentInfo, error)
	Client() agent.AgentClientInterface
	GetAgent(agentID string) (*agent.AgentInfo, bool)
}

// StreamClientInterface Stream 客户端接口
type StreamClientInterface interface {
	GenerateSessionTokens(ctx context.Context, deviceID, userID, agentID string, expiry time.Duration) (*SessionTokens, error)
	ReleaseDeviceLock(ctx context.Context, deviceID, sessionID string) error
	RefreshDeviceLock(ctx context.Context, deviceID, sessionID string, ttl time.Duration) error
}

// UserRepositoryInterface 用户仓库接口
type UserRepositoryInterface interface {
	FindByID(ctx context.Context, id primitive.ObjectID) (*model.User, error)
}

// ProxyRepositoryInterface 代理仓库接口
type ProxyRepositoryInterface interface {
	UpdateUsageStatus(ctx context.Context, id primitive.ObjectID, isUsed bool, deviceID *primitive.ObjectID, deviceName string) error
}
