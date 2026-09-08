// Package stream WebSocket 流中转服务测试
package stream

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/cloudphone/api-gateway/pkg/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// mockWebSocketConn 模拟 WebSocket 连接
type mockWebSocketConn struct {
	mu           sync.Mutex
	closed       bool
	readChan     chan []byte
	writeChan    chan []byte
	closeChan    chan struct{}
	readDelay    time.Duration
	writeDelay   time.Duration
	writeError   error
	readError    error
	messagesSent [][]byte
}

func newMockWebSocketConn() *mockWebSocketConn {
	return &mockWebSocketConn{
		readChan:     make(chan []byte, 100),
		writeChan:    make(chan []byte, 100),
		closeChan:    make(chan struct{}),
		messagesSent: make([][]byte, 0),
	}
}

func (m *mockWebSocketConn) ReadMessage() (int, []byte, error) {
	if m.readDelay > 0 {
		time.Sleep(m.readDelay)
	}
	if m.readError != nil {
		return 0, nil, m.readError
	}
	select {
	case data := <-m.readChan:
		return len(data), data, nil
	case <-m.closeChan:
		return 0, nil, errors.New("connection closed")
	case <-time.After(100 * time.Millisecond):
		return 0, nil, errors.New("read timeout")
	}
}

func (m *mockWebSocketConn) WriteMessage(messageType int, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return errors.New("connection closed")
	}

	if m.writeDelay > 0 {
		time.Sleep(m.writeDelay)
	}

	if m.writeError != nil {
		return m.writeError
	}

	m.messagesSent = append(m.messagesSent, data)
	select {
	case m.writeChan <- data:
	default:
		// Channel full, message dropped
	}
	return nil
}

func (m *mockWebSocketConn) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.closed {
		m.closed = true
		close(m.closeChan)
	}
	return nil
}

func (m *mockWebSocketConn) IsClosed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.closed
}

func (m *mockWebSocketConn) GetSentMessages() [][]byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := make([][]byte, len(m.messagesSent))
	copy(result, m.messagesSent)
	return result
}

// TestHub_NewHub 测试 Hub 创建
func TestHub_NewHub(t *testing.T) {
	hub := NewHub(zap.NewNop(), nil)
	assert.NotNil(t, hub)
	assert.True(t, hub.running)
}

// TestHub_ConnectUserByJWT 测试用户通过 JWT 连接
func TestHub_ConnectUserByJWT(t *testing.T) {
	hub := NewHub(zap.NewNop(), nil)
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	sessionID := jwt.GenerateSessionID()
	deviceID := "device-001"
	userID := "user-001"

	// 生成用户 session token
	token, err := sessionMgr.GenerateUserSession(sessionID, deviceID, userID, []string{"touch", "keyboard"}, 5*time.Minute)
	require.NoError(t, err)

	// 验证 token
	claims, err := sessionMgr.ValidateSession(token)
	require.NoError(t, err)

	// 创建用户连接
	mockConn := newMockWebSocketConn()
	userConn := &UserConnection{
		ID:         "user-conn-1",
		UserID:     userID,
		Conn:       mockConn,
		Send:       make(chan []byte, 10),
		LastActive: time.Now(),
	}

	// 连接用户
	session := hub.ConnectUserByJWT(claims, userConn)
	assert.NotNil(t, session)
	assert.Equal(t, sessionID, session.ID)
	assert.Equal(t, deviceID, session.DeviceID)
	assert.Equal(t, userID, session.UserID)
	assert.True(t, session.UserConnected)
	assert.NotNil(t, session.UserConn)

	// 验证会话已存储
	stored, ok := hub.GetSession(sessionID)
	assert.True(t, ok)
	assert.Equal(t, session.ID, stored.ID)

	// 验证设备会话映射
	storedSession, ok := hub.GetDeviceSession(deviceID)
	assert.True(t, ok)
	assert.Equal(t, sessionID, storedSession.ID)
}

