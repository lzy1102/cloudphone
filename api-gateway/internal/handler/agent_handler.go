package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/cloudphone/api-gateway/pkg/scheduler"
)

// AgentHandler Agent 处理器
type AgentHandler struct {
	service *service.AgentService
	logger  *zap.Logger
}

// NewAgentHandler 创建 Agent 处理器
func NewAgentHandler(service *service.AgentService, logger *zap.Logger) *AgentHandler {
	return &AgentHandler{
		service: service,
		logger:  logger,
	}
}

// ListAgents 列出所有 Agent
// @Summary 列出所有 Agent
// @Tags agent
// @Param status query string false "状态过滤"
// @Success 200 {object} Response
// @Router /api/v1/agents [get]
func (h *AgentHandler) ListAgents(c *gin.Context) {
	status := c.Query("status")

	agents, err := h.service.ListAgents(c.Request.Context(), status)
	if err != nil {
		h.logger.Error("Failed to list agents", zap.Error(err))
		c.JSON(http.StatusInternalServerError, Response{
			Code:    500,
			Message: "Failed to list agents",
		})
		return
	}

	c.JSON(http.StatusOK, Response{
		Code:    0,
		Message: "success",
		Data:    agents,
	})
}

// GetAgent 获取 Agent 详情
// @Summary 获取 Agent 详情
// @Tags agent
// @Param agent_id path string true "Agent ID"
// @Success 200 {object} Response
// @Router /api/v1/agents/{agent_id} [get]
func (h *AgentHandler) GetAgent(c *gin.Context) {
	agentID := c.Param("agent_id")

	agent, err := h.service.GetAgent(c.Request.Context(), agentID)
	if err != nil {
		h.logger.Error("Failed to get agent", zap.Error(err), zap.String("agent_id", agentID))
		c.JSON(http.StatusNotFound, Response{
			Code:    404,
			Message: "Agent not found",
		})
		return
	}

	c.JSON(http.StatusOK, Response{
		Code:    0,
		Message: "success",
		Data:    agent,
	})
}

// AgentStats Agent 统计信息
type AgentStats struct {
	TotalAgents   int `json:"total_agents"`
	OnlineAgents  int `json:"online_agents"`
	OfflineAgents int `json:"offline_agents"`
	TotalDevices  int `json:"total_devices"`
	RunningDevice int `json:"running_devices"`
}

// GetAgentStats 获取 Agent 统计
// @Summary 获取 Agent 统计
// @Tags agent
// @Success 200 {object} Response
// @Router /api/v1/agents/stats [get]
func (h *AgentHandler) GetAgentStats(c *gin.Context) {
	agents, err := h.service.ListAgents(c.Request.Context(), "")
	if err != nil {
		h.logger.Error("Failed to get agent stats", zap.Error(err))
		c.JSON(http.StatusInternalServerError, Response{
			Code:    500,
			Message: "Failed to get agent stats",
		})
		return
	}

	stats := AgentStats{}
	for _, agent := range agents {
		stats.TotalAgents++
		stats.TotalDevices += agent.DeviceCount
		stats.RunningDevice += agent.RunningCount
		if agent.Status == "online" {
			stats.OnlineAgents++
		} else {
			stats.OfflineAgents++
		}
	}

	c.JSON(http.StatusOK, Response{
		Code:    0,
		Message: "success",
		Data:    stats,
	})
}

// Response 通用响应
type Response struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// SchedulerStrategyRequest 调度策略请求
type SchedulerStrategyRequest struct {
	Strategy string `json:"strategy" binding:"required"`
}

// GetSchedulerStrategy 获取当前调度策略
// @Summary 获取当前调度策略
// @Tags scheduler
// @Success 200 {object} Response
// @Router /api/v1/admin/scheduler/strategy [get]
func (h *AgentHandler) GetSchedulerStrategy(c *gin.Context) {
	strategy := h.service.GetSchedulerStrategy()

	c.JSON(http.StatusOK, Response{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"strategy": string(strategy),
			"available_strategies": []string{
				string(scheduler.StrategyLeastDevices),
				string(scheduler.StrategyResourceAware),
				string(scheduler.StrategyRoundRobin),
				string(scheduler.StrategyWeighted),
			},
		},
	})
}

// SetSchedulerStrategy 设置调度策略
// @Summary 设置调度策略
// @Tags scheduler
// @Param request body SchedulerStrategyRequest true "调度策略"
// @Success 200 {object} Response
// @Router /api/v1/admin/scheduler/strategy [put]
func (h *AgentHandler) SetSchedulerStrategy(c *gin.Context) {
	var req SchedulerStrategyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, Response{
			Code:    400,
			Message: "Invalid request: " + err.Error(),
		})
		return
	}

	// 验证策略
	strategy := scheduler.Strategy(req.Strategy)
	switch strategy {
	case scheduler.StrategyLeastDevices,
		scheduler.StrategyResourceAware,
		scheduler.StrategyRoundRobin,
		scheduler.StrategyWeighted:
		// 有效策略
	default:
		c.JSON(http.StatusBadRequest, Response{
			Code:    400,
			Message: "Invalid strategy. Available: least_devices, resource_aware, round_robin, weighted",
		})
		return
	}

	h.service.SetSchedulerStrategy(strategy)

	h.logger.Info("Scheduler strategy updated",
		zap.String("strategy", string(strategy)),
		zap.String("client_ip", c.ClientIP()),
	)

	c.JSON(http.StatusOK, Response{
		Code:    0,
		Message: "Strategy updated successfully",
		Data: gin.H{
			"strategy": string(strategy),
		},
	})
}

// GetSchedulerStats 获取调度器统计
// @Summary 获取调度器统计
// @Tags scheduler
// @Success 200 {object} Response
// @Router /api/v1/admin/scheduler/stats [get]
func (h *AgentHandler) GetSchedulerStats(c *gin.Context) {
	stats, err := h.service.GetAgentStats(c.Request.Context())
	if err != nil {
		h.logger.Error("Failed to get scheduler stats", zap.Error(err))
		c.JSON(http.StatusInternalServerError, Response{
			Code:    500,
			Message: "Failed to get scheduler stats",
		})
		return
	}

	c.JSON(http.StatusOK, Response{
		Code:    0,
		Message: "success",
		Data:    stats,
	})
}
