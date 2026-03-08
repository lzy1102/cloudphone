// Package model 数据模型
package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// APIKeyStatus API Key 状态
type APIKeyStatus string

const (
	APIKeyStatusActive  APIKeyStatus = "active"
	APIKeyStatusRevoked APIKeyStatus = "revoked"
	APIKeyStatusExpired APIKeyStatus = "expired"
)

// APIKey API 密钥
type APIKey struct {
	ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	UserID      primitive.ObjectID `bson:"user_id" json:"user_id"`
	KeyID       string             `bson:"key_id" json:"key_id"`
	KeySecret   string             `bson:"key_secret" json:"-"` // 不返回给前端
	Name        string             `bson:"name" json:"name"`
	Description string             `bson:"description,omitempty" json:"description,omitempty"`
	Permissions []string           `bson:"permissions,omitempty" json:"permissions,omitempty"`
	Status      APIKeyStatus       `bson:"status" json:"status"`
	ExpiresAt   *time.Time         `bson:"expires_at,omitempty" json:"expires_at,omitempty"`
	LastUsedAt  *time.Time         `bson:"last_used_at,omitempty" json:"last_used_at,omitempty"`
	CreatedAt   time.Time          `bson:"created_at" json:"created_at"`
	UpdatedAt   *time.Time         `bson:"updated_at,omitempty" json:"updated_at,omitempty"`
}

// HasPermission 检查权限
func (k *APIKey) HasPermission(permission string) bool {
	if len(k.Permissions) == 0 {
		return true // 空权限列表表示拥有所有权限
	}
	for _, p := range k.Permissions {
		if p == permission || p == "*" {
			return true
		}
	}
	return false
}

// IsExpired 检查是否过期
func (k *APIKey) IsExpired() bool {
	if k.ExpiresAt == nil {
		return false
	}
	return k.ExpiresAt.Before(time.Now())
}

// IsActive 检查是否有效
func (k *APIKey) IsActive() bool {
	return k.Status == APIKeyStatusActive && !k.IsExpired()
}
