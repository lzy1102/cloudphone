// Package handler HTTP 处理器
package handler

import (
	"github.com/cloudphone/api-gateway/internal/middleware"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/cloudphone/api-gateway/pkg/response"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// DeviceGroupHandler 设备分组处理器
type DeviceGroupHandler struct {
	deviceService *service.DeviceService
}

// NewDeviceGroupHandler 创建设备分组处理器
func NewDeviceGroupHandler(deviceService *service.DeviceService) *DeviceGroupHandler {
	return &DeviceGroupHandler{
		deviceService: deviceService,
	}
}

// ListGroups 列出分组
func (h *DeviceGroupHandler) ListGroups(c *gin.Context) {
	userID := middleware.GetUserID(c)

	groups, err := h.deviceService.ListGroups(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, groups)
}

// GetGroupTree 获取分组树
func (h *DeviceGroupHandler) GetGroupTree(c *gin.Context) {
	userID := middleware.GetUserID(c)

	tree, err := h.deviceService.GetGroupTree(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, tree)
}

// CreateGroup 创建分组
func (h *DeviceGroupHandler) CreateGroup(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req struct {
		Name     string `json:"name" binding:"required,min=2,max=50"`
		ParentID string `json:"parent_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	var parentID primitive.ObjectID
	if req.ParentID != "" {
		var err error
		parentID, err = primitive.ObjectIDFromHex(req.ParentID)
		if err != nil {
			response.BadRequest(c, "无效的父分组 ID")
			return
		}
	}

	group, err := h.deviceService.CreateGroup(c.Request.Context(), userID, req.Name, parentID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, group)
}

// GetGroup 获取分组
func (h *DeviceGroupHandler) GetGroup(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的分组 ID")
		return
	}

	group, err := h.deviceService.GetGroup(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, group)
}

// UpdateGroup 更新分组
func (h *DeviceGroupHandler) UpdateGroup(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的分组 ID")
		return
	}

	var req struct {
		Name string `json:"name" binding:"required,min=2,max=50"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if err := h.deviceService.UpdateGroup(c.Request.Context(), id, req.Name); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, nil)
}

// DeleteGroup 删除分组
func (h *DeviceGroupHandler) DeleteGroup(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的分组 ID")
		return
	}

	if err := h.deviceService.DeleteGroup(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, nil)
}

// MoveGroup 移动分组
func (h *DeviceGroupHandler) MoveGroup(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的分组 ID")
		return
	}

	var req struct {
		ParentID string `json:"parent_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	var parentID primitive.ObjectID
	if req.ParentID != "" {
		parentID, err = primitive.ObjectIDFromHex(req.ParentID)
		if err != nil {
			response.BadRequest(c, "无效的父分组 ID")
			return
		}
	}

	if err := h.deviceService.MoveGroup(c.Request.Context(), id, parentID); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, nil)
}

// GetGroupDevices 获取分组设备
func (h *DeviceGroupHandler) GetGroupDevices(c *gin.Context) {
	groupID, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的分组 ID")
		return
	}

	devices, err := h.deviceService.GetGroupDevices(c.Request.Context(), groupID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, devices)
}
