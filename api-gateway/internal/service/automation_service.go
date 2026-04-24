package service

import (
	"context"
	"fmt"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"github.com/robfig/cron/v3"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

const (
	TaskStatusPending   = "pending"
	TaskStatusRunning   = "running"
	TaskStatusCompleted = "completed"
	TaskStatusFailed    = "failed"
	TaskStatusCancelled = "cancelled"

	MaxScriptsPerUser = 100
	MaxRunningTasks   = 10
)

type AutomationRepo interface {
	CreateScript(ctx context.Context, script *model.Script) error
	FindScriptByID(ctx context.Context, id primitive.ObjectID) (*model.Script, error)
	FindScriptsByUserID(ctx context.Context, userID primitive.ObjectID) ([]*model.Script, error)
	FindAllScripts(ctx context.Context) ([]*model.Script, error)
	FindSystemScripts(ctx context.Context) ([]*model.Script, error)
	UpdateScript(ctx context.Context, id primitive.ObjectID, script *model.Script) error
	DeleteScript(ctx context.Context, id primitive.ObjectID) error
	CountScriptsByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error)
	CreateTask(ctx context.Context, task *model.AutomationTask) error
	FindTaskByID(ctx context.Context, id primitive.ObjectID) (*model.AutomationTask, error)
	FindTasksByUserID(ctx context.Context, userID primitive.ObjectID) ([]*model.AutomationTask, error)
	FindTasksByDeviceID(ctx context.Context, deviceID primitive.ObjectID) ([]*model.AutomationTask, error)
	UpdateTaskStatus(ctx context.Context, id primitive.ObjectID, status, result, errMsg string) error
	CountRunningTasksByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error)
	DeleteTask(ctx context.Context, id primitive.ObjectID) error
	CreateSchedule(ctx context.Context, schedule *model.Schedule) error
	FindScheduleByID(ctx context.Context, id primitive.ObjectID) (*model.Schedule, error)
	FindSchedulesByUserID(ctx context.Context, userID primitive.ObjectID) ([]*model.Schedule, error)
	FindEnabledSchedules(ctx context.Context) ([]*model.Schedule, error)
	FindSchedulesByDeviceID(ctx context.Context, deviceID primitive.ObjectID) ([]*model.Schedule, error)
	UpdateSchedule(ctx context.Context, id primitive.ObjectID, schedule *model.Schedule) error
	UpdateScheduleEnabled(ctx context.Context, id primitive.ObjectID, enabled bool) error
	UpdateScheduleLastRun(ctx context.Context, id primitive.ObjectID, nextRun time.Time) error
	DeleteSchedule(ctx context.Context, id primitive.ObjectID) error
	DeleteSchedulesByDeviceID(ctx context.Context, deviceID primitive.ObjectID) error
}

type AutomationService struct {
	automationRepo AutomationRepo
	agentMgr       AgentCommander
}

type AgentCommander interface {
	SendAutomationCommand(ctx context.Context, agentID, deviceID string, command string, payload interface{}) (interface{}, error)
	GetDeviceAgentID(ctx context.Context, deviceID primitive.ObjectID) (string, error)
}

func NewAutomationService(
	automationRepo AutomationRepo,
	agentMgr AgentCommander,
) *AutomationService {
	return &AutomationService{
		automationRepo: automationRepo,
		agentMgr:       agentMgr,
	}
}

// ==================== Script ====================

func (s *AutomationService) ListScripts(ctx context.Context, userID primitive.ObjectID, isAdmin bool) ([]*model.Script, error) {
	if isAdmin {
		// 管理员：查看所有脚本
		return s.automationRepo.FindAllScripts(ctx)
	}
	// 普通用户：只查看系统脚本
	return s.automationRepo.FindSystemScripts(ctx)
}

func (s *AutomationService) CreateScript(ctx context.Context, userID primitive.ObjectID, script *model.Script) error {
	count, err := s.automationRepo.CountScriptsByUserID(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to count scripts: %w", err)
	}
	if count >= MaxScriptsPerUser {
		return apperrors.ErrScriptLimitReached
	}

	script.UserID = userID
	if script.Language == "" {
		script.Language = "visual"
	}
	if script.Name == "" {
		return fmt.Errorf("script name is required")
	}

	return s.automationRepo.CreateScript(ctx, script)
}

