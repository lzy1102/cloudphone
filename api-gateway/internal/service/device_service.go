// Package service 业务逻辑层
package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/repository"
	"github.com/cloudphone/api-gateway/pkg/agent"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"github.com/cloudphone/api-gateway/pkg/storage"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// DeviceService 设备服务
type DeviceService struct {
	deviceRepo          *repository.DeviceRepository
	userRepo            *repository.UserRepository
	proxyRepo           *repository.ProxyRepository
	agentMgr            *agent.Manager
	agentService        *AgentService
	streamClient        *StreamClient
	defaultAndroidImage string
	storage             storage.Storage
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
		deviceRepo:   deviceRepo,
		userRepo:     userRepo,
		proxyRepo:    proxyRepo,
		agentMgr:     agentMgr,
		streamClient: streamClient,
	}
}

// SetAgentService 设置 Agent 服务（用于高级调度）
func (s *DeviceService) SetAgentService(agentService *AgentService) {
	s.agentService = agentService
}

// SetStreamClient 设置 Stream 客户端（可选）
func (s *DeviceService) SetStreamClient(client *StreamClient) {
	s.streamClient = client
}

// SetDefaultAndroidImage 设置默认 Android 镜像
func (s *DeviceService) SetDefaultAndroidImage(image string) {
	s.defaultAndroidImage = image
}

// SetStorage 设置存储服务
func (s *DeviceService) SetStorage(stg storage.Storage) {
	s.storage = stg
}

// CreateDeviceRequest 创建设备请求
type CreateDeviceRequest struct {
	Name      string              `json:"name" binding:"required,min=2,max=50"`
	GroupID   *primitive.ObjectID `json:"group_id,omitempty"`
	Platform  string              `json:"platform" binding:"omitempty,oneof=android ios"` // android (默认), ios
	Config    model.DeviceConfig  `json:"config"`
	Proxy     *model.DeviceProxy  `json:"proxy,omitempty"`
	Tags      []string            `json:"tags,omitempty"`
	AutoStart bool                `json:"auto_start"` // 创建后自动启动
}

// CreateDevice 创建设备
func (s *DeviceService) CreateDevice(ctx context.Context, userID primitive.ObjectID, req *CreateDeviceRequest) (*model.Device, error) {
	// 检查配额
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, apperrors.ErrUserNotFound
	}

	count, err := s.deviceRepo.CountByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if count >= int64(user.Quota.MaxDevices) {
		return nil, apperrors.ErrQuotaExceeded
	}

	if req.AutoStart {
		runningCount, err := s.deviceRepo.CountRunningByUserID(ctx, userID)
		if err != nil {
			return nil, err
		}
		if runningCount >= int64(user.Quota.MaxRunningDevices) {
			return nil, apperrors.ErrRunningLimitExceeded.WithMessage(
				fmt.Sprintf("同时运行设备数已达上限（当前 %d/%d），无法创建并启动新设备", runningCount, user.Quota.MaxRunningDevices),
			)
		}
	}

	// 确定平台类型 (默认为 android)
	platform := req.Platform
	if platform == "" {
		platform = model.PlatformAndroid
	}

	// 选择一个可用的 Agent (优先使用高级调度器)
	var agentID string
	var agentHost string

	// 构建平台标签要求 - iOS 设备需要路由到 iOS Agents
	platformLabels := map[string]string{"platform": platform}

	if s.agentService != nil {
		// 使用高级调度器，带平台标签过滤
		agentModel, err := s.agentService.SelectBestAgentWithLabels(ctx, platformLabels)
		if err != nil {
			return nil, apperrors.ErrAgentUnavailable
		}
		agentID = agentModel.AgentID
		agentHost = agentModel.Host
	} else {
		// 回退到简单调度 (不支持平台过滤)
		agentInfo, err := s.agentMgr.SelectAgent()
		if err != nil {
			return nil, apperrors.ErrAgentUnavailable
		}
		agentID = agentInfo.AgentID
		agentHost = agentInfo.Host
	}

	// 创建设备模型
	device := &model.Device{
		DeviceID:  generateDeviceID(),
		UserID:    userID,
		Name:      req.Name,
		Platform:  platform, // 使用已确定默认值的 platform 变量
		Status:    model.DeviceStatusCreating,
		AgentID:   agentID,
		AgentURL:  agentHost,
		Config:    &req.Config,
		Proxy:     req.Proxy,
		Tags:      req.Tags,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	// 处理可选的 GroupID
	if req.GroupID != nil {
		device.GroupID = *req.GroupID
	}

	// 保存到数据库
	if err := s.deviceRepo.Create(ctx, device); err != nil {
		return nil, err
	}

	// 发送创建命令到 Agent
	agentReq := &agent.DeviceRequest{
		DeviceID: device.DeviceID,
		UserID:   userID.Hex(),
		Name:     req.Name,
		Platform: platform, // 传递平台类型 (已确保有默认值)
		Config: map[string]interface{}{
			"cpu":     req.Config.CPU,
			"memory":  req.Config.Memory,
			"storage": req.Config.Storage,
			"width":   req.Config.Width,
			"height":  req.Config.Height,
			"dpi":     req.Config.DPI,
		},
	}

	// 添加平台特定配置
	if platform == model.PlatformIOS {
		// iOS 设备使用 VZVirtualMachine
		agentReq.Config["platform"] = "ios"
		// 优先使用 OSVersion，回退到 AndroidVersion (兼容旧数据)
		osVersion := req.Config.OSVersion
		if osVersion == "" {
			osVersion = req.Config.AndroidVersion
		}
		if osVersion == "" {
			osVersion = "17.0" // iOS 默认版本
		}
		agentReq.Config["os_version"] = osVersion
	} else {
		// Android 设备使用 Docker + redroid
		agentReq.Config["platform"] = "android"
		androidVersion := req.Config.AndroidVersion
		if androidVersion == "" {
			androidVersion = req.Config.OSVersion
		}
		if androidVersion == "" {
			androidVersion = "12" // Android 默认版本
		}
		agentReq.Config["android_version"] = androidVersion
		agentReq.Config["android_image"] = s.defaultAndroidImage
	}

	// 添加代理配置
	if req.Proxy != nil && req.Proxy.Enabled {
		agentReq.Config["proxy_enabled"] = true
		if req.Proxy.URL != "" {
			agentReq.Config["proxy_url"] = req.Proxy.URL
		}
		if req.Proxy.DNS != "" {
			agentReq.Config["proxy_dns"] = req.Proxy.DNS
		}
	}

	agentResp, err := s.agentMgr.Client().CreateDevice(ctx, agentID, agentReq)
	if err != nil {
		// 回滚数据库操作
		_ = s.deviceRepo.Delete(ctx, device.ID)
		return nil, apperrors.ErrAgentUnavailable
	}

	if agentResp.Error != "" {
		_ = s.deviceRepo.Delete(ctx, device.ID)
		return nil, fmt.Errorf("agent error: %s", agentResp.Error)
	}

	// 更新设备信息
	device.ContainerID = agentResp.ContainerID
	device.ADBPort = agentResp.ADBPort
	device.StreamPort = agentResp.StreamPort
	device.Status = model.DeviceStatusStopped
	device.UpdatedAt = time.Now()

	if err := s.deviceRepo.Update(ctx, device); err != nil {
		return nil, err
	}

	// 更新代理使用状态
	if req.Proxy != nil && req.Proxy.Enabled && req.Proxy.ProxyID != "" {
		proxyOID, err := primitive.ObjectIDFromHex(req.Proxy.ProxyID)
		if err == nil && s.proxyRepo != nil {
			_ = s.proxyRepo.UpdateUsageStatus(ctx, proxyOID, true, &device.ID, device.Name)
		}
	}

	// 自动启动设备
	if req.AutoStart {
		if err := s.startDeviceInternal(ctx, device, user); err != nil {
			appErr := apperrors.GetAppError(err)
			device.AutoStartError = appErr.Message
		} else {
			device.Status = model.DeviceStatusRunning
			now := time.Now()
			device.StartedAt = &now
		}
	}

	return device, nil
}

