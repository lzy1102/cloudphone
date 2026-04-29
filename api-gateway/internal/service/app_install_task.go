package service

import (
	"context"
	"fmt"
	"math/rand"
	"sort"
	"sync"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/pkg/agent"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.uber.org/zap"
)

// BackgroundTaskStatus 后台任务状态
type BackgroundTaskStatus string

const (
	BackgroundTaskStatusPending   BackgroundTaskStatus = "pending"   // 等待中
	BackgroundTaskStatusRunning   BackgroundTaskStatus = "running"   // 执行中
	BackgroundTaskStatusSuccess   BackgroundTaskStatus = "success"   // 成功
	BackgroundTaskStatusFailed    BackgroundTaskStatus = "failed"    // 失败
	BackgroundTaskStatusCancelled BackgroundTaskStatus = "cancelled" // 已取消
)

// BackgroundTaskType 后台任务类型
type BackgroundTaskType string

const (
	BackgroundTaskTypeInstall BackgroundTaskType = "install" // 应用安装
	BackgroundTaskTypePush    BackgroundTaskType = "push"    // 文件推送
)

// BackgroundTask 后台任务
type BackgroundTask struct {
	ID          string               `json:"id"`
	Type        BackgroundTaskType   `json:"type"`
	UserID      string               `json:"user_id"`
	AppID       string               `json:"app_id,omitempty"`
	AppName     string               `json:"app_name,omitempty"`
	FileID      string               `json:"file_id,omitempty"`
	FileName    string               `json:"file_name,omitempty"`
	DeviceID    string               `json:"device_id"`
	Status      BackgroundTaskStatus `json:"status"`
	Progress    int                  `json:"progress"` // 0-100
	Message     string               `json:"message"`  // 当前状态描述
	Result      any                  `json:"result"`   // 任务结果
	Error       string               `json:"error"`    // 错误信息
	CreatedAt   time.Time            `json:"created_at"`
	StartedAt   *time.Time           `json:"started_at"`
	CompletedAt *time.Time           `json:"completed_at"`
}

// InstallResult 安装结果
type InstallResult struct {
	Installed []string `json:"installed"`
	Failed    []string `json:"failed"`
}

// PushResult 推送结果
type PushResult struct {
	RemotePath string `json:"remote_path"`
	FileName   string `json:"file_name"`
	FileSize   int64  `json:"file_size"`
}

// BackgroundTaskManager 后台任务管理器
type BackgroundTaskManager struct {
	tasks map[string]*BackgroundTask
	mu    sync.RWMutex
}

// NewBackgroundTaskManager 创建任务管理器
func NewBackgroundTaskManager() *BackgroundTaskManager {
	return &BackgroundTaskManager{
		tasks: make(map[string]*BackgroundTask),
	}
}

// CreateTask 创建新任务
func (m *BackgroundTaskManager) CreateTask(taskType BackgroundTaskType, userID, deviceID string) *BackgroundTask {
	m.mu.Lock()
	defer m.mu.Unlock()

	task := &BackgroundTask{
		ID:        fmt.Sprintf("task_%d_%d", time.Now().UnixNano(), rand.Int()),
		Type:      taskType,
		UserID:    userID,
		DeviceID:  deviceID,
		Status:    BackgroundTaskStatusPending,
		Progress:  0,
		Message:   "等待执行...",
		CreatedAt: time.Now(),
	}
	m.tasks[task.ID] = task
	return task
}

// GetTask 获取任务
func (m *BackgroundTaskManager) GetTask(taskID string) *BackgroundTask {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.tasks[taskID]
}

// UpdateTaskStatus 更新任务状态
func (m *BackgroundTaskManager) UpdateTaskStatus(taskID string, status BackgroundTaskStatus, message string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	task, ok := m.tasks[taskID]
	if !ok {
		return
	}

	task.Status = status
	task.Message = message
	now := time.Now()
	if status == BackgroundTaskStatusRunning && task.StartedAt == nil {
		task.StartedAt = &now
	}
	if status == BackgroundTaskStatusSuccess || status == BackgroundTaskStatusFailed || status == BackgroundTaskStatusCancelled {
		task.CompletedAt = &now
	}
}

// UpdateTaskProgress 更新任务进度
func (m *BackgroundTaskManager) UpdateTaskProgress(taskID string, progress int, message string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	task, ok := m.tasks[taskID]
	if !ok {
		return
	}
	task.Progress = progress
	if message != "" {
		task.Message = message
	}
}

