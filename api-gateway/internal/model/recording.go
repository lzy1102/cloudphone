// Package model 数据模型
package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// RecordingStatus 录制状态
type RecordingStatus string

const (
	RecordingStatusRecording  RecordingStatus = "recording"
	RecordingStatusCompleted  RecordingStatus = "completed"
	RecordingStatusFailed     RecordingStatus = "failed"
)

// Recording 录制记录
type Recording struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	DeviceID  primitive.ObjectID `bson:"device_id" json:"device_id"`
	UserID    primitive.ObjectID `bson:"user_id" json:"user_id"`
	StartTime time.Time          `bson:"start_time" json:"start_time"`
	EndTime   *time.Time         `bson:"end_time,omitempty" json:"end_time,omitempty"`
	Duration  int                `bson:"duration" json:"duration"` // 秒
	Status    RecordingStatus    `bson:"status" json:"status"`
	Format    string             `bson:"format" json:"format"`   // mp4, webm
	FilePath  string             `bson:"file_path,omitempty" json:"file_path,omitempty"`
	FileSize  int64              `bson:"file_size" json:"file_size"`
	CreatedAt time.Time          `bson:"created_at" json:"created_at"`
}