func (s *AutomationService) GetScript(ctx context.Context, id primitive.ObjectID) (*model.Script, error) {
	script, err := s.automationRepo.FindScriptByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get script: %w", err)
	}
	if script == nil {
		return nil, apperrors.ErrScriptNotFound
	}
	return script, nil
}

func (s *AutomationService) UpdateScript(ctx context.Context, id primitive.ObjectID, script *model.Script) error {
	existing, err := s.automationRepo.FindScriptByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to find script: %w", err)
	}
	if existing == nil {
		return apperrors.ErrScriptNotFound
	}

	return s.automationRepo.UpdateScript(ctx, id, script)
}

func (s *AutomationService) DeleteScript(ctx context.Context, id primitive.ObjectID) error {
	existing, err := s.automationRepo.FindScriptByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to find script: %w", err)
	}
	if existing == nil {
		return apperrors.ErrScriptNotFound
	}

	return s.automationRepo.DeleteScript(ctx, id)
}

// ==================== Task ====================

func (s *AutomationService) ListTasks(ctx context.Context, userID primitive.ObjectID) ([]*model.AutomationTask, error) {
	return s.automationRepo.FindTasksByUserID(ctx, userID)
}

func (s *AutomationService) CreateTask(ctx context.Context, userID primitive.ObjectID, task *model.AutomationTask) error {
	runningCount, err := s.automationRepo.CountRunningTasksByUserID(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to count running tasks: %w", err)
	}
	if runningCount >= MaxRunningTasks {
		return apperrors.ErrConcurrencyLimit
	}

	script, err := s.automationRepo.FindScriptByID(ctx, task.ScriptID)
	if err != nil {
		return fmt.Errorf("failed to find script: %w", err)
	}
	if script == nil {
		return apperrors.ErrScriptNotFound
	}

	task.UserID = userID
	task.Status = TaskStatusPending

	if err := s.automationRepo.CreateTask(ctx, task); err != nil {
		return fmt.Errorf("failed to create task: %w", err)
	}

	go s.executeTask(task, script)

	return nil
}

func (s *AutomationService) GetTask(ctx context.Context, id primitive.ObjectID) (*model.AutomationTask, error) {
	task, err := s.automationRepo.FindTaskByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get task: %w", err)
	}
	if task == nil {
		return nil, apperrors.ErrTaskNotFound
	}
	return task, nil
}

func (s *AutomationService) CancelTask(ctx context.Context, id primitive.ObjectID) error {
	task, err := s.automationRepo.FindTaskByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to find task: %w", err)
	}
	if task == nil {
		return apperrors.ErrTaskNotFound
	}
	if task.Status != TaskStatusPending && task.Status != TaskStatusRunning {
		return apperrors.ErrTaskCannotCancel
	}

	return s.automationRepo.UpdateTaskStatus(ctx, id, TaskStatusCancelled, "", "")
}

func (s *AutomationService) RetryTask(ctx context.Context, id primitive.ObjectID) error {
	task, err := s.automationRepo.FindTaskByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to find task: %w", err)
	}
	if task == nil {
		return apperrors.ErrTaskNotFound
	}
	if task.Status != TaskStatusFailed && task.Status != TaskStatusCancelled {
		return fmt.Errorf("can only retry failed or cancelled tasks, current status: %s", task.Status)
	}

	script, err := s.automationRepo.FindScriptByID(ctx, task.ScriptID)
	if err != nil {
		return fmt.Errorf("failed to find script: %w", err)
	}
	if script == nil {
		return apperrors.ErrScriptNotFound
	}

	if err := s.automationRepo.UpdateTaskStatus(ctx, id, TaskStatusPending, "", ""); err != nil {
		return fmt.Errorf("failed to reset task status: %w", err)
	}

	go s.executeTask(task, script)

	return nil
}

func (s *AutomationService) executeTask(task *model.AutomationTask, script *model.Script) {
	ctx := context.Background()

	_ = s.automationRepo.UpdateTaskStatus(ctx, task.ID, TaskStatusRunning, "", "")

	if s.agentMgr == nil {
		_ = s.automationRepo.UpdateTaskStatus(ctx, task.ID, TaskStatusFailed, "", "agent manager not available")
		return
	}

	agentID, err := s.agentMgr.GetDeviceAgentID(ctx, task.DeviceID)
	if err != nil || agentID == "" {
		_ = s.automationRepo.UpdateTaskStatus(ctx, task.ID, TaskStatusFailed, "", "cannot find agent for device")
		return
	}

	payload := map[string]interface{}{
		"task_id":   task.ID.Hex(),
		"script_id": script.ID.Hex(),
		"language":  script.Language,
		"content":   script.Content,
	}
	result, err := s.agentMgr.SendAutomationCommand(ctx, agentID, task.DeviceID.Hex(), "automation.run", payload)
	if err != nil {
		_ = s.automationRepo.UpdateTaskStatus(ctx, task.ID, TaskStatusFailed, "", err.Error())
		return
	}
	resultStr := fmt.Sprintf("%v", result)
	_ = s.automationRepo.UpdateTaskStatus(ctx, task.ID, TaskStatusCompleted, resultStr, "")
}

