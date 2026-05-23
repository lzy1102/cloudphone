// Package handler HTTP 处理器
package handler

import (
	"fmt"
	"time"

	"github.com/cloudphone/api-gateway/internal/middleware"
	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/cloudphone/api-gateway/pkg/response"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// DeviceHandler 设备处理器
type DeviceHandler struct {
	deviceService *service.DeviceService
	streamClient  *service.StreamClient
}

// NewDeviceHandler 创建设备处理器
func NewDeviceHandler(deviceService *service.DeviceService, streamClient *service.StreamClient) *DeviceHandler {
	return &DeviceHandler{
		deviceService: deviceService,
		streamClient:  streamClient,
	}
}

// List 列出设备
func (h *DeviceHandler) List(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req service.ListDevicesRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if req.Page == 0 {
		req.Page = 1
	}
	if req.PageSize == 0 {
		req.PageSize = 20
	}

	devices, total, err := h.deviceService.ListDevices(c.Request.Context(), userID, &req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.SuccessWithPage(c, devices, total, int(req.Page), int(req.PageSize))
}

// Get 获取设备详情
func (h *DeviceHandler) Get(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	device, err := h.deviceService.GetDevice(c.Request.Context(), id, userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, device)
}

// Create 创建设备
func (h *DeviceHandler) Create(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req service.CreateDeviceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	// 设置默认平台为 android
	if req.Platform == "" {
		req.Platform = "android"
	}

	device, err := h.deviceService.CreateDevice(c.Request.Context(), userID, &req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, device)
}

// Update 更新设备
func (h *DeviceHandler) Update(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	var req service.UpdateDeviceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	_, err = h.deviceService.UpdateDevice(c.Request.Context(), id, userID, &req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, nil)
}

// Delete 删除设备
func (h *DeviceHandler) Delete(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	if err := h.deviceService.DeleteDevice(c.Request.Context(), id, userID); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, nil)
}

// Start 启动设备
func (h *DeviceHandler) Start(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	if err := h.deviceService.StartDevice(c.Request.Context(), id, userID); err != nil {
		response.Error(c, err)
		return
	}

	response.Accepted(c, gin.H{
		"message": "设备启动中",
	})
}

// Stop 停止设备
func (h *DeviceHandler) Stop(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	if err := h.deviceService.StopDevice(c.Request.Context(), id, userID); err != nil {
		response.Error(c, err)
		return
	}

	response.Accepted(c, gin.H{
		"message": "设备停止中",
	})
}

// Restart 异步重启设备
func (h *DeviceHandler) Restart(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	if err := h.deviceService.RestartDevice(c.Request.Context(), id, userID); err != nil {
		response.Error(c, err)
		return
	}

	response.Accepted(c, gin.H{
		"message": "设备重启中",
	})
}

// Clone 克隆设备
func (h *DeviceHandler) Clone(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	var req struct {
		Name string `json:"name" binding:"required,min=2,max=50"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	device, err := h.deviceService.Clone(c.Request.Context(), id, userID, req.Name)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, device)
}

// ==================== 批量操作 ====================

// BatchStart 批量启动
func (h *DeviceHandler) BatchStart(c *gin.Context) {
	userID := middleware.GetUserID(c)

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

	if err := h.deviceService.BatchStart(c.Request.Context(), userID, ids); err != nil {
		response.Error(c, err)
		return
	}

	response.Accepted(c, gin.H{
		"message": "批量启动中",
	})
}

// BatchStop 批量停止
func (h *DeviceHandler) BatchStop(c *gin.Context) {
	userID := middleware.GetUserID(c)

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

	if err := h.deviceService.BatchStop(c.Request.Context(), userID, ids); err != nil {
		response.Error(c, err)
		return
	}

	response.Accepted(c, gin.H{
		"message": "批量停止中",
	})
}

// BatchDelete 批量删除
func (h *DeviceHandler) BatchDelete(c *gin.Context) {
	userID := middleware.GetUserID(c)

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

	if err := h.deviceService.BatchDelete(c.Request.Context(), userID, ids); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, nil)
}

// BatchRestart 批量重启
func (h *DeviceHandler) BatchRestart(c *gin.Context) {
	userID := middleware.GetUserID(c)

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

	if err := h.deviceService.BatchRestart(c.Request.Context(), userID, ids); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"message": "批量重启中",
	})
}

// BatchCapture 批量截图
func (h *DeviceHandler) BatchCapture(c *gin.Context) {
	userID := middleware.GetUserID(c)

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

	urls, err := h.deviceService.BatchCapture(c.Request.Context(), userID, ids)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, urls)
}

// BatchMoveToGroup 批量移动到分组
func (h *DeviceHandler) BatchMoveToGroup(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req struct {
		IDs     []string `json:"ids" binding:"required"`
		GroupID string   `json:"group_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	groupID, err := primitive.ObjectIDFromHex(req.GroupID)
	if err != nil {
		response.BadRequest(c, "无效的分组 ID")
		return
	}

	ids := make([]primitive.ObjectID, 0, len(req.IDs))
	for _, idStr := range req.IDs {
		if id, err := primitive.ObjectIDFromHex(idStr); err == nil {
			ids = append(ids, id)
		}
	}

	if err := h.deviceService.BatchMoveToGroup(c.Request.Context(), userID, ids, groupID); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, nil)
}

// BatchAddTags 批量添加标签
func (h *DeviceHandler) BatchAddTags(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req struct {
		IDs  []string `json:"ids" binding:"required"`
		Tags []string `json:"tags" binding:"required"`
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

	if err := h.deviceService.BatchAddTags(c.Request.Context(), userID, ids, req.Tags); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, nil)
}

// ==================== 设备监控 ====================

// GetMetrics 获取设备指标
func (h *DeviceHandler) GetMetrics(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	metrics, err := h.deviceService.GetMetrics(c.Request.Context(), id, userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, metrics)
}

// GetScreenshot 获取设备截图
func (h *DeviceHandler) GetScreenshot(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	url, err := h.deviceService.GetScreenshot(c.Request.Context(), id, userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"url": url,
	})
}