// TestHub_ConnectAgentByJWT 测试 Agent 通过 JWT 连接
func TestHub_ConnectAgentByJWT(t *testing.T) {
	hub := NewHub(zap.NewNop(), nil)
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	sessionID := jwt.GenerateSessionID()
	deviceID := "device-001"
	agentID := "agent-001"

	// 生成 Agent session token
	token, err := sessionMgr.GenerateAgentSession(sessionID, deviceID, agentID, "ws://agent:8082", 5*time.Minute)
	require.NoError(t, err)

	// 验证 token
	claims, err := sessionMgr.ValidateSession(token)
	require.NoError(t, err)

	// 创建 Agent 连接
	mockConn := newMockWebSocketConn()
	agentConn := &AgentConnection{
		ID:         "agent-conn-1",
		AgentID:    agentID,
		Conn:       mockConn,
		Send:       make(chan []byte, 10),
		LastActive: time.Now(),
	}

	// 连接 Agent
	session := hub.ConnectAgentByJWT(claims, agentConn)
	assert.NotNil(t, session)
	assert.Equal(t, sessionID, session.ID)
	assert.Equal(t, deviceID, session.DeviceID)
	assert.Equal(t, agentID, session.AgentID)
	assert.NotNil(t, session.AgentConn)
}

// TestHub_DeviceOccupancy 测试设备占用检查
func TestHub_DeviceOccupancy(t *testing.T) {
	hub := NewHub(zap.NewNop(), nil)
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	deviceID := "device-001"
	userID1 := "user-001"
	userID2 := "user-002"

	// 第一个用户连接
	sessionID1 := jwt.GenerateSessionID()
	token1, _ := sessionMgr.GenerateUserSession(sessionID1, deviceID, userID1, nil, 5*time.Minute)
	claims1, _ := sessionMgr.ValidateSession(token1)

	mockConn1 := newMockWebSocketConn()
	userConn1 := &UserConnection{
		ID:         "user-conn-1",
		UserID:     userID1,
		Conn:       mockConn1,
		Send:       make(chan []byte, 10),
		LastActive: time.Now(),
	}

	session1 := hub.ConnectUserByJWT(claims1, userConn1)
	assert.NotNil(t, session1)

	// 第二个用户尝试连接同一设备
	sessionID2 := jwt.GenerateSessionID()
	token2, _ := sessionMgr.GenerateUserSession(sessionID2, deviceID, userID2, nil, 5*time.Minute)
	claims2, _ := sessionMgr.ValidateSession(token2)

	mockConn2 := newMockWebSocketConn()
	userConn2 := &UserConnection{
		ID:         "user-conn-2",
		UserID:     userID2,
		Conn:       mockConn2,
		Send:       make(chan []byte, 10),
		LastActive: time.Now(),
	}

	session2 := hub.ConnectUserByJWT(claims2, userConn2)
	assert.Nil(t, session2, "Second user should not connect to occupied device")

	// 验证设备占用状态
	assert.True(t, hub.IsDeviceOccupied(deviceID))
}

// TestHub_RouteToAgent 测试消息路由到 Agent
func TestHub_RouteToAgent(t *testing.T) {
	hub := NewHub(zap.NewNop(), nil)
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	sessionID := jwt.GenerateSessionID()
	deviceID := "device-001"
	userID := "user-001"
	agentID := "agent-001"

	// 生成 tokens
	userToken, _ := sessionMgr.GenerateUserSession(sessionID, deviceID, userID, nil, 5*time.Minute)
	userClaims, _ := sessionMgr.ValidateSession(userToken)

	agentToken, _ := sessionMgr.GenerateAgentSession(sessionID, deviceID, agentID, "", 5*time.Minute)
	agentClaims, _ := sessionMgr.ValidateSession(agentToken)

	// 连接 Agent
	mockAgentConn := newMockWebSocketConn()
	agentConn := &AgentConnection{
		ID:         "agent-conn-1",
		AgentID:    agentID,
		Conn:       mockAgentConn,
		Send:       make(chan []byte, 10),
		LastActive: time.Now(),
	}
	hub.ConnectAgentByJWT(agentClaims, agentConn)

	// 连接用户
	mockUserConn := newMockWebSocketConn()
	userConn := &UserConnection{
		ID:         "user-conn-1",
		UserID:     userID,
		Conn:       mockUserConn,
		Send:       make(chan []byte, 10),
		LastActive: time.Now(),
	}
	hub.ConnectUserByJWT(userClaims, userConn)

	// 路由消息到 Agent
	testMessage := []byte(`{"type":"touch","x":100,"y":200}`)
	routed := hub.RouteToAgent(sessionID, testMessage)
	assert.True(t, routed, "Message should be routed to agent")

	// 验证消息已发送到 Agent 的 Send channel
	select {
	case msg := <-agentConn.Send:
		assert.Equal(t, testMessage, msg)
	case <-time.After(100 * time.Millisecond):
		t.Fatal("Message not received by agent")
	}
}

