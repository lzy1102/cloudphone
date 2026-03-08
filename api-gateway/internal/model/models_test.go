package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// TestAPIKeyHasPermission 测试 API Key 权限检查
func TestAPIKeyHasPermission(t *testing.T) {
	tests := []struct {
		name        string
		permissions []string
		check       string
		expected    bool
	}{
		{"empty permissions", []string{}, "device:read", true},
		{"empty permissions any", []string{}, "any:action", true},
		{"exact match", []string{"device:read", "device:write"}, "device:read", true},
		{"no match", []string{"device:read"}, "admin:delete", false},
		{"wildcard", []string{"*"}, "any:permission", true},
		{"wildstar star", []string{"*"}, "everything", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key := &APIKey{Permissions: tt.permissions}
			assert.Equal(t, tt.expected, key.HasPermission(tt.check))
		})
	}
}

// TestAPIKeyIsExpired 测试 API Key 过期检查
func TestAPIKeyIsExpired(t *testing.T) {
	t.Run("no expiry", func(t *testing.T) {
		key := &APIKey{}
		assert.False(t, key.IsExpired())
	})

	t.Run("already expired", func(t *testing.T) {
		pastTime := time.Now().Add(-24 * time.Hour)
		key := &APIKey{ExpiresAt: &pastTime}
		assert.True(t, key.IsExpired())
	})

	t.Run("not expired yet", func(t *testing.T) {
		futureTime := time.Now().Add(24 * time.Hour)
		key := &APIKey{ExpiresAt: &futureTime}
		assert.False(t, key.IsExpired())
	})
}

// TestAPIKeyIsActive 测试 API Key 活跃状态
func TestAPIKeyIsActive(t *testing.T) {
	futureTime := time.Now().Add(24 * time.Hour)
	pastTime := time.Now().Add(-24 * time.Hour)

	tests := []struct {
		name     string
		status   APIKeyStatus
		expiresAt *time.Time
		expected bool
	}{
		{"active and not expired", APIKeyStatusActive, &futureTime, true},
		{"active but expired", APIKeyStatusActive, &pastTime, false},
		{"active no expiry", APIKeyStatusActive, nil, true},
		{"revoked", APIKeyStatusRevoked, &futureTime, false},
		{"expired status", APIKeyStatusExpired, &futureTime, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key := &APIKey{Status: tt.status, ExpiresAt: tt.expiresAt}
			assert.Equal(t, tt.expected, key.IsActive())
		})
	}
}

// TestNotificationCreation 测试通知创建
func TestNotificationCreation(t *testing.T) {
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()

	notification := &Notification{
		UserID:    userID,
		DeviceID:  deviceID,
		Type:      "device",
		Title:     "设备离线",
		Content:   "您的设备已离线",
		Priority:  1,
		IsRead:    false,
		Data:      map[string]interface{}{"device_id": deviceID.Hex()},
		CreatedAt: time.Now(),
	}

	assert.Equal(t, userID, notification.UserID)
	assert.Equal(t, deviceID, notification.DeviceID)
	assert.Equal(t, "device", notification.Type)
	assert.Equal(t, "设备离线", notification.Title)
	assert.False(t, notification.IsRead)
	assert.NotNil(t, notification.Data)
}

// TestAuditLogCreation 测试审计日志创建
func TestAuditLogCreation(t *testing.T) {
	userID := primitive.NewObjectID()

	auditLog := &AuditLog{
		UserID:       userID,
		Action:       "login",
		ResourceType: "session",
		ResourceID:   "session_001",
		IPAddress:    "192.168.1.100",
		UserAgent:    "Mozilla/5.0",
		Status:       "success",
		Details:      map[string]interface{}{"method": "password"},
		CreatedAt:    time.Now(),
	}

	assert.Equal(t, userID, auditLog.UserID)
	assert.Equal(t, "login", auditLog.Action)
	assert.Equal(t, "session", auditLog.ResourceType)
	assert.Equal(t, "192.168.1.100", auditLog.IPAddress)
	assert.Equal(t, "success", auditLog.Status)
}

// TestAuditLogWithFailedStatus 测试失败状态的审计日志
func TestAuditLogWithFailedStatus(t *testing.T) {
	userID := primitive.NewObjectID()

	auditLog := &AuditLog{
		UserID:       userID,
		Action:       "login",
		ResourceType: "session",
		IPAddress:    "192.168.1.100",
		Status:       "failed",
		Error:        "invalid credentials",
		CreatedAt:    time.Now(),
	}

	assert.Equal(t, "failed", auditLog.Status)
	assert.Equal(t, "invalid credentials", auditLog.Error)
}

// TestDeviceGroupCreation 测试设备分组创建
func TestDeviceGroupCreation(t *testing.T) {
	userID := primitive.NewObjectID()
	parentID := primitive.NewObjectID()

	group := &DeviceGroup{
		UserID:    userID,
		Name:      "生产环境",
		ParentID:  parentID,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	assert.Equal(t, userID, group.UserID)
	assert.Equal(t, "生产环境", group.Name)
	assert.Equal(t, parentID, group.ParentID)
}

// TestNotificationSettingsDefaults 测试通知设置
func TestNotificationSettingsDefaults(t *testing.T) {
	settings := &NotificationSettings{
		EmailEnabled:   true,
		PushEnabled:    true,
		DeviceNotify:   true,
		BillingNotify:  true,
		SecurityNotify: true,
	}

	assert.True(t, settings.EmailEnabled)
	assert.True(t, settings.PushEnabled)
	assert.True(t, settings.DeviceNotify)
	assert.True(t, settings.BillingNotify)
	assert.True(t, settings.SecurityNotify)
}

// TestNotificationSettingsDisabled 测试禁用通知设置
func TestNotificationSettingsDisabled(t *testing.T) {
	settings := &NotificationSettings{
		EmailEnabled:   false,
		PushEnabled:    false,
		DeviceNotify:   false,
		BillingNotify:  false,
		SecurityNotify: false,
	}

	assert.False(t, settings.EmailEnabled)
	assert.False(t, settings.PushEnabled)
	assert.False(t, settings.DeviceNotify)
	assert.False(t, settings.BillingNotify)
	assert.False(t, settings.SecurityNotify)
}
