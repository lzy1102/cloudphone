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

// AutomationHandler 自动化处理器
type AutomationHandler struct {
	deviceService *service.DeviceService
}

// NewAutomationHandler 创建自动化处理器
func NewAutomationHandler(deviceService *service.DeviceService) *AutomationHandler {
	return &AutomationHandler{
		deviceService: deviceService,
	}
}

// ListScripts 列出脚本
func (h *AutomationHandler) ListScripts(c *gin.Context) {
	userID := middleware.GetUserID(c)
	scripts, err := h.deviceService.ListScripts(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, scripts)
}

// CreateScript 创建脚本
func (h *AutomationHandler) CreateScript(c *gin.Context) {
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
func (h *AutomationHandler) GetScript(c *gin.Context) {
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
func (h *AutomationHandler) UpdateScript(c *gin.Context) {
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
func (h *AutomationHandler) DeleteScript(c *gin.Context) {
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
func (h *AutomationHandler) ListTasks(c *gin.Context) {
	userID := middleware.GetUserID(c)
	tasks, err := h.deviceService.ListTasks(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, tasks)
}

// CreateTask 创建任务
func (h *AutomationHandler) CreateTask(c *gin.Context) {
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
func (h *AutomationHandler) GetTask(c *gin.Context) {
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
func (h *AutomationHandler) CancelTask(c *gin.Context) {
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
func (h *AutomationHandler) RetryTask(c *gin.Context) {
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
func (h *AutomationHandler) ListSchedules(c *gin.Context) {
	userID := middleware.GetUserID(c)
	schedules, err := h.deviceService.ListSchedules(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, schedules)
}

// CreateSchedule 创建定时任务
func (h *AutomationHandler) CreateSchedule(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	var schedule model.Schedule
	if err := c.ShouldBindJSON(&schedule); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	// TODO: 实现
	_ = userID
	_ = id
	response.Success(c, schedule)
}

// GetSchedule 获取定时任务
func (h *AutomationHandler) GetSchedule(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	// TODO: 实现
	_ = userID
	_ = id
	response.Success(c, nil)
}

// DeleteSchedule 删除定时任务
func (h *AutomationHandler) DeleteSchedule(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	// TODO: 实现
	_ = userID
	_ = id
	response.Success(c, nil)
}

// CreateScheduleTask 创建定时任务（自动化模块）
func (h *AutomationHandler) CreateScheduleTask(c *gin.Context) {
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
func (h *AutomationHandler) UpdateSchedule(c *gin.Context) {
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
func (h *AutomationHandler) DeleteScheduleTask(c *gin.Context) {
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
func (h *AutomationHandler) TriggerSchedule(c *gin.Context) {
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
func (h *AutomationHandler) PauseSchedule(c *gin.Context) {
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
func (h *AutomationHandler) ResumeSchedule(c *gin.Context) {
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