// TestHub_RouteToUser 测试消息路由到用户
func TestHub_RouteToUser(t *testing.T) {
	hub := NewHub(zap.NewNop(), nil)
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	sessionID := jwt.GenerateSessionID()
	deviceID := "device-001"
	userID := "user-001"
	agentID := "agent-001"

	// 生成 tokens
	userToken, _ := sessionMgr.GenerateUserSession(sessionID, deviceID, userID, nil, 5*time.Minute)
	userClaims, _ := sessionMgr.ValidateSession(userToken)

	agentToken, _ := sessionMgr.GenerateAgentSession(sessionID, deviceID, agentID, "", 5*time.Minute)
	agentClaims, _ := sessionMgr.ValidateSession(agentToken)

	// 连接用户
	mockUserConn := newMockWebSocketConn()
	userConn := &UserConnection{
		ID:         "user-conn-1",
		UserID:     userID,
		Conn:       mockUserConn,
		Send:       make(chan []byte, 10),
		LastActive: time.Now(),
	}
	hub.ConnectUserByJWT(userClaims, userConn)

	// 连接 Agent
	mockAgentConn := newMockWebSocketConn()
	agentConn := &AgentConnection{
		ID:         "agent-conn-1",
		AgentID:    agentID,
		Conn:       mockAgentConn,
		Send:       make(chan []byte, 10),
		LastActive: time.Now(),
	}
	hub.ConnectAgentByJWT(agentClaims, agentConn)

	// 路由消息到用户（模拟视频帧）
	testFrame := make([]byte, 1024)
	for i := range testFrame {
		testFrame[i] = byte(i % 256)
	}
	routed := hub.RouteToUser(sessionID, testFrame)
	assert.True(t, routed, "Frame should be routed to user")

	// 验证消息已发送到用户的 Send channel
	select {
	case msg := <-userConn.Send:
		assert.Equal(t, testFrame, msg)
	case <-time.After(100 * time.Millisecond):
		t.Fatal("Message not received by user")
	}
}

// TestHub_DisconnectUser 测试用户断开连接
func TestHub_DisconnectUser(t *testing.T) {
	hub := NewHub(zap.NewNop(), nil)
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	sessionID := jwt.GenerateSessionID()
	deviceID := "device-001"
	userID := "user-001"
	agentID := "agent-001"

	// 先连接 Agent（这样会话不会在用户断开时被清理）
	agentToken, _ := sessionMgr.GenerateAgentSession(sessionID, deviceID, agentID, "", 5*time.Minute)
	agentClaims, _ := sessionMgr.ValidateSession(agentToken)

	mockAgentConn := newMockWebSocketConn()
	agentConn := &AgentConnection{
		ID:         "agent-conn-1",
		AgentID:    agentID,
		Conn:       mockAgentConn,
		Send:       make(chan []byte, 10),
		LastActive: time.Now(),
	}
	hub.ConnectAgentByJWT(agentClaims, agentConn)

	// 连接用户
	token, _ := sessionMgr.GenerateUserSession(sessionID, deviceID, userID, nil, 5*time.Minute)
	claims, _ := sessionMgr.ValidateSession(token)

	mockUserConn := newMockWebSocketConn()
	userConn := &UserConnection{
		ID:         "user-conn-1",
		UserID:     userID,
		Conn:       mockUserConn,
		Send:       make(chan []byte, 10),
		LastActive: time.Now(),
	}

	session := hub.ConnectUserByJWT(claims, userConn)
	assert.NotNil(t, session)
	assert.True(t, session.UserConnected)

	// 断开用户
	hub.DisconnectUser(sessionID)

	// 验证用户已断开
	session, ok := hub.GetSession(sessionID)
	assert.True(t, ok, "Session should still exist (Agent still connected)")
	assert.False(t, session.UserConnected, "User should be disconnected")
	assert.Nil(t, session.UserConn, "User connection should be cleared")

	// 验证设备不再被占用
	assert.False(t, hub.IsDeviceOccupied(deviceID))
}