// GetDevice 获取设备
func (s *DeviceService) GetDevice(ctx context.Context, id, userID primitive.ObjectID) (*model.Device, error) {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}
	return device, nil
}

// UpdateDevice 更新设备
func (s *DeviceService) UpdateDevice(ctx context.Context, id, userID primitive.ObjectID, req *UpdateDeviceRequest) (*model.Device, error) {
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

// DeleteDevice 删除设备
func (s *DeviceService) DeleteDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

	// 检查设备状态
	if device.Status == model.DeviceStatusRunning {
		// 先停止设备
		if _, err := s.agentMgr.Client().StopDevice(ctx, device.AgentID, device.DeviceID); err != nil {
			// 忽略错误，继续删除
		}
	}

	// 发送删除命令到 Agent
	if err := s.agentMgr.Client().DeleteDevice(ctx, device.AgentID, device.DeviceID); err != nil {
		return err
	}

	// 释放代理
	if device.Proxy != nil && device.Proxy.Enabled && device.Proxy.ProxyID != "" && s.proxyRepo != nil {
		proxyOID, err := primitive.ObjectIDFromHex(device.Proxy.ProxyID)
		if err == nil {
			_ = s.proxyRepo.UpdateUsageStatus(ctx, proxyOID, false, nil, "")
		}
	}

	return s.deviceRepo.Delete(ctx, id)
}

// StartDevice 启动设备
func (s *DeviceService) StartDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

	// 检查设备状态
	if device.Status == model.DeviceStatusRunning {
		return apperrors.ErrDeviceAlreadyRunning
	}

	// 检查用户余额
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}

	if user.Balance.Minutes <= 0 {
		return apperrors.ErrInsufficientBalance
	}

	// 检查运行设备数量限制
	runningCount, err := s.deviceRepo.CountRunningByUserID(ctx, userID)
	if err != nil {
		return err
	}

	if runningCount >= int64(user.Quota.MaxRunningDevices) {
		return apperrors.ErrRunningLimitExceeded.WithMessage(
			fmt.Sprintf("同时运行设备数已达上限（当前 %d/%d）", runningCount, user.Quota.MaxRunningDevices),
		)
	}

	// 发送启动命令到 Agent
	if _, err := s.agentMgr.Client().StartDevice(ctx, device.AgentID, device.DeviceID); err != nil {
		return apperrors.ErrAgentUnavailable
	}

	// 更新设备状态
	device.Status = model.DeviceStatusRunning
	now := time.Now()
	device.StartedAt = &now
	device.UpdatedAt = time.Now()

	return s.deviceRepo.Update(ctx, device)
}

// startDeviceInternal 内部启动设备方法（复用已获取的 device 和 user）
func (s *DeviceService) startDeviceInternal(ctx context.Context, device *model.Device, user *model.User) error {
	// 检查设备状态
	if device.Status == model.DeviceStatusRunning {
		return apperrors.ErrDeviceAlreadyRunning
	}

	// 检查用户余额
	if user.Balance.Minutes <= 0 {
		return apperrors.ErrInsufficientBalance
	}

	// 检查运行设备数量限制
	runningCount, err := s.deviceRepo.CountRunningByUserID(ctx, device.UserID)
	if err != nil {
		return err
	}

	if runningCount >= int64(user.Quota.MaxRunningDevices) {
		return apperrors.ErrRunningLimitExceeded.WithMessage(
			fmt.Sprintf("同时运行设备数已达上限（当前 %d/%d）", runningCount, user.Quota.MaxRunningDevices),
		)
	}

	// 发送启动命令到 Agent
	if _, err := s.agentMgr.Client().StartDevice(ctx, device.AgentID, device.DeviceID); err != nil {
		return apperrors.ErrAgentUnavailable
	}

	// 更新设备状态
	device.Status = model.DeviceStatusRunning
	now := time.Now()
	device.StartedAt = &now
	device.UpdatedAt = time.Now()

	return s.deviceRepo.Update(ctx, device)
}

// StopDevice 停止设备
func (s *DeviceService) StopDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

	// 检查设备状态
	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}

	// 发送停止命令到 Agent
	if _, err := s.agentMgr.Client().StopDevice(ctx, device.AgentID, device.DeviceID); err != nil {
		return apperrors.ErrAgentUnavailable
	}

	// 更新设备状态
	device.Status = model.DeviceStatusStopped
	now := time.Now()
	device.StoppedAt = &now
	device.UpdatedAt = time.Now()

	return s.deviceRepo.Update(ctx, device)
}