// PickColor 取色 - 获取屏幕指定位置的像素颜色
func (h *DeviceHandler) PickColor(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	var req struct {
		X int `json:"x" binding:"required"`
		Y int `json:"y" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	result, err := h.deviceService.PickColor(c.Request.Context(), id, userID, req.X, req.Y)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, result)
}

// PickColors 多点取色 - 获取屏幕多个位置的像素颜色
func (h *DeviceHandler) PickColors(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	var req struct {
		Points []map[string]int `json:"points" binding:"required,min=1"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	result, err := h.deviceService.PickColors(c.Request.Context(), id, userID, req.Points)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, result)
}

// FindMultiColor 多点找色 - 在屏幕中查找颜色组合
func (h *DeviceHandler) FindMultiColor(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	var req struct {
		FirstColor     string   `json:"first_color" binding:"required"`
		OffsetColors   string   `json:"offset_colors" binding:"required"`
		Region         []int    `json:"region"`
		Threshold      *float64 `json:"threshold"`
		ColorTolerance *int     `json:"color_tolerance"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	threshold := 0.9
	if req.Threshold != nil {
		threshold = *req.Threshold
	}
	colorTolerance := 10
	if req.ColorTolerance != nil {
		colorTolerance = *req.ColorTolerance
	}

	result, err := h.deviceService.FindMultiColor(
		c.Request.Context(), id, userID,
		req.FirstColor, req.OffsetColors, req.Region,
		threshold, colorTolerance,
	)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, result)
}

// CmpColorEx 多点比色 - 懒人精灵 cmpColorEx 兼容接口
func (h *DeviceHandler) CmpColorEx(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	var req struct {
		ColorStr       string   `json:"color_str" binding:"required"`
		Sim            *float64 `json:"sim"`
		Region         []int    `json:"region"`
		ColorTolerance *int     `json:"color_tolerance"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	sim := 0.9
	if req.Sim != nil {
		sim = *req.Sim
	}
	colorTolerance := 10
	if req.ColorTolerance != nil {
		colorTolerance = *req.ColorTolerance
	}

	result, err := h.deviceService.CmpColorEx(
		c.Request.Context(), id, userID,
		req.ColorStr, req.Region, sim, colorTolerance,
	)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, result)
}