// TestHub_DisconnectAgent 测试 Agent 断开连接
func TestHub_DisconnectAgent(t *testing.T) {
	hub := NewHub(zap.NewNop(), nil)
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	sessionID := jwt.GenerateSessionID()
	deviceID := "device-001"
	agentID := "agent-001"
	userID := "user-001"

	// 先连接用户（这样会话不会在 Agent 断开时被清理）
	userToken, _ := sessionMgr.GenerateUserSession(sessionID, deviceID, userID, nil, 5*time.Minute)
	userClaims, _ := sessionMgr.ValidateSession(userToken)

	mockUserConn := newMockWebSocketConn()
	userConn := &UserConnection{
		ID:         "user-conn-1",
		UserID:     userID,
		Conn:       mockUserConn,
		Send:       make(chan []byte, 10),
		LastActive: time.Now(),
	}
	hub.ConnectUserByJWT(userClaims, userConn)

	// 连接 Agent
	token, _ := sessionMgr.GenerateAgentSession(sessionID, deviceID, agentID, "", 5*time.Minute)
	claims, _ := sessionMgr.ValidateSession(token)

	mockAgentConn := newMockWebSocketConn()
	agentConn := &AgentConnection{
		ID:         "agent-conn-1",
		AgentID:    agentID,
		Conn:       mockAgentConn,
		Send:       make(chan []byte, 10),
		LastActive: time.Now(),
	}

	session := hub.ConnectAgentByJWT(claims, agentConn)
	assert.NotNil(t, session)
	assert.NotNil(t, session.AgentConn)

	// 断开 Agent
	hub.DisconnectAgent(sessionID)

	// 验证 Agent 已断开
	session, ok := hub.GetSession(sessionID)
	assert.True(t, ok, "Session should still exist (User still connected)")
	assert.Nil(t, session.AgentConn, "Agent connection should be cleared")
}

// TestHub_CleanupSession 测试会话清理
func TestHub_CleanupSession(t *testing.T) {
	hub := NewHub(zap.NewNop(), nil)
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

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

	// 验证会话存在
	_, ok := hub.GetSession(sessionID)
	assert.True(t, ok)

	// 清理会话
	hub.CloseSession(sessionID)

	// 验证会话已删除
	_, ok = hub.GetSession(sessionID)
	assert.False(t, ok)

	// 验证设备会话映射已删除
	_, ok = hub.GetDeviceSession(deviceID)
	assert.False(t, ok)

	// 验证连接已关闭
	assert.True(t, mockConn.IsClosed())
}

// TestHub_GetStats 测试获取统计信息
func TestHub_GetStats(t *testing.T) {
	hub := NewHub(zap.NewNop(), nil)
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	// 初始状态
	stats := hub.GetStats()
	assert.Equal(t, 0, stats["active_sessions"])
	assert.Equal(t, int64(0), stats["total_sessions"])

	// 创建一些会话，同时连接 Agent 避免会话被清理
	for i := 0; i < 3; i++ {
		sessionID := jwt.GenerateSessionID()
		deviceID := "device-001"

		// 连接 Agent
		agentToken, _ := sessionMgr.GenerateAgentSession(sessionID, deviceID, "agent-001", "", 5*time.Minute)
		agentClaims, _ := sessionMgr.ValidateSession(agentToken)

		mockAgentConn := newMockWebSocketConn()
		agentConn := &AgentConnection{
			ID:         "agent-conn-1",
			AgentID:    "agent-001",
			Conn:       mockAgentConn,
			Send:       make(chan []byte, 10),
			LastActive: time.Now(),
		}
		hub.ConnectAgentByJWT(agentClaims, agentConn)

		// 连接用户
		token, _ := sessionMgr.GenerateUserSession(sessionID, deviceID, "user-001", nil, 5*time.Minute)
		claims, _ := sessionMgr.ValidateSession(token)

		mockUserConn := newMockWebSocketConn()
		userConn := &UserConnection{
			ID:         "user-conn-1",
			UserID:     "user-001",
			Conn:       mockUserConn,
			Send:       make(chan []byte, 10),
			LastActive: time.Now(),
		}

		hub.ConnectUserByJWT(claims, userConn)
		hub.DisconnectUser(sessionID)
	}

	stats = hub.GetStats()
	assert.Equal(t, 3, stats["active_sessions"])
	// total_sessions includes both user and agent connections
	assert.Greater(t, stats["total_sessions"].(int64), int64(0))
}