// RestartDevice 重启设备
func (s *DeviceService) RestartDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}

	// 发送重启命令到 Agent
	if _, err := s.agentMgr.Client().RestartDevice(ctx, device.AgentID, device.DeviceID); err != nil {
		return apperrors.ErrAgentUnavailable
	}

	device.UpdatedAt = time.Now()
	return s.deviceRepo.Update(ctx, device)
}

// ListDevices 列出设备
func (s *DeviceService) ListDevices(ctx context.Context, userID primitive.ObjectID, req *ListDevicesRequest) ([]*model.Device, int64, error) {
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

// UpdateDeviceRequest 更新设备请求
type UpdateDeviceRequest struct {
	Name    string              `json:"name,omitempty"`
	GroupID *primitive.ObjectID `json:"group_id,omitempty"`
	Platform string             `json:"platform,omitempty" binding:"omitempty,oneof=android ios"` // android, ios
	Config  *model.DeviceConfig `json:"config,omitempty"`
	Proxy   *model.DeviceProxy  `json:"proxy,omitempty"`
	Tags    []string            `json:"tags,omitempty"`
}

// ListDevicesRequest 列出设备请求
type ListDevicesRequest struct {
	Status   string              `form:"status"`
	Platform string              `form:"platform"` // android, ios
	GroupID  *primitive.ObjectID `form:"group_id"`
	Tags     []string            `form:"tags"`
	Search   string              `form:"search"`
	Page     int64               `form:"page"`
	PageSize int64               `form:"page_size"`
}

// GetMetrics 获取设备指标
func (s *DeviceService) GetMetrics(ctx context.Context, id, userID primitive.ObjectID) (*model.DeviceMetrics, error) {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}

	// 从 Agent 获取指标
	metrics, err := s.agentMgr.Client().GetMetrics(ctx, device.AgentID, device.DeviceID)
	if err != nil {
		// 返回缓存指标
		return device.Metrics, nil
	}

	// 更新设备指标
	device.Metrics = &model.DeviceMetrics{
		CPUPercent:  metrics.CPUPercent,
		MemoryUsage: metrics.MemoryUsage,
		MemoryLimit: metrics.MemoryLimit,
		NetworkRx:   metrics.NetworkRx,
		NetworkTx:   metrics.NetworkTx,
		UpdatedAt:   time.Now(),
	}
	_ = s.deviceRepo.Update(ctx, device)

	return device.Metrics, nil
}

// GetScreenshot 获取设备截图
func (s *DeviceService) GetScreenshot(ctx context.Context, id, userID primitive.ObjectID) ([]byte, error) {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}

	if device.Status != model.DeviceStatusRunning {
		return nil, apperrors.ErrDeviceNotRunning
	}

	// 从 Agent 获取截图
	resp, err := s.agentMgr.Client().GetScreenshot(ctx, device.AgentID, device.DeviceID)
	if err != nil {
		return nil, apperrors.ErrAgentUnavailable
	}

	if !resp.Success {
		return nil, fmt.Errorf("screenshot failed: %s", resp.Error)
	}

	return resp.Data, nil
}

// PickColor 取色 - 获取屏幕指定位置的像素颜色
func (s *DeviceService) PickColor(ctx context.Context, id, userID primitive.ObjectID, x, y int) (*agent.PickColorResponse, error) {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}

	if device.Status != model.DeviceStatusRunning {
		return nil, apperrors.ErrDeviceNotRunning
	}

	resp, err := s.agentMgr.Client().PickColor(ctx, device.AgentID, device.DeviceID, x, y)
	if err != nil {
		return nil, apperrors.ErrAgentUnavailable
	}

	return resp, nil
}

// PickColors 多点取色 - 获取屏幕多个位置的像素颜色
func (s *DeviceService) PickColors(ctx context.Context, id, userID primitive.ObjectID, points []map[string]int) (*agent.PickColorsResponse, error) {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}

	if device.Status != model.DeviceStatusRunning {
		return nil, apperrors.ErrDeviceNotRunning
	}

	resp, err := s.agentMgr.Client().PickColors(ctx, device.AgentID, device.DeviceID, points)
	if err != nil {
		return nil, apperrors.ErrAgentUnavailable
	}

	return resp, nil
}

// FindMultiColor 多点找色 - 在屏幕中查找颜色组合
func (s *DeviceService) FindMultiColor(ctx context.Context, id, userID primitive.ObjectID, firstColor, offsetColors string, region []int, threshold float64, colorTolerance int) (*agent.FindMultiColorResponse, error) {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}

	if device.Status != model.DeviceStatusRunning {
		return nil, apperrors.ErrDeviceNotRunning
	}

	resp, err := s.agentMgr.Client().FindMultiColor(ctx, device.AgentID, device.DeviceID, firstColor, offsetColors, region, threshold, colorTolerance)
	if err != nil {
		return nil, apperrors.ErrAgentUnavailable
	}

	return resp, nil
}

// BatchStart 批量启动设备
func (s *DeviceService) BatchStart(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) error {
	// 检查用户余额和配额
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}

	runningCount, _ := s.deviceRepo.CountRunningByUserID(ctx, userID)
	if runningCount+int64(len(ids)) > int64(user.Quota.MaxRunningDevices) {
		return apperrors.ErrRunningLimitExceeded.WithMessage(
			fmt.Sprintf("同时运行设备数已达上限（当前 %d + 新增 %d > 上限 %d）", runningCount, len(ids), user.Quota.MaxRunningDevices),
		)
	}

	// 启动每个设备
	for _, id := range ids {
		if err := s.StartDevice(ctx, id, userID); err != nil {
			// 记录错误但继续启动其他设备
			fmt.Printf("Failed to start device %s: %v\n", id.Hex(), err)
		}
	}

	return nil
}

// BatchStop 批量停止设备
func (s *DeviceService) BatchStop(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) error {
	for _, id := range ids {
		if err := s.StopDevice(ctx, id, userID); err != nil {
			fmt.Printf("Failed to stop device %s: %v\n", id.Hex(), err)
		}
	}
	return nil
}

