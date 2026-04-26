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

	response.Success(c, gin.H{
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

	response.Success(c, gin.H{
		"message": "设备停止中",
	})
}

// Restart 重启设备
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

	response.Success(c, gin.H{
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

	response.Success(c, gin.H{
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

	response.Success(c, gin.H{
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
		FirstColor     string  `json:"first_color" binding:"required"`
		OffsetColors   string  `json:"offset_colors" binding:"required"`
		Region         []int   `json:"region"`
		Threshold      float64 `json:"threshold"`
		ColorTolerance int     `json:"color_tolerance"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if req.Threshold == 0 {
		req.Threshold = 0.9
	}
	if req.ColorTolerance == 0 {
		req.ColorTolerance = 10
	}

	result, err := h.deviceService.FindMultiColor(
		c.Request.Context(), id, userID,
		req.FirstColor, req.OffsetColors, req.Region,
		req.Threshold, req.ColorTolerance,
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

// ==================== 设备分组 ====================

// ListGroups 列出分组
func (h *DeviceHandler) ListGroups(c *gin.Context) {
	userID := middleware.GetUserID(c)

	groups, err := h.deviceService.ListGroups(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, groups)
}

// GetGroupTree 获取分组树
func (h *DeviceHandler) GetGroupTree(c *gin.Context) {
	userID := middleware.GetUserID(c)

	tree, err := h.deviceService.GetGroupTree(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, tree)
}

// CreateGroup 创建分组
func (h *DeviceHandler) CreateGroup(c *gin.Context) {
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
func (h *DeviceHandler) GetGroup(c *gin.Context) {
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
func (h *DeviceHandler) UpdateGroup(c *gin.Context) {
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
func (h *DeviceHandler) DeleteGroup(c *gin.Context) {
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
func (h *DeviceHandler) MoveGroup(c *gin.Context) {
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
func (h *DeviceHandler) GetGroupDevices(c *gin.Context) {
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

// ==================== 自动化相关（占位实现）====================

// ListScripts 列出脚本
func (h *DeviceHandler) ListScripts(c *gin.Context) {
	userID := middleware.GetUserID(c)
	scripts, err := h.deviceService.ListScripts(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, scripts)
}

// CreateScript 创建脚本
func (h *DeviceHandler) CreateScript(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var script model.Script
	if err := c.ShouldBindJSON(&script); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.deviceService.CreateScript(c.Request.Context(), userID, &script); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, script)
}

// GetScript 获取脚本
func (h *DeviceHandler) GetScript(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的脚本 ID")
		return
	}
	script, err := h.deviceService.GetScript(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, script)
}

// UpdateScript 更新脚本
func (h *DeviceHandler) UpdateScript(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的脚本 ID")
		return
	}
	var script model.Script
	if err := c.ShouldBindJSON(&script); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.deviceService.UpdateScript(c.Request.Context(), id, &script); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// DeleteScript 删除脚本
func (h *DeviceHandler) DeleteScript(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的脚本 ID")
		return
	}
	if err := h.deviceService.DeleteScript(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// ListTasks 列出任务
func (h *DeviceHandler) ListTasks(c *gin.Context) {
	userID := middleware.GetUserID(c)
	tasks, err := h.deviceService.ListTasks(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, tasks)
}

// CreateTask 创建任务
func (h *DeviceHandler) CreateTask(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var task model.AutomationTask
	if err := c.ShouldBindJSON(&task); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.deviceService.CreateTask(c.Request.Context(), userID, &task); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, task)
}

// GetTask 获取任务
func (h *DeviceHandler) GetTask(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的任务 ID")
		return
	}
	task, err := h.deviceService.GetTask(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, task)
}

// CancelTask 取消任务
func (h *DeviceHandler) CancelTask(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的任务 ID")
		return
	}
	if err := h.deviceService.CancelTask(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// RetryTask 重试任务
func (h *DeviceHandler) RetryTask(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的任务 ID")
		return
	}
	if err := h.deviceService.RetryTask(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// ListSchedules 列出定时任务
func (h *DeviceHandler) ListSchedules(c *gin.Context) {
	userID := middleware.GetUserID(c)
	schedules, err := h.deviceService.ListSchedules(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, schedules)
}

// CreateScheduleTask 创建定时任务（自动化模块）
func (h *DeviceHandler) CreateScheduleTask(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var schedule model.Schedule
	if err := c.ShouldBindJSON(&schedule); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	// TODO: 实现
	_ = userID
	response.Success(c, schedule)
}

// UpdateSchedule 更新定时任务（自动化模块）
func (h *DeviceHandler) UpdateSchedule(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的定时任务 ID")
		return
	}
	var schedule model.Schedule
	if err := c.ShouldBindJSON(&schedule); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.deviceService.UpdateSchedule(c.Request.Context(), id, &schedule); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// DeleteScheduleTask 删除定时任务（自动化模块）
func (h *DeviceHandler) DeleteScheduleTask(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的定时任务 ID")
		return
	}
	// TODO: 实现
	_ = id
	response.Success(c, nil)
}

// TriggerSchedule 触发定时任务
func (h *DeviceHandler) TriggerSchedule(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的定时任务 ID")
		return
	}
	if err := h.deviceService.TriggerSchedule(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// PauseSchedule 暂停定时任务
func (h *DeviceHandler) PauseSchedule(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的定时任务 ID")
		return
	}
	if err := h.deviceService.PauseSchedule(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// ResumeSchedule 恢复定时任务
func (h *DeviceHandler) ResumeSchedule(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的定时任务 ID")
		return
	}
	if err := h.deviceService.ResumeSchedule(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// ==================== 代理相关（占位实现）====================

// ListProxies 列出代理
func (h *DeviceHandler) ListProxies(c *gin.Context) {
	userID := middleware.GetUserID(c)
	proxies, err := h.deviceService.ListProxies(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, proxies)
}

// CreateProxy 创建代理
func (h *DeviceHandler) CreateProxy(c *gin.Context) {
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
func (h *DeviceHandler) ImportProxies(c *gin.Context) {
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
func (h *DeviceHandler) GetProxy(c *gin.Context) {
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
func (h *DeviceHandler) UpdateProxy(c *gin.Context) {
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
func (h *DeviceHandler) DeleteProxy(c *gin.Context) {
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
func (h *DeviceHandler) TestProxy(c *gin.Context) {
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
func (h *DeviceHandler) BatchTestProxies(c *gin.Context) {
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

// ==================== 应用市场相关（占位实现）====================

// GetAppCategories 获取应用分类
func (h *DeviceHandler) GetAppCategories(c *gin.Context) {
	categories, err := h.deviceService.GetAppCategories(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, categories)
}

// ListApps 列出应用
func (h *DeviceHandler) ListApps(c *gin.Context) {
	var req struct {
		Page     int64  `form:"page"`
		PageSize int64  `form:"page_size"`
		Category string `form:"category"`
	}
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
	apps, total, err := h.deviceService.ListApps(c.Request.Context(), req.Category, req.Page, req.PageSize)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.SuccessWithPage(c, apps, total, int(req.Page), int(req.PageSize))
}

// GetApp 获取应用
func (h *DeviceHandler) GetApp(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的应用 ID")
		return
	}
	app, err := h.deviceService.GetApp(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, app)
}

// InstallApp 安装应用
func (h *DeviceHandler) InstallApp(c *gin.Context) {
	_ = middleware.GetUserID(c)
	appID, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的应用 ID")
		return
	}
	var req struct {
		DeviceID string `json:"device_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	deviceID, err := primitive.ObjectIDFromHex(req.DeviceID)
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}
	if err := h.deviceService.InstallApp(c.Request.Context(), deviceID, appID); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// BatchInstallApps 批量安装应用
func (h *DeviceHandler) BatchInstallApps(c *gin.Context) {
	var req struct {
		DeviceIDs []string `json:"device_ids" binding:"required"`
		AppIDs    []string `json:"app_ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	deviceIDs := make([]primitive.ObjectID, 0, len(req.DeviceIDs))
	for _, idStr := range req.DeviceIDs {
		if id, err := primitive.ObjectIDFromHex(idStr); err == nil {
			deviceIDs = append(deviceIDs, id)
		}
	}
	appIDs := make([]primitive.ObjectID, 0, len(req.AppIDs))
	for _, idStr := range req.AppIDs {
		if id, err := primitive.ObjectIDFromHex(idStr); err == nil {
			appIDs = append(appIDs, id)
		}
	}
	if err := h.deviceService.BatchInstallApps(c.Request.Context(), deviceIDs, appIDs); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// GetInstalledApps 获取已安装应用
func (h *DeviceHandler) GetInstalledApps(c *gin.Context) {
	userID := middleware.GetUserID(c)
	_ = userID // TODO: 使用
	deviceID, err := primitive.ObjectIDFromHex(c.Query("device_id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}
	apps, err := h.deviceService.GetInstalledApps(c.Request.Context(), deviceID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, apps)
}

// UninstallApp 卸载应用
func (h *DeviceHandler) UninstallApp(c *gin.Context) {
	userID := middleware.GetUserID(c)
	_ = userID // TODO: 使用
	appID, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的应用 ID")
		return
	}
	var req struct {
		DeviceID string `json:"device_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	deviceID, err := primitive.ObjectIDFromHex(req.DeviceID)
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}
	if err := h.deviceService.UninstallApp(c.Request.Context(), deviceID, appID); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// UploadApp 上传应用
func (h *DeviceHandler) UploadApp(c *gin.Context) {
	userID := middleware.GetUserID(c)
	// TODO: 处理文件上传
	_ = userID
	response.Success(c, nil)
}

// SearchApps 搜索应用
func (h *DeviceHandler) SearchApps(c *gin.Context) {
	keyword := c.Query("keyword")
	if keyword == "" {
		response.BadRequest(c, "搜索关键词不能为空")
		return
	}
	apps, err := h.deviceService.SearchApps(c.Request.Context(), keyword)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, apps)
}

// ==================== 通知相关（占位实现）====================

// GetNotifications 获取通知
func (h *DeviceHandler) GetNotifications(c *gin.Context) {
	userID := middleware.GetUserID(c)
	notifications, err := h.deviceService.GetNotifications(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, notifications)
}

// MarkNotificationsRead 标记通知已读
func (h *DeviceHandler) MarkNotificationsRead(c *gin.Context) {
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
	if err := h.deviceService.MarkNotificationsRead(c.Request.Context(), ids); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// MarkAllNotificationsRead 标记所有通知已读
func (h *DeviceHandler) MarkAllNotificationsRead(c *gin.Context) {
	userID := middleware.GetUserID(c)
	if err := h.deviceService.MarkAllNotificationsRead(c.Request.Context(), userID); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// DeleteNotification 删除通知
func (h *DeviceHandler) DeleteNotification(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的通知 ID")
		return
	}
	if err := h.deviceService.DeleteNotification(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// GetNotificationSettings 获取通知设置
func (h *DeviceHandler) GetNotificationSettings(c *gin.Context) {
	userID := middleware.GetUserID(c)
	settings, err := h.deviceService.GetNotificationSettings(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, settings)
}

// UpdateNotificationSettings 更新通知设置
func (h *DeviceHandler) UpdateNotificationSettings(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var settings model.NotificationSettings
	if err := c.ShouldBindJSON(&settings); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.deviceService.UpdateNotificationSettings(c.Request.Context(), userID, &settings); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// ==================== API Key 相关（占位实现）====================

// ListAPIKeys 列出 API Key
func (h *DeviceHandler) ListAPIKeys(c *gin.Context) {
	userID := middleware.GetUserID(c)
	keys, err := h.deviceService.ListAPIKeys(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, keys)
}

// CreateAPIKey 创建 API Key
func (h *DeviceHandler) CreateAPIKey(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var key model.APIKey
	if err := c.ShouldBindJSON(&key); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.deviceService.CreateAPIKey(c.Request.Context(), userID, &key); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, key)
}

// UpdateAPIKey 更新 API Key
func (h *DeviceHandler) UpdateAPIKey(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的 API Key ID")
		return
	}
	var key model.APIKey
	if err := c.ShouldBindJSON(&key); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.deviceService.UpdateAPIKey(c.Request.Context(), id, &key); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// DeleteAPIKey 删除 API Key
func (h *DeviceHandler) DeleteAPIKey(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的 API Key ID")
		return
	}
	if err := h.deviceService.DeleteAPIKey(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// RegenerateAPIKey 重新生成 API Key
func (h *DeviceHandler) RegenerateAPIKey(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的 API Key ID")
		return
	}
	newKey, err := h.deviceService.RegenerateAPIKey(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, gin.H{"key": newKey})
}

// ==================== 安全相关（占位实现）====================

// GetLoginHistory 获取登录历史
func (h *DeviceHandler) GetLoginHistory(c *gin.Context) {
	userID := middleware.GetUserID(c)
	history, err := h.deviceService.GetLoginHistory(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, history)
}

// GetAuditLogs 获取审计日志
func (h *DeviceHandler) GetAuditLogs(c *gin.Context) {
	userID := middleware.GetUserID(c)
	logs, err := h.deviceService.GetAuditLogs(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, logs)
}

// GetIPWhitelist 获取 IP 白名单
func (h *DeviceHandler) GetIPWhitelist(c *gin.Context) {
	userID := middleware.GetUserID(c)
	whitelist, err := h.deviceService.GetIPWhitelist(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, whitelist)
}

// AddIPWhitelist 添加 IP 白名单
func (h *DeviceHandler) AddIPWhitelist(c *gin.Context) {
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
func (h *DeviceHandler) DeleteIPWhitelist(c *gin.Context) {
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
func (h *DeviceHandler) ToggleIPWhitelist(c *gin.Context) {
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

// ListAgents 列出 Agent（超级管理员）
func (h *DeviceHandler) ListAgents(c *gin.Context) {
	agents, err := h.deviceService.ListAgents(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, agents)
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
