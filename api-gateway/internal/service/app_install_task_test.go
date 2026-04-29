package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestBackgroundTaskManager_CreateTask(t *testing.T) {
	mgr := NewBackgroundTaskManager()

	task := mgr.CreateTask(BackgroundTaskTypeInstall, "user-001", "device-001")

	assert.NotEmpty(t, task.ID)
	assert.Equal(t, BackgroundTaskTypeInstall, task.Type)
	assert.Equal(t, "user-001", task.UserID)
	assert.Equal(t, "device-001", task.DeviceID)
	assert.Equal(t, BackgroundTaskStatusPending, task.Status)
	assert.Equal(t, 0, task.Progress)
	assert.Equal(t, "等待执行...", task.Message)
	assert.NotZero(t, task.CreatedAt)
}

func TestBackgroundTaskManager_GetTask(t *testing.T) {
	mgr := NewBackgroundTaskManager()

	task := mgr.CreateTask(BackgroundTaskTypePush, "user-001", "device-001")

	// 获取存在的任务
	found := mgr.GetTask(task.ID)
	assert.NotNil(t, found)
	assert.Equal(t, task.ID, found.ID)

	// 获取不存在的任务
	notFound := mgr.GetTask("non-existent")
	assert.Nil(t, notFound)
}

func TestBackgroundTaskManager_UpdateTaskStatus(t *testing.T) {
	mgr := NewBackgroundTaskManager()
	task := mgr.CreateTask(BackgroundTaskTypeInstall, "user-001", "device-001")

	// 更新为运行中
	mgr.UpdateTaskStatus(task.ID, BackgroundTaskStatusRunning, "正在执行...")
	updated := mgr.GetTask(task.ID)
	assert.Equal(t, BackgroundTaskStatusRunning, updated.Status)
	assert.Equal(t, "正在执行...", updated.Message)
	assert.NotNil(t, updated.StartedAt)

	// 更新为成功
	mgr.UpdateTaskStatus(task.ID, BackgroundTaskStatusSuccess, "执行完成")
	updated = mgr.GetTask(task.ID)
	assert.Equal(t, BackgroundTaskStatusSuccess, updated.Status)
	assert.NotNil(t, updated.CompletedAt)

	// 更新不存在的任务（不应 panic）
	mgr.UpdateTaskStatus("non-existent", BackgroundTaskStatusFailed, "")
}

func TestBackgroundTaskManager_UpdateTaskProgress(t *testing.T) {
	mgr := NewBackgroundTaskManager()
	task := mgr.CreateTask(BackgroundTaskTypeInstall, "user-001", "device-001")

	mgr.UpdateTaskProgress(task.ID, 50, "50% 完成")
	updated := mgr.GetTask(task.ID)
	assert.Equal(t, 50, updated.Progress)
	assert.Equal(t, "50% 完成", updated.Message)

	// 只更新进度不更新消息
	mgr.UpdateTaskProgress(task.ID, 75, "")
	updated = mgr.GetTask(task.ID)
	assert.Equal(t, 75, updated.Progress)
	assert.Equal(t, "50% 完成", updated.Message) // 消息不变
}

func TestBackgroundTaskManager_SetTaskResult(t *testing.T) {
	mgr := NewBackgroundTaskManager()
	task := mgr.CreateTask(BackgroundTaskTypeInstall, "user-001", "device-001")

	// 设置成功结果
	result := &InstallResult{
		Installed: []string{"app1.apk"},
		Failed:    []string{},
	}
	mgr.SetTaskResult(task.ID, result, "")
	updated := mgr.GetTask(task.ID)
	assert.Equal(t, BackgroundTaskStatusSuccess, updated.Status)
	assert.NotNil(t, updated.Result)
	assert.Empty(t, updated.Error)
	assert.NotNil(t, updated.CompletedAt)

	// 设置失败结果
	task2 := mgr.CreateTask(BackgroundTaskTypePush, "user-001", "device-001")
	mgr.SetTaskResult(task2.ID, nil, "连接超时")
	updated2 := mgr.GetTask(task2.ID)
	assert.Equal(t, BackgroundTaskStatusFailed, updated2.Status)
	assert.Equal(t, "连接超时", updated2.Error)
}