// BatchDelete 批量删除设备
func (s *DeviceService) BatchDelete(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) error {
	for _, id := range ids {
		if err := s.DeleteDevice(ctx, id, userID); err != nil {
			fmt.Printf("Failed to delete device %s: %v\n", id.Hex(), err)
		}
	}
	return nil
}

// BatchRestart 批量重启设备
func (s *DeviceService) BatchRestart(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) error {
	for _, id := range ids {
		if err := s.RestartDevice(ctx, id, userID); err != nil {
			fmt.Printf("Failed to restart device %s: %v\n", id.Hex(), err)
		}
	}
	return nil
}

// BatchCapture 批量截图
func (s *DeviceService) BatchCapture(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) (map[string]string, error) {
	results := make(map[string]string)
	for _, id := range ids {
		_, err := s.GetScreenshot(ctx, id, userID)
		if err != nil {
			fmt.Printf("Failed to capture device %s: %v\n", id.Hex(), err)
			results[id.Hex()] = ""
		} else {
			// 返回截图的 URL
			results[id.Hex()] = fmt.Sprintf("/api/v1/devices/%s/screenshot", id.Hex())
		}
	}
	return results, nil
}

// 输入控制方法

// Tap 点击设备
func (s *DeviceService) Tap(ctx context.Context, id, userID primitive.ObjectID, x, y int) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}

	return s.agentMgr.Client().Tap(ctx, device.AgentID, device.DeviceID, x, y)
}

// Swipe 滑动设备
func (s *DeviceService) Swipe(ctx context.Context, id, userID primitive.ObjectID, x1, y1, x2, y2, duration int) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}

	return s.agentMgr.Client().Swipe(ctx, device.AgentID, device.DeviceID, x1, y1, x2, y2, duration)
}

// InputText 输入文本
func (s *DeviceService) InputText(ctx context.Context, id, userID primitive.ObjectID, text string) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}

	return s.agentMgr.Client().InputText(ctx, device.AgentID, device.DeviceID, text)
}

// KeyEvent 按键事件
func (s *DeviceService) KeyEvent(ctx context.Context, id, userID primitive.ObjectID, keyCode int) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}

	return s.agentMgr.Client().KeyEvent(ctx, device.AgentID, device.DeviceID, keyCode)
}

// generateDeviceID 生成设备ID
func generateDeviceID() string {
	return fmt.Sprintf("D%s", strings.ToUpper(primitive.NewObjectID().Hex()[:8]))
}

// Clone 克隆设备
func (s *DeviceService) Clone(ctx context.Context, id, userID primitive.ObjectID, name string) (*model.Device, error) {
	// TODO: Implement device cloning
	return nil, apperrors.ErrBadRequest
}

