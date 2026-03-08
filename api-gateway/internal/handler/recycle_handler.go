// Package handler HTTP 处理器
package handler

import (
	"github.com/cloudphone/api-gateway/internal/middleware"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/cloudphone/api-gateway/pkg/response"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// RecycleHandler 回收站处理器
type RecycleHandler struct {
	recycleService *service.RecycleService
}

// NewRecycleHandler 创建回收站处理器
func NewRecycleHandler(recycleService *service.RecycleService) *RecycleHandler {
	return &RecycleHandler{
		recycleService: recycleService,
	}
}

// List 列出回收站
func (h *RecycleHandler) List(c *gin.Context) {
	userID := middleware.GetUserID(c)

	result, err := h.recycleService.ListRecycleItems(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, result)
}

// Restore 从回收站恢复
func (h *RecycleHandler) Restore(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的回收站记录 ID")
		return
	}

	if err := h.recycleService.RestoreFromRecycle(c.Request.Context(), userID, id); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"status": "restored",
	})
}

// Delete 彻底删除
func (h *RecycleHandler) Delete(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的回收站记录 ID")
		return
	}

	if err := h.recycleService.DeleteFromRecycle(c.Request.Context(), userID, id); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"status": "deleted",
	})
}

// Clear 清空回收站
func (h *RecycleHandler) Clear(c *gin.Context) {
	userID := middleware.GetUserID(c)

	deletedCount, err := h.recycleService.ClearRecycleBin(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"deleted_count": deletedCount,
	})
}

// Stats 获取回收站统计
func (h *RecycleHandler) Stats(c *gin.Context) {
	userID := middleware.GetUserID(c)

	stats, err := h.recycleService.GetRecycleItemStats(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, stats)
}