// SetTaskResult 设置任务结果
func (m *BackgroundTaskManager) SetTaskResult(taskID string, result any, err string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	task, ok := m.tasks[taskID]
	if !ok {
		return
	}

	task.Result = result
	if err != "" {
		task.Error = err
		task.Status = BackgroundTaskStatusFailed
	} else {
		task.Status = BackgroundTaskStatusSuccess
	}
	now := time.Now()
	task.CompletedAt = &now
}

// GetUserTasks 获取用户的任务列表
func (m *BackgroundTaskManager) GetUserTasks(userID string, limit int) []*BackgroundTask {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var tasks []*BackgroundTask
	for _, task := range m.tasks {
		if task.UserID == userID {
			tasks = append(tasks, task)
		}
	}

	// 按创建时间倒序（最新的在前）
	sort.Slice(tasks, func(i, j int) bool {
		return tasks[i].CreatedAt.After(tasks[j].CreatedAt)
	})

	if limit > 0 && len(tasks) > limit {
		tasks = tasks[:limit]
	}
	return tasks
}

// CleanupOldTasks 清理旧任务
func (m *BackgroundTaskManager) CleanupOldTasks(maxAge time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()

	cutoff := time.Now().Add(-maxAge)
	for id, task := range m.tasks {
		if task.CreatedAt.Before(cutoff) {
			delete(m.tasks, id)
		}
	}
}

// AsyncInstallApp 异步安装应用
func (s *AppMarketService) AsyncInstallApp(ctx context.Context, userID primitive.ObjectID, fileID primitive.ObjectID, deviceIDStr string, taskMgr *BackgroundTaskManager) (*BackgroundTask, error) {
	logger := zap.L()

	// 1. 获取文件信息
	item, err := s.fileRepo.FindByID(ctx, fileID)
	if err != nil {
		return nil, apperrors.ErrNotFound
	}
	if item.UserID != userID {
		return nil, apperrors.ErrForbidden
	}

	// 2. 获取设备信息
	device, err := s.deviceRepo.FindByDeviceIDAndUserID(ctx, deviceIDStr, userID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}
	if device.Status != "running" {
		return nil, apperrors.ErrDeviceNotRunning
	}

	// 3. 创建任务
	task := taskMgr.CreateTask(BackgroundTaskTypeInstall, userID.Hex(), deviceIDStr)
	task.AppID = fileID.Hex()
	task.AppName = item.FileName
	logger.Info("[AppMarketService] AsyncInstallApp task created",
		zap.String("taskID", task.ID),
		zap.String("deviceID", deviceIDStr),
		zap.String("fileName", item.FileName))

	// 4. 后台执行安装
	go s.runInstallTask(task, taskMgr, device, item)

	return task, nil
}

// runInstallTask 在后台运行安装任务
func (s *AppMarketService) runInstallTask(task *BackgroundTask, taskMgr *BackgroundTaskManager, device *model.Device, item *model.FileLibraryItem) {
	logger := zap.L()
	logger.Info("[AppMarketService] runInstallTask started",
		zap.String("taskID", task.ID),
		zap.String("deviceID", device.DeviceID))

	taskMgr.UpdateTaskStatus(task.ID, BackgroundTaskStatusRunning, "开始安装...")

	// 生成下载 URL
	downloadURL, err := s.storage.GetPresignedURL(context.Background(), item.BucketName, item.ObjectName, time.Hour)
	if err != nil {
		logger.Error("[AppMarketService] runInstallTask GetPresignedURL error", zap.Error(err))
		taskMgr.SetTaskResult(task.ID, nil, fmt.Sprintf("生成下载链接失败: %v", err))
		return
	}
	taskMgr.UpdateTaskProgress(task.ID, 10, "已生成下载链接")

	// 发送安装命令到 Agent
	agentClient := s.agentMgr.Client()
	if agentClient == nil {
		taskMgr.SetTaskResult(task.ID, nil, "Agent 客户端不可用")
		return
	}

	taskMgr.UpdateTaskProgress(task.ID, 20, "正在下载并安装...")

	// 使用 10 分钟超时
	installCtx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	resp, err := agentClient.InstallApp(installCtx, device.AgentID, &agent.AppInstallRequest{
		DeviceID:    device.DeviceID,
		DownloadURL: downloadURL,
		FileName:    item.FileName,
	})

	if err != nil {
		logger.Error("[AppMarketService] runInstallTask agent InstallApp error",
			zap.String("taskID", task.ID),
			zap.Error(err))
		taskMgr.SetTaskResult(task.ID, nil, fmt.Sprintf("安装失败: %v", err))
		return
	}

	result := &InstallResult{
		Installed: resp.Installed,
		Failed:    resp.Failed,
	}

	if resp.Success {
		taskMgr.UpdateTaskProgress(task.ID, 100, "安装完成")
		taskMgr.SetTaskResult(task.ID, result, "")
		logger.Info("[AppMarketService] runInstallTask success",
			zap.String("taskID", task.ID))
	} else {
		taskMgr.SetTaskResult(task.ID, result, resp.Error)
		logger.Warn("[AppMarketService] runInstallTask failed",
			zap.String("taskID", task.ID),
			zap.String("error", resp.Error))
	}
}

