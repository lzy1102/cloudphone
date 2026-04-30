package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/pkg/agent"
	"github.com/cloudphone/api-gateway/pkg/storage"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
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
	coll  *mongo.Collection
}

// NewBackgroundTaskManager 创建任务管理器
func NewBackgroundTaskManager() *BackgroundTaskManager {
	return &BackgroundTaskManager{
		tasks: make(map[string]*BackgroundTask),
	}
}

// SetCollection 设置 MongoDB 集合（用于持久化）
func (m *BackgroundTaskManager) SetCollection(coll *mongo.Collection) {
	m.coll = coll
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	m.restoreFromDB(ctx)
}

// restoreFromDB 从 MongoDB 恢复未完成任务
func (m *BackgroundTaskManager) restoreFromDB(ctx context.Context) {
	if m.coll == nil {
		return
	}

	filter := bson.M{
		"status": bson.M{
			"$in": []BackgroundTaskStatus{
				BackgroundTaskStatusPending,
				BackgroundTaskStatusRunning,
			},
		},
	}

	cursor, err := m.coll.Find(ctx, filter)
	if err != nil {
		zap.L().Warn("Failed to restore tasks from MongoDB", zap.Error(err))
		return
	}
	defer cursor.Close(ctx)

	m.mu.Lock()
	defer m.mu.Unlock()

	count := 0
	for cursor.Next(ctx) {
		var task BackgroundTask
		if err := cursor.Decode(&task); err != nil {
			continue
		}
		if task.Status == BackgroundTaskStatusRunning {
			task.Status = BackgroundTaskStatusPending
			task.Message = "服务重启，任务待重新执行"
		}
		m.tasks[task.ID] = &task
		count++
	}
	zap.L().Info("Restored tasks from MongoDB", zap.Int("count", count))
}

// persistTask 持久化任务到 MongoDB
func (m *BackgroundTaskManager) persistTask(task *BackgroundTask) {
	if m.coll == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	opts := options.Replace().SetUpsert(true)
	filter := bson.M{"id": task.ID}
	if _, err := m.coll.ReplaceOne(ctx, filter, task, opts); err != nil {
		zap.L().Warn("Failed to persist task to MongoDB", zap.String("task_id", task.ID), zap.Error(err))
	}
}

// deleteTaskFromDB 从 MongoDB 删除任务
func (m *BackgroundTaskManager) deleteTaskFromDB(taskID string) {
	if m.coll == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := m.coll.DeleteOne(ctx, bson.M{"id": taskID}); err != nil {
		zap.L().Warn("Failed to delete task from MongoDB", zap.String("task_id", taskID), zap.Error(err))
	}
}

// generateTaskID 生成安全的唯一任务ID
func generateTaskID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		// 回退到时间戳+纳秒
		return fmt.Sprintf("task_%d", time.Now().UnixNano())
	}
	return "task_" + hex.EncodeToString(b)
}