func TestBackgroundTaskManager_GetUserTasks(t *testing.T) {
	mgr := NewBackgroundTaskManager()

	// 创建多个用户的任务
	mgr.CreateTask(BackgroundTaskTypeInstall, "user-001", "device-001")
	mgr.CreateTask(BackgroundTaskTypePush, "user-001", "device-002")
	mgr.CreateTask(BackgroundTaskTypeInstall, "user-002", "device-003")

	// 获取 user-001 的任务
	tasks := mgr.GetUserTasks("user-001", 0)
	assert.Equal(t, 2, len(tasks))

	// 获取 user-002 的任务
	tasks = mgr.GetUserTasks("user-002", 0)
	assert.Equal(t, 1, len(tasks))

	// 获取不存在的用户
	tasks = mgr.GetUserTasks("user-999", 0)
	assert.Equal(t, 0, len(tasks))

	// 限制数量
	tasks = mgr.GetUserTasks("user-001", 1)
	assert.Equal(t, 1, len(tasks))
}

func TestBackgroundTaskManager_GetUserTasks_Order(t *testing.T) {
	mgr := NewBackgroundTaskManager()

	// 按顺序创建任务
	task1 := mgr.CreateTask(BackgroundTaskTypeInstall, "user-001", "device-001")
	time.Sleep(1 * time.Millisecond)
	task2 := mgr.CreateTask(BackgroundTaskTypeInstall, "user-001", "device-002")

	tasks := mgr.GetUserTasks("user-001", 0)
	assert.Equal(t, 2, len(tasks))
	// 应该是倒序（最新的在前）
	assert.Equal(t, task2.ID, tasks[0].ID)
	assert.Equal(t, task1.ID, tasks[1].ID)
}

func TestBackgroundTaskManager_CleanupOldTasks(t *testing.T) {
	mgr := NewBackgroundTaskManager()

	// 创建一个任务
	task := mgr.CreateTask(BackgroundTaskTypeInstall, "user-001", "device-001")

	// 修改创建时间为 2 小时前
	mgr.mu.Lock()
	mgr.tasks[task.ID].CreatedAt = time.Now().Add(-2 * time.Hour)
	mgr.mu.Unlock()

	// 清理 1 小时前的任务
	mgr.CleanupOldTasks(1 * time.Hour)

	// 任务应该被删除
	assert.Nil(t, mgr.GetTask(task.ID))

	// 创建一个新任务
	task2 := mgr.CreateTask(BackgroundTaskTypeInstall, "user-001", "device-001")
	mgr.CleanupOldTasks(1 * time.Hour)
	// 新任务应该还在
	assert.NotNil(t, mgr.GetTask(task2.ID))
}

func TestBackgroundTaskManager_ConcurrentAccess(t *testing.T) {
	mgr := NewBackgroundTaskManager()

	// 并发创建任务
	done := make(chan bool, 10)
	for i := 0; i < 10; i++ {
		go func(idx int) {
			task := mgr.CreateTask(BackgroundTaskTypeInstall, "user-001", "device-001")
			mgr.UpdateTaskProgress(task.ID, idx*10, "")
			done <- true
		}(i)
	}

	// 等待所有 goroutine 完成
	for i := 0; i < 10; i++ {
		<-done
	}

	// 验证所有任务都存在
	tasks := mgr.GetUserTasks("user-001", 0)
	assert.Equal(t, 10, len(tasks))
}

func TestBackgroundTask_Types(t *testing.T) {
	mgr := NewBackgroundTaskManager()

	installTask := mgr.CreateTask(BackgroundTaskTypeInstall, "user-001", "device-001")
	assert.Equal(t, BackgroundTaskTypeInstall, installTask.Type)

	pushTask := mgr.CreateTask(BackgroundTaskTypePush, "user-001", "device-001")
	assert.Equal(t, BackgroundTaskTypePush, pushTask.Type)
}

func TestBackgroundTask_StatusTransitions(t *testing.T) {
	mgr := NewBackgroundTaskManager()
	task := mgr.CreateTask(BackgroundTaskTypeInstall, "user-001", "device-001")

	// pending -> running
	mgr.UpdateTaskStatus(task.ID, BackgroundTaskStatusRunning, "开始执行")
	assert.Equal(t, BackgroundTaskStatusRunning, mgr.GetTask(task.ID).Status)

	// running -> success
	mgr.UpdateTaskStatus(task.ID, BackgroundTaskStatusSuccess, "完成")
	assert.Equal(t, BackgroundTaskStatusSuccess, mgr.GetTask(task.ID).Status)

	// 验证时间戳
	assert.NotNil(t, mgr.GetTask(task.ID).StartedAt)
	assert.NotNil(t, mgr.GetTask(task.ID).CompletedAt)
}

