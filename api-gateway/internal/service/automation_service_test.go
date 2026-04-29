package service

import (
	"context"
	"testing"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type mockAutomationRepo struct {
	scripts   map[string]*model.Script
	tasks     map[string]*model.AutomationTask
	schedules map[string]*model.Schedule
}

func newMockRepo() *mockAutomationRepo {
	return &mockAutomationRepo{
		scripts:   make(map[string]*model.Script),
		tasks:     make(map[string]*model.AutomationTask),
		schedules: make(map[string]*model.Schedule),
	}
}

var _ AutomationRepo = (*mockAutomationRepo)(nil)

func (m *mockAutomationRepo) CreateScript(_ context.Context, script *model.Script) error {
	script.ID = primitive.NewObjectID()
	m.scripts[script.ID.Hex()] = script
	return nil
}

func (m *mockAutomationRepo) FindScriptByID(_ context.Context, id primitive.ObjectID) (*model.Script, error) {
	s, ok := m.scripts[id.Hex()]
	if !ok {
		return nil, nil
	}
	return s, nil
}

func (m *mockAutomationRepo) FindScriptsByUserID(_ context.Context, userID primitive.ObjectID) ([]*model.Script, error) {
	var result []*model.Script
	for _, s := range m.scripts {
		if s.UserID == userID {
			result = append(result, s)
		}
	}
	return result, nil
}

func (m *mockAutomationRepo) UpdateScript(_ context.Context, id primitive.ObjectID, script *model.Script) error {
	if _, ok := m.scripts[id.Hex()]; !ok {
		return nil
	}
	script.ID = id
	m.scripts[id.Hex()] = script
	return nil
}

func (m *mockAutomationRepo) DeleteScript(_ context.Context, id primitive.ObjectID) error {
	delete(m.scripts, id.Hex())
	return nil
}

func (m *mockAutomationRepo) CountScriptsByUserID(_ context.Context, userID primitive.ObjectID) (int64, error) {
	var count int64
	for _, s := range m.scripts {
		if s.UserID == userID {
			count++
		}
	}
	return count, nil
}

func (m *mockAutomationRepo) CreateTask(_ context.Context, task *model.AutomationTask) error {
	task.ID = primitive.NewObjectID()
	m.tasks[task.ID.Hex()] = task
	return nil
}

func (m *mockAutomationRepo) FindTaskByID(_ context.Context, id primitive.ObjectID) (*model.AutomationTask, error) {
	t, ok := m.tasks[id.Hex()]
	if !ok {
		return nil, nil
	}
	return t, nil
}

func (m *mockAutomationRepo) FindTasksByUserID(_ context.Context, userID primitive.ObjectID) ([]*model.AutomationTask, error) {
	var result []*model.AutomationTask
	for _, t := range m.tasks {
		if t.UserID == userID {
			result = append(result, t)
		}
	}
	return result, nil
}

func (m *mockAutomationRepo) FindTasksByDeviceID(_ context.Context, deviceID primitive.ObjectID) ([]*model.AutomationTask, error) {
	return nil, nil
}

func (m *mockAutomationRepo) UpdateTaskStatus(_ context.Context, id primitive.ObjectID, status, result, errMsg string) error {
	t, ok := m.tasks[id.Hex()]
	if !ok {
		return nil
	}
	t.Status = status
	t.Result = result
	t.Error = errMsg
	return nil
}

func (m *mockAutomationRepo) CountRunningTasksByUserID(_ context.Context, userID primitive.ObjectID) (int64, error) {
	var count int64
	for _, t := range m.tasks {
		if t.UserID == userID && t.Status == "running" {
			count++
		}
	}
	return count, nil
}

func (m *mockAutomationRepo) DeleteTask(_ context.Context, id primitive.ObjectID) error {
	delete(m.tasks, id.Hex())
	return nil
}

func (m *mockAutomationRepo) FindAllScripts(_ context.Context) ([]*model.Script, error) {
	var result []*model.Script
	for _, s := range m.scripts {
		result = append(result, s)
	}
	return result, nil
}

func (m *mockAutomationRepo) FindSystemScripts(_ context.Context) ([]*model.Script, error) {
	return nil, nil
}

func (m *mockAutomationRepo) CreateSchedule(_ context.Context, schedule *model.Schedule) error {
	schedule.ID = primitive.NewObjectID()
	m.schedules[schedule.ID.Hex()] = schedule
	return nil
}

func (m *mockAutomationRepo) FindScheduleByID(_ context.Context, id primitive.ObjectID) (*model.Schedule, error) {
	s, ok := m.schedules[id.Hex()]
	if !ok {
		return nil, nil
	}
	return s, nil
}

func (m *mockAutomationRepo) FindSchedulesByUserID(_ context.Context, userID primitive.ObjectID) ([]*model.Schedule, error) {
	var result []*model.Schedule
	for _, s := range m.schedules {
		if s.UserID == userID {
			result = append(result, s)
		}
	}
	return result, nil
}

func (m *mockAutomationRepo) FindEnabledSchedules(_ context.Context) ([]*model.Schedule, error) {
	return nil, nil
}

func (m *mockAutomationRepo) FindSchedulesByDeviceID(_ context.Context, deviceID primitive.ObjectID) ([]*model.Schedule, error) {
	return nil, nil
}

func (m *mockAutomationRepo) UpdateSchedule(_ context.Context, id primitive.ObjectID, schedule *model.Schedule) error {
	if _, ok := m.schedules[id.Hex()]; !ok {
		return nil
	}
	schedule.ID = id
	m.schedules[id.Hex()] = schedule
	return nil
}

func (m *mockAutomationRepo) UpdateScheduleEnabled(_ context.Context, id primitive.ObjectID, enabled bool) error {
	s, ok := m.schedules[id.Hex()]
	if !ok {
		return nil
	}
	s.Enabled = enabled
	return nil
}

func (m *mockAutomationRepo) UpdateScheduleLastRun(_ context.Context, id primitive.ObjectID, nextRun time.Time) error {
	return nil
}

func (m *mockAutomationRepo) DeleteSchedule(_ context.Context, id primitive.ObjectID) error {
	delete(m.schedules, id.Hex())
	return nil
}

func (m *mockAutomationRepo) DeleteSchedulesByDeviceID(_ context.Context, deviceID primitive.ObjectID) error {
	return nil
}

func TestCreateScript(t *testing.T) {
	repo := newMockRepo()
	svc := NewAutomationService(repo, nil)
	userID := primitive.NewObjectID()

	script := &model.Script{
		Name:        "test script",
		Language:    "visual",
		Description: "a test",
		Content:     `[{"type":"tap","x":100,"y":200}]`,
	}

	err := svc.CreateScript(context.Background(), userID, script)
	if err != nil {
		t.Fatalf("CreateScript failed: %v", err)
	}
	if script.ID.IsZero() {
		t.Error("Script ID should be set after creation")
	}
	if script.UserID != userID {
		t.Error("Script UserID should be set")
	}
}

func TestCreateScript_NoName(t *testing.T) {
	repo := newMockRepo()
	svc := NewAutomationService(repo, nil)
	userID := primitive.NewObjectID()

	script := &model.Script{Language: "visual"}
	err := svc.CreateScript(context.Background(), userID, script)
	if err == nil {
		t.Error("Expected error for empty name")
	}
}

func TestGetScript_NotFound(t *testing.T) {
	repo := newMockRepo()
	svc := NewAutomationService(repo, nil)

	_, err := svc.GetScript(context.Background(), primitive.NewObjectID())
	if err != apperrors.ErrScriptNotFound {
		t.Errorf("Expected ErrScriptNotFound, got: %v", err)
	}
}

func TestListScripts(t *testing.T) {
	repo := newMockRepo()
	svc := NewAutomationService(repo, nil)
	userID := primitive.NewObjectID()

	for i := 0; i < 3; i++ {
		_ = svc.CreateScript(context.Background(), userID, &model.Script{
			Name:     "script" + string(rune('0'+i)),
			Language: "visual",
			Content:  "[]",
		})
	}

	scripts, err := svc.ListScripts(context.Background(), userID, false)
	if err != nil {
		t.Fatalf("ListScripts failed: %v", err)
	}
	if len(scripts) != 3 {
		t.Errorf("Expected 3 scripts, got %d", len(scripts))
	}
}

func TestUpdateScript(t *testing.T) {
	repo := newMockRepo()
	svc := NewAutomationService(repo, nil)
	userID := primitive.NewObjectID()

	script := &model.Script{Name: "original", Language: "visual", Content: "[]"}
	_ = svc.CreateScript(context.Background(), userID, script)

	err := svc.UpdateScript(context.Background(), script.ID, &model.Script{
		Name: "updated", Language: "python", Content: "print(1)",
	})
	if err != nil {
		t.Fatalf("UpdateScript failed: %v", err)
	}

	updated, _ := svc.GetScript(context.Background(), script.ID)
	if updated.Name != "updated" {
		t.Errorf("Expected name 'updated', got '%s'", updated.Name)
	}
}

func TestDeleteScript(t *testing.T) {
	repo := newMockRepo()
	svc := NewAutomationService(repo, nil)
	userID := primitive.NewObjectID()

	script := &model.Script{Name: "to-delete", Language: "visual", Content: "[]"}
	_ = svc.CreateScript(context.Background(), userID, script)

	err := svc.DeleteScript(context.Background(), script.ID)
	if err != nil {
		t.Fatalf("DeleteScript failed: %v", err)
	}

	_, err = svc.GetScript(context.Background(), script.ID)
	if err != apperrors.ErrScriptNotFound {
		t.Errorf("Expected ErrScriptNotFound after delete, got: %v", err)
	}
}

func TestCreateTask(t *testing.T) {
	repo := newMockRepo()
	svc := NewAutomationService(repo, nil)
	userID := primitive.NewObjectID()

	script := &model.Script{Name: "test", Language: "visual", Content: "[]"}
	_ = svc.CreateScript(context.Background(), userID, script)

	task := &model.AutomationTask{
		ScriptID: script.ID,
		DeviceID: primitive.NewObjectID(),
	}

	err := svc.CreateTask(context.Background(), userID, task)
	if err != nil {
		t.Fatalf("CreateTask failed: %v", err)
	}
	if task.Status != TaskStatusPending {
		t.Errorf("Expected status '%s', got '%s'", TaskStatusPending, task.Status)
	}
}

func TestCreateTask_ScriptNotFound(t *testing.T) {
	repo := newMockRepo()
	svc := NewAutomationService(repo, nil)
	userID := primitive.NewObjectID()

	task := &model.AutomationTask{
		ScriptID: primitive.NewObjectID(),
		DeviceID: primitive.NewObjectID(),
	}

	err := svc.CreateTask(context.Background(), userID, task)
	if err != apperrors.ErrScriptNotFound {
		t.Errorf("Expected ErrScriptNotFound, got: %v", err)
	}
}

func TestCancelTask(t *testing.T) {
	repo := newMockRepo()
	svc := NewAutomationService(repo, nil)
	userID := primitive.NewObjectID()

	script := &model.Script{Name: "test", Language: "visual", Content: "[]"}
	_ = svc.CreateScript(context.Background(), userID, script)

	task := &model.AutomationTask{
		ScriptID: script.ID,
		DeviceID: primitive.NewObjectID(),
		Status:   TaskStatusPending,
	}
	_ = repo.CreateTask(context.Background(), task)

	err := svc.CancelTask(context.Background(), task.ID)
	if err != nil {
		t.Fatalf("CancelTask failed: %v", err)
	}

	updated, _ := svc.GetTask(context.Background(), task.ID)
	if updated.Status != TaskStatusCancelled {
		t.Errorf("Expected status '%s', got '%s'", TaskStatusCancelled, updated.Status)
	}
}

func TestCreateSchedule(t *testing.T) {
	repo := newMockRepo()
	svc := NewAutomationService(repo, nil)
	userID := primitive.NewObjectID()

	schedule := &model.Schedule{
		Name:     "daily backup",
		Type:     "backup",
		Cron:     "0 0 * * *",
		DeviceID: primitive.NewObjectID(),
	}

	err := svc.CreateSchedule(context.Background(), userID, schedule)
	if err != nil {
		t.Fatalf("CreateSchedule failed: %v", err)
	}
	if !schedule.Enabled {
		t.Error("New schedule should be enabled by default")
	}
}

func TestCreateSchedule_NoCron(t *testing.T) {
	repo := newMockRepo()
	svc := NewAutomationService(repo, nil)
	userID := primitive.NewObjectID()

	schedule := &model.Schedule{Name: "no cron"}
	err := svc.CreateSchedule(context.Background(), userID, schedule)
	if err == nil {
		t.Error("Expected error for empty cron")
	}
}

func TestPauseResumeSchedule(t *testing.T) {
	repo := newMockRepo()
	svc := NewAutomationService(repo, nil)
	userID := primitive.NewObjectID()

	schedule := &model.Schedule{Name: "test", Type: "script", Cron: "0 * * * *"}
	_ = svc.CreateSchedule(context.Background(), userID, schedule)

	err := svc.PauseSchedule(context.Background(), schedule.ID)
	if err != nil {
		t.Fatalf("PauseSchedule failed: %v", err)
	}

	paused, _ := svc.GetSchedule(context.Background(), schedule.ID)
	if paused.Enabled {
		t.Error("Schedule should be paused (enabled=false)")
	}

	err = svc.ResumeSchedule(context.Background(), schedule.ID)
	if err != nil {
		t.Fatalf("ResumeSchedule failed: %v", err)
	}

	resumed, _ := svc.GetSchedule(context.Background(), schedule.ID)
	if !resumed.Enabled {
		t.Error("Schedule should be resumed (enabled=true)")
	}
}

func TestDeleteSchedule(t *testing.T) {
	repo := newMockRepo()
	svc := NewAutomationService(repo, nil)
	userID := primitive.NewObjectID()

	schedule := &model.Schedule{Name: "test", Type: "script", Cron: "0 * * * *"}
	_ = svc.CreateSchedule(context.Background(), userID, schedule)

	err := svc.DeleteSchedule(context.Background(), schedule.ID)
	if err != nil {
		t.Fatalf("DeleteSchedule failed: %v", err)
	}

	_, err = svc.GetSchedule(context.Background(), schedule.ID)
	if err == nil {
		t.Error("Expected error for deleted schedule")
	}
}
