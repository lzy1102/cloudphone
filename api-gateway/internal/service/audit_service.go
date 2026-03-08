// Package service 业务逻辑层
package service

import (
	"context"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/repository"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// AuditAction 审计动作类型
type AuditAction string

const (
	// 认证相关
	ActionLogin         AuditAction = "login"
	ActionLogout        AuditAction = "logout"
	ActionRegister      AuditAction = "register"
	ActionPasswordChange AuditAction = "password_change"
	Action2FAEnable     AuditAction = "2fa_enable"
	Action2FADisable    AuditAction = "2fa_disable"

	// 设备相关
	ActionDeviceCreate  AuditAction = "device_create"
	ActionDeviceStart   AuditAction = "device_start"
	ActionDeviceStop    AuditAction = "device_stop"
	ActionDeviceDelete  AuditAction = "device_delete"
	ActionDeviceBackup  AuditAction = "device_backup"
	ActionDeviceRestore AuditAction = "device_restore"

	// 用户相关
	ActionProfileUpdate  AuditAction = "profile_update"
	ActionEmailChange    AuditAction = "email_change"
	ActionPhoneChange    AuditAction = "phone_change"

	// 计费相关
	ActionBalanceRecharge AuditAction = "balance_recharge"
	ActionBalanceConsume  AuditAction = "balance_consume"

	// 安全相关
	ActionAPIKeyCreate AuditAction = "api_key_create"
	ActionAPIKeyDelete AuditAction = "api_key_delete"
	ActionSessionRevoke AuditAction = "session_revoke"
)

// AuditService 审计服务
type AuditService struct {
	auditRepo *repository.AuditLogRepository
}

// NewAuditService 创建审计服务
func NewAuditService(auditRepo *repository.AuditLogRepository) *AuditService {
	return &AuditService{
		auditRepo: auditRepo,
	}
}

// LogRequest 日志请求
type LogRequest struct {
	UserID      primitive.ObjectID  `json:"user_id"`
	Action      AuditAction         `json:"action"`
	ResourceType string             `json:"resource_type"`
	ResourceID   string             `json:"resource_id"`
	IPAddress   string              `json:"ip_address"`
	UserAgent   string              `json:"user_agent"`
	Details     map[string]interface{} `json:"details"`
	Status      string              `json:"status"` // success, failed
	Error       string              `json:"error,omitempty"`
}

// Log 记录审计日志
func (s *AuditService) Log(ctx context.Context, req *LogRequest) error {
	log := &model.AuditLog{
		UserID:       req.UserID,
		Action:       string(req.Action),
		ResourceType: req.ResourceType,
		ResourceID:   req.ResourceID,
		IPAddress:    req.IPAddress,
		UserAgent:    req.UserAgent,
		Details:      req.Details,
		Status:       req.Status,
		Error:        req.Error,
		CreatedAt:    time.Now(),
	}

	return s.auditRepo.Create(ctx, log)
}

// LogLogin 记录登录
func (s *AuditService) LogLogin(ctx context.Context, userID primitive.ObjectID, ipAddress, userAgent, status string) error {
	return s.Log(ctx, &LogRequest{
		UserID:      userID,
		Action:      ActionLogin,
		ResourceType: "session",
		IPAddress:   ipAddress,
		UserAgent:   userAgent,
		Status:      status,
	})
}

// LogLogout 记录登出
func (s *AuditService) LogLogout(ctx context.Context, userID primitive.ObjectID, ipAddress string) error {
	return s.Log(ctx, &LogRequest{
		UserID:      userID,
		Action:      ActionLogout,
		ResourceType: "session",
		IPAddress:   ipAddress,
		Status:      "success",
	})
}

// LogDeviceAction 记录设备操作
func (s *AuditService) LogDeviceAction(ctx context.Context, userID primitive.ObjectID, action AuditAction, deviceID, ipAddress string, details map[string]interface{}) error {
	return s.Log(ctx, &LogRequest{
		UserID:       userID,
		Action:       action,
		ResourceType: "device",
		ResourceID:   deviceID,
		IPAddress:    ipAddress,
		Details:      details,
		Status:       "success",
	})
}

// LogBalanceChange 记录余额变更
func (s *AuditService) LogBalanceChange(ctx context.Context, userID primitive.ObjectID, action AuditAction, amount int64, details map[string]interface{}) error {
	if details == nil {
		details = make(map[string]interface{})
	}
	details["amount"] = amount

	return s.Log(ctx, &LogRequest{
		UserID:       userID,
		Action:       action,
		ResourceType: "balance",
		IPAddress:    "", // 内部操作可能没有 IP
		Details:      details,
		Status:       "success",
	})
}

// ListRequest 列表请求
type ListRequest struct {
	UserID       *primitive.ObjectID `form:"user_id"`
	Action       string              `form:"action"`
	ResourceType string              `form:"resource_type"`
	StartDate    *time.Time          `form:"start_date"`
	EndDate      *time.Time          `form:"end_date"`
	Page         int64               `form:"page"`
	PageSize     int64               `form:"page_size"`
}

// List 列出审计日志
func (s *AuditService) List(ctx context.Context, req *ListRequest) ([]*model.AuditLog, int64, error) {
	filter := bson.M{}

	if req.UserID != nil {
		filter["user_id"] = *req.UserID
	}
	if req.Action != "" {
		filter["action"] = req.Action
	}
	if req.ResourceType != "" {
		filter["resource_type"] = req.ResourceType
	}

	if req.StartDate != nil || req.EndDate != nil {
		dateFilter := bson.M{}
		if req.StartDate != nil {
			dateFilter["$gte"] = *req.StartDate
		}
		if req.EndDate != nil {
			dateFilter["$lte"] = *req.EndDate
		}
		filter["created_at"] = dateFilter
	}

	return s.auditRepo.List(ctx, filter, req.Page, req.PageSize)
}

// GetUserLogs 获取用户日志
func (s *AuditService) GetUserLogs(ctx context.Context, userID primitive.ObjectID, page, pageSize int64) ([]*model.AuditLog, int64, error) {
	return s.auditRepo.ListByUserID(ctx, userID, page, pageSize)
}

// GetLoginHistory 获取登录历史
func (s *AuditService) GetLoginHistory(ctx context.Context, userID primitive.ObjectID, page, pageSize int64) ([]*model.AuditLog, int64, error) {
	filter := bson.M{
		"user_id": userID,
		"action": bson.M{
			"$in": []string{string(ActionLogin), string(ActionLogout)},
		},
	}

	return s.auditRepo.List(ctx, filter, page, pageSize)
}

// GetSecurityEvents 获取安全事件
func (s *AuditService) GetSecurityEvents(ctx context.Context, userID primitive.ObjectID, page, pageSize int64) ([]*model.AuditLog, int64, error) {
	filter := bson.M{
		"user_id": userID,
		"action": bson.M{
			"$in": []string{
				string(ActionLogin),
				string(ActionPasswordChange),
				string(Action2FAEnable),
				string(Action2FADisable),
				string(ActionEmailChange),
				string(ActionAPIKeyCreate),
				string(ActionAPIKeyDelete),
			},
		},
	}

	return s.auditRepo.List(ctx, filter, page, pageSize)
}

// DeleteOldLogs 删除旧日志
func (s *AuditService) DeleteOldLogs(ctx context.Context, before time.Time) (int64, error) {
	return s.auditRepo.DeleteBefore(ctx, before)
}

// CleanupOldLogs 清理旧日志（保留最近90天）
func (s *AuditService) CleanupOldLogs(ctx context.Context) error {
	before := time.Now().AddDate(0, 0, -90) // 90天前
	_, err := s.DeleteOldLogs(ctx, before)
	return err
}

// GetStats 获取统计
func (s *AuditService) GetStats(ctx context.Context, userID primitive.ObjectID, startDate, endDate time.Time) (*AuditStats, error) {
	filter := bson.M{
		"user_id": userID,
		"created_at": bson.M{
			"$gte": startDate,
			"$lte": endDate,
		},
	}

	logs, _, err := s.auditRepo.List(ctx, filter, 1, 10000)
	if err != nil {
		return nil, err
	}

	stats := &AuditStats{
		ByAction: make(map[string]int64),
		ByStatus: make(map[string]int64),
	}

	for _, log := range logs {
		stats.ByAction[log.Action]++
		stats.ByStatus[log.Status]++
		stats.Total++
	}

	return stats, nil
}

// AuditStats 审计统计
type AuditStats struct {
	Total    int64            `json:"total"`
	ByAction map[string]int64 `json:"by_action"`
	ByStatus map[string]int64 `json:"by_status"`
}