// TestHub_ConcurrentConnections 测试并发连接
func TestHub_ConcurrentConnections(t *testing.T) {
	hub := NewHub(zap.NewNop(), nil)
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	var wg sync.WaitGroup
	numConnections := 10

	for i := 0; i < numConnections; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()

			sessionID := jwt.GenerateSessionID()
			deviceID := "device-001" // 使用相同设备测试并发
			userID := "user-001"

			// 先连接 Agent
			agentToken, _ := sessionMgr.GenerateAgentSession(sessionID, deviceID, "agent-001", "", 5*time.Minute)
			agentClaims, _ := sessionMgr.ValidateSession(agentToken)

			mockAgentConn := newMockWebSocketConn()
			agentConn := &AgentConnection{
				ID:         "agent-conn-1",
				AgentID:    "agent-001",
				Conn:       mockAgentConn,
				Send:       make(chan []byte, 10),
				LastActive: time.Now(),
			}
			hub.ConnectAgentByJWT(agentClaims, agentConn)

			// 再连接用户
			token, _ := sessionMgr.GenerateUserSession(sessionID, deviceID, userID, nil, 5*time.Minute)
			claims, _ := sessionMgr.ValidateSession(token)

			mockUserConn := newMockWebSocketConn()
			userConn := &UserConnection{
				ID:         "user-conn-1",
				UserID:     userID,
				Conn:       mockUserConn,
				Send:       make(chan []byte, 10),
				LastActive: time.Now(),
			}

			session := hub.ConnectUserByJWT(claims, userConn)
			assert.NotNil(t, session)

			// 等待一小段时间
			time.Sleep(10 * time.Millisecond)

			hub.DisconnectUser(sessionID)
		}(i)
	}

	wg.Wait()

	// 验证有活跃会话
	stats := hub.GetStats()
	assert.Greater(t, stats["active_sessions"], 0, "Should have active sessions")
}

// TestHub_MultipleSessionsPerDevice 测试同一设备多会话
func TestHub_MultipleSessionsPerDevice(t *testing.T) {
	hub := NewHub(zap.NewNop(), nil)
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	deviceID := "device-shared"

	// 第一个会话
	sessionID1 := jwt.GenerateSessionID()
	token1, _ := sessionMgr.GenerateUserSession(sessionID1, deviceID, "user-001", nil, 5*time.Minute)
	claims1, _ := sessionMgr.ValidateSession(token1)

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

	// 第二个会话（同一设备，不同 session ID）
	sessionID2 := jwt.GenerateSessionID()
	token2, _ := sessionMgr.GenerateUserSession(sessionID2, deviceID, "user-002", nil, 5*time.Minute)
	claims2, _ := sessionMgr.ValidateSession(token2)

	mockConn2 := newMockWebSocketConn()
	userConn2 := &UserConnection{
		ID:         "user-conn-2",
		UserID:     "user-002",
		Conn:       mockConn2,
		Send:       make(chan []byte, 10),
		LastActive: time.Now(),
	}

	session2 := hub.ConnectUserByJWT(claims2, userConn2)
	assert.Nil(t, session2, "Should not connect to occupied device")
}

