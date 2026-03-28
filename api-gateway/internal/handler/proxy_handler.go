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

// ProxyHandler 代理处理器
type ProxyHandler struct {
	deviceService *service.DeviceService
}

// NewProxyHandler 创建代理处理器
func NewProxyHandler(deviceService *service.DeviceService) *ProxyHandler {
	return &ProxyHandler{
		deviceService: deviceService,
	}
}

// ListProxies 列出代理
func (h *ProxyHandler) ListProxies(c *gin.Context) {
	userID := middleware.GetUserID(c)
	proxies, err := h.deviceService.ListProxies(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, proxies)
}

// CreateProxy 创建代理
func (h *ProxyHandler) CreateProxy(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var proxy model.Proxy
	if err := c.ShouldBindJSON(&proxy); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.deviceService.CreateProxy(c.Request.Context(), userID, &proxy); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, proxy)
}

// ImportProxies 导入代理
func (h *ProxyHandler) ImportProxies(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var req struct {
		Proxies []*model.Proxy `json:"proxies" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.deviceService.ImportProxies(c.Request.Context(), userID, req.Proxies); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// GetProxy 获取代理
func (h *ProxyHandler) GetProxy(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的代理 ID")
		return
	}
	proxy, err := h.deviceService.GetProxy(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, proxy)
}

// UpdateProxy 更新代理
func (h *ProxyHandler) UpdateProxy(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的代理 ID")
		return
	}
	var proxy model.Proxy
	if err := c.ShouldBindJSON(&proxy); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.deviceService.UpdateProxy(c.Request.Context(), id, &proxy); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// DeleteProxy 删除代理
func (h *ProxyHandler) DeleteProxy(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的代理 ID")
		return
	}
	if err := h.deviceService.DeleteProxy(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// TestProxy 测试代理
func (h *ProxyHandler) TestProxy(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的代理 ID")
		return
	}
	result, err := h.deviceService.TestProxy(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, result)
}

// BatchTestProxies 批量测试代理
func (h *ProxyHandler) BatchTestProxies(c *gin.Context) {
	var req struct {
		IDs []string `json:"ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	ids := make([]primitive.ObjectID, 0, len(req.IDs))
	for _, idStr := range req.IDs {
		if id, err := primitive.ObjectIDFromHex(idStr); err == nil {
			ids = append(ids, id)
		}
	}
	results, err := h.deviceService.BatchTestProxies(c.Request.Context(), ids)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, results)
}
