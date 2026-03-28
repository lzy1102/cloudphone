// Package handler HTTP 处理器
package handler

import (
	"github.com/cloudphone/api-gateway/internal/middleware"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/cloudphone/api-gateway/pkg/response"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// SecurityHandler 安全处理器
type SecurityHandler struct {
	deviceService *service.DeviceService
	auditService  *service.AuditService
}

// NewSecurityHandler 创建安全处理器
func NewSecurityHandler(deviceService *service.DeviceService, auditService *service.AuditService) *SecurityHandler {
	return &SecurityHandler{
		deviceService: deviceService,
		auditService:  auditService,
	}
}

// GetLoginHistory 获取登录历史
func (h *SecurityHandler) GetLoginHistory(c *gin.Context) {
	userID := middleware.GetUserID(c)
	page := int64(1)
	pageSize := int64(20)
	history, total, err := h.auditService.GetLoginHistory(c.Request.Context(), userID, page, pageSize)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.SuccessWithPage(c, history, total, int(page), int(pageSize))
}

// GetAuditLogs 获取审计日志
func (h *SecurityHandler) GetAuditLogs(c *gin.Context) {
	userID := middleware.GetUserID(c)
	page := int64(1)
	pageSize := int64(20)
	logs, total, err := h.auditService.GetUserLogs(c.Request.Context(), userID, page, pageSize)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.SuccessWithPage(c, logs, total, int(page), int(pageSize))
}

// GetIPWhitelist 获取 IP 白名单
func (h *SecurityHandler) GetIPWhitelist(c *gin.Context) {
	userID := middleware.GetUserID(c)
	whitelist, err := h.deviceService.GetIPWhitelist(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, whitelist)
}

// AddIPWhitelist 添加 IP 白名单
func (h *SecurityHandler) AddIPWhitelist(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var req struct {
		IP string `json:"ip" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.deviceService.AddIPWhitelist(c.Request.Context(), userID, req.IP); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// DeleteIPWhitelist 删除 IP 白名单
func (h *SecurityHandler) DeleteIPWhitelist(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的白名单 ID")
		return
	}
	if err := h.deviceService.DeleteIPWhitelist(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// ToggleIPWhitelist 切换 IP 白名单开关
func (h *SecurityHandler) ToggleIPWhitelist(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.deviceService.ToggleIPWhitelist(c.Request.Context(), userID, req.Enabled); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}