// ==================== Schedule ====================

func (s *AutomationService) ListSchedules(ctx context.Context, userID primitive.ObjectID) ([]*model.Schedule, error) {
	return s.automationRepo.FindSchedulesByUserID(ctx, userID)
}

func (s *AutomationService) CreateSchedule(ctx context.Context, userID primitive.ObjectID, schedule *model.Schedule) error {
	schedule.UserID = userID
	if schedule.Name == "" {
		return fmt.Errorf("schedule name is required")
	}
	if schedule.Cron == "" {
		return apperrors.ErrScheduleNoCron
	}
	if schedule.Type == "" {
		schedule.Type = "script"
	}
	schedule.Enabled = true

	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	sched, err := parser.Parse(schedule.Cron)
	if err != nil {
		return fmt.Errorf("invalid cron expression: %w", err)
	}
	schedule.NextRunAt = sched.Next(time.Now())

	return s.automationRepo.CreateSchedule(ctx, schedule)
}

func (s *AutomationService) GetSchedule(ctx context.Context, id primitive.ObjectID) (*model.Schedule, error) {
	schedule, err := s.automationRepo.FindScheduleByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get schedule: %w", err)
	}
	if schedule == nil {
		return nil, apperrors.ErrScheduleNotFound
	}
	return schedule, nil
}

func (s *AutomationService) UpdateSchedule(ctx context.Context, id primitive.ObjectID, schedule *model.Schedule) error {
	existing, err := s.automationRepo.FindScheduleByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to find schedule: %w", err)
	}
	if existing == nil {
		return apperrors.ErrScheduleNotFound
	}

	return s.automationRepo.UpdateSchedule(ctx, id, schedule)
}

func (s *AutomationService) DeleteSchedule(ctx context.Context, id primitive.ObjectID) error {
	existing, err := s.automationRepo.FindScheduleByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to find schedule: %w", err)
	}
	if existing == nil {
		return apperrors.ErrScheduleNotFound
	}

	return s.automationRepo.DeleteSchedule(ctx, id)
}

func (s *AutomationService) TriggerSchedule(ctx context.Context, id primitive.ObjectID) error {
	schedule, err := s.automationRepo.FindScheduleByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to find schedule: %w", err)
	}
	if schedule == nil {
		return apperrors.ErrScheduleNotFound
	}

	if schedule.Type == "script" && !schedule.ScriptID.IsZero() {
		task := &model.AutomationTask{
			UserID:   schedule.UserID,
			DeviceID: schedule.DeviceID,
			ScriptID: schedule.ScriptID,
			Status:   TaskStatusPending,
		}
		if err := s.automationRepo.CreateTask(ctx, task); err != nil {
			return fmt.Errorf("failed to create task from schedule: %w", err)
		}

		script, _ := s.automationRepo.FindScriptByID(ctx, schedule.ScriptID)
		if script != nil {
			go s.executeTask(task, script)
		}
	}

	now := time.Now()
	nextRun, _ := calcNextRunFromCron(schedule.Cron, now)
	if !nextRun.IsZero() {
		_ = s.automationRepo.UpdateScheduleLastRun(ctx, id, nextRun)
	}

	return nil
}

func (s *AutomationService) PauseSchedule(ctx context.Context, id primitive.ObjectID) error {
	return s.automationRepo.UpdateScheduleEnabled(ctx, id, false)
}

func (s *AutomationService) ResumeSchedule(ctx context.Context, id primitive.ObjectID) error {
	return s.automationRepo.UpdateScheduleEnabled(ctx, id, true)
}

func calcNextRunFromCron(cronExpr string, from time.Time) (time.Time, error) {
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	sched, err := parser.Parse(cronExpr)
	if err != nil {
		return time.Time{}, err
	}
	return sched.Next(from), nil
}