// TestHub_MessageOrdering 测试消息顺序
func TestHub_MessageOrdering(t *testing.T) {
	hub := NewHub(zap.NewNop(), nil)
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	sessionID := jwt.GenerateSessionID()
	deviceID := "device-001"

	userToken, _ := sessionMgr.GenerateUserSession(sessionID, deviceID, "user-001", nil, 5*time.Minute)
	userClaims, _ := sessionMgr.ValidateSession(userToken)

	agentToken, _ := sessionMgr.GenerateAgentSession(sessionID, deviceID, "agent-001", "", 5*time.Minute)
	agentClaims, _ := sessionMgr.ValidateSession(agentToken)

	mockUserConn := newMockWebSocketConn()
	userConn := &UserConnection{
		ID:         "user-conn-1",
		UserID:     "user-001",
		Conn:       mockUserConn,
		Send:       make(chan []byte, 100),
		LastActive: time.Now(),
	}
	hub.ConnectUserByJWT(userClaims, userConn)

	mockAgentConn := newMockWebSocketConn()
	agentConn := &AgentConnection{
		ID:         "agent-conn-1",
		AgentID:    "agent-001",
		Conn:       mockAgentConn,
		Send:       make(chan []byte, 100),
		LastActive: time.Now(),
	}
	hub.ConnectAgentByJWT(agentClaims, agentConn)

	// 发送多条消息
	numMessages := 10
	for i := 0; i < numMessages; i++ {
		msg := []byte{byte(i)}
		hub.RouteToUser(sessionID, msg)
	}

	// 验证消息顺序
	received := make([]byte, 0, numMessages)
	for i := 0; i < numMessages; i++ {
		select {
		case msg := <-userConn.Send:
			received = append(received, msg...)
		case <-time.After(100 * time.Millisecond):
			t.Fatalf("Timeout waiting for message %d", i)
		}
	}

	// 验证顺序
	for i := 0; i < numMessages; i++ {
		assert.Equal(t, byte(i), received[i], "Message order should be preserved")
	}
}

// TestHub_SessionExpiration 测试会话过期处理
func TestHub_SessionExpiration(t *testing.T) {
	// 只测试 JWT token 过期，不测试 Hub 连接
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	sessionID := jwt.GenerateSessionID()
	deviceID := "device-001"

	// 创建短过期时间的 token (500ms 足够短用于测试，但足够长以避免 CI 环境下的时序问题)
	token, _ := sessionMgr.GenerateUserSession(sessionID, deviceID, "user-001", nil, 500*time.Millisecond)

	// 立即验证应该成功
	claims, err := sessionMgr.ValidateSession(token)
	require.NoError(t, err, "Token should be valid immediately after creation")
	assert.Equal(t, sessionID, claims.SessionID)

	// 等待过期
	time.Sleep(600 * time.Millisecond)

	// 尝试验证过期的 token（应该失败）
	_, err = sessionMgr.ValidateSession(token)
	assert.Error(t, err, "Expired token should be invalid")
}

// TestHub_BufferOverflow 测试缓冲区溢出处理
// 平滑追帧语义：缓冲满时只丢最旧帧、保留最新 1 帧（cap=2 时 keep=cap-1），
// 路由恒成功，dropped 计数累计，被保留的是最新的帧
func TestHub_BufferOverflow(t *testing.T) {
	hub := NewHub(zap.NewNop(), nil)
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	sessionID := jwt.GenerateSessionID()
	deviceID := "device-001"

	userToken, _ := sessionMgr.GenerateUserSession(sessionID, deviceID, "user-001", nil, 5*time.Minute)
	userClaims, _ := sessionMgr.ValidateSession(userToken)

	agentToken, _ := sessionMgr.GenerateAgentSession(sessionID, deviceID, "agent-001", "", 5*time.Minute)
	agentClaims, _ := sessionMgr.ValidateSession(agentToken)

	// 创建小缓冲区的连接
	mockUserConn := newMockWebSocketConn()
	userConn := &UserConnection{
		ID:         "user-conn-1",
		UserID:     "user-001",
		Conn:       mockUserConn,
		Send:       make(chan []byte, 2), // 小缓冲区
		LastActive: time.Now(),
	}
	hub.ConnectUserByJWT(userClaims, userConn)

	mockAgentConn := newMockWebSocketConn()
	agentConn := &AgentConnection{
		ID:         "agent-conn-1",
		AgentID:    "agent-001",
		Conn:       mockAgentConn,
		Send:       make(chan []byte, 2),
		LastActive: time.Now(),
	}
	hub.ConnectAgentByJWT(agentClaims, agentConn)

	// 发送超过缓冲区大小的消息
	successCount := 0
	for i := 0; i < 10; i++ {
		if hub.RouteToUser(sessionID, []byte{byte(i)}) {
			successCount++
		}
	}

	// 平滑追帧下路由恒成功（旧帧被丢弃让位）
	assert.Equal(t, 10, successCount, "All routes should succeed with smooth catch-up")

	// 每次 compact 丢 1 帧：前 2 次填满，后 8 次各 compact 一次
	stats := hub.GetStats()
	assert.Equal(t, int64(8), stats["dropped"], "Should have dropped 8 stale frames")

	// 通道里留的是最新的两帧
	assert.Equal(t, 2, len(userConn.Send))
	first := <-userConn.Send
	second := <-userConn.Send
	assert.Equal(t, []byte{8}, first, "Should keep latest frames in order")
	assert.Equal(t, []byte{9}, second, "Newest frame should be last")
}