// AsyncPushFile 异步推送文件到设备
func (s *FileLibraryService) AsyncPushFile(ctx context.Context, userID primitive.ObjectID, fileID primitive.ObjectID, deviceIDStr string, remotePath string, taskMgr *BackgroundTaskManager) (*BackgroundTask, error) {
	logger := zap.L()

	// 1. 获取文件信息
	item, err := s.fileRepo.FindByID(ctx, fileID)
	if err != nil {
		return nil, apperrors.ErrNotFound
	}
	if item.UserID != userID {
		return nil, apperrors.ErrForbidden
	}

	// 2. 获取设备信息
	device, err := s.deviceRepo.FindByDeviceIDAndUserID(ctx, deviceIDStr, userID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}
	if device.Status != "running" {
		return nil, apperrors.ErrDeviceNotRunning
	}

	// 3. 创建任务
	task := taskMgr.CreateTask(BackgroundTaskTypePush, userID.Hex(), deviceIDStr)
	task.FileID = fileID.Hex()
	task.FileName = item.FileName
	logger.Info("[FileLibraryService] AsyncPushFile task created",
		zap.String("taskID", task.ID),
		zap.String("deviceID", deviceIDStr),
		zap.String("fileName", item.FileName),
		zap.String("remotePath", remotePath))

	// 4. 后台执行推送
	go s.runPushTask(task, taskMgr, device, item, remotePath)

	return task, nil
}

// runPushTask 在后台运行推送任务
func (s *FileLibraryService) runPushTask(task *BackgroundTask, taskMgr *BackgroundTaskManager, device *model.Device, item *model.FileLibraryItem, remotePath string) {
	logger := zap.L()
	logger.Info("[FileLibraryService] runPushTask started",
		zap.String("taskID", task.ID),
		zap.String("deviceID", device.DeviceID),
		zap.String("fileName", item.FileName))

	taskMgr.UpdateTaskStatus(task.ID, BackgroundTaskStatusRunning, "开始推送...")

	// 生成下载 URL
	downloadURL, err := s.storage.GetPresignedURL(context.Background(), item.BucketName, item.ObjectName, time.Hour)
	if err != nil {
		logger.Error("[FileLibraryService] runPushTask GetPresignedURL error", zap.Error(err))
		taskMgr.SetTaskResult(task.ID, nil, fmt.Sprintf("生成下载链接失败: %v", err))
		return
	}
	taskMgr.UpdateTaskProgress(task.ID, 10, "已生成下载链接")

	agentClient := s.agentMgr.Client()
	if agentClient == nil {
		taskMgr.SetTaskResult(task.ID, nil, "Agent 客户端不可用")
		return
	}

	taskMgr.UpdateTaskProgress(task.ID, 20, "正在下载并推送到设备...")

	// 使用 10 分钟超时
	pushCtx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	result, err := agentClient.PushFile(pushCtx, device.AgentID, &agent.FilePushRequest{
		DeviceID:    device.DeviceID,
		DownloadURL: downloadURL,
		RemotePath:  remotePath,
		FileName:    item.FileName,
		Timeout:     600,
	})

	if err != nil {
		logger.Error("[FileLibraryService] runPushTask agent PushFile error",
			zap.String("taskID", task.ID),
			zap.Error(err))
		taskMgr.SetTaskResult(task.ID, nil, fmt.Sprintf("推送失败: %v", err))
		return
	}

	pushResult := &PushResult{
		RemotePath: remotePath,
		FileName:   item.FileName,
		FileSize:   item.FileSize,
	}

	// 从 agent 返回结果中提取实际路径
	if result != nil {
		if path, ok := result["remote_path"].(string); ok && path != "" {
			pushResult.RemotePath = path
		}
	}

	taskMgr.UpdateTaskProgress(task.ID, 100, "推送完成")
	taskMgr.SetTaskResult(task.ID, pushResult, "")
	logger.Info("[FileLibraryService] runPushTask success",
		zap.String("taskID", task.ID),
		zap.String("remotePath", pushResult.RemotePath))
}
