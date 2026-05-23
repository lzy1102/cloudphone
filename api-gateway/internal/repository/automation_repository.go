package repository

import (
	"context"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/pkg/database"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type AutomationRepository struct {
	scriptRepo   *mongo.Collection
	taskRepo     *mongo.Collection
	scheduleRepo *mongo.Collection
}

func NewAutomationRepository(db *database.MongoDB) *AutomationRepository {
	return &AutomationRepository{
		scriptRepo:   db.Collection(database.CollectionScripts),
		taskRepo:     db.Collection(database.CollectionTasks),
		scheduleRepo: db.Collection(database.CollectionTaskSchedules),
	}
}

// ==================== Script CRUD ====================

func (r *AutomationRepository) CreateScript(ctx context.Context, script *model.Script) error {
	if script.ID.IsZero() {
		script.ID = primitive.NewObjectID()
	}
	now := time.Now()
	script.CreatedAt = now
	script.UpdatedAt = now
	_, err := r.scriptRepo.InsertOne(ctx, script)
	return err
}

func (r *AutomationRepository) FindScriptByID(ctx context.Context, id primitive.ObjectID) (*model.Script, error) {
	var script model.Script
	err := r.scriptRepo.FindOne(ctx, bson.M{"_id": id}).Decode(&script)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, nil
		}
		return nil, err
	}
	return &script, nil
}

func (r *AutomationRepository) FindScriptsByUserID(ctx context.Context, userID primitive.ObjectID) ([]*model.Script, error) {
	opts := options.Find().SetSort(bson.D{{Key: "updated_at", Value: -1}})
	cursor, err := r.scriptRepo.Find(ctx, bson.M{"user_id": userID}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var scripts []*model.Script
	if err := cursor.All(ctx, &scripts); err != nil {
		return nil, err
	}
	return scripts, nil
}

func (r *AutomationRepository) FindAllScripts(ctx context.Context) ([]*model.Script, error) {
	opts := options.Find().SetSort(bson.D{{Key: "updated_at", Value: -1}})
	cursor, err := r.scriptRepo.Find(ctx, bson.M{}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var scripts []*model.Script
	if err := cursor.All(ctx, &scripts); err != nil {
		return nil, err
	}
	return scripts, nil
}

func (r *AutomationRepository) FindSystemScripts(ctx context.Context) ([]*model.Script, error) {
	opts := options.Find().SetSort(bson.D{{Key: "updated_at", Value: -1}})
	cursor, err := r.scriptRepo.Find(ctx, bson.M{"is_system": true}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var scripts []*model.Script
	if err := cursor.All(ctx, &scripts); err != nil {
		return nil, err
	}
	return scripts, nil
}

func (r *AutomationRepository) UpdateScript(ctx context.Context, id primitive.ObjectID, script *model.Script) error {
	script.UpdatedAt = time.Now()
	update := bson.M{
		"$set": bson.M{
			"name":        script.Name,
			"description": script.Description,
			"language":    script.Language,
			"content":     script.Content,
			"updated_at":  script.UpdatedAt,
		},
	}
	result, err := r.scriptRepo.UpdateByID(ctx, id, update)
	return checkUpdateResult(result, err)
}

func (r *AutomationRepository) DeleteScript(ctx context.Context, id primitive.ObjectID) error {
	result, err := r.scriptRepo.DeleteOne(ctx, bson.M{"_id": id})
	return checkDeleteResult(result, err)
}

func (r *AutomationRepository) CountScriptsByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	return r.scriptRepo.CountDocuments(ctx, bson.M{"user_id": userID})
}

// ==================== Task CRUD ====================

func (r *AutomationRepository) CreateTask(ctx context.Context, task *model.AutomationTask) error {
	if task.ID.IsZero() {
		task.ID = primitive.NewObjectID()
	}
	task.CreatedAt = time.Now()
	_, err := r.taskRepo.InsertOne(ctx, task)
	return err
}

func (r *AutomationRepository) FindTaskByID(ctx context.Context, id primitive.ObjectID) (*model.AutomationTask, error) {
	var task model.AutomationTask
	err := r.taskRepo.FindOne(ctx, bson.M{"_id": id}).Decode(&task)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, nil
		}
		return nil, err
	}
	return &task, nil
}