// TestHub_GetAgentSession 测试获取 Agent 会话
func TestHub_GetAgentSession(t *testing.T) {
	hub := NewHub(zap.NewNop(), nil)
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	sessionID := jwt.GenerateSessionID()
	deviceID := "device-001"
	agentID := "agent-001"

	token, _ := sessionMgr.GenerateAgentSession(sessionID, deviceID, agentID, "", 5*time.Minute)
	claims, _ := sessionMgr.ValidateSession(token)

	mockConn := newMockWebSocketConn()
	agentConn := &AgentConnection{
		ID:         "agent-conn-1",
		AgentID:    agentID,
		Conn:       mockConn,
		Send:       make(chan []byte, 10),
		LastActive: time.Now(),
	}

	hub.ConnectAgentByJWT(claims, agentConn)

	// 查找 Agent 会话
	session, ok := hub.GetAgentSession(agentID)
	assert.True(t, ok)
	assert.Equal(t, sessionID, session.ID)
	assert.Equal(t, agentID, session.AgentID)
}

// TestHub_FullSessionLifeCycle 测试完整会话生命周期
func TestHub_FullSessionLifeCycle(t *testing.T) {
	hub := NewHub(zap.NewNop(), nil)
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	sessionID := jwt.GenerateSessionID()
	deviceID := "device-001"
	userID := "user-001"
	agentID := "agent-001"

	// 1. 生成 tokens
	userToken, _ := sessionMgr.GenerateUserSession(sessionID, deviceID, userID, nil, 5*time.Minute)
	userClaims, _ := sessionMgr.ValidateSession(userToken)

	agentToken, _ := sessionMgr.GenerateAgentSession(sessionID, deviceID, agentID, "", 5*time.Minute)
	agentClaims, _ := sessionMgr.ValidateSession(agentToken)

	// 2. Agent 先连接
	mockAgentConn := newMockWebSocketConn()
	agentConn := &AgentConnection{
		ID:         "agent-conn-1",
		AgentID:    agentID,
		Conn:       mockAgentConn,
		Send:       make(chan []byte, 100),
		LastActive: time.Now(),
	}
	session := hub.ConnectAgentByJWT(agentClaims, agentConn)
	assert.NotNil(t, session)
	assert.Nil(t, session.UserConn)
	assert.NotNil(t, session.AgentConn)

	// 3. 用户连接
	mockUserConn := newMockWebSocketConn()
	userConn := &UserConnection{
		ID:         "user-conn-1",
		UserID:     userID,
		Conn:       mockUserConn,
		Send:       make(chan []byte, 100),
		LastActive: time.Now(),
	}
	session = hub.ConnectUserByJWT(userClaims, userConn)
	assert.NotNil(t, session)
	assert.NotNil(t, session.UserConn)
	assert.NotNil(t, session.AgentConn)

	// 4. 消息双向传输
	// 用户 -> Agent
	userMessage := []byte(`{"type":"touch","x":100,"y":200}`)
	assert.True(t, hub.RouteToAgent(sessionID, userMessage))
	select {
	case msg := <-agentConn.Send:
		assert.Equal(t, userMessage, msg)
	case <-time.After(time.Second):
		t.Fatal("Agent did not receive user message")
	}

	// Agent -> 用户
	videoFrame := []byte("video-data")
	assert.True(t, hub.RouteToUser(sessionID, videoFrame))
	select {
	case msg := <-userConn.Send:
		assert.Equal(t, videoFrame, msg)
	case <-time.After(time.Second):
		t.Fatal("User did not receive agent message")
	}

	// 5. 用户断开
	hub.DisconnectUser(sessionID)
	session, _ = hub.GetSession(sessionID)
	assert.False(t, session.UserConnected)
	assert.Nil(t, session.UserConn)

	// 6. Agent 断开
	hub.DisconnectAgent(sessionID)
	_, ok := hub.GetSession(sessionID)
	assert.False(t, ok, "Session should be cleaned up after both disconnect")

	// 7. 验证设备会话映射已清理
	_, ok = hub.GetDeviceSession(deviceID)
	assert.False(t, ok)
}

