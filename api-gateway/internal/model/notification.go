// Package model 数据模型
package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Notification 通知
type Notification struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	UserID    primitive.ObjectID `bson:"user_id,omitempty" json:"user_id,omitempty"`
	DeviceID  primitive.ObjectID `bson:"device_id,omitempty" json:"device_id,omitempty"`
	Type      string             `bson:"type" json:"type"`
	Title     string             `bson:"title" json:"title"`
	Content   string             `bson:"content" json:"content"`
	Priority  int                `bson:"priority" json:"priority"`
	IsRead    bool               `bson:"is_read" json:"is_read"`
	Data      map[string]interface{} `bson:"data,omitempty" json:"data,omitempty"`
	CreatedAt time.Time          `bson:"created_at" json:"created_at"`
}

// NotificationSettings 通知设置
type NotificationSettings struct {
	EmailEnabled   bool `json:"email_enabled" bson:"email_enabled"`
	PushEnabled    bool `json:"push_enabled" bson:"push_enabled"`
	DeviceNotify   bool `json:"device_notify" bson:"device_notify"`
	BillingNotify  bool `json:"billing_notify" bson:"billing_notify"`
	SecurityNotify bool `json:"security_notify" bson:"security_notify"`
}
