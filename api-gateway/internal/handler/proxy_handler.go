package handler

import (
	"github.com/cloudphone/api-gateway/internal/middleware"
	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/cloudphone/api-gateway/pkg/response"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type ProxyHandler struct {
	proxyService *service.ProxyService
}

func NewProxyHandler(proxyService *service.ProxyService) *ProxyHandler {
	return &ProxyHandler{
		proxyService: proxyService,
	}
}

func (h *ProxyHandler) ListProxies(c *gin.Context) {
	userID := middleware.GetUserID(c)
	proxies, err := h.proxyService.ListProxies(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, proxies)
}

func (h *ProxyHandler) CreateProxy(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var proxy model.Proxy
	if err := c.ShouldBindJSON(&proxy); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.proxyService.CreateProxy(c.Request.Context(), userID, &proxy); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, proxy)
}

func (h *ProxyHandler) ImportProxies(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var req struct {
		Proxies []*model.Proxy `json:"proxies" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.proxyService.ImportProxies(c.Request.Context(), userID, req.Proxies); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *ProxyHandler) GetProxy(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的代理 ID")
		return
	}
	proxy, err := h.proxyService.GetProxy(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, proxy)
}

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
	if err := h.proxyService.UpdateProxy(c.Request.Context(), id, &proxy); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *ProxyHandler) DeleteProxy(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的代理 ID")
		return
	}
	if err := h.proxyService.DeleteProxy(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *ProxyHandler) TestProxy(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的代理 ID")
		return
	}
	result, err := h.proxyService.TestProxy(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, result)
}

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
	results, err := h.proxyService.BatchTestProxies(c.Request.Context(), ids)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, results)
}