// BenchmarkHub_RouteToUser 基准测试：用户路由性能
func BenchmarkHub_RouteToUser(b *testing.B) {
	hub := NewHub(zap.NewNop(), nil)
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	sessionID := jwt.GenerateSessionID()
	deviceID := "device-001"

	userToken, _ := sessionMgr.GenerateUserSession(sessionID, deviceID, "user-001", nil, 5*time.Minute)
	userClaims, _ := sessionMgr.ValidateSession(userToken)

	mockUserConn := newMockWebSocketConn()
	userConn := &UserConnection{
		ID:         "user-conn-1",
		UserID:     "user-001",
		Conn:       mockUserConn,
		Send:       make(chan []byte, 1000),
		LastActive: time.Now(),
	}
	hub.ConnectUserByJWT(userClaims, userConn)

	testData := make([]byte, 1024)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		hub.RouteToUser(sessionID, testData)
	}
}

// BenchmarkHub_RouteToAgent 基准测试：Agent 路由性能
func BenchmarkHub_RouteToAgent(b *testing.B) {
	hub := NewHub(zap.NewNop(), nil)
	sessionMgr := jwt.NewSessionManager("test-secret", "cloudphone-test", 5*time.Minute)

	sessionID := jwt.GenerateSessionID()
	deviceID := "device-001"

	agentToken, _ := sessionMgr.GenerateAgentSession(sessionID, deviceID, "agent-001", "", 5*time.Minute)
	agentClaims, _ := sessionMgr.ValidateSession(agentToken)

	mockAgentConn := newMockWebSocketConn()
	agentConn := &AgentConnection{
		ID:         "agent-conn-1",
		AgentID:    "agent-001",
		Conn:       mockAgentConn,
		Send:       make(chan []byte, 1000),
		LastActive: time.Now(),
	}
	hub.ConnectAgentByJWT(agentClaims, agentConn)

	testData := make([]byte, 1024)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		hub.RouteToAgent(sessionID, testData)
	}
}

// TestBuildStreamEvent 测试流生命周期事件形状（计费链路的输入契约）
func TestBuildStreamEvent(t *testing.T) {
	session := &Session{
		ID:        "sess-001",
		DeviceID:  "device-001",
		UserID:    "64f000000000000000000001",
		AgentID:   "agent-001",
		CreatedAt: time.Now(),
	}

	started := buildStreamEvent("started", session, nil)
	assert.Equal(t, "stream.started", started["event_type"])
	assert.Equal(t, "sess-001", started["aggregate_id"])
	assert.Equal(t, "session", started["aggregate_type"])
	payload := started["payload"].(map[string]interface{})
	assert.Equal(t, "device-001", payload["device_id"])
	assert.Equal(t, "64f000000000000000000001", payload["user_id"])
	assert.Equal(t, "agent-001", payload["agent_id"])

	stopped := buildStreamEvent("stopped", session, map[string]interface{}{"duration": 125})
	assert.Equal(t, "stream.stopped", stopped["event_type"])
	assert.Equal(t, 125, stopped["payload"].(map[string]interface{})["duration"])

	// 两次构造 event_id 不同（幂等靠消费端 event_id 去重）
	assert.NotEqual(t, started["event_id"], stopped["event_id"])
}