// CreateTask 创建新任务
func (m *BackgroundTaskManager) CreateTask(taskType BackgroundTaskType, userID, deviceID string) *BackgroundTask {
	m.mu.Lock()
	defer m.mu.Unlock()

	task := &BackgroundTask{
		ID:        generateTaskID(),
		Type:      taskType,
		UserID:    userID,
		DeviceID:  deviceID,
		Status:    BackgroundTaskStatusPending,
		Progress:  0,
		Message:   "等待执行...",
		CreatedAt: time.Now(),
	}
	m.tasks[task.ID] = task
	m.persistTask(task)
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
	m.persistTask(task)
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
	m.persistTask(task)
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
	m.persistTask(task)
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
			m.deleteTaskFromDB(id)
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

// taskExecutor 封装异步任务的公共执行逻辑
type taskExecutor struct {
	logger      *zap.Logger
	taskMgr     *BackgroundTaskManager
	task        *BackgroundTask
	device      *model.Device
	item        *model.FileLibraryItem
	storage     storage.Storage
	agentMgr    *agent.Manager
	taskType    BackgroundTaskType
}

// execute 执行任务的通用流程：生成下载URL -> 检查Agent -> 执行操作 -> 处理结果
func (e *taskExecutor) execute(
	prepareMsg string,
	action func(ctx context.Context, agentClient agent.AgentClientInterface, downloadURL string) error,
	onSuccess func(),
	onError func(err error),
) {
	e.taskMgr.UpdateTaskStatus(e.task.ID, BackgroundTaskStatusRunning, prepareMsg)

	// 生成下载 URL
	downloadURL, err := e.storage.GetPresignedURL(context.Background(), e.item.BucketName, e.item.ObjectName, time.Hour)
	if err != nil {
		e.logger.Error("[taskExecutor] GetPresignedURL error", zap.Error(err))
		e.taskMgr.SetTaskResult(e.task.ID, nil, fmt.Sprintf("生成下载链接失败: %v", err))
		return
	}
	e.taskMgr.UpdateTaskProgress(e.task.ID, 10, "已生成下载链接")

	// 检查 Agent 客户端
	agentClient := e.agentMgr.Client()
	if agentClient == nil {
		e.taskMgr.SetTaskResult(e.task.ID, nil, "Agent 客户端不可用")
		return
	}

	e.taskMgr.UpdateTaskProgress(e.task.ID, 20, "正在执行...")

	// 使用 10 分钟超时
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	if err := action(ctx, agentClient, downloadURL); err != nil {
		onError(err)
		return
	}

	onSuccess()
}

// runInstallTask 在后台运行安装任务
func (s *AppMarketService) runInstallTask(task *BackgroundTask, taskMgr *BackgroundTaskManager, device *model.Device, item *model.FileLibraryItem) {
	logger := zap.L()
	logger.Info("[AppMarketService] runInstallTask started",
		zap.String("taskID", task.ID),
		zap.String("deviceID", device.DeviceID))

	executor := &taskExecutor{
		logger:   logger,
		taskMgr:  taskMgr,
		task:     task,
		device:   device,
		item:     item,
		storage:  s.storage,
		agentMgr: s.agentMgr,
		taskType: BackgroundTaskTypeInstall,
	}

	executor.execute("开始安装...",
		func(ctx context.Context, agentClient agent.AgentClientInterface, downloadURL string) error {
			resp, err := agentClient.InstallApp(ctx, device.AgentID, &agent.AppInstallRequest{
				DeviceID:    device.DeviceID,
				DownloadURL: downloadURL,
				FileName:    item.FileName,
			})
			if err != nil {
				return err
			}
			if !resp.Success {
				return fmt.Errorf("%s", resp.Error)
			}
			return nil
		},
		func() {
			taskMgr.UpdateTaskProgress(task.ID, 100, "安装完成")
			taskMgr.SetTaskResult(task.ID, &InstallResult{}, "")
			logger.Info("[AppMarketService] runInstallTask success", zap.String("taskID", task.ID))
		},
		func(err error) {
			logger.Error("[AppMarketService] runInstallTask failed",
				zap.String("taskID", task.ID),
				zap.Error(err))
			taskMgr.SetTaskResult(task.ID, nil, fmt.Sprintf("安装失败: %v", err))
		},
	)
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

	executor := &taskExecutor{
		logger:   logger,
		taskMgr:  taskMgr,
		task:     task,
		device:   device,
		item:     item,
		storage:  s.storage,
		agentMgr: s.agentMgr,
		taskType: BackgroundTaskTypePush,
	}

	var pushResultMap map[string]interface{}

	executor.execute("开始推送...",
		func(ctx context.Context, agentClient agent.AgentClientInterface, downloadURL string) error {
			result, err := agentClient.PushFile(ctx, device.AgentID, &agent.FilePushRequest{
				DeviceID:    device.DeviceID,
				DownloadURL: downloadURL,
				RemotePath:  remotePath,
				FileName:    item.FileName,
				Timeout:     600,
			})
			if err != nil {
				return err
			}
			pushResultMap = result
			return nil
		},
		func() {
			pushResult := &PushResult{
				RemotePath: remotePath,
				FileName:   item.FileName,
				FileSize:   item.FileSize,
			}
			// 从 agent 返回结果中提取实际路径
			if pushResultMap != nil {
				if path, ok := pushResultMap["remote_path"].(string); ok && path != "" {
					pushResult.RemotePath = path
				}
			}
			taskMgr.UpdateTaskProgress(task.ID, 100, "推送完成")
			taskMgr.SetTaskResult(task.ID, pushResult, "")
			logger.Info("[FileLibraryService] runPushTask success",
				zap.String("taskID", task.ID),
				zap.String("remotePath", pushResult.RemotePath))
		},
		func(err error) {
			logger.Error("[FileLibraryService] runPushTask failed",
				zap.String("taskID", task.ID),
				zap.Error(err))
			taskMgr.SetTaskResult(task.ID, nil, fmt.Sprintf("推送失败: %v", err))
		},
	)
}
