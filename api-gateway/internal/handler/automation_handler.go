package handler

import (
	"github.com/cloudphone/api-gateway/internal/middleware"
	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/cloudphone/api-gateway/pkg/response"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type AutomationHandler struct {
	automationService *service.AutomationService
	deviceService     *service.DeviceService
}

func NewAutomationHandler(automationService *service.AutomationService, deviceService *service.DeviceService) *AutomationHandler {
	return &AutomationHandler{
		automationService: automationService,
		deviceService:     deviceService,
	}
}

// ==================== Script ====================

func (h *AutomationHandler) ListScripts(c *gin.Context) {
	userID := middleware.GetUserID(c)
	isAdmin := middleware.IsAdmin(c)

	// 管理员：查看所有脚本（自己的 + 系统脚本）
	// 普通用户：只查看系统脚本
	scripts, err := h.automationService.ListScripts(c.Request.Context(), userID, isAdmin)
	if err != nil {
		response.Error(c, err)
		return
	}
	if scripts == nil {
		scripts = []*model.Script{}
	}
	response.Success(c, scripts)
}

func (h *AutomationHandler) CreateScript(c *gin.Context) {
	// 只有管理员可以创建脚本
	if !middleware.IsAdmin(c) {
		response.Forbidden(c, "只有管理员可以创建脚本")
		return
	}

	userID := middleware.GetUserID(c)
	var script model.Script
	if err := c.ShouldBindJSON(&script); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	// 标记为系统脚本（管理员创建）
	script.IsSystem = true
	script.CreatedBy = userID

	if err := h.automationService.CreateScript(c.Request.Context(), userID, &script); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, script)
}

func (h *AutomationHandler) GetScript(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的脚本 ID")
		return
	}
	script, err := h.automationService.GetScript(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, script)
}

func (h *AutomationHandler) UpdateScript(c *gin.Context) {
	// 只有管理员可以更新脚本
	if !middleware.IsAdmin(c) {
		response.Forbidden(c, "只有管理员可以更新脚本")
		return
	}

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
	if err := h.automationService.UpdateScript(c.Request.Context(), id, &script); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *AutomationHandler) DeleteScript(c *gin.Context) {
	// 只有管理员可以删除脚本
	if !middleware.IsAdmin(c) {
		response.Forbidden(c, "只有管理员可以删除脚本")
		return
	}

	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的脚本 ID")
		return
	}
	if err := h.automationService.DeleteScript(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// ==================== Task ====================

func (h *AutomationHandler) ListTasks(c *gin.Context) {
	userID := middleware.GetUserID(c)
	tasks, err := h.automationService.ListTasks(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	if tasks == nil {
		tasks = []*model.AutomationTask{}
	}
	response.Success(c, tasks)
}

func (h *AutomationHandler) CreateTask(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var task model.AutomationTask
	if err := c.ShouldBindJSON(&task); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.automationService.CreateTask(c.Request.Context(), userID, &task); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, task)
}

func (h *AutomationHandler) GetTask(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的任务 ID")
		return
	}
	task, err := h.automationService.GetTask(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, task)
}

func (h *AutomationHandler) CancelTask(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的任务 ID")
		return
	}
	if err := h.automationService.CancelTask(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *AutomationHandler) RetryTask(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的任务 ID")
		return
	}
	if err := h.automationService.RetryTask(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// ==================== Schedule ====================

func (h *AutomationHandler) ListSchedules(c *gin.Context) {
	userID := middleware.GetUserID(c)
	schedules, err := h.automationService.ListSchedules(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	if schedules == nil {
		schedules = []*model.Schedule{}
	}
	response.Success(c, schedules)
}

func (h *AutomationHandler) CreateSchedule(c *gin.Context) {
	userID := middleware.GetUserID(c)
	var schedule model.Schedule
	if err := c.ShouldBindJSON(&schedule); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if err := h.automationService.CreateSchedule(c.Request.Context(), userID, &schedule); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, schedule)
}

func (h *AutomationHandler) CreateScheduleTask(c *gin.Context) {
	h.CreateSchedule(c)
}

func (h *AutomationHandler) GetSchedule(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的定时任务 ID")
		return
	}
	schedule, err := h.automationService.GetSchedule(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, schedule)
}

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
	if err := h.automationService.UpdateSchedule(c.Request.Context(), id, &schedule); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *AutomationHandler) DeleteScheduleTask(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的定时任务 ID")
		return
	}
	if err := h.automationService.DeleteSchedule(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *AutomationHandler) TriggerSchedule(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的定时任务 ID")
		return
	}
	if err := h.automationService.TriggerSchedule(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *AutomationHandler) PauseSchedule(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的定时任务 ID")
		return
	}
	if err := h.automationService.PauseSchedule(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *AutomationHandler) ResumeSchedule(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的定时任务 ID")
		return
	}
	if err := h.automationService.ResumeSchedule(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}