func TestBackgroundTaskManager_UpdateTaskProgress_NotFound(t *testing.T) {
	mgr := NewBackgroundTaskManager()

	// 更新不存在的任务进度（不应 panic）
	mgr.UpdateTaskProgress("non-existent", 50, "测试")

	// 更新不存在的任务状态（不应 panic）
	mgr.UpdateTaskStatus("non-existent", BackgroundTaskStatusRunning, "测试")

	// 设置不存在的任务结果（不应 panic）
	mgr.SetTaskResult("non-existent", nil, "错误")
}

func TestBackgroundTaskManager_TaskIDUniqueness(t *testing.T) {
	mgr := NewBackgroundTaskManager()

	// 创建大量任务，验证ID唯一性
	idSet := make(map[string]bool)
	for i := 0; i < 100; i++ {
		task := mgr.CreateTask(BackgroundTaskTypeInstall, "user-001", "device-001")
		assert.False(t, idSet[task.ID], "任务ID应该唯一，但发现重复: %s", task.ID)
		idSet[task.ID] = true
	}

	assert.Equal(t, 100, len(idSet))
}

func TestBackgroundTaskManager_CancelledStatus(t *testing.T) {
	mgr := NewBackgroundTaskManager()
	task := mgr.CreateTask(BackgroundTaskTypeInstall, "user-001", "device-001")

	// 设置为已取消
	mgr.UpdateTaskStatus(task.ID, BackgroundTaskStatusCancelled, "用户取消")
	updated := mgr.GetTask(task.ID)

	assert.Equal(t, BackgroundTaskStatusCancelled, updated.Status)
	assert.Equal(t, "用户取消", updated.Message)
	assert.NotNil(t, updated.CompletedAt)
}

func TestBackgroundTaskManager_SetTaskResult_Overwrite(t *testing.T) {
	mgr := NewBackgroundTaskManager()
	task := mgr.CreateTask(BackgroundTaskTypeInstall, "user-001", "device-001")

	// 先设置为成功
	mgr.SetTaskResult(task.ID, &InstallResult{Installed: []string{"app1.apk"}}, "")
	assert.Equal(t, BackgroundTaskStatusSuccess, mgr.GetTask(task.ID).Status)

	// 再设置为失败（应该覆盖）
	mgr.SetTaskResult(task.ID, nil, "新错误")
	updated := mgr.GetTask(task.ID)
	assert.Equal(t, BackgroundTaskStatusFailed, updated.Status)
	assert.Equal(t, "新错误", updated.Error)
}

func TestBackgroundTaskManager_ConcurrentCreateAndRead(t *testing.T) {
	mgr := NewBackgroundTaskManager()

	// 并发创建和读取
	done := make(chan bool, 20)

	// 10个 goroutine 创建任务
	for i := 0; i < 10; i++ {
		go func() {
			for j := 0; j < 10; j++ {
				mgr.CreateTask(BackgroundTaskTypeInstall, "user-001", "device-001")
			}
			done <- true
		}()
	}

	// 10个 goroutine 读取任务
	for i := 0; i < 10; i++ {
		go func() {
			for j := 0; j < 10; j++ {
				mgr.GetUserTasks("user-001", 50)
			}
			done <- true
		}()
	}

	// 等待所有 goroutine 完成
	for i := 0; i < 20; i++ {
		<-done
	}

	// 验证所有任务都存在
	tasks := mgr.GetUserTasks("user-001", 0)
	assert.Equal(t, 100, len(tasks))
}

func TestBackgroundTaskManager_CleanupOldTasks_Multiple(t *testing.T) {
	mgr := NewBackgroundTaskManager()

	// 创建3个任务，分别设置为不同时间
	task1 := mgr.CreateTask(BackgroundTaskTypeInstall, "user-001", "device-001")
	task2 := mgr.CreateTask(BackgroundTaskTypeInstall, "user-001", "device-002")
	task3 := mgr.CreateTask(BackgroundTaskTypeInstall, "user-001", "device-003")

	// 修改创建时间
	mgr.mu.Lock()
	mgr.tasks[task1.ID].CreatedAt = time.Now().Add(-3 * time.Hour)
	mgr.tasks[task2.ID].CreatedAt = time.Now().Add(-2 * time.Hour)
	mgr.tasks[task3.ID].CreatedAt = time.Now().Add(-30 * time.Minute)
	mgr.mu.Unlock()

	// 清理 1 小时前的任务
	mgr.CleanupOldTasks(1 * time.Hour)

	// task1 和 task2 应该被删除
	assert.Nil(t, mgr.GetTask(task1.ID))
	assert.Nil(t, mgr.GetTask(task2.ID))
	// task3 应该还在
	assert.NotNil(t, mgr.GetTask(task3.ID))
}
