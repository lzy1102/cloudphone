// Package model 数据模型
package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// DeviceFile 设备文件
type DeviceFile struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	DeviceID  primitive.ObjectID `bson:"device_id" json:"device_id"`
	UserID    primitive.ObjectID `bson:"user_id" json:"user_id"`
	Filename  string             `bson:"filename" json:"filename"`
	Path      string             `bson:"path" json:"path,omitempty"`
	Size      int64              `bson:"size" json:"size"`
	MimeType  string             `bson:"mime_type" json:"mime_type"`
	CreatedAt time.Time          `bson:"created_at" json:"created_at"`
}
