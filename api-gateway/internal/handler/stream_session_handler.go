// Package handler HTTP 处理器
package handler

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/cloudphone/api-gateway/internal/middleware"
	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/cloudphone/api-gateway/pkg/response"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// DeviceServiceInterface 设备服务接口
type DeviceServiceInterface interface {
	GetDevice(ctx context.Context, id, userID primitive.ObjectID) (*model.Device, error)
}

// StreamClientInterface 流客户端接口
type StreamClientInterface interface {
	GenerateSessionTokens(ctx context.Context, deviceID, userID, agentID string, expiry time.Duration) (*service.SessionTokens, error)
	ReleaseDeviceLock(ctx context.Context, deviceID, sessionID string) error
	RefreshDeviceLock(ctx context.Context, deviceID, sessionID string, ttl time.Duration) error
}

// AgentStreamClient Agent 流命令接口
type AgentStreamClient interface {
	DisconnectStream(ctx context.Context, agentID, deviceID string) error
}

// StreamSessionHandler 流会话处理器
type StreamSessionHandler struct {
	deviceService DeviceServiceInterface
	streamClient  StreamClientInterface
	agentClient   AgentStreamClient
}

// NewStreamSessionHandler 创建流会话处理器
func NewStreamSessionHandler(deviceService DeviceServiceInterface, streamClient StreamClientInterface, agentClient AgentStreamClient) *StreamSessionHandler {
	return &StreamSessionHandler{
		deviceService: deviceService,
		streamClient:  streamClient,
		agentClient:   agentClient,
	}
}

// GetStreamSession 获取流会话 token
// 用户请求连接设备时，API Gateway 生成 JWT session token
func (h *StreamSessionHandler) GetStreamSession(c *gin.Context) {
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
		30*time.Second, // 锁 TTL，异常退出后自动释放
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

// BatchStreamSessions 批量获取流会话 token
// 用于多设备同时预览场景
func (h *StreamSessionHandler) BatchStreamSessions(c *gin.Context) {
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
			30*time.Second,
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
func (h *StreamSessionHandler) ReleaseSession(c *gin.Context) {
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
	// 注意：如果 session 不匹配（前端状态不一致），视为锁已释放，返回成功
	if err := h.streamClient.ReleaseDeviceLock(c.Request.Context(), device.DeviceID, req.SessionID); err != nil {
		// 检查是否是 session 不匹配错误
		errMsg := err.Error()
		if strings.Contains(errMsg, "lock not held") || strings.Contains(errMsg, "lock not acquired") {
			// 锁不存在或不匹配，视为已释放
			response.Success(c, gin.H{
				"message": "Session already released or not held",
			})
			return
		}
		// 其他错误返回给客户端
		response.Error(c, err)
		return
	}

	// 通过 NATS 通知 Agent 停止推流（更可靠，不依赖 WS 链路）
	if h.agentClient != nil && device.AgentID != "" {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := h.agentClient.DisconnectStream(ctx, device.AgentID, device.DeviceID); err != nil {
				// 非致命错误：Agent 可能已经断开或设备不存在
				// Stream Server 的 WS 断开仍会兜底清理
			}
		}()
	}

	response.Success(c, gin.H{
		"message": "Session released",
	})
}

// RefreshSession 刷新设备锁（续期）
// 前端在连接期间每 10 秒调用一次，防止锁自动过期
func (h *StreamSessionHandler) RefreshSession(c *gin.Context) {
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

	var req struct {
		SessionID string `json:"session_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.SessionID == "" {
		response.BadRequest(c, "缺少 session_id")
		return
	}

	if err := h.streamClient.RefreshDeviceLock(c.Request.Context(), device.DeviceID, req.SessionID, 30*time.Second); err != nil {
		// 锁不匹配时视为已过期，需要前端重新获取 session
		errMsg := err.Error()
		if strings.Contains(errMsg, "lock not held") || strings.Contains(errMsg, "lock not acquired") {
			response.Error(c, fmt.Errorf("session expired, please reconnect"))
			return
		}
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"message": "Session refreshed",
	})
}
