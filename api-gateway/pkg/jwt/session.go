// Package jwt JWT session_key 处理
// session_key 使用 JWT 格式，包含 device_id, agent_id, stream_url, permissions
// Stream Server 无需存储会话状态，只需验证 JWT
package jwt

import (
	"crypto/rand"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var (
	// ErrInvalidToken 无效的 token
	ErrInvalidToken = errors.New("invalid token")
	// ErrTokenExpired token 已过期
	ErrTokenExpired = errors.New("token expired")
	// ErrMissingClaim 缺少必要的 claim
	ErrMissingClaim = errors.New("missing required claim")
)

// SessionClaims session_key JWT claims
type SessionClaims struct {
	DeviceID    string   `json:"device_id"`              // 设备 ID
	AgentID     string   `json:"agent_id"`               // Agent ID
	StreamURL   string   `json:"stream_url,omitempty"`   // Agent 推流地址
	UserID      string   `json:"user_id,omitempty"`      // 用户 ID (用户连接时)
	Permissions []string `json:"permissions,omitempty"`  // 权限列表
	SessionID   string   `json:"session_id"`             // 会话 ID
	jwt.RegisteredClaims
}

// SessionType 会话类型
type SessionType string

const (
	SessionTypeUser  SessionType = "user"  // 用户会话
	SessionTypeAgent SessionType = "agent" // Agent 会话
)

// SessionConfig JWT 配置
type SessionConfig struct {
	// 签名密钥
	SecretKey string
	// 发行者
	Issuer string
	// 默认过期时间
	DefaultTTL time.Duration
}

// SessionManager session JWT 管理器
type SessionManager struct {
	config SessionConfig
}

// NewSessionManager 创建 session 管理器
func NewSessionManager(secretKey, issuer string, defaultTTL time.Duration) *SessionManager {
	if defaultTTL == 0 {
		defaultTTL = 5 * time.Minute
	}
	return &SessionManager{
		config: SessionConfig{
			SecretKey:  secretKey,
			Issuer:     issuer,
			DefaultTTL: defaultTTL,
		},
	}
}

// GenerateUserSession 生成用户会话 token
func (m *SessionManager) GenerateUserSession(
	sessionID string,
	deviceID string,
	userID string,
	permissions []string,
	ttl time.Duration,
) (string, error) {
	if ttl == 0 {
		ttl = m.config.DefaultTTL
	}

	now := time.Now()
	claims := SessionClaims{
		DeviceID:    deviceID,
		UserID:      userID,
		Permissions: permissions,
		SessionID:   sessionID,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        sessionID,
			Issuer:    m.config.Issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			NotBefore: jwt.NewNumericDate(now),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(m.config.SecretKey))
}

// GenerateAgentSession 生成 Agent 会话 token
func (m *SessionManager) GenerateAgentSession(
	sessionID string,
	deviceID string,
	agentID string,
	streamURL string,
	ttl time.Duration,
) (string, error) {
	if ttl == 0 {
		ttl = m.config.DefaultTTL
	}

	now := time.Now()
	claims := SessionClaims{
		DeviceID:  deviceID,
		AgentID:   agentID,
		StreamURL: streamURL,
		SessionID: sessionID,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        sessionID,
			Issuer:    m.config.Issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			NotBefore: jwt.NewNumericDate(now),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(m.config.SecretKey))
}

// ValidateSession 验证并解析 session token
func (m *SessionManager) ValidateSession(tokenString string) (*SessionClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &SessionClaims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, ErrInvalidToken
		}
		return []byte(m.config.SecretKey), nil
	})

	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrTokenExpired
		}
		return nil, ErrInvalidToken
	}

	claims, ok := token.Claims.(*SessionClaims)
	if !ok || !token.Valid {
		return nil, ErrInvalidToken
	}

	// 验证必要字段
	if claims.DeviceID == "" || claims.SessionID == "" {
		return nil, ErrMissingClaim
	}

	return claims, nil
}

// GenerateSessionID 生成会话 ID
func GenerateSessionID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return "sess_" + encodeBase62(b)
}

// encodeBase62 编码为 base62
func encodeBase62(b []byte) string {
	const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	result := make([]byte, len(b)*2)
	for i, v := range b {
		// 确保索引在有效范围内
		idx1 := (v >> 2) % 62
		idx2 := ((v & 0x03) << 4 | (v >> 4) & 0x0f) % 62
		result[i*2] = alphabet[idx1]
		result[i*2+1] = alphabet[idx2]
	}
	return string(result)
}
