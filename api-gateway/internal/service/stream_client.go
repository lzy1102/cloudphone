// Package service Stream Server 会话管理
// 无状态设计：本地生成 JWT session token，无需调用 Stream Server 创建会话
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/cloudphone/api-gateway/pkg/jwt"
	"github.com/cloudphone/api-gateway/pkg/loadbalancer"
	"go.uber.org/zap"
)

// StreamClient Stream Server 客户端
type StreamClient struct {
	lb         *loadbalancer.StreamLoadBalancer
	client     *http.Client
	logger     *zap.Logger
	sessionMgr *jwt.SessionManager
}

// NewStreamClient 创建 Stream 客户端
func NewStreamClient(lb *loadbalancer.StreamLoadBalancer, jwtSecret string, logger *zap.Logger) *StreamClient {
	return &StreamClient{
		lb:         lb,
		logger:     logger,
		sessionMgr: jwt.NewSessionManager(jwtSecret, "cloudphone-stream", 5*time.Minute),
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// SessionTokens 会话 token 对
type SessionTokens struct {
	SessionID    string `json:"session_id"`
	UserToken    string `json:"user_token"`    // 用户连接用的 JWT
	AgentToken   string `json:"agent_token"`   // Agent 连接用的 JWT
	StreamURL    string `json:"stream_url"`    // Agent 推流地址
	UserWSURL    string `json:"user_ws_url"`   // 用户 WebSocket 地址
	AgentWSURL   string `json:"agent_ws_url"`  // Agent WebSocket 地址
	ExpiresAt    int64  `json:"expires_at"`
}

// StreamSessionInfo 流会话信息
type StreamSessionInfo struct {
	SessionID      string `json:"session_id"`
	DeviceID       string `json:"device_id"`
	UserConnected  bool   `json:"user_connected"`
	AgentConnected bool   `json:"agent_connected"`
	ExpiresAt      int64  `json:"expires_at"`
}

// SelectServer 选择一个 Stream Server
func (c *StreamClient) SelectServer() (string, error) {
	instance := c.lb.Select()
	if instance == nil {
		return "", fmt.Errorf("no available stream server")
	}
	return instance.Address, nil
}

// GenerateSessionTokens 生成会话 token
// 无状态设计：本地生成 JWT，无需调用 Stream Server
func (c *StreamClient) GenerateSessionTokens(
	ctx context.Context,
	deviceID string,
	userID string,
	agentID string,
	ttl time.Duration,
) (*SessionTokens, error) {
	// 选择 Stream Server
	server, err := c.SelectServer()
	if err != nil {
		return nil, err
	}

	// 检查设备是否被占用
	occupied, err := c.IsDeviceOccupied(ctx, server, deviceID)
	if err != nil {
		c.logger.Warn("Failed to check device occupation", zap.Error(err))
		// 继续处理，让 Stream Server 拒绝连接
	} else if occupied {
		return nil, fmt.Errorf("device is occupied")
	}

	// 生成会话 ID
	sessionID := jwt.GenerateSessionID()

	// 生成 WebSocket URL
	streamURL := fmt.Sprintf("ws://%s", server)
	userWSURL := fmt.Sprintf("%s/ws/user", streamURL)
	agentWSURL := fmt.Sprintf("%s/ws/agent", streamURL)

	// 生成用户 token
	userToken, err := c.sessionMgr.GenerateUserSession(
		sessionID,
		deviceID,
		userID,
		[]string{"view", "control"}, // 默认权限
		ttl,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to generate user token: %w", err)
	}

	// 生成 Agent token
	agentToken, err := c.sessionMgr.GenerateAgentSession(
		sessionID,
		deviceID,
		agentID,
		streamURL,
		ttl,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to generate agent token: %w", err)
	}

	c.logger.Info("Session tokens generated",
		zap.String("session_id", sessionID),
		zap.String("device_id", deviceID),
		zap.String("user_id", userID),
		zap.String("agent_id", agentID),
		zap.String("server", server),
	)

	return &SessionTokens{
		SessionID:  sessionID,
		UserToken:  userToken,
		AgentToken: agentToken,
		StreamURL:  streamURL,
		UserWSURL:  userWSURL,
		AgentWSURL: agentWSURL,
		ExpiresAt:  time.Now().Add(ttl).Unix(),
	}, nil
}

// GetSession 获取会话状态
func (c *StreamClient) GetSession(ctx context.Context, server, sessionID string) (*StreamSessionInfo, error) {
	url := fmt.Sprintf("http://%s/internal/session/%s", server, sessionID)

	httpReq, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("session not found")
	}

	var info StreamSessionInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return nil, err
	}

	return &info, nil
}

// CloseSession 关闭会话
func (c *StreamClient) CloseSession(ctx context.Context, server, sessionID string) error {
	url := fmt.Sprintf("http://%s/internal/session/%s", server, sessionID)

	httpReq, err := http.NewRequestWithContext(ctx, "DELETE", url, nil)
	if err != nil {
		return err
	}

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("close session failed")
	}

	return nil
}

// IsDeviceOccupied 检查设备是否被占用
func (c *StreamClient) IsDeviceOccupied(ctx context.Context, server, deviceID string) (bool, error) {
	url := fmt.Sprintf("http://%s/internal/device/%s/occupied", server, deviceID)

	httpReq, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return false, err
	}

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	var result struct {
		Occupied bool `json:"occupied"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return false, err
	}

	return result.Occupied, nil
}

// ValidateSessionToken 验证 session token
func (c *StreamClient) ValidateSessionToken(token string) (*jwt.SessionClaims, error) {
	return c.sessionMgr.ValidateSession(token)
}
