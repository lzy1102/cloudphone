package handler

import (
	"strconv"

	"github.com/cloudphone/api-gateway/internal/middleware"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/cloudphone/api-gateway/pkg/response"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type SecurityHandler struct {
	auditService *service.AuditService
}

func NewSecurityHandler(auditService *service.AuditService) *SecurityHandler {
	return &SecurityHandler{
		auditService: auditService,
	}
}

func (h *SecurityHandler) GetLoginHistory(c *gin.Context) {
	userID := middleware.GetUserID(c)
	page := int64(1)
	pageSize := int64(20)
	if p, err := strconv.Atoi(c.Query("page")); err == nil && p > 0 {
		page = int64(p)
	}
	if ps, err := strconv.Atoi(c.Query("page_size")); err == nil && ps > 0 {
		pageSize = int64(ps)
	}

	if h.auditService == nil {
		response.SuccessWithPage(c, []interface{}{}, 0, int(page), int(pageSize))
		return
	}

	logs, total, err := h.auditService.GetLoginHistory(c.Request.Context(), userID, page, pageSize)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.SuccessWithPage(c, logs, total, int(page), int(pageSize))
}

func (h *SecurityHandler) GetAuditLogs(c *gin.Context) {
	userID := middleware.GetUserID(c)
	page := int64(1)
	pageSize := int64(20)
	if p, err := strconv.Atoi(c.Query("page")); err == nil && p > 0 {
		page = int64(p)
	}
	if ps, err := strconv.Atoi(c.Query("page_size")); err == nil && ps > 0 {
		pageSize = int64(ps)
	}

	if h.auditService == nil {
		response.SuccessWithPage(c, []interface{}{}, 0, int(page), int(pageSize))
		return
	}

	logs, total, err := h.auditService.GetAuditLogs(c.Request.Context(), userID, page, pageSize)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.SuccessWithPage(c, logs, total, int(page), int(pageSize))
}

func (h *SecurityHandler) GetIPWhitelist(c *gin.Context) {
	response.Success(c, []interface{}{})
}

func (h *SecurityHandler) AddIPWhitelist(c *gin.Context) {
	response.BadRequest(c, "IP 白名单功能尚未实现")
}

func (h *SecurityHandler) DeleteIPWhitelist(c *gin.Context) {
	_, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的 ID")
		return
	}
	response.BadRequest(c, "IP 白名单功能尚未实现")
}

func (h *SecurityHandler) ToggleIPWhitelist(c *gin.Context) {
	response.BadRequest(c, "IP 白名单功能尚未实现")
}