// GetStreamSession 获取流会话 token
// 用户请求连接设备时，API Gateway 生成 JWT session token
func (h *DeviceHandler) GetStreamSession(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	// 获取设备信息，验证权限并获取 agent_id
	device, err := h.deviceService.GetDevice(c.Request.Context(), id, userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	// 检查设备状态
	if device.Status != "running" {
		response.BadRequest(c, "设备未运行")
		return
	}

	// 获取 Agent ID
	agentID := device.AgentID
	if agentID == "" {
		response.Error(c, fmt.Errorf("设备未分配 Agent"))
		return
	}

	// 生成流会话 token (包含用户 token 和 Agent token)
	tokens, err := h.streamClient.GenerateSessionTokens(
		c.Request.Context(),
		device.DeviceID,
		userID.Hex(),
		agentID,
		5*time.Minute, // 会话有效期
	)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"session_id":  tokens.SessionID,
		"user_token":  tokens.UserToken,
		"user_ws_url": tokens.UserWSURL,
		"expires_at":  tokens.ExpiresAt,
	})
}

// BatchStreamSessionsRequest 批量获取流会话请求
type BatchStreamSessionsRequest struct {
	DeviceIDs []string `json:"device_ids" binding:"required,max=9"`
}

// BatchStreamSessionsResponse 批量获取流会话响应
type BatchStreamSessionsResponse struct {
	Sessions map[string]interface{} `json:"sessions"`
	Errors   map[string]string      `json:"errors,omitempty"`
}

// BatchStreamSessions 批量获取流会话 token
// 用于多设备同时预览场景
func (h *DeviceHandler) BatchStreamSessions(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req BatchStreamSessionsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	// 限制最大设备数量
	if len(req.DeviceIDs) > 9 {
		response.BadRequest(c, "最多支持 9 个设备同时预览")
		return
	}

	sessions := make(map[string]interface{})
	errors := make(map[string]string)

	for _, deviceIDStr := range req.DeviceIDs {
		id, err := primitive.ObjectIDFromHex(deviceIDStr)
		if err != nil {
			errors[deviceIDStr] = "无效的设备 ID"
			continue
		}

		// 获取设备信息
		device, err := h.deviceService.GetDevice(c.Request.Context(), id, userID)
		if err != nil {
			errors[deviceIDStr] = "设备不存在或无权访问"
			continue
		}

		// 检查设备状态
		if device.Status != "running" {
			errors[deviceIDStr] = "设备未运行"
			continue
		}

		// 获取 Agent ID
		agentID := device.AgentID
		if agentID == "" {
			errors[deviceIDStr] = "设备未分配 Agent"
			continue
		}

		// 生成流会话 token
		tokens, err := h.streamClient.GenerateSessionTokens(
			c.Request.Context(),
			device.DeviceID,
			userID.Hex(),
			agentID,
			5*time.Minute,
		)
		if err != nil {
			errors[deviceIDStr] = err.Error()
			continue
		}

		sessions[deviceIDStr] = gin.H{
			"session_id":  tokens.SessionID,
			"user_token":  tokens.UserToken,
			"user_ws_url": tokens.UserWSURL,
			"expires_at":  tokens.ExpiresAt,
			"device_id":   device.DeviceID,
			"name":        device.Name,
		}
	}

	response.Success(c, BatchStreamSessionsResponse{
		Sessions: sessions,
		Errors:   errors,
	})
}

