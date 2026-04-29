// Package handler HTTP 处理器测试
package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.mongodb.org/mongo-driver/bson/primitive"
)



// MockDeviceService 设备服务模拟
type MockDeviceService struct {
	mock.Mock
}

func (m *MockDeviceService) GetDevice(ctx context.Context, id, userID primitive.ObjectID) (*model.Device, error) {
	args := m.Called(ctx, id, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Device), args.Error(1)
}

// MockStreamClient 流客户端模拟
type MockStreamClient struct {
	mock.Mock
}

func (m *MockStreamClient) GenerateSessionTokens(ctx context.Context, deviceID, userID, agentID string, expiry time.Duration) (*service.SessionTokens, error) {
	args := m.Called(ctx, deviceID, userID, agentID, expiry)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*service.SessionTokens), args.Error(1)
}

func (m *MockStreamClient) ReleaseDeviceLock(ctx context.Context, deviceID, sessionID string) error {
	args := m.Called(ctx, deviceID, sessionID)
	return args.Error(0)
}

func (m *MockStreamClient) RefreshDeviceLock(ctx context.Context, deviceID, sessionID string, ttl time.Duration) error {
	args := m.Called(ctx, deviceID, sessionID, ttl)
	return args.Error(0)
}

// MockAgentStreamClient Agent流命令模拟
type MockAgentStreamClient struct {
	mock.Mock
}

func (m *MockAgentStreamClient) DisconnectStream(ctx context.Context, agentID, deviceID string) error {
	args := m.Called(ctx, agentID, deviceID)
	return args.Error(0)
}

// TestStreamSessionHandler_GetStreamSession 测试获取流会话
func TestStreamSessionHandler_GetStreamSession(t *testing.T) {
	// 准备测试数据
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	agentID := "agent_001"

	// 创建模拟服务
	mockDeviceService := new(MockDeviceService)
	mockStreamClient := new(MockStreamClient)

	// 设置模拟行为
	device := &model.Device{
		ID:       deviceID,
		DeviceID: "device_001",
		Name:     "测试设备",
		UserID:   userID,
		Status:   "running",
		AgentID:  agentID,
	}
	mockDeviceService.On("GetDevice", mock.Anything, deviceID, userID).Return(device, nil)

	tokens := &service.SessionTokens{
		SessionID: "session_001",
		UserToken: "user_token_001",
		UserWSURL: "wss://example.com/ws",
		ExpiresAt: time.Now().Add(30 * time.Minute).Unix(),
	}
	mockStreamClient.On("GenerateSessionTokens", mock.Anything, "device_001", userID.Hex(), agentID, 30*time.Minute).Return(tokens, nil)

	// 创建 Handler
	mockAgentClient := new(MockAgentStreamClient)
	handler := NewStreamSessionHandler(mockDeviceService, mockStreamClient, mockAgentClient)

	// 创建 Gin 上下文
	router := gin.Default()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", userID.Hex())
		c.Next()
	})
	router.GET("/devices/:id/stream-session", handler.GetStreamSession)

	// 创建 HTTP 请求
	req, _ := http.NewRequest("GET", "/devices/"+deviceID.Hex()+"/stream-session", nil)
	w := httptest.NewRecorder()

	// 执行请求
	router.ServeHTTP(w, req)

	// 验证结果
	assert.Equal(t, http.StatusOK, w.Code)

	// 验证模拟调用
	mockDeviceService.AssertExpectations(t)
	mockStreamClient.AssertExpectations(t)
}

// TestStreamSessionHandler_GetStreamSession_DeviceNotRunning 测试设备未运行时获取流会话
func TestStreamSessionHandler_GetStreamSession_DeviceNotRunning(t *testing.T) {
	// 准备测试数据
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()

	// 创建模拟服务
	mockDeviceService := new(MockDeviceService)
	mockStreamClient := new(MockStreamClient)

	// 设置模拟行为
	device := &model.Device{
		ID:       deviceID,
		DeviceID: "device_001",
		Name:     "测试设备",
		UserID:   userID,
		Status:   "stopped", // 设备未运行
		AgentID:  "agent_001",
	}
	mockDeviceService.On("GetDevice", mock.Anything, deviceID, userID).Return(device, nil)

	// 创建 Handler
	mockAgentClient := new(MockAgentStreamClient)
	handler := NewStreamSessionHandler(mockDeviceService, mockStreamClient, mockAgentClient)

	// 创建 Gin 上下文
	router := gin.Default()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", userID.Hex())
		c.Next()
	})
	router.GET("/devices/:id/stream-session", handler.GetStreamSession)

	// 创建 HTTP 请求
	req, _ := http.NewRequest("GET", "/devices/"+deviceID.Hex()+"/stream-session", nil)
	w := httptest.NewRecorder()

	// 执行请求
	router.ServeHTTP(w, req)

	// 验证结果
	assert.Equal(t, http.StatusBadRequest, w.Code)

	// 验证模拟调用
	mockDeviceService.AssertExpectations(t)
	mockStreamClient.AssertExpectations(t)
}

// TestStreamSessionHandler_ReleaseSession 测试释放会话
func TestStreamSessionHandler_ReleaseSession(t *testing.T) {
	// 准备测试数据
	userID := primitive.NewObjectID()
	deviceID := primitive.ObjectID{}
	deviceIDHex := "5f9f1b9b9c9b9a9f9e9d9c9b"
	deviceID, _ = primitive.ObjectIDFromHex(deviceIDHex)
	sessionID := "session_001"

	// 创建模拟服务
	mockDeviceService := new(MockDeviceService)
	mockStreamClient := new(MockStreamClient)

	// 设置模拟行为
	device := &model.Device{
		ID:       deviceID,
		DeviceID: "device_001",
		Name:     "测试设备",
		UserID:   userID,
		Status:   "running",
		AgentID:  "agent_001",
	}
	mockDeviceService.On("GetDevice", mock.Anything, deviceID, userID).Return(device, nil)
	mockStreamClient.On("ReleaseDeviceLock", mock.Anything, "device_001", sessionID).Return(nil)

	// 创建 Handler
	mockAgentClient := new(MockAgentStreamClient)
	mockAgentClient.On("DisconnectStream", mock.Anything, "agent_001", "device_001").Return(nil)
	handler := NewStreamSessionHandler(mockDeviceService, mockStreamClient, mockAgentClient)

	// 创建 Gin 上下文
	router := gin.Default()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", userID.Hex())
		c.Next()
	})
	router.POST("/devices/:id/release-session", handler.ReleaseSession)

	// 创建 HTTP 请求
	reqBody, _ := json.Marshal(map[string]string{"session_id": sessionID})
	req, _ := http.NewRequest("POST", "/devices/"+deviceIDHex+"/release-session", bytes.NewBuffer(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	// 执行请求
	router.ServeHTTP(w, req)

	// 验证结果
	assert.Equal(t, http.StatusOK, w.Code)

	// 验证模拟调用
	mockDeviceService.AssertExpectations(t)
	mockStreamClient.AssertExpectations(t)
}
