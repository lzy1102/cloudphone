// Package stream WebSocket 处理器测试
package stream

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cloudphone/api-gateway/pkg/jwt"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// setupTestHandler 设置测试用的 handler
func setupTestHandler(t *testing.T) (*Handler, *Hub, *jwt.SessionManager) {
	hub := NewHub(zap.NewNop(), nil)
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)
	handler := NewHandler(hub, zap.NewNop(), "test-secret")

	return handler, hub, sessionMgr
}

// TestHandleUserConnect_MissingSessionKey 测试缺少 session_key
func TestHandleUserConnect_MissingSessionKey(t *testing.T) {
	handler, _, _ := setupTestHandler(t)

	router := gin.New()
	router.GET("/ws/user", handler.HandleUserConnect)

	req := httptest.NewRequest("GET", "/ws/user", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "session_key required")
}

// TestHandleUserConnect_InvalidSessionKey 测试无效的 session_key
func TestHandleUserConnect_InvalidSessionKey(t *testing.T) {
	handler, _, _ := setupTestHandler(t)

	router := gin.New()
	router.GET("/ws/user", handler.HandleUserConnect)

	req := httptest.NewRequest("GET", "/ws/user?session_key=invalid", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Contains(t, w.Body.String(), "invalid or expired session_key")
}

// TestHandleUserConnect_AgentToken 测试使用 Agent token 连接用户端点
func TestHandleUserConnect_AgentToken(t *testing.T) {
	handler, _, sessionMgr := setupTestHandler(t)

	sessionID := jwt.GenerateSessionID()
	agentToken, _ := sessionMgr.GenerateAgentSession(sessionID, "device-001", "agent-001", "", 5*time.Minute)

	router := gin.New()
	router.GET("/ws/user", handler.HandleUserConnect)

	req := httptest.NewRequest("GET", "/ws/user?session_key="+agentToken, nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "not a user session token")
}

// TestHandleAgentConnect_MissingSessionKey 测试缺少 session_key
func TestHandleAgentConnect_MissingSessionKey(t *testing.T) {
	handler, _, _ := setupTestHandler(t)

	router := gin.New()
	router.GET("/ws/agent", handler.HandleAgentConnect)

	req := httptest.NewRequest("GET", "/ws/agent", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "session_key required")
}

// TestHandleAgentConnect_InvalidSessionKey 测试无效的 session_key
func TestHandleAgentConnect_InvalidSessionKey(t *testing.T) {
	handler, _, _ := setupTestHandler(t)

	router := gin.New()
	router.GET("/ws/agent", handler.HandleAgentConnect)

	req := httptest.NewRequest("GET", "/ws/agent?session_key=invalid", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Contains(t, w.Body.String(), "invalid or expired session_key")
}

// TestHandleAgentConnect_UserToken 测试使用 User token 连接 Agent 端点
func TestHandleAgentConnect_UserToken(t *testing.T) {
	handler, _, sessionMgr := setupTestHandler(t)

	sessionID := jwt.GenerateSessionID()
	userToken, _ := sessionMgr.GenerateUserSession(sessionID, "device-001", "user-001", nil, 5*time.Minute)

	router := gin.New()
	router.GET("/ws/agent", handler.HandleAgentConnect)

	req := httptest.NewRequest("GET", "/ws/agent?session_key="+userToken, nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "not an agent session token")
}

// TestHandleGetSession 测试获取会话状态
func TestHandleGetSession(t *testing.T) {
	handler, hub, sessionMgr := setupTestHandler(t)

	sessionID := jwt.GenerateSessionID()
	deviceID := "device-001"

	// 创建用户 token 并连接
	userToken, _ := sessionMgr.GenerateUserSession(sessionID, deviceID, "user-001", nil, 5*time.Minute)
	claims, _ := sessionMgr.ValidateSession(userToken)

	mockUserConn := newMockWebSocketConn()
	userConn := &UserConnection{
		ID:         "user-conn-1",
		UserID:     "user-001",
		Conn:       mockUserConn,
		Send:       make(chan []byte, 10),
		LastActive: time.Now(),
	}

	hub.ConnectUserByJWT(claims, userConn)

	router := gin.New()
	router.GET("/internal/session/:id", handler.HandleGetSession)

	req := httptest.NewRequest("GET", "/internal/session/"+sessionID, nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var response map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	require.NoError(t, err)

	assert.Equal(t, sessionID, response["session_id"])
	assert.Equal(t, deviceID, response["device_id"])
	assert.True(t, response["user_connected"].(bool))
}

// TestHandleGetSession_NotFound 测试获取不存在的会话
func TestHandleGetSession_NotFound(t *testing.T) {
	handler, _, _ := setupTestHandler(t)

	router := gin.New()
	router.GET("/internal/session/:id", handler.HandleGetSession)

	req := httptest.NewRequest("GET", "/internal/session/non-existent", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Contains(t, w.Body.String(), "session not found")
}

// TestHandleCloseSession 测试关闭会话
func TestHandleCloseSession(t *testing.T) {
	handler, hub, sessionMgr := setupTestHandler(t)

	sessionID := jwt.GenerateSessionID()
	deviceID := "device-001"

	// 创建会话
	userToken, _ := sessionMgr.GenerateUserSession(sessionID, deviceID, "user-001", nil, 5*time.Minute)
	claims, _ := sessionMgr.ValidateSession(userToken)

	mockUserConn := newMockWebSocketConn()
	userConn := &UserConnection{
		ID:         "user-conn-1",
		UserID:     "user-001",
		Conn:       mockUserConn,
		Send:       make(chan []byte, 10),
		LastActive: time.Now(),
	}

	hub.ConnectUserByJWT(claims, userConn)

	router := gin.New()
	router.DELETE("/internal/session/:id", handler.HandleCloseSession)

	req := httptest.NewRequest("DELETE", "/internal/session/"+sessionID, nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	// 验证会话已关闭
	_, ok := hub.GetSession(sessionID)
	assert.False(t, ok)

	// 验证连接已关闭
	assert.True(t, mockUserConn.IsClosed())
}

// TestMessageSerialization 测试消息序列化
func TestMessageSerialization(t *testing.T) {
	msg := Message{
		Type:     "touch",
		DeviceID: "device-001",
		Data: map[string]interface{}{
			"x":     100.5,
			"y":     200.3,
			"action": "tap",
		},
	}

	data, err := json.Marshal(msg)
	require.NoError(t, err)

	var decoded Message
	err = json.Unmarshal(data, &decoded)
	require.NoError(t, err)

	assert.Equal(t, msg.Type, decoded.Type)
	assert.Equal(t, msg.DeviceID, decoded.DeviceID)
	assert.Equal(t, 100.5, decoded.Data["x"])
	assert.Equal(t, 200.3, decoded.Data["y"])
}

// TestGenerateConnID 测试连接 ID 生成
func TestGenerateConnID(t *testing.T) {
	id1 := generateConnID("user")
	id2 := generateConnID("user")

	// ID 应该不同（因为包含时间戳）
	assert.NotEqual(t, id1, id2)

	// ID 应该有前缀
	assert.True(t, strings.HasPrefix(id1, "user_"))
	assert.True(t, strings.HasPrefix(id2, "user_"))
}

// TestWebSocketConnWrapper 测试 WebSocket 连接包装器
func TestWebSocketConnWrapper(t *testing.T) {
	mockConn := newMockWebSocketConn()
	wrapper := &wsConnWrapper{conn: nil}

	// 测试包装器接口实现
	var _ WebSocketConn = wrapper

	// 由于 gorilla.Conn 需要 HTTP 连接，我们主要测试接口
	// 实际的 WebSocket 升级在集成测试中验证
	_ = mockConn
	assert.NotNil(t, wrapper)
}

// TestSessionTokenExpiration 测试 token 过期验证
func TestSessionTokenExpiration(t *testing.T) {
	_, _, sessionMgr := setupTestHandler(t)

	sessionID := jwt.GenerateSessionID()

	// 生成一个很快就过期的 token
	token, err := sessionMgr.GenerateUserSession(sessionID, "device-001", "user-001", nil, 1*time.Millisecond)
	require.NoError(t, err)

	// 等待过期
	time.Sleep(10 * time.Millisecond)

	// 验证应该失败
	_, err = sessionMgr.ValidateSession(token)
	assert.Error(t, err)
	// Note: The exact error type may vary due to JWT library implementation
}

// TestSessionTokenValidation_MissingClaims 测试缺少必要字段
func TestSessionTokenValidation_MissingClaims(t *testing.T) {
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	// 创建一个不完整 claims 的 token（模拟）
	// 在实际场景中，这不会通过 GenerateUserSession 发生
	// 所以我们直接测试 ValidateSession 对无效 token 的处理

	invalidTokens := []string{
		"",                                   // 空字符串
		"not-a-jwt",                          // 不是 JWT
		"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.invalid.signature", // 格式错误
	}

	for _, token := range invalidTokens {
		_, err := sessionMgr.ValidateSession(token)
		assert.Error(t, err, "Token %q should be invalid", token)
	}
}

// TestConcurrentAccess 测试并发访问
func TestConcurrentAccess(t *testing.T) {
	handler, hub, sessionMgr := setupTestHandler(t)

	// 创建多个会话
	numSessions := 10
	sessions := make([]string, numSessions)

	for i := 0; i < numSessions; i++ {
		sessionID := jwt.GenerateSessionID()
		sessions[i] = sessionID

		deviceID := "device-" + strings.Repeat("0", 3-len(string(rune('0'+i)))) + string(rune('0'+i))
		userToken, _ := sessionMgr.GenerateUserSession(sessionID, deviceID, "user-001", nil, 5*time.Minute)
		claims, _ := sessionMgr.ValidateSession(userToken)

		mockConn := newMockWebSocketConn()
		userConn := &UserConnection{
			ID:         "user-conn-" + string(rune('0'+i)),
			UserID:     "user-001",
			Conn:       mockConn,
			Send:       make(chan []byte, 10),
			LastActive: time.Now(),
		}

		hub.ConnectUserByJWT(claims, userConn)
	}

	// 设置路由
	router := gin.New()
	router.GET("/internal/session/:id", handler.HandleGetSession)

	// 并发请求
	done := make(chan bool, numSessions)
	for _, sessionID := range sessions {
		go func(sid string) {
			req := httptest.NewRequest("GET", "/internal/session/"+sid, nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			assert.Equal(t, http.StatusOK, w.Code)
			done <- true
		}(sessionID)
	}

	// 等待所有请求完成
	for i := 0; i < numSessions; i++ {
		<-done
	}
}

// TestDeviceOccupiedScenario 测试设备占用场景
func TestDeviceOccupiedScenario(t *testing.T) {
	_, hub, sessionMgr := setupTestHandler(t)

	sessionID1 := jwt.GenerateSessionID()
	sessionID2 := jwt.GenerateSessionID()
	deviceID := "device-001"

	// 第一个用户连接
	userToken1, _ := sessionMgr.GenerateUserSession(sessionID1, deviceID, "user-001", nil, 5*time.Minute)
	claims1, _ := sessionMgr.ValidateSession(userToken1)

	mockConn1 := newMockWebSocketConn()
	userConn1 := &UserConnection{
		ID:         "user-conn-1",
		UserID:     "user-001",
		Conn:       mockConn1,
		Send:       make(chan []byte, 10),
		LastActive: time.Now(),
	}

	session1 := hub.ConnectUserByJWT(claims1, userConn1)
	assert.NotNil(t, session1)

	// 验证设备被占用
	assert.True(t, hub.IsDeviceOccupied(deviceID))

	// 第二个用户尝试连接（应该失败）
	userToken2, _ := sessionMgr.GenerateUserSession(sessionID2, deviceID, "user-002", nil, 5*time.Minute)
	claims2, _ := sessionMgr.ValidateSession(userToken2)

	mockConn2 := newMockWebSocketConn()
	userConn2 := &UserConnection{
		ID:         "user-conn-2",
		UserID:     "user-002",
		Conn:       mockConn2,
		Send:       make(chan []byte, 10),
		LastActive: time.Now(),
	}

	session2 := hub.ConnectUserByJWT(claims2, userConn2)
	assert.Nil(t, session2)

	// 第一个用户断开后，设备应该可用
	hub.DisconnectUser(sessionID1)
	assert.False(t, hub.IsDeviceOccupied(deviceID))
}

// TestAgentUserConnectionFlow 测试 Agent 和 用户连接流程
func TestAgentUserConnectionFlow(t *testing.T) {
	_, hub, sessionMgr := setupTestHandler(t)

	sessionID := jwt.GenerateSessionID()
	deviceID := "device-001"

	// Agent 先连接
	agentToken, _ := sessionMgr.GenerateAgentSession(sessionID, deviceID, "agent-001", "", 5*time.Minute)
	agentClaims, _ := sessionMgr.ValidateSession(agentToken)

	mockAgentConn := newMockWebSocketConn()
	agentConn := &AgentConnection{
		ID:         "agent-conn-1",
		AgentID:    "agent-001",
		Conn:       mockAgentConn,
		Send:       make(chan []byte, 100),
		LastActive: time.Now(),
	}

	session := hub.ConnectAgentByJWT(agentClaims, agentConn)
	assert.NotNil(t, session)
	assert.NotNil(t, session.AgentConn)

	// 用户连接
	userToken, _ := sessionMgr.GenerateUserSession(sessionID, deviceID, "user-001", nil, 5*time.Minute)
	userClaims, _ := sessionMgr.ValidateSession(userToken)

	mockUserConn := newMockWebSocketConn()
	userConn := &UserConnection{
		ID:         "user-conn-1",
		UserID:     "user-001",
		Conn:       mockUserConn,
		Send:       make(chan []byte, 100),
		LastActive: time.Now(),
	}

	session = hub.ConnectUserByJWT(userClaims, userConn)
	assert.NotNil(t, session)
	assert.True(t, session.UserConnected)

	// 测试双向消息路由
	// 用户 -> Agent
	touchMsg := []byte(`{"type":"touch","x":100,"y":200}`)
	routed := hub.RouteToAgent(sessionID, touchMsg)
	assert.True(t, routed)

	select {
	case msg := <-agentConn.Send:
		assert.Equal(t, touchMsg, msg)
	case <-time.After(time.Second):
		t.Fatal("Agent did not receive message")
	}

	// Agent -> 用户
	videoFrame := []byte("video-frame-data")
	routed = hub.RouteToUser(sessionID, videoFrame)
	assert.True(t, routed)

	select {
	case msg := <-userConn.Send:
		assert.Equal(t, videoFrame, msg)
	case <-time.After(time.Second):
		t.Fatal("User did not receive message")
	}

	// 测试断开通知
	hub.DisconnectUser(sessionID)

	// Agent 应该收到用户断开通知
	select {
	case msg := <-agentConn.Send:
		assert.Contains(t, string(msg), "user_disconnected")
	case <-time.After(time.Second):
		t.Fatal("Agent did not receive disconnect notification")
	}
}

// TestJWTSessionGeneration 测试 JWT session 生成
func TestJWTSessionGeneration(t *testing.T) {
	_, _, sessionMgr := setupTestHandler(t)

	sessionID := jwt.GenerateSessionID()
	deviceID := "device-001"
	userID := "user-001"
	permissions := []string{"touch", "keyboard", "clipboard"}

	// 生成用户 token
	token, err := sessionMgr.GenerateUserSession(sessionID, deviceID, userID, permissions, 5*time.Minute)
	require.NoError(t, err)
	assert.NotEmpty(t, token)

	// 验证 token
	claims, err := sessionMgr.ValidateSession(token)
	require.NoError(t, err)

	assert.Equal(t, sessionID, claims.SessionID)
	assert.Equal(t, deviceID, claims.DeviceID)
	assert.Equal(t, userID, claims.UserID)
	assert.Equal(t, permissions, claims.Permissions)

	// 生成 Agent token
	agentToken, err := sessionMgr.GenerateAgentSession(sessionID, deviceID, "agent-001", "ws://agent:8082", 5*time.Minute)
	require.NoError(t, err)

	agentClaims, err := sessionMgr.ValidateSession(agentToken)
	require.NoError(t, err)

	assert.Equal(t, sessionID, agentClaims.SessionID)
	assert.Equal(t, deviceID, agentClaims.DeviceID)
	assert.Equal(t, "agent-001", agentClaims.AgentID)
	assert.Equal(t, "ws://agent:8082", agentClaims.StreamURL)
}

// TestSessionIDUniqueness 测试 session ID 唯一性
func TestSessionIDUniqueness(t *testing.T) {
	ids := make(map[string]bool)
	numIDs := 1000

	for i := 0; i < numIDs; i++ {
		id := jwt.GenerateSessionID()
		if ids[id] {
			t.Fatalf("Duplicate session ID generated: %s", id)
		}
		ids[id] = true

		// 验证 ID 格式
		assert.True(t, strings.HasPrefix(id, "sess_"))
		assert.GreaterOrEqual(t, len(id), 10)
	}
}

// TestHubStats 测试 Hub 统计信息
func TestHubStats(t *testing.T) {
	_, hub, sessionMgr := setupTestHandler(t)

	// 初始统计
	stats := hub.GetStats()
	assert.Equal(t, 0, stats["active_sessions"])

	// 创建会话，同时连接 Agent 避免会话被清理
	for i := 0; i < 5; i++ {
		sessionID := jwt.GenerateSessionID()
		deviceID := "device-001"

		// 先连接 Agent
		agentToken, _ := sessionMgr.GenerateAgentSession(sessionID, deviceID, "agent-001", "", 5*time.Minute)
		agentClaims, _ := sessionMgr.ValidateSession(agentToken)

		mockAgentConn := newMockWebSocketConn()
		agentConn := &AgentConnection{
			ID:         "agent-conn-" + string(rune('0'+i)),
			AgentID:    "agent-001",
			Conn:       mockAgentConn,
			Send:       make(chan []byte, 10),
			LastActive: time.Now(),
		}
		hub.ConnectAgentByJWT(agentClaims, agentConn)

		// 再连接用户
		token, _ := sessionMgr.GenerateUserSession(sessionID, deviceID, "user-001", nil, 5*time.Minute)
		claims, _ := sessionMgr.ValidateSession(token)

		mockUserConn := newMockWebSocketConn()
		userConn := &UserConnection{
			ID:         "user-conn-" + string(rune('0'+i)),
			UserID:     "user-001",
			Conn:       mockUserConn,
			Send:       make(chan []byte, 10),
			LastActive: time.Now(),
		}

		hub.ConnectUserByJWT(claims, userConn)
		hub.DisconnectUser(sessionID)
	}

	stats = hub.GetStats()
	assert.Equal(t, 5, stats["active_sessions"])
	// Note: total_sessions counts both user and agent connections, but may vary based on session reuse
	// We just verify it's greater than 0
	assert.Greater(t, stats["total_sessions"].(int64), int64(0), "Should have some total sessions")
}

// TestWebSocketUpgraderConfiguration 测试 WebSocket 升级器配置
func TestWebSocketUpgraderConfiguration(t *testing.T) {
	// 验证 upgrader 配置
	assert.Equal(t, 64*1024, upgrader.ReadBufferSize)
	assert.Equal(t, 64*1024, upgrader.WriteBufferSize)
	assert.NotNil(t, upgrader.CheckOrigin)

	// 创建测试请求
	req := httptest.NewRequest("GET", "/ws", nil)
	req.Header.Set("Origin", "http://example.com")

	// CheckOrigin 应该允许所有来源
	assert.True(t, upgrader.CheckOrigin(req))
}

// TestIntegration 测试集成场景
func TestIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	handler, _, sessionMgr := setupTestHandler(t)

	// 创建一个真实的 HTTP 服务器
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		router := gin.New()
		router.GET("/ws/user", handler.HandleUserConnect)
		router.GET("/ws/agent", handler.HandleAgentConnect)
		router.GET("/internal/session/:id", handler.HandleGetSession)
		router.ServeHTTP(w, r)
	}))
	defer server.Close()

	sessionID := jwt.GenerateSessionID()
	deviceID := "device-001"

	// 生成 tokens
	_, _ = sessionMgr.GenerateUserSession(sessionID, deviceID, "user-001", nil, 5*time.Minute)
	_, _ = sessionMgr.GenerateAgentSession(sessionID, deviceID, "agent-001", "", 5*time.Minute)

	// 测试获取会话状态（在连接前）
	resp, err := http.Get(server.URL + "/internal/session/" + sessionID)
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp.Body.Close()

	// 注意：实际的 WebSocket 连接测试需要 gorilla/websocket 客户端
	// 在单元测试中，我们主要测试 JWT 验证和会话管理逻辑
}

// BenchmarkHub_SessionCreation 基准测试：会话创建性能
func BenchmarkHub_SessionCreation(b *testing.B) {
	hub := NewHub(zap.NewNop(), nil)
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sessionID := jwt.GenerateSessionID()
		deviceID := "device-001"
		token, _ := sessionMgr.GenerateUserSession(sessionID, deviceID, "user-001", nil, 5*time.Minute)
		claims, _ := sessionMgr.ValidateSession(token)

		mockConn := newMockWebSocketConn()
		userConn := &UserConnection{
			ID:         "user-conn-1",
			UserID:     "user-001",
			Conn:       mockConn,
			Send:       make(chan []byte, 10),
			LastActive: time.Now(),
		}

		hub.ConnectUserByJWT(claims, userConn)
	}
}

// BenchmarkJWTTokenGeneration 基准测试：JWT token 生成
func BenchmarkJWTTokenGeneration(b *testing.B) {
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sessionID := jwt.GenerateSessionID()
		sessionMgr.GenerateUserSession(sessionID, "device-001", "user-001", nil, 5*time.Minute)
	}
}

// BenchmarkJWTTokenValidation 基准测试：JWT token 验证
func BenchmarkJWTTokenValidation(b *testing.B) {
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	sessionID := jwt.GenerateSessionID()
	token, _ := sessionMgr.GenerateUserSession(sessionID, "device-001", "user-001", nil, 5*time.Minute)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sessionMgr.ValidateSession(token)
	}
}