// ReleaseSession 释放设备会话（解锁设备）
// 当用户离开设备页面时调用，释放设备锁
func (h *DeviceHandler) ReleaseSession(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	// 获取设备信息
	device, err := h.deviceService.GetDevice(c.Request.Context(), id, userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	// 从请求中获取 session_id
	var req struct {
		SessionID string `json:"session_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.SessionID == "" {
		response.BadRequest(c, "缺少 session_id")
		return
	}

	// 释放设备锁
	if err := h.streamClient.ReleaseDeviceLock(c.Request.Context(), device.DeviceID, req.SessionID); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"message": "Session released",
	})
}

// StartRecording 开始录制
func (h *DeviceHandler) StartRecording(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	if err := h.deviceService.StartRecording(c.Request.Context(), id, userID); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"message": "开始录制",
	})
}

// StopRecording 停止录制
func (h *DeviceHandler) StopRecording(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	url, err := h.deviceService.StopRecording(c.Request.Context(), id, userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"url": url,
	})
}

// GetRecordings 获取录制列表
func (h *DeviceHandler) GetRecordings(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	recordings, err := h.deviceService.GetRecordings(c.Request.Context(), id, userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, recordings)
}

// ==================== 设备定时任务 ====================

// CreateSchedule 创建定时任务
func (h *DeviceHandler) CreateSchedule(c *gin.Context) {
	userID := middleware.GetUserID(c)
	deviceID, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	var schedule model.Schedule
	if err := c.ShouldBindJSON(&schedule); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if err := h.deviceService.CreateSchedule(c.Request.Context(), deviceID, userID, &schedule); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, schedule)
}

// GetSchedule 获取定时任务
func (h *DeviceHandler) GetSchedule(c *gin.Context) {
	_ = middleware.GetUserID(c)
	deviceID, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	schedule, err := h.deviceService.GetSchedule(c.Request.Context(), deviceID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, schedule)
}

// DeleteSchedule 删除定时任务
func (h *DeviceHandler) DeleteSchedule(c *gin.Context) {
	_ = middleware.GetUserID(c)
	deviceID, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	if err := h.deviceService.DeleteSchedule(c.Request.Context(), deviceID); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, nil)
}

// ==================== 文件传输 ====================

// UploadFile 上传文件到设备
func (h *DeviceHandler) UploadFile(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "请选择要上传的文件")
		return
	}
	defer file.Close()

	remotePath := c.PostForm("path")
	if remotePath == "" {
		remotePath = "/sdcard/Download/"
	}

	result, err := h.deviceService.UploadFile(c.Request.Context(), id, userID, file, header.Filename, header.Size, remotePath)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, result)
}

// DownloadFile 下载文件
func (h *DeviceHandler) DownloadFile(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	filePath := c.Query("path")
	if filePath == "" {
		response.BadRequest(c, "文件路径不能为空")
		return
	}

	url, err := h.deviceService.DownloadFile(c.Request.Context(), id, userID, filePath)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"url": url,
	})
}

// ListFiles 列出文件
func (h *DeviceHandler) ListFiles(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	dir := c.Query("dir")
	files, err := h.deviceService.ListFiles(c.Request.Context(), id, userID, dir)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, files)
}

// DeleteFile 删除文件
func (h *DeviceHandler) DeleteFile(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	filePath := c.Query("path")
	if filePath == "" {
		response.BadRequest(c, "文件路径不能为空")
		return
	}

	if err := h.deviceService.DeleteFile(c.Request.Context(), id, userID, filePath); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, nil)
}

// BatchControl 批量控制设备
func (h *DeviceHandler) BatchControl(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req service.BatchControlRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	result, err := h.deviceService.BatchControl(c.Request.Context(), userID, &req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, result)
}

func (h *DeviceHandler) SetClipboard(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	var req struct {
		Text  string `json:"text" binding:"required"`
		Paste bool   `json:"paste"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if err := h.deviceService.SetClipboard(c.Request.Context(), id, userID, req.Text, req.Paste); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{"message": "剪贴板已设置"})
}

func (h *DeviceHandler) GetClipboard(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	if err := h.deviceService.GetClipboard(c.Request.Context(), id, userID); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{"message": "剪贴板获取请求已发送"})
}

func (h *DeviceHandler) RotateDevice(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	if err := h.deviceService.RotateDevice(c.Request.Context(), id, userID); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{"message": "设备已旋转"})
}

func (h *DeviceHandler) MockLocation(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	var req struct {
		Latitude  float64 `json:"latitude" binding:"required"`
		Longitude float64 `json:"longitude" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if err := h.deviceService.MockLocation(c.Request.Context(), id, userID, req.Latitude, req.Longitude); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{"message": "定位已设置"})
}