func (r *AutomationRepository) FindTasksByUserID(ctx context.Context, userID primitive.ObjectID) ([]*model.AutomationTask, error) {
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	cursor, err := r.taskRepo.Find(ctx, bson.M{"user_id": userID}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var tasks []*model.AutomationTask
	if err := cursor.All(ctx, &tasks); err != nil {
		return nil, err
	}
	return tasks, nil
}

func (r *AutomationRepository) FindTasksByDeviceID(ctx context.Context, deviceID primitive.ObjectID) ([]*model.AutomationTask, error) {
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	cursor, err := r.taskRepo.Find(ctx, bson.M{"device_id": deviceID}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var tasks []*model.AutomationTask
	if err := cursor.All(ctx, &tasks); err != nil {
		return nil, err
	}
	return tasks, nil
}

func (r *AutomationRepository) UpdateTaskStatus(ctx context.Context, id primitive.ObjectID, status, result, errMsg string) error {
	update := bson.M{
		"$set": bson.M{
			"status": status,
			"result": result,
			"error":  errMsg,
		},
	}
	now := time.Now()
	switch status {
	case "running":
		update["$set"].(bson.M)["started_at"] = now
	case "completed", "failed", "cancelled":
		update["$set"].(bson.M)["completed_at"] = now
	}
	updateResult, err := r.taskRepo.UpdateByID(ctx, id, update)
	return checkUpdateResult(updateResult, err)
}

func (r *AutomationRepository) CountRunningTasksByUserID(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	return r.taskRepo.CountDocuments(ctx, bson.M{
		"user_id": userID,
		"status":  "running",
	})
}

func (r *AutomationRepository) DeleteTask(ctx context.Context, id primitive.ObjectID) error {
	result, err := r.taskRepo.DeleteOne(ctx, bson.M{"_id": id})
	return checkDeleteResult(result, err)
}

// ==================== Schedule CRUD ====================

func (r *AutomationRepository) CreateSchedule(ctx context.Context, schedule *model.Schedule) error {
	if schedule.ID.IsZero() {
		schedule.ID = primitive.NewObjectID()
	}
	now := time.Now()
	schedule.CreatedAt = now
	schedule.UpdatedAt = now
	_, err := r.scheduleRepo.InsertOne(ctx, schedule)
	return err
}

func (r *AutomationRepository) FindScheduleByID(ctx context.Context, id primitive.ObjectID) (*model.Schedule, error) {
	var schedule model.Schedule
	err := r.scheduleRepo.FindOne(ctx, bson.M{"_id": id}).Decode(&schedule)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, nil
		}
		return nil, err
	}
	return &schedule, nil
}

func (r *AutomationRepository) FindSchedulesByUserID(ctx context.Context, userID primitive.ObjectID) ([]*model.Schedule, error) {
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	cursor, err := r.scheduleRepo.Find(ctx, bson.M{"user_id": userID}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var schedules []*model.Schedule
	if err := cursor.All(ctx, &schedules); err != nil {
		return nil, err
	}
	return schedules, nil
}

func (r *AutomationRepository) FindEnabledSchedules(ctx context.Context) ([]*model.Schedule, error) {
	cursor, err := r.scheduleRepo.Find(ctx, bson.M{"enabled": true})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var schedules []*model.Schedule
	if err := cursor.All(ctx, &schedules); err != nil {
		return nil, err
	}
	return schedules, nil
}

func (r *AutomationRepository) FindSchedulesByDeviceID(ctx context.Context, deviceID primitive.ObjectID) ([]*model.Schedule, error) {
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	cursor, err := r.scheduleRepo.Find(ctx, bson.M{"device_id": deviceID}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var schedules []*model.Schedule
	if err := cursor.All(ctx, &schedules); err != nil {
		return nil, err
	}
	return schedules, nil
}

func (r *AutomationRepository) UpdateSchedule(ctx context.Context, id primitive.ObjectID, schedule *model.Schedule) error {
	schedule.UpdatedAt = time.Now()
	update := bson.M{
		"$set": bson.M{
			"name":       schedule.Name,
			"type":       schedule.Type,
			"cron":       schedule.Cron,
			"script_id":  schedule.ScriptID,
			"device_id":  schedule.DeviceID,
			"enabled":    schedule.Enabled,
			"updated_at": schedule.UpdatedAt,
		},
	}
	result, err := r.scheduleRepo.UpdateByID(ctx, id, update)
	return checkUpdateResult(result, err)
}

func (r *AutomationRepository) UpdateScheduleEnabled(ctx context.Context, id primitive.ObjectID, enabled bool) error {
	update := bson.M{
		"$set": bson.M{
			"enabled":    enabled,
			"updated_at": time.Now(),
		},
	}
	result, err := r.scheduleRepo.UpdateByID(ctx, id, update)
	return checkUpdateResult(result, err)
}

func (r *AutomationRepository) UpdateScheduleLastRun(ctx context.Context, id primitive.ObjectID, nextRun time.Time) error {
	update := bson.M{
		"$set": bson.M{
			"last_run_at": time.Now(),
			"next_run_at": nextRun,
			"updated_at":  time.Now(),
		},
	}
	result, err := r.scheduleRepo.UpdateByID(ctx, id, update)
	return checkUpdateResult(result, err)
}

func (r *AutomationRepository) DeleteSchedule(ctx context.Context, id primitive.ObjectID) error {
	result, err := r.scheduleRepo.DeleteOne(ctx, bson.M{"_id": id})
	return checkDeleteResult(result, err)
}

func (r *AutomationRepository) DeleteSchedulesByDeviceID(ctx context.Context, deviceID primitive.ObjectID) error {
	_, err := r.scheduleRepo.DeleteMany(ctx, bson.M{"device_id": deviceID})
	return err
}
