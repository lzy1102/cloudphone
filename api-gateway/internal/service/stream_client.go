// Package service Stream Server 会话管理
// 无状态设计：本地生成 JWT session token，无需调用 Stream Server 创建会话
// 使用 Redis 分布式锁实现跨服务器的设备占用检查
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	appErrors "github.com/cloudphone/api-gateway/pkg/errors"
	"github.com/cloudphone/api-gateway/pkg/jwt"
	"github.com/cloudphone/api-gateway/pkg/loadbalancer"
	redispkg "github.com/cloudphone/api-gateway/pkg/redis"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// StreamClient Stream Server 客户端
type StreamClient struct {
	lb         *loadbalancer.StreamLoadBalancer
	client     *http.Client
	logger     *zap.Logger
	sessionMgr *jwt.SessionManager
	deviceLock *redispkg.DeviceLock
	natsClient NatsPublisher // NATS 客户端用于发送命令到 Agent
}

// NatsPublisher NATS 发布接口
type NatsPublisher interface {
	PublishWithReply(ctx context.Context, subject string, data interface{}, timeout time.Duration) ([]byte, error)
}

// NewStreamClient 创建 Stream 客户端
func NewStreamClient(lb *loadbalancer.StreamLoadBalancer, jwtSecret string, logger *zap.Logger) *StreamClient {
	return &StreamClient{
		lb:         lb,
		logger:     logger,
		sessionMgr: jwt.NewSessionManager(jwtSecret, "cloudphone-stream", 30*time.Minute),
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// NewStreamClientWithRedis 创建带 Redis 分布式锁的 Stream 客户端
func NewStreamClientWithRedis(
	lb *loadbalancer.StreamLoadBalancer,
	jwtSecret string,
	redisClient *redis.Client,
	logger *zap.Logger,
) *StreamClient {
	lockManager := redispkg.NewLockManager(redisClient, logger)
	deviceLock := redispkg.NewDeviceLock(lockManager)

	return &StreamClient{
		lb:         lb,
		logger:     logger,
		sessionMgr: jwt.NewSessionManager(jwtSecret, "cloudphone-stream", 30*time.Minute),
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
		deviceLock: deviceLock,
	}
}

// SetNatsClient 设置 NATS 客户端
func (c *StreamClient) SetNatsClient(natsClient NatsPublisher) {
	c.natsClient = natsClient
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
// 使用 Redis 分布式锁确保跨服务器的设备占用检查
func (c *StreamClient) GenerateSessionTokens(
	ctx context.Context,
	deviceID string,
	userID string,
	agentID string,
	ttl time.Duration,
) (*SessionTokens, error) {
	// 生成会话 ID（用于锁持有者标识）
	sessionID := jwt.GenerateSessionID()

	// 使用 Redis 分布式锁检查并锁定设备
	if c.deviceLock != nil {
		// 尝试获取设备锁（带重试，最多等待 3 秒）
		lockCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()

		err := c.deviceLock.LockDevice(lockCtx, deviceID, sessionID, ttl)
		if err != nil {
			if err == redispkg.ErrLockNotAcquired {
				locked, currentHolder, holderErr := c.deviceLock.IsDeviceLocked(ctx, deviceID)
				if holderErr == nil && locked && currentHolder != "" {
					ownerUserID, _ := c.deviceLock.GetLockOwner(ctx, deviceID)
					if ownerUserID == userID {
						c.logger.Info("Device locked by same user, force releasing stale lock",
							zap.String("device_id", deviceID),
							zap.String("user_id", userID),
							zap.String("old_session", currentHolder),
						)
						_ = c.deviceLock.ForceUnlockDevice(ctx, deviceID)
						_ = c.deviceLock.DeleteLockOwner(ctx, deviceID)
					} else {
						c.logger.Warn("Device locked by different user, cannot force release",
							zap.String("device_id", deviceID),
							zap.String("current_holder", currentHolder),
							zap.String("owner_user_id", ownerUserID),
							zap.String("requesting_user", userID),
						)
						return nil, appErrors.ErrDeviceBusy
					}
				} else {
					c.logger.Info("Device locked but holder unknown, force releasing stale lock",
						zap.String("device_id", deviceID),
					)
					_ = c.deviceLock.ForceUnlockDevice(ctx, deviceID)
					_ = c.deviceLock.DeleteLockOwner(ctx, deviceID)
				}

				// 重试获取锁
				retryCtx, retryCancel := context.WithTimeout(ctx, 2*time.Second)
				defer retryCancel()
				err = c.deviceLock.LockDevice(retryCtx, deviceID, sessionID, ttl)
				if err != nil {
					return nil, appErrors.ErrDeviceBusy
				}
			} else {
				c.logger.Error("Failed to acquire device lock",
					zap.String("device_id", deviceID),
					zap.Error(err),
				)
				return nil, fmt.Errorf("failed to acquire device lock: %w", err)
			}
		}

		if setOwnerErr := c.deviceLock.SetLockOwner(ctx, deviceID, userID, ttl); setOwnerErr != nil {
			c.logger.Warn("Failed to set lock owner",
				zap.String("device_id", deviceID),
				zap.Error(setOwnerErr),
			)
		}

		c.logger.Info("Device lock acquired",
			zap.String("device_id", deviceID),
			zap.String("session_id", sessionID),
		)
	} else {
		// 降级：如果没有 Redis，使用旧的检查方式（仅检查单个服务器）
		server, err := c.SelectServer()
		if err != nil {
			return nil, err
		}

		occupied, err := c.IsDeviceOccupied(ctx, server, deviceID)
		if err != nil {
			c.logger.Warn("Failed to check device occupation (fallback mode)", zap.Error(err))
		} else if occupied {
			return nil, appErrors.ErrDeviceBusy
		}
	}

	// 选择 Stream Server
	server, err := c.SelectServer()
	if err != nil {
		// 如果选择服务器失败，释放设备锁
		if c.deviceLock != nil {
			_ = c.deviceLock.UnlockDevice(ctx, deviceID, sessionID)
		}
		return nil, err
	}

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
		if c.deviceLock != nil {
			_ = c.deviceLock.UnlockDevice(ctx, deviceID, sessionID)
		}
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
		if c.deviceLock != nil {
			_ = c.deviceLock.UnlockDevice(ctx, deviceID, sessionID)
		}
		return nil, fmt.Errorf("failed to generate agent token: %w", err)
	}

	c.logger.Info("Session tokens generated",
		zap.String("session_id", sessionID),
		zap.String("device_id", deviceID),
		zap.String("user_id", userID),
		zap.String("agent_id", agentID),
		zap.String("server", server),
	)

	// 发送 stream.start 命令到 Agent
	if c.natsClient != nil {
		streamStartCmd := map[string]interface{}{
			"device_id":    deviceID,
			"stream_url":   agentWSURL + "?session_key=" + agentToken,
			"session_key":  agentToken,
			"fps":          30,
			"bitrate":      4000000,
			"command_id":   sessionID,
		}

		// 发送命令到 Agent: command.{agent_id}.stream.start
		subject := fmt.Sprintf("command.%s.stream.start", agentID)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		_, err := c.natsClient.PublishWithReply(ctx, subject, streamStartCmd, 10*time.Second)
		if err != nil {
			c.logger.Warn("Failed to send stream.start command to Agent (stream will start when Agent connects)",
				zap.String("agent_id", agentID),
				zap.String("device_id", deviceID),
				zap.Error(err),
			)
			// 不返回错误，允许用户连接，Agent 可能会自动连接
		} else {
			c.logger.Info("Sent stream.start command to Agent",
				zap.String("agent_id", agentID),
				zap.String("device_id", deviceID),
			)
		}
	}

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

// ReleaseDeviceLock 释放设备锁
// 当会话结束或出错时调用
func (c *StreamClient) ReleaseDeviceLock(ctx context.Context, deviceID, sessionID string) error {
	if c.deviceLock == nil {
		return nil
	}

	err := c.deviceLock.UnlockDevice(ctx, deviceID, sessionID)
	if err != nil {
		c.logger.Warn("Failed to release device lock",
			zap.String("device_id", deviceID),
			zap.String("session_id", sessionID),
			zap.Error(err),
		)
		return err
	}

	_ = c.deviceLock.DeleteLockOwner(ctx, deviceID)

	c.logger.Info("Device lock released",
		zap.String("device_id", deviceID),
		zap.String("session_id", sessionID),
	)
	return nil
}

// RefreshDeviceLock 刷新设备锁（延长过期时间）
// 用于长时间会话的保活
func (c *StreamClient) RefreshDeviceLock(ctx context.Context, deviceID, sessionID string, ttl time.Duration) error {
	if c.deviceLock == nil {
		return nil
	}

	err := c.deviceLock.RefreshDeviceLock(ctx, deviceID, sessionID, ttl)
	if err != nil {
		c.logger.Warn("Failed to refresh device lock",
			zap.String("device_id", deviceID),
			zap.String("session_id", sessionID),
			zap.Error(err),
		)
		return err
	}

	c.logger.Debug("Device lock refreshed",
		zap.String("device_id", deviceID),
		zap.String("session_id", sessionID),
	)
	return nil
}

// IsDeviceLocked 检查设备是否被锁定
// 返回锁定状态和持有锁的 session ID
func (c *StreamClient) IsDeviceLocked(ctx context.Context, deviceID string) (bool, string, error) {
	if c.deviceLock == nil {
		return false, "", nil
	}
	return c.deviceLock.IsDeviceLocked(ctx, deviceID)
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

// IsDeviceOccupied 检查设备是否被占用（单个服务器）
// ⚠️ 此方法仅检查单个 Stream Server，不适用于分布式环境
// 推荐使用 IsDeviceLocked 进行全局检查
func (c *StreamClient) IsDeviceOccupied(ctx context.Context, server, deviceID string) (bool, error) {
	url := fmt.Sprintf("http://%s/internal/device/%s/occupied", server, deviceID)

	c.logger.Debug("Checking device occupation (single server)",
		zap.String("server", server),
		zap.String("device_id", deviceID),
	)

	httpReq, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return false, err
	}

	resp, err := c.client.Do(httpReq)
	if err != nil {
		c.logger.Warn("Failed to check device occupation",
			zap.String("server", server),
			zap.Error(err),
		)
		return false, err
	}
	defer resp.Body.Close()

	var result struct {
		Occupied bool `json:"occupied"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return false, err
	}

	c.logger.Debug("Device occupation checked",
		zap.String("device_id", deviceID),
		zap.Bool("occupied", result.Occupied),
	)

	return result.Occupied, nil
}

// ValidateSessionToken 验证 session token
func (c *StreamClient) ValidateSessionToken(token string) (*jwt.SessionClaims, error) {
	return c.sessionMgr.ValidateSession(token)
}
