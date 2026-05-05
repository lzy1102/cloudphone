// Package service 业务逻辑层
package service

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/repository"
	"github.com/cloudphone/api-gateway/pkg/agent"
	"github.com/cloudphone/api-gateway/pkg/storage"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// DeviceService 设备服务（组合三个子服务，向后兼容）
type DeviceService struct {
	lifecycle  *DeviceLifecycleService
	query      *DeviceQueryService
	connection *DeviceConnectionService
}

// NewDeviceService 创建设备服务
func NewDeviceService(
	deviceRepo *repository.DeviceRepository,
	userRepo *repository.UserRepository,
	proxyRepo *repository.ProxyRepository,
	agentMgr *agent.Manager,
	streamClient *StreamClient,
) *DeviceService {
	return &DeviceService{
		lifecycle:  NewDeviceLifecycleService(deviceRepo, userRepo, proxyRepo, agentMgr),
		query:      NewDeviceQueryService(deviceRepo),
		connection: NewDeviceConnectionService(deviceRepo, agentMgr, streamClient),
	}
}

// SetAgentService 设置 Agent 服务
func (s *DeviceService) SetAgentService(agentService *AgentService) {
	s.lifecycle.SetAgentService(agentService)
}

// SetStreamClient 设置 Stream 客户端
func (s *DeviceService) SetStreamClient(client *StreamClient) {
	s.connection.SetStreamClient(client)
}

// SetDefaultAndroidImage 设置默认 Android 镜像
func (s *DeviceService) SetDefaultAndroidImage(image string) {
	s.lifecycle.SetDefaultAndroidImage(image)
}

// SetStorage 设置存储服务
func (s *DeviceService) SetStorage(stg storage.Storage) {
	s.connection.SetStorage(stg)
}

// ========== 生命周期方法（委托给 DeviceLifecycleService）==========

func (s *DeviceService) CreateDevice(ctx context.Context, userID primitive.ObjectID, req *CreateDeviceRequest) (*model.Device, error) {
	return s.lifecycle.CreateDevice(ctx, userID, req)
}

func (s *DeviceService) DeleteDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	return s.lifecycle.DeleteDevice(ctx, id, userID)
}

func (s *DeviceService) StartDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	return s.lifecycle.StartDevice(ctx, id, userID)
}

func (s *DeviceService) StopDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	return s.lifecycle.StopDevice(ctx, id, userID)
}

func (s *DeviceService) RestartDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	return s.lifecycle.RestartDevice(ctx, id, userID)
}

func (s *DeviceService) BatchStart(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) error {
	return s.lifecycle.BatchStart(ctx, userID, ids)
}

func (s *DeviceService) BatchStop(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) error {
	return s.lifecycle.BatchStop(ctx, userID, ids)
}

func (s *DeviceService) BatchDelete(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) error {
	return s.lifecycle.BatchDelete(ctx, userID, ids)
}

func (s *DeviceService) BatchRestart(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) error {
	return s.lifecycle.BatchRestart(ctx, userID, ids)
}

// ========== 查询方法（委托给 DeviceQueryService）==========

func (s *DeviceService) GetDevice(ctx context.Context, id, userID primitive.ObjectID) (*model.Device, error) {
	return s.query.GetDevice(ctx, id, userID)
}

func (s *DeviceService) UpdateDevice(ctx context.Context, id, userID primitive.ObjectID, req *UpdateDeviceRequest) (*model.Device, error) {
	return s.query.UpdateDevice(ctx, id, userID, req)
}

func (s *DeviceService) ListDevices(ctx context.Context, userID primitive.ObjectID, req *ListDevicesRequest) ([]*model.Device, int64, error) {
	return s.query.ListDevices(ctx, userID, req)
}

func (s *DeviceService) GetDeviceByDeviceID(ctx context.Context, deviceID string) (*model.Device, error) {
	return s.query.GetDeviceByDeviceID(ctx, deviceID)
}

func (s *DeviceService) UpdateDeviceStatus(ctx context.Context, deviceID string, status string) error {
	return s.query.UpdateDeviceStatus(ctx, deviceID, status)
}

func (s *DeviceService) UpdateDeviceStatusWithContainer(ctx context.Context, deviceID, status, containerID string, adbPort, streamPort int) error {
	return s.query.UpdateDeviceStatusWithContainer(ctx, deviceID, status, containerID, adbPort, streamPort)
}

func (s *DeviceService) BatchMoveToGroup(ctx context.Context, userID primitive.ObjectID, deviceIDs []primitive.ObjectID, groupID primitive.ObjectID) error {
	return s.query.BatchMoveToGroup(ctx, userID, deviceIDs, groupID)
}

func (s *DeviceService) BatchAddTags(ctx context.Context, userID primitive.ObjectID, deviceIDs []primitive.ObjectID, tags []string) error {
	return s.query.BatchAddTags(ctx, userID, deviceIDs, tags)
}

func (s *DeviceService) Clone(ctx context.Context, id, userID primitive.ObjectID, name string) (*model.Device, error) {
	return s.query.Clone(ctx, id, userID, name)
}

// ========== 连接控制方法（委托给 DeviceConnectionService）==========

func (s *DeviceService) ConnectDevice(ctx context.Context, id, userID primitive.ObjectID) (*ConnectDeviceResponse, error) {
	return s.connection.ConnectDevice(ctx, id, userID)
}

func (s *DeviceService) DisconnectDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	return s.connection.DisconnectDevice(ctx, id, userID)
}