// BatchMoveToGroup 批量移动到分组
func (s *DeviceService) BatchMoveToGroup(ctx context.Context, userID primitive.ObjectID, deviceIDs []primitive.ObjectID, groupID primitive.ObjectID) error {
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
func (s *DeviceService) BatchAddTags(ctx context.Context, userID primitive.ObjectID, deviceIDs []primitive.ObjectID, tags []string) error {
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

// StartRecording 开始录制
func (s *DeviceService) StartRecording(ctx context.Context, id, userID primitive.ObjectID) error {
	// TODO: Implement recording
	return nil
}

// StopRecording 停止录制
func (s *DeviceService) StopRecording(ctx context.Context, id, userID primitive.ObjectID) (string, error) {
	// TODO: Implement recording
	return "", nil
}

// GetRecordings 获取录制列表
func (s *DeviceService) GetRecordings(ctx context.Context, id, userID primitive.ObjectID) ([]*model.Recording, error) {
	// TODO: Implement recording
	return nil, nil
}

// CreateSchedule 创建定时任务
func (s *DeviceService) CreateSchedule(ctx context.Context, deviceID, userID primitive.ObjectID, schedule *model.Schedule) error {
	// TODO: Implement schedule
	return nil
}

// GetSchedule 获取定时任务
func (s *DeviceService) GetSchedule(ctx context.Context, deviceID primitive.ObjectID) (*model.Schedule, error) {
	// TODO: Implement schedule
	return nil, nil
}

// DeleteSchedule 删除定时任务
func (s *DeviceService) DeleteSchedule(ctx context.Context, deviceID primitive.ObjectID) error {
	// TODO: Implement schedule
	return nil
}

// UploadFile 上传文件
func (s *DeviceService) UploadFile(ctx context.Context, deviceID, userID primitive.ObjectID, file io.Reader, filename string, fileSize int64, remotePath string) (map[string]interface{}, error) {
	device, err := s.deviceRepo.FindByID(ctx, deviceID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}

	if device.Status != "running" {
		return nil, apperrors.ErrDeviceNotRunning
	}

	if s.storage == nil {
		return nil, fmt.Errorf("storage service not available")
	}

	objectName := fmt.Sprintf("device-files/%s/%d_%s", deviceID.Hex(), time.Now().Unix(), filepath.Base(filename))
	bucketName := "cloudphone"

	if err := s.storage.Upload(ctx, bucketName, objectName, file, fileSize, "application/octet-stream"); err != nil {
		return nil, fmt.Errorf("failed to upload file to storage: %w", err)
	}

	downloadURL, err := s.storage.GetPresignedURL(ctx, bucketName, objectName, time.Hour)
	if err != nil {
		return nil, fmt.Errorf("failed to generate download URL: %w", err)
	}

	agentID := device.AgentID
	if agentID == "" {
		return nil, fmt.Errorf("device has no agent assigned")
	}

	agentInfo, ok := s.agentMgr.GetAgent(agentID)
	if !ok {
		return nil, fmt.Errorf("agent not found: %s", agentID)
	}
	_ = agentInfo

	agentClient := s.agentMgr.Client()
	if agentClient == nil {
		return nil, fmt.Errorf("agent client not available")
	}

	result, err := agentClient.PushFile(ctx, agentID, &agent.FilePushRequest{
		DeviceID:      device.DeviceID,
		DownloadURL:   downloadURL,
		RemotePath:    remotePath,
		FileName:      filename,
		Timeout:       300,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to push file to device: %w", err)
	}

	go func() {
		time.Sleep(5 * time.Minute)
		s.storage.DeleteObject(context.Background(), bucketName, objectName)
	}()

	return result, nil
}

// DownloadFile 下载文件
func (s *DeviceService) DownloadFile(ctx context.Context, deviceID, userID primitive.ObjectID, filePath string) (string, error) {
	// TODO: Implement file download
	return "", nil
}

// ListFiles 列出文件
func (s *DeviceService) ListFiles(ctx context.Context, deviceID, userID primitive.ObjectID, dir string) ([]*model.FileInfo, error) {
	device, err := s.deviceRepo.FindByID(ctx, deviceID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}
	if device.UserID != userID {
		return nil, apperrors.ErrDeviceNotFound
	}
	if device.Status != model.DeviceStatusRunning {
		return nil, apperrors.ErrDeviceNotRunning
	}
	agentID := device.AgentID
	if agentID == "" {
		return nil, fmt.Errorf("device has no agent assigned")
	}
	agentClient := s.agentMgr.Client()
	if agentClient == nil {
		return nil, fmt.Errorf("agent client not available")
	}
	if dir == "" {
		dir = "/sdcard/"
	}
	result, err := agentClient.ListFiles(ctx, agentID, &agent.FileListRequest{
		DeviceID:   device.DeviceID,
		RemotePath: dir,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list files: %w", err)
	}
	if success, ok := result["success"].(bool); !ok || !success {
		errMsg := "unknown error"
		if e, ok := result["error"].(string); ok {
			errMsg = e
		}
		return nil, fmt.Errorf("failed to list files: %s", errMsg)
	}
	var files []*model.FileInfo
	if rawFiles, ok := result["files"].([]interface{}); ok {
		for _, raw := range rawFiles {
			if fMap, ok := raw.(map[string]interface{}); ok {
				fi := &model.FileInfo{}
				if v, ok := fMap["name"].(string); ok {
					fi.Name = v
				}
				if v, ok := fMap["path"].(string); ok {
					fi.Path = v
				}
				if v, ok := fMap["is_dir"].(bool); ok {
					fi.IsDir = v
				}
				if v, ok := fMap["size"].(float64); ok {
					fi.Size = int64(v)
				}
				if v, ok := fMap["mod_time"].(string); ok {
					fi.ModTime = v
				}
				files = append(files, fi)
			}
		}
	}
	return files, nil
}

// DeleteFile 删除文件
func (s *DeviceService) DeleteFile(ctx context.Context, deviceID, userID primitive.ObjectID, filePath string) error {
	device, err := s.deviceRepo.FindByID(ctx, deviceID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}
	if device.Status != "running" {
		return apperrors.ErrDeviceNotRunning
	}
	agentID := device.AgentID
	if agentID == "" {
		return fmt.Errorf("device has no agent assigned")
	}
	agentClient := s.agentMgr.Client()
	if agentClient == nil {
		return fmt.Errorf("agent client not available")
	}
	result, err := agentClient.DeleteFile(ctx, agentID, &agent.FileDeleteRequest{
		DeviceID: device.DeviceID,
		Path:     filePath,
	})
	if err != nil {
		return fmt.Errorf("failed to delete file: %w", err)
	}
	if success, ok := result["success"].(bool); !ok || !success {
		errMsg := "unknown error"
		if e, ok := result["error"].(string); ok {
			errMsg = e
		}
		return fmt.Errorf("failed to delete file: %s", errMsg)
	}
	return nil
}

// ListGroups 列出分组
func (s *DeviceService) ListGroups(ctx context.Context, userID primitive.ObjectID) ([]*model.DeviceGroup, error) {
	// TODO: Implement group list
	return nil, nil
}

// GetGroupTree 获取分组树
func (s *DeviceService) GetGroupTree(ctx context.Context, userID primitive.ObjectID) ([]*model.DeviceGroup, error) {
	// TODO: Implement group tree
	return nil, nil
}

// CreateGroup 创建分组
func (s *DeviceService) CreateGroup(ctx context.Context, userID primitive.ObjectID, name string, parentID primitive.ObjectID) (*model.DeviceGroup, error) {
	// TODO: Implement group create
	return nil, nil
}

// GetGroup 获取分组
func (s *DeviceService) GetGroup(ctx context.Context, id primitive.ObjectID) (*model.DeviceGroup, error) {
	// TODO: Implement group get
	return nil, nil
}

// UpdateGroup 更新分组
func (s *DeviceService) UpdateGroup(ctx context.Context, id primitive.ObjectID, name string) error {
	// TODO: Implement group update
	return nil
}

// DeleteGroup 删除分组
func (s *DeviceService) DeleteGroup(ctx context.Context, id primitive.ObjectID) error {
	// TODO: Implement group delete
	return nil
}

// MoveGroup 移动分组
func (s *DeviceService) MoveGroup(ctx context.Context, id, parentID primitive.ObjectID) error {
	// TODO: Implement group move
	return nil
}

// GetGroupDevices 获取分组设备
func (s *DeviceService) GetGroupDevices(ctx context.Context, id primitive.ObjectID) ([]*model.Device, error) {
	// TODO: Implement group devices
	return nil, nil
}

// ListScripts 列出脚本
func (s *DeviceService) ListScripts(ctx context.Context, userID primitive.ObjectID) ([]*model.Script, error) {
	// TODO: Implement script list
	return nil, nil
}

// CreateScript 创建脚本
func (s *DeviceService) CreateScript(ctx context.Context, userID primitive.ObjectID, script *model.Script) error {
	// TODO: Implement script create
	return nil
}

// GetScript 获取脚本
func (s *DeviceService) GetScript(ctx context.Context, id primitive.ObjectID) (*model.Script, error) {
	// TODO: Implement script get
	return nil, nil
}

// UpdateScript 更新脚本
func (s *DeviceService) UpdateScript(ctx context.Context, id primitive.ObjectID, script *model.Script) error {
	// TODO: Implement script update
	return nil
}

// DeleteScript 删除脚本
func (s *DeviceService) DeleteScript(ctx context.Context, id primitive.ObjectID) error {
	// TODO: Implement script delete
	return nil
}

// ListTasks 列出任务
func (s *DeviceService) ListTasks(ctx context.Context, userID primitive.ObjectID) ([]*model.AutomationTask, error) {
	// TODO: Implement task list
	return nil, nil
}

// CreateTask 创建任务
func (s *DeviceService) CreateTask(ctx context.Context, userID primitive.ObjectID, task *model.AutomationTask) error {
	// TODO: Implement task create
	return nil
}

// GetTask 获取任务
func (s *DeviceService) GetTask(ctx context.Context, id primitive.ObjectID) (*model.AutomationTask, error) {
	// TODO: Implement task get
	return nil, nil
}

// CancelTask 取消任务
func (s *DeviceService) CancelTask(ctx context.Context, id primitive.ObjectID) error {
	// TODO: Implement task cancel
	return nil
}

// RetryTask 重试任务
func (s *DeviceService) RetryTask(ctx context.Context, id primitive.ObjectID) error {
	// TODO: Implement task retry
	return nil
}

// ListSchedules 列出定时任务
func (s *DeviceService) ListSchedules(ctx context.Context, userID primitive.ObjectID) ([]*model.Schedule, error) {
	// TODO: Implement schedule list
	return nil, nil
}

// UpdateSchedule 更新定时任务
func (s *DeviceService) UpdateSchedule(ctx context.Context, id primitive.ObjectID, schedule *model.Schedule) error {
	// TODO: Implement schedule update
	return nil
}

// TriggerSchedule 触发定时任务
func (s *DeviceService) TriggerSchedule(ctx context.Context, id primitive.ObjectID) error {
	// TODO: Implement schedule trigger
	return nil
}

// PauseSchedule 暂停定时任务
func (s *DeviceService) PauseSchedule(ctx context.Context, id primitive.ObjectID) error {
	// TODO: Implement schedule pause
	return nil
}

// ResumeSchedule 恢复定时任务
func (s *DeviceService) ResumeSchedule(ctx context.Context, id primitive.ObjectID) error {
	// TODO: Implement schedule resume
	return nil
}

// ListProxies 列出代理
func (s *DeviceService) ListProxies(ctx context.Context, userID primitive.ObjectID) ([]*model.Proxy, error) {
	if s.proxyRepo == nil {
		return nil, fmt.Errorf("proxy repository not initialized")
	}
	return s.proxyRepo.FindByUserID(ctx, userID)
}

// CreateProxy 创建代理
func (s *DeviceService) CreateProxy(ctx context.Context, userID primitive.ObjectID, proxy *model.Proxy) error {
	if s.proxyRepo == nil {
		return fmt.Errorf("proxy repository not initialized")
	}
	proxy.UserID = userID
	proxy.Status = "active"
	proxy.IsUsed = false
	return s.proxyRepo.Create(ctx, proxy)
}

// ImportProxies 导入代理
func (s *DeviceService) ImportProxies(ctx context.Context, userID primitive.ObjectID, proxies []*model.Proxy) error {
	if s.proxyRepo == nil {
		return fmt.Errorf("proxy repository not initialized")
	}
	for _, p := range proxies {
		p.UserID = userID
		p.Status = "active"
		p.IsUsed = false
	}
	return s.proxyRepo.CreateBatch(ctx, proxies)
}

// GetProxy 获取代理
func (s *DeviceService) GetProxy(ctx context.Context, id primitive.ObjectID) (*model.Proxy, error) {
	if s.proxyRepo == nil {
		return nil, fmt.Errorf("proxy repository not initialized")
	}
	return s.proxyRepo.FindByID(ctx, id)
}

// UpdateProxy 更新代理
func (s *DeviceService) UpdateProxy(ctx context.Context, id primitive.ObjectID, proxy *model.Proxy) error {
	if s.proxyRepo == nil {
		return fmt.Errorf("proxy repository not initialized")
	}
	existing, err := s.proxyRepo.FindByID(ctx, id)
	if err != nil || existing == nil {
		return fmt.Errorf("proxy not found")
	}
	proxy.ID = id
	proxy.UserID = existing.UserID
	proxy.IsUsed = existing.IsUsed
	proxy.DeviceID = existing.DeviceID
	proxy.DeviceName = existing.DeviceName
	return s.proxyRepo.Update(ctx, proxy)
}

// DeleteProxy 删除代理
func (s *DeviceService) DeleteProxy(ctx context.Context, id primitive.ObjectID) error {
	if s.proxyRepo == nil {
		return fmt.Errorf("proxy repository not initialized")
	}
	proxy, err := s.proxyRepo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if proxy != nil && proxy.IsUsed {
		return fmt.Errorf("proxy is in use, cannot delete")
	}
	return s.proxyRepo.Delete(ctx, id)
}

// TestProxy 测试代理
func (s *DeviceService) TestProxy(ctx context.Context, id primitive.ObjectID) (*model.ProxyTestResult, error) {
	proxy, err := s.GetProxy(ctx, id)
	if err != nil || proxy == nil {
		return nil, fmt.Errorf("proxy not found")
	}

	result := &model.ProxyTestResult{
		ProxyID: id,
	}

	// 测试代理连接
	start := time.Now()
	client := &http.Client{
		Transport: &http.Transport{
			Proxy: func(req *http.Request) (*url.URL, error) {
				return url.Parse(proxy.URL)
			},
		},
		Timeout: 10 * time.Second,
	}

	resp, err := client.Get("http://ip-api.com/json/")
	result.Latency = int(time.Since(start).Milliseconds())

	if err != nil {
		result.Success = false
		result.Error = err.Error()
		proxy.Status = "inactive"
	} else {
		defer resp.Body.Close()
		result.Success = resp.StatusCode == 200
		if !result.Success {
			result.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
			proxy.Status = "inactive"
		} else {
			proxy.Status = "active"
			proxy.Latency = result.Latency
		}
	}

	_ = s.proxyRepo.Update(ctx, proxy)
	return result, nil
}

// BatchTestProxies 批量测试代理
func (s *DeviceService) BatchTestProxies(ctx context.Context, ids []primitive.ObjectID) ([]*model.ProxyTestResult, error) {
	results := make([]*model.ProxyTestResult, len(ids))
	for i, id := range ids {
		result, err := s.TestProxy(ctx, id)
		if err != nil {
			results[i] = &model.ProxyTestResult{
				ProxyID: id,
				Success: false,
				Error:   err.Error(),
			}
		} else {
			results[i] = result
		}
	}
	return results, nil
}

// GetAppCategories 获取应用分类
func (s *DeviceService) GetAppCategories(ctx context.Context) ([]*model.AppCategory, error) {
	// TODO: Implement app categories
	return nil, nil
}

// ListApps 列出应用
func (s *DeviceService) ListApps(ctx context.Context, category string, page, pageSize int64) ([]*model.App, int64, error) {
	// TODO: Implement app list
	return nil, 0, nil
}

// GetApp 获取应用
func (s *DeviceService) GetApp(ctx context.Context, id primitive.ObjectID) (*model.App, error) {
	// TODO: Implement app get
	return nil, nil
}

// InstallApp 安装应用
func (s *DeviceService) InstallApp(ctx context.Context, deviceID, appID primitive.ObjectID) error {
	// TODO: Implement app install
	return nil
}

// BatchInstallApps 批量安装应用
func (s *DeviceService) BatchInstallApps(ctx context.Context, deviceIDs, appIDs []primitive.ObjectID) error {
	// TODO: Implement batch app install
	return nil
}

// GetInstalledApps 获取已安装应用
func (s *DeviceService) GetInstalledApps(ctx context.Context, deviceID primitive.ObjectID) ([]*model.InstalledApp, error) {
	// TODO: Implement installed apps
	return nil, nil
}

// UninstallApp 卸载应用
func (s *DeviceService) UninstallApp(ctx context.Context, deviceID, appID primitive.ObjectID) error {
	// TODO: Implement app uninstall
	return nil
}

// SearchApps 搜索应用
func (s *DeviceService) SearchApps(ctx context.Context, query string) ([]*model.App, error) {
	// TODO: Implement app search
	return nil, nil
}

// GetNotifications 获取通知
func (s *DeviceService) GetNotifications(ctx context.Context, userID primitive.ObjectID) ([]*model.Notification, error) {
	// TODO: Implement notifications
	return nil, nil
}

// MarkNotificationsRead 标记通知已读
func (s *DeviceService) MarkNotificationsRead(ctx context.Context, ids []primitive.ObjectID) error {
	// TODO: Implement mark notifications read
	return nil
}

// MarkAllNotificationsRead 标记所有通知已读
func (s *DeviceService) MarkAllNotificationsRead(ctx context.Context, userID primitive.ObjectID) error {
	// TODO: Implement mark all notifications read
	return nil
}

// DeleteNotification 删除通知
func (s *DeviceService) DeleteNotification(ctx context.Context, id primitive.ObjectID) error {
	// TODO: Implement notification delete
	return nil
}

// GetNotificationSettings 获取通知设置
func (s *DeviceService) GetNotificationSettings(ctx context.Context, userID primitive.ObjectID) (*model.NotificationSettings, error) {
	// TODO: Implement notification settings
	return nil, nil
}

// UpdateNotificationSettings 更新通知设置
func (s *DeviceService) UpdateNotificationSettings(ctx context.Context, userID primitive.ObjectID, settings *model.NotificationSettings) error {
	// TODO: Implement notification settings update
	return nil
}

// ListAPIKeys 列出 API Key
func (s *DeviceService) ListAPIKeys(ctx context.Context, userID primitive.ObjectID) ([]*model.APIKey, error) {
	// TODO: Implement API key list
	return nil, nil
}

// CreateAPIKey 创建 API Key
func (s *DeviceService) CreateAPIKey(ctx context.Context, userID primitive.ObjectID, req *model.APIKey) error {
	// TODO: Implement API key create
	return nil
}

// UpdateAPIKey 更新 API Key
func (s *DeviceService) UpdateAPIKey(ctx context.Context, id primitive.ObjectID, req *model.APIKey) error {
	// TODO: Implement API key update
	return nil
}

// DeleteAPIKey 删除 API Key
func (s *DeviceService) DeleteAPIKey(ctx context.Context, id primitive.ObjectID) error {
	// TODO: Implement API key delete
	return nil
}

// RegenerateAPIKey 重新生成 API Key
func (s *DeviceService) RegenerateAPIKey(ctx context.Context, id primitive.ObjectID) (string, error) {
	// TODO: Implement API key regenerate
	return "", nil
}

// GetLoginHistory 获取登录历史
func (s *DeviceService) GetLoginHistory(ctx context.Context, userID primitive.ObjectID) ([]*model.LoginHistory, error) {
	// TODO: Implement login history
	return nil, nil
}

// GetAuditLogs 获取审计日志
func (s *DeviceService) GetAuditLogs(ctx context.Context, userID primitive.ObjectID) ([]*model.AuditLog, error) {
	// TODO: Implement audit logs
	return nil, nil
}

// GetIPWhitelist 获取 IP 白名单
func (s *DeviceService) GetIPWhitelist(ctx context.Context, userID primitive.ObjectID) ([]*model.IPWhitelist, error) {
	// TODO: Implement IP whitelist
	return nil, nil
}

// AddIPWhitelist 添加 IP 白名单
func (s *DeviceService) AddIPWhitelist(ctx context.Context, userID primitive.ObjectID, ip string) error {
	// TODO: Implement IP whitelist add
	return nil
}

// RemoveIPWhitelist 移除 IP 白名单
func (s *DeviceService) RemoveIPWhitelist(ctx context.Context, id primitive.ObjectID) error {
	// TODO: Implement IP whitelist remove
	return nil
}

// DeleteIPWhitelist 删除 IP 白名单
func (s *DeviceService) DeleteIPWhitelist(ctx context.Context, id primitive.ObjectID) error {
	// TODO: Implement IP whitelist delete
	return nil
}

// ToggleIPWhitelist 切换 IP 白名单
func (s *DeviceService) ToggleIPWhitelist(ctx context.Context, userID primitive.ObjectID, enabled bool) error {
	// TODO: Implement IP whitelist toggle
	return nil
}

// ListAgents 列出 Agent
func (s *DeviceService) ListAgents(ctx context.Context) ([]*model.Agent, error) {
	// TODO: Implement agent list
	return nil, nil
}

// CreateScheduleRequest 创建定时任务请求
type CreateScheduleRequest struct {
	Name     string              `json:"name" binding:"required"`
	Type     string              `json:"type" binding:"required"`
	Cron     string              `json:"cron" binding:"required"`
	DeviceID *primitive.ObjectID `json:"device_id,omitempty"`
}

// ConnectDevice 连接设备（获取推流信息）
// 返回 Stream Server 地址和 session_key
func (s *DeviceService) ConnectDevice(ctx context.Context, id, userID primitive.ObjectID) (*ConnectDeviceResponse, error) {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}

	// 检查设备状态
	if device.Status != model.DeviceStatusRunning {
		return nil, apperrors.ErrDeviceNotRunning
	}

	// 生成会话 token (无状态设计，本地生成 JWT)
	tokens, err := s.streamClient.GenerateSessionTokens(
		ctx,
		device.DeviceID,
		userID.Hex(),
		device.AgentID,
		5*time.Minute, // 5 分钟 TTL
	)
	if err != nil {
		return nil, fmt.Errorf("failed to generate session tokens: %w", err)
	}

	// 通知 Agent 连接到 Stream Server
	go func() {
		// 使用独立的 context，避免请求取消影响
		bgCtx := context.Background()
		err := s.agentMgr.Client().ConnectStream(bgCtx, device.AgentID, &agent.StreamConnectRequest{
			DeviceID:   device.DeviceID,
			StreamURL:  tokens.StreamURL,
			SessionKey: tokens.AgentToken,
		})
		if err != nil {
			fmt.Printf("Failed to notify agent: %v\n", err)
		}
	}()

	return &ConnectDeviceResponse{
		StreamURL:  tokens.UserWSURL,
		SessionKey: tokens.UserToken,
		SessionID:  tokens.SessionID,
		ExpiresAt:  tokens.ExpiresAt,
	}, nil
}

// DisconnectDevice 断开设备连接
func (s *DeviceService) DisconnectDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

	// 通知 Agent 断开推流
	return s.agentMgr.Client().DisconnectStream(ctx, device.AgentID, device.DeviceID)
}

// BatchControlRequest 批量控制请求
type BatchControlRequest struct {
	DeviceIDs   []string `json:"device_ids" binding:"required"`
	ControlType string   `json:"control_type" binding:"required"` // touch, swipe, key, text
	X          int      `json:"x,omitempty"`
	Y          int      `json:"y,omitempty"`
	X2         int      `json:"x2,omitempty"`      // for swipe
	Y2         int      `json:"y2,omitempty"`      // for swipe
	Duration   int      `json:"duration,omitempty"` // for swipe (ms)
	Text       string   `json:"text,omitempty"`    // for text
	KeyCode    int      `json:"key_code,omitempty"` // for key
}

// BatchControlResponse 批量控制响应
type BatchControlResponse struct {
	Results map[string]string `json:"results"`
	Errors  map[string]string `json:"errors,omitempty"`
}

// BatchControl 批量控制设备
func (s *DeviceService) BatchControl(ctx context.Context, userID primitive.ObjectID, req *BatchControlRequest) (*BatchControlResponse, error) {
	results := make(map[string]string)
	errors := make(map[string]string)

	for _, deviceIDStr := range req.DeviceIDs {
		// 支持两种 ID 格式:
		// 1. MongoDB ObjectID (24位十六进制字符串)
		// 2. device_id 字符串 (如 D69C26668)
		var device *model.Device
		var err error

		// 先尝试解析为 MongoDB ObjectID
		deviceID, objIDErr := primitive.ObjectIDFromHex(deviceIDStr)
		if objIDErr == nil {
			// 是 MongoDB ObjectID
			device, err = s.deviceRepo.FindByIDAndUserID(ctx, deviceID, userID)
		} else {
			// 不是 ObjectID，尝试作为 device_id 字符串查找
			device, err = s.deviceRepo.FindByDeviceIDAndUserID(ctx, deviceIDStr, userID)
		}

		if err != nil {
			errors[deviceIDStr] = "设备不存在或无权访问"
			continue
		}

		if device.Status != model.DeviceStatusRunning {
			errors[deviceIDStr] = "设备未运行"
			continue
		}

		// 根据控制类型执行不同的操作
		switch req.ControlType {
		case "touch":
			err = s.agentMgr.Client().Tap(ctx, device.AgentID, device.DeviceID, req.X, req.Y)
		case "swipe":
			err = s.agentMgr.Client().Swipe(ctx, device.AgentID, device.DeviceID, req.X, req.Y, req.X2, req.Y2, req.Duration)
		case "key":
			err = s.agentMgr.Client().KeyEvent(ctx, device.AgentID, device.DeviceID, req.KeyCode)
		case "text":
			err = s.agentMgr.Client().InputText(ctx, device.AgentID, device.DeviceID, req.Text)
		default:
			errors[deviceIDStr] = "不支持的控制类型"
			continue
		}

		if err != nil {
			errors[deviceIDStr] = err.Error()
		} else {
			results[deviceIDStr] = "success"
		}
	}

	return &BatchControlResponse{
		Results: results,
		Errors:  errors,
	}, nil
}

func (s *DeviceService) SetClipboard(ctx context.Context, id, userID primitive.ObjectID, text string, paste bool) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}
	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}
	return s.agentMgr.Client().SetClipboard(ctx, device.AgentID, device.DeviceID, text, paste)
}

func (s *DeviceService) GetClipboard(ctx context.Context, id, userID primitive.ObjectID) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}
	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}
	return s.agentMgr.Client().GetClipboard(ctx, device.AgentID, device.DeviceID)
}

func (s *DeviceService) RotateDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}
	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}
	return s.agentMgr.Client().RotateDevice(ctx, device.AgentID, device.DeviceID)
}

func (s *DeviceService) MockLocation(ctx context.Context, id, userID primitive.ObjectID, latitude, longitude float64) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}
	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}
	return s.agentMgr.Client().MockLocation(ctx, device.AgentID, device.DeviceID, latitude, longitude)
}

// ConnectDeviceResponse 连接设备响应
type ConnectDeviceResponse struct {
	StreamURL  string `json:"stream_url"`  // WebSocket 连接地址
	SessionKey string `json:"session_key"` // 会话密钥
	SessionID  string `json:"session_id"`  // 会话 ID
	ExpiresAt  int64  `json:"expires_at"`  // 过期时间戳
}
