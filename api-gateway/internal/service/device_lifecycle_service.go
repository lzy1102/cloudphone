// Package service 业务逻辑层
package service

import (
	"context"
	"fmt"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/pkg/agent"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// DeviceLifecycleService 设备生命周期服务（创建、启动、停止、删除、重启）
type DeviceLifecycleService struct {
	deviceRepo          DeviceRepositoryInterface
	userRepo            UserRepositoryInterface
	proxyRepo           ProxyRepositoryInterface
	agentMgr            AgentManagerInterface
	agentService        *AgentService
	defaultAndroidImage string
}

// NewDeviceLifecycleService 创建设备生命周期服务
func NewDeviceLifecycleService(
	deviceRepo DeviceRepositoryInterface,
	userRepo UserRepositoryInterface,
	proxyRepo ProxyRepositoryInterface,
	agentMgr AgentManagerInterface,
) *DeviceLifecycleService {
	return &DeviceLifecycleService{
		deviceRepo: deviceRepo,
		userRepo:   userRepo,
		proxyRepo:  proxyRepo,
		agentMgr:   agentMgr,
	}
}

// SetAgentService 设置 Agent 服务（用于高级调度）
func (s *DeviceLifecycleService) SetAgentService(agentService *AgentService) {
	s.agentService = agentService
}

// SetDefaultAndroidImage 设置默认 Android 镜像
func (s *DeviceLifecycleService) SetDefaultAndroidImage(image string) {
	s.defaultAndroidImage = image
}

// CreateDeviceRequest 创建设备请求
type CreateDeviceRequest struct {
	Name      string              `json:"name" binding:"required,min=2,max=50"`
	GroupID   *primitive.ObjectID `json:"group_id,omitempty"`
	Platform  string              `json:"platform" binding:"omitempty,oneof=android ios"` // android (默认), ios
	AgentID   string              `json:"agent_id,omitempty"`                             // 指定 Agent ID（可选，不指定则自动调度）
	Config    model.DeviceConfig  `json:"config"`
	Proxy     *model.DeviceProxy  `json:"proxy,omitempty"`
	Tags      []string            `json:"tags,omitempty"`
	AutoStart bool                `json:"auto_start"` // 创建后自动启动
}

// CreateDevice 创建设备
func (s *DeviceLifecycleService) CreateDevice(ctx context.Context, userID primitive.ObjectID, req *CreateDeviceRequest) (*model.Device, error) {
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

	if req.AgentID != "" {
		// 用户指定了 Agent ID，直接使用
		if s.agentService != nil {
			agentModel, err := s.agentService.GetAgent(ctx, req.AgentID)
			if err != nil || agentModel == nil {
				return nil, apperrors.ErrAgentUnavailable.WithMessage(fmt.Sprintf("指定的 Agent %s 不存在", req.AgentID))
			}
			if agentModel.Status != "online" {
				return nil, apperrors.ErrAgentUnavailable.WithMessage(fmt.Sprintf("指定的 Agent %s 不在线 (状态: %s)", req.AgentID, agentModel.Status))
			}
			agentID = agentModel.AgentID
			agentHost = agentModel.Host
		} else {
			agentInfo, ok := s.agentMgr.GetAgent(req.AgentID)
			if !ok || agentInfo.Status != "online" {
				return nil, apperrors.ErrAgentUnavailable.WithMessage(fmt.Sprintf("指定的 Agent %s 不可用", req.AgentID))
			}
			agentID = agentInfo.AgentID
			agentHost = agentInfo.Host
		}
	} else {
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
	}

	now := time.Now()
	// 创建设备模型
	device := &model.Device{
		DeviceID:   generateDeviceID(),
		UserID:     userID,
		Name:       req.Name,
		Platform:   platform,
		Status:     model.DeviceStatusCreating,
		AgentID:    agentID,
		AgentURL:   agentHost,
		Config:     &req.Config,
		Proxy:      req.Proxy,
		Tags:       req.Tags,
		LastActive: now,
		CreatedAt:  now,
		UpdatedAt:  now,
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
		DeviceID:   device.DeviceID,
		UserID:     userID.Hex(),
		Name:       req.Name,
		Platform:   platform,
		AutoStart:  req.AutoStart,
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
		agentReq.Config["platform"] = "ios"
		osVersion := req.Config.OSVersion
		if osVersion == "" {
			osVersion = req.Config.AndroidVersion
		}
		if osVersion == "" {
			osVersion = "17.0"
		}
		agentReq.Config["os_version"] = osVersion
	} else {
		agentReq.Config["platform"] = "android"
		androidVersion := req.Config.AndroidVersion
		if androidVersion == "" {
			androidVersion = req.Config.OSVersion
		}
		if androidVersion == "" {
			androidVersion = "12"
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
		_ = s.deviceRepo.Delete(ctx, device.ID)
		return nil, apperrors.ErrAgentUnavailable
	}

	if agentResp.Error != "" {
		_ = s.deviceRepo.Delete(ctx, device.ID)
		return nil, fmt.Errorf("agent error: %s", agentResp.Error)
	}

	if agentResp.ContainerID != "" {
		device.ContainerID = agentResp.ContainerID
		device.ADBPort = agentResp.ADBPort
		device.StreamPort = agentResp.StreamPort
	}

	if agentResp.Status == "creating" {
		device.Status = model.DeviceStatusCreating
	} else {
		device.Status = model.DeviceStatusStopped
	}
	device.UpdatedAt = time.Now()

	if err := s.deviceRepo.Update(ctx, device); err != nil {
		return nil, err
	}

	if req.Proxy != nil && req.Proxy.Enabled && req.Proxy.ProxyID != "" {
		proxyOID, err := primitive.ObjectIDFromHex(req.Proxy.ProxyID)
		if err == nil && s.proxyRepo != nil {
			_ = s.proxyRepo.UpdateUsageStatus(ctx, proxyOID, true, &device.ID, device.Name)
		}
	}

	return device, nil
}

// DeleteDevice 删除设备
func (s *DeviceLifecycleService) DeleteDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

	// 检查设备状态
	if device.Status == model.DeviceStatusRunning {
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
func (s *DeviceLifecycleService) StartDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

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
	agentResp, err := s.agentMgr.Client().StartDevice(ctx, device.AgentID, device.DeviceID)
	if err != nil {
		return apperrors.ErrAgentUnavailable
	}

	// 检查 Agent 响应
	if !agentResp.Success || agentResp.Error != "" {
		errMsg := agentResp.Error
		if errMsg == "" {
			errMsg = "agent reported start failure"
		}
		device.Status = model.DeviceStatusError
		device.UpdatedAt = time.Now()
		_ = s.deviceRepo.Update(ctx, device)
		return apperrors.ErrAgentUnavailable.WithMessage(fmt.Sprintf("设备启动失败: %s", errMsg))
	}

	// 更新设备状态
	device.Status = model.DeviceStatusRunning
	now := time.Now()
	device.StartedAt = &now
	device.LastActive = now
	device.UpdatedAt = now

	return s.deviceRepo.Update(ctx, device)
}

// startDeviceInternal 内部启动设备方法（复用已获取的 device 和 user）
func (s *DeviceLifecycleService) startDeviceInternal(ctx context.Context, device *model.Device, user *model.User) error {
	if device.Status == model.DeviceStatusRunning {
		return apperrors.ErrDeviceAlreadyRunning
	}

	if user.Balance.Minutes <= 0 {
		return apperrors.ErrInsufficientBalance
	}

	runningCount, err := s.deviceRepo.CountRunningByUserID(ctx, device.UserID)
	if err != nil {
		return err
	}

	if runningCount >= int64(user.Quota.MaxRunningDevices) {
		return apperrors.ErrRunningLimitExceeded.WithMessage(
			fmt.Sprintf("同时运行设备数已达上限（当前 %d/%d）", runningCount, user.Quota.MaxRunningDevices),
		)
	}

	agentResp, err := s.agentMgr.Client().StartDevice(ctx, device.AgentID, device.DeviceID)
	if err != nil {
		return apperrors.ErrAgentUnavailable
	}

	if !agentResp.Success || agentResp.Error != "" {
		errMsg := agentResp.Error
		if errMsg == "" {
			errMsg = "agent reported start failure"
		}
		device.Status = model.DeviceStatusError
		device.UpdatedAt = time.Now()
		_ = s.deviceRepo.Update(ctx, device)
		return apperrors.ErrAgentUnavailable.WithMessage(fmt.Sprintf("设备启动失败: %s", errMsg))
	}

	device.Status = model.DeviceStatusRunning
	now := time.Now()
	device.StartedAt = &now
	device.LastActive = now
	device.UpdatedAt = now

	return s.deviceRepo.Update(ctx, device)
}

// StopDevice 停止设备
func (s *DeviceLifecycleService) StopDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}

	agentResp, err := s.agentMgr.Client().StopDevice(ctx, device.AgentID, device.DeviceID)
	if err != nil {
		return apperrors.ErrAgentUnavailable
	}

	if !agentResp.Success || agentResp.Error != "" {
		errMsg := agentResp.Error
		if errMsg == "" {
			errMsg = "agent reported stop failure"
		}
		device.Status = model.DeviceStatusError
		device.UpdatedAt = time.Now()
		_ = s.deviceRepo.Update(ctx, device)
		return apperrors.ErrAgentUnavailable.WithMessage(fmt.Sprintf("设备停止失败: %s", errMsg))
	}

	device.Status = model.DeviceStatusStopped
	now := time.Now()
	device.StoppedAt = &now
	device.UpdatedAt = time.Now()

	return s.deviceRepo.Update(ctx, device)
}

