// Package handler HTTP 处理器
package handler

import (
	"github.com/cloudphone/api-gateway/internal/middleware"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/cloudphone/api-gateway/pkg/response"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// APIKeyHandler API Key 处理器
type APIKeyHandler struct {
	apiKeyService *service.APIKeyService
}

// NewAPIKeyHandler 创建 API Key 处理器
func NewAPIKeyHandler(apiKeyService *service.APIKeyService) *APIKeyHandler {
	return &APIKeyHandler{
		apiKeyService: apiKeyService,
	}
}

// ListAPIKeys 列出 API Key
func (h *APIKeyHandler) ListAPIKeys(c *gin.Context) {
	userID := middleware.GetUserID(c)
	keys, err := h.apiKeyService.ListAPIKeys(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, keys)
}

// CreateAPIKey 创建 API Key
func (h *APIKeyHandler) CreateAPIKey(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var req service.CreateAPIKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	apiKey, fullKey, err := h.apiKeyService.CreateAPIKey(c.Request.Context(), userID, &req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, gin.H{
		"api_key":  apiKey,
		"full_key": fullKey,
	})
}

// UpdateAPIKey 更新 API Key
func (h *APIKeyHandler) UpdateAPIKey(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的 API Key ID")
		return
	}
	userID := middleware.GetUserID(c)
	var req service.UpdateAPIKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	apiKey, err := h.apiKeyService.UpdateAPIKey(c.Request.Context(), id, userID, &req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, apiKey)
}

// DeleteAPIKey 删除 API Key
func (h *APIKeyHandler) DeleteAPIKey(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的 API Key ID")
		return
	}
	userID := middleware.GetUserID(c)
	if err := h.apiKeyService.DeleteAPIKey(c.Request.Context(), id, userID); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// RegenerateAPIKey 重新生成 API Key
func (h *APIKeyHandler) RegenerateAPIKey(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的 API Key ID")
		return
	}
	userID := middleware.GetUserID(c)
	apiKey, fullKey, err := h.apiKeyService.RegenerateAPIKey(c.Request.Context(), id, userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, gin.H{
		"api_key":  apiKey,
		"full_key": fullKey,
	})
}