func (s *DeviceService) GetMetrics(ctx context.Context, id, userID primitive.ObjectID) (*model.DeviceMetrics, error) {
	return s.connection.GetMetrics(ctx, id, userID)
}

func (s *DeviceService) GetScreenshot(ctx context.Context, id, userID primitive.ObjectID) ([]byte, error) {
	return s.connection.GetScreenshot(ctx, id, userID)
}

func (s *DeviceService) BatchCapture(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) (map[string]string, error) {
	return s.connection.BatchCapture(ctx, userID, ids)
}

func (s *DeviceService) PickColor(ctx context.Context, id, userID primitive.ObjectID, x, y int) (*agent.PickColorResponse, error) {
	return s.connection.PickColor(ctx, id, userID, x, y)
}

func (s *DeviceService) PickColors(ctx context.Context, id, userID primitive.ObjectID, points []map[string]int) (*agent.PickColorsResponse, error) {
	return s.connection.PickColors(ctx, id, userID, points)
}

func (s *DeviceService) FindMultiColor(ctx context.Context, id, userID primitive.ObjectID, firstColor, offsetColors string, region []int, threshold float64, colorTolerance int) (*agent.FindMultiColorResponse, error) {
	return s.connection.FindMultiColor(ctx, id, userID, firstColor, offsetColors, region, threshold, colorTolerance)
}

func (s *DeviceService) CmpColorEx(ctx context.Context, id, userID primitive.ObjectID, colorStr string, region []int, sim float64, colorTolerance int) (*agent.FindMultiColorResponse, error) {
	return s.connection.CmpColorEx(ctx, id, userID, colorStr, region, sim, colorTolerance)
}

func (s *DeviceService) Tap(ctx context.Context, id, userID primitive.ObjectID, x, y int) error {
	return s.connection.Tap(ctx, id, userID, x, y)
}

func (s *DeviceService) Swipe(ctx context.Context, id, userID primitive.ObjectID, x1, y1, x2, y2, duration int) error {
	return s.connection.Swipe(ctx, id, userID, x1, y1, x2, y2, duration)
}

func (s *DeviceService) InputText(ctx context.Context, id, userID primitive.ObjectID, text string) error {
	return s.connection.InputText(ctx, id, userID, text)
}

func (s *DeviceService) KeyEvent(ctx context.Context, id, userID primitive.ObjectID, keyCode int) error {
	return s.connection.KeyEvent(ctx, id, userID, keyCode)
}

func (s *DeviceService) BatchControl(ctx context.Context, userID primitive.ObjectID, req *BatchControlRequest) (*BatchControlResponse, error) {
	return s.connection.BatchControl(ctx, userID, req)
}

func (s *DeviceService) SetClipboard(ctx context.Context, id, userID primitive.ObjectID, text string, paste bool) error {
	return s.connection.SetClipboard(ctx, id, userID, text, paste)
}

func (s *DeviceService) GetClipboard(ctx context.Context, id, userID primitive.ObjectID) error {
	return s.connection.GetClipboard(ctx, id, userID)
}

func (s *DeviceService) RotateDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	return s.connection.RotateDevice(ctx, id, userID)
}

func (s *DeviceService) MockLocation(ctx context.Context, id, userID primitive.ObjectID, latitude, longitude float64) error {
	return s.connection.MockLocation(ctx, id, userID, latitude, longitude)
}

func (s *DeviceService) UploadFile(ctx context.Context, deviceID, userID primitive.ObjectID, file io.Reader, filename string, fileSize int64, remotePath string) (map[string]interface{}, error) {
	return s.connection.UploadFile(ctx, deviceID, userID, file, filename, fileSize, remotePath)
}

func (s *DeviceService) ListFiles(ctx context.Context, deviceID, userID primitive.ObjectID, dir string) ([]*model.FileInfo, error) {
	return s.connection.ListFiles(ctx, deviceID, userID, dir)
}

func (s *DeviceService) DeleteFile(ctx context.Context, deviceID, userID primitive.ObjectID, filePath string) error {
	return s.connection.DeleteFile(ctx, deviceID, userID, filePath)
}

func (s *DeviceService) DownloadFile(ctx context.Context, deviceID, userID primitive.ObjectID, filePath string) (string, error) {
	return s.connection.DownloadFile(ctx, deviceID, userID, filePath)
}

func (s *DeviceService) StartRecording(ctx context.Context, id, userID primitive.ObjectID) error {
	return s.connection.StartRecording(ctx, id, userID)
}

func (s *DeviceService) StopRecording(ctx context.Context, id, userID primitive.ObjectID) (string, error) {
	return s.connection.StopRecording(ctx, id, userID)
}

func (s *DeviceService) GetRecordings(ctx context.Context, id, userID primitive.ObjectID) ([]*model.Recording, error) {
	return s.connection.GetRecordings(ctx, id, userID)
}

func (s *DeviceService) CreateSchedule(ctx context.Context, deviceID, userID primitive.ObjectID, schedule *model.Schedule) error {
	return s.connection.CreateSchedule(ctx, deviceID, userID, schedule)
}

func (s *DeviceService) GetSchedule(ctx context.Context, deviceID primitive.ObjectID) (*model.Schedule, error) {
	return s.connection.GetSchedule(ctx, deviceID)
}

func (s *DeviceService) DeleteSchedule(ctx context.Context, deviceID primitive.ObjectID) error {
	return s.connection.DeleteSchedule(ctx, deviceID)
}

// generateDeviceID 生成设备ID
func generateDeviceID() string {
	return fmt.Sprintf("D%s", strings.ToUpper(primitive.NewObjectID().Hex()[:8]))
}