// RestartDevice 重启设备
func (s *DeviceLifecycleService) RestartDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}

	agentResp, err := s.agentMgr.Client().RestartDevice(ctx, device.AgentID, device.DeviceID)
	if err != nil {
		return apperrors.ErrAgentUnavailable
	}

	if !agentResp.Success || agentResp.Error != "" {
		errMsg := agentResp.Error
		if errMsg == "" {
			errMsg = "agent reported restart failure"
		}
		device.Status = model.DeviceStatusError
		device.UpdatedAt = time.Now()
		_ = s.deviceRepo.Update(ctx, device)
		return apperrors.ErrAgentUnavailable.WithMessage(fmt.Sprintf("设备重启失败: %s", errMsg))
	}

	now := time.Now()
	device.LastActive = now
	device.UpdatedAt = now
	return s.deviceRepo.Update(ctx, device)
}

// BatchStart 批量启动设备
func (s *DeviceLifecycleService) BatchStart(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) error {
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

	for _, id := range ids {
		if err := s.StartDevice(ctx, id, userID); err != nil {
			fmt.Printf("Failed to start device %s: %v\n", id.Hex(), err)
		}
	}

	return nil
}

// BatchStop 批量停止设备
func (s *DeviceLifecycleService) BatchStop(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) error {
	for _, id := range ids {
		if err := s.StopDevice(ctx, id, userID); err != nil {
			fmt.Printf("Failed to stop device %s: %v\n", id.Hex(), err)
		}
	}
	return nil
}

// BatchDelete 批量删除设备
func (s *DeviceLifecycleService) BatchDelete(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) error {
	for _, id := range ids {
		if err := s.DeleteDevice(ctx, id, userID); err != nil {
			fmt.Printf("Failed to delete device %s: %v\n", id.Hex(), err)
		}
	}
	return nil
}

// BatchRestart 批量重启设备
func (s *DeviceLifecycleService) BatchRestart(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) error {
	for _, id := range ids {
		if err := s.RestartDevice(ctx, id, userID); err != nil {
			fmt.Printf("Failed to restart device %s: %v\n", id.Hex(), err)
		}
	}
	return nil
}
