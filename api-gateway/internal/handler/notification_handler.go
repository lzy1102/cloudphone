// Package handler HTTP 处理器
package handler

import (
	"github.com/cloudphone/api-gateway/internal/middleware"
	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/cloudphone/api-gateway/pkg/response"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// NotificationHandler 通知处理器
type NotificationHandler struct {
	notificationService *service.NotificationService
}

// NewNotificationHandler 创建通知处理器
func NewNotificationHandler(notificationService *service.NotificationService) *NotificationHandler {
	return &NotificationHandler{
		notificationService: notificationService,
	}
}

// GetNotifications 获取通知
func (h *NotificationHandler) GetNotifications(c *gin.Context) {
	userID := middleware.GetUserID(c)
	page := int64(1)
	pageSize := int64(20)
	notifications, total, err := h.notificationService.GetUserNotifications(c.Request.Context(), userID, page, pageSize)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.SuccessWithPage(c, notifications, total, int(page), int(pageSize))
}

// MarkNotificationsRead 标记通知已读
func (h *NotificationHandler) MarkNotificationsRead(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var req struct {
		IDs []string `json:"ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	for _, idStr := range req.IDs {
		if id, err := primitive.ObjectIDFromHex(idStr); err == nil {
			if err := h.notificationService.MarkAsRead(c.Request.Context(), id, userID); err != nil {
				response.Error(c, err)
				return
			}
		}
	}
	response.Success(c, nil)
}

// MarkAllNotificationsRead 标记所有通知已读
func (h *NotificationHandler) MarkAllNotificationsRead(c *gin.Context) {
	userID := middleware.GetUserID(c)
	if err := h.notificationService.MarkAllAsRead(c.Request.Context(), userID); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// DeleteNotification 删除通知
func (h *NotificationHandler) DeleteNotification(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的通知 ID")
		return
	}
	userID := middleware.GetUserID(c)
	if err := h.notificationService.DeleteNotification(c.Request.Context(), id, userID); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// GetNotificationSettings 获取通知设置
func (h *NotificationHandler) GetNotificationSettings(c *gin.Context) {
	userID := middleware.GetUserID(c)
	settings, err := h.notificationService.GetNotificationSettings(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, settings)
}

// UpdateNotificationSettings 更新通知设置
func (h *NotificationHandler) UpdateNotificationSettings(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var settings model.NotificationSettings
	if err := c.ShouldBindJSON(&settings); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.notificationService.UpdateNotificationSettings(c.Request.Context(), userID, &settings); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}
