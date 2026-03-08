// Package service 业务逻辑层
package service

import (
	"context"
	"sync"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/repository"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// NotificationType 通知类型
type NotificationType string

const (
	NotificationTypeSystem     NotificationType = "system"     // 系统通知
	NotificationTypeDevice     NotificationType = "device"     // 设备通知
	NotificationTypeBilling    NotificationType = "billing"    // 计费通知
	NotificationTypeSecurity   NotificationType = "security"   // 安全通知
	NotificationTypeAnnouncement NotificationType = "announcement" // 公告
)

// NotificationPriority 通知优先级
type NotificationPriority int

const (
	PriorityLow      NotificationPriority = 1
	PriorityNormal   NotificationPriority = 2
	PriorityHigh     NotificationPriority = 3
	PriorityCritical NotificationPriority = 4
)

// NotificationService 通知服务
type NotificationService struct {
	notificationRepo *repository.NotificationRepository
	userRepo        *repository.UserRepository
	emailService    EmailService
	wsHub           WebSocketHub
	mu              sync.Mutex
	subscribers     map[string][]chan *model.Notification
}

// WebSocketHub WebSocket Hub 接口
type WebSocketHub interface {
	BroadcastToUser(userID string, message interface{})
}

// NewNotificationService 创建通知服务
func NewNotificationService(
	notificationRepo *repository.NotificationRepository,
	userRepo *repository.UserRepository,
	emailService EmailService,
	wsHub WebSocketHub,
) *NotificationService {
	return &NotificationService{
		notificationRepo: notificationRepo,
		userRepo:        userRepo,
		emailService:    emailService,
		wsHub:           wsHub,
		subscribers:     make(map[string][]chan *model.Notification),
	}
}

// CreateNotificationRequest 创建通知请求
type CreateNotificationRequest struct {
	Type        NotificationType     `json:"type" binding:"required"`
	Title       string              `json:"title" binding:"required"`
	Content     string              `json:"content" binding:"required"`
	Priority    NotificationPriority `json:"priority"`
	UserID      *primitive.ObjectID `json:"user_id,omitempty"` // 为空则发送给所有用户
	DeviceID    *primitive.ObjectID `json:"device_id,omitempty"`
	Data        map[string]interface{} `json:"data,omitempty"`
	SendEmail   bool                `json:"send_email"`
}

// CreateNotification 创建通知
func (s *NotificationService) CreateNotification(ctx context.Context, req *CreateNotificationRequest) (*model.Notification, error) {
	notification := &model.Notification{
		Type:      string(req.Type),
		Title:     req.Title,
		Content:   req.Content,
		Priority: int(req.Priority),
		IsRead:    false,
		Data:      req.Data,
		CreatedAt: time.Now(),
	}

	if req.UserID != nil {
		notification.UserID = *req.UserID
	}

	if req.DeviceID != nil {
		notification.DeviceID = *req.DeviceID
	}

	// 保存通知
	if err := s.notificationRepo.Create(ctx, notification); err != nil {
		return nil, err
	}

	// 发送实时通知
	if s.wsHub != nil && req.UserID != nil {
		s.wsHub.BroadcastToUser(req.UserID.Hex(), map[string]interface{}{
			"type": "notification",
			"data": notification,
		})
	}

	// 发送邮件
	if req.SendEmail && s.emailService != nil && req.UserID != nil {
		user, err := s.userRepo.FindByID(ctx, *req.UserID)
		if err == nil {
			go func() {
				_ = s.emailService.SendNotificationEmail(
					user.Email,
					req.Title,
					req.Content,
				)
			}()
		}
	}

	return notification, nil
}

// GetUserNotifications 获取用户通知
func (s *NotificationService) GetUserNotifications(ctx context.Context, userID primitive.ObjectID, page, pageSize int64) ([]*model.Notification, int64, error) {
	filter := bson.M{
		"user_id": userID,
	}

	return s.notificationRepo.List(ctx, filter, page, pageSize)
}

// GetUnreadCount 获取未读数量
func (s *NotificationService) GetUnreadCount(ctx context.Context, userID primitive.ObjectID) (int64, error) {
	return s.notificationRepo.CountUnreadByUserID(ctx, userID)
}

// MarkAsRead 标记为已读
func (s *NotificationService) MarkAsRead(ctx context.Context, id, userID primitive.ObjectID) error {
	notification, err := s.notificationRepo.FindByID(ctx, id)
	if err != nil {
		return apperrors.ErrNotFound
	}

	if !notification.UserID.IsZero() && notification.UserID != userID {
		return apperrors.ErrPermissionDenied
	}

	return s.notificationRepo.MarkAsRead(ctx, id)
}

// MarkAllAsRead 标记所有为已读
func (s *NotificationService) MarkAllAsRead(ctx context.Context, userID primitive.ObjectID) error {
	return s.notificationRepo.MarkAllAsReadByUserID(ctx, userID)
}

// DeleteNotification 删除通知
func (s *NotificationService) DeleteNotification(ctx context.Context, id, userID primitive.ObjectID) error {
	notification, err := s.notificationRepo.FindByID(ctx, id)
	if err != nil {
		return apperrors.ErrNotFound
	}

	if !notification.UserID.IsZero() && notification.UserID != userID {
		return apperrors.ErrPermissionDenied
	}

	return s.notificationRepo.Delete(ctx, id)
}

// BroadcastSystemNotification 广播系统通知
func (s *NotificationService) BroadcastSystemNotification(ctx context.Context, title, content string, priority NotificationPriority) error {
	req := &CreateNotificationRequest{
		Type:     NotificationTypeSystem,
		Title:    title,
		Content:  content,
		Priority: priority,
	}

	// 创建通知记录
	notification := &model.Notification{
		Type:      string(req.Type),
		Title:     req.Title,
		Content:   req.Content,
		Priority: int(req.Priority),
		IsRead:    false,
		CreatedAt: time.Now(),
	}

	if err := s.notificationRepo.Create(ctx, notification); err != nil {
		return err
	}

	// 广播到所有连接的用户
	if s.wsHub != nil {
		s.wsHub.BroadcastToUser("", map[string]interface{}{
			"type": "system_notification",
			"data": notification,
		})
	}

	return nil
}

// SendDeviceNotification 发送设备通知
func (s *NotificationService) SendDeviceNotification(ctx context.Context, userID primitive.ObjectID, deviceID *primitive.ObjectID, title, content string) error {
	req := &CreateNotificationRequest{
		Type:     NotificationTypeDevice,
		Title:    title,
		Content:  content,
		Priority: PriorityNormal,
		UserID:   &userID,
		DeviceID: deviceID,
	}

	_, err := s.CreateNotification(ctx, req)
	return err
}

// SendBillingNotification 发送计费通知
func (s *NotificationService) SendBillingNotification(ctx context.Context, userID primitive.ObjectID, title, content string) error {
	req := &CreateNotificationRequest{
		Type:      NotificationTypeBilling,
		Title:     title,
		Content:   content,
		Priority:  PriorityHigh,
		UserID:    &userID,
		SendEmail: true,
	}

	_, err := s.CreateNotification(ctx, req)
	return err
}

// SendSecurityNotification 发送安全通知
func (s *NotificationService) SendSecurityNotification(ctx context.Context, userID primitive.ObjectID, title, content string) error {
	req := &CreateNotificationRequest{
		Type:      NotificationTypeSecurity,
		Title:     title,
		Content:   content,
		Priority:  PriorityCritical,
		UserID:    &userID,
		SendEmail: true,
	}

	_, err := s.CreateNotification(ctx, req)
	return err
}

// Subscribe 订阅实时通知
func (s *NotificationService) Subscribe(userID string) <-chan *model.Notification {
	s.mu.Lock()
	defer s.mu.Unlock()

	ch := make(chan *model.Notification, 10)
	s.subscribers[userID] = append(s.subscribers[userID], ch)

	return ch
}

// Unsubscribe 取消订阅
func (s *NotificationService) Unsubscribe(userID string, ch <-chan *model.Notification) {
	s.mu.Lock()
	defer s.mu.Unlock()

	subs := s.subscribers[userID]
	for i, sub := range subs {
		if sub == ch {
			s.subscribers[userID] = append(subs[:i], subs[i+1:]...)
			close(sub)
			break
		}
	}
}

// pushNotification 推送通知到订阅者
func (s *NotificationService) pushNotification(userID string, notification *model.Notification) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, ch := range s.subscribers[userID] {
		select {
		case ch <- notification:
		default:
			// 通道满了，丢弃
		}
	}
}

// GetNotificationSettings 获取通知设置
func (s *NotificationService) GetNotificationSettings(ctx context.Context, userID primitive.ObjectID) (*model.NotificationSettings, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if user.NotificationSettings == nil {
		return &model.NotificationSettings{
			EmailEnabled: true,
			PushEnabled:  true,
			DeviceNotify: true,
			BillingNotify: true,
			SecurityNotify: true,
		}, nil
	}

	return user.NotificationSettings, nil
}

// UpdateNotificationSettings 更新通知设置
func (s *NotificationService) UpdateNotificationSettings(ctx context.Context, userID primitive.ObjectID, settings *model.NotificationSettings) error {
	return s.userRepo.UpdateNotificationSettings(ctx, userID, settings)
}
