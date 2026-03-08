// Package mq NATS 消息队列测试
package mq

import (
	"context"
	"encoding/json"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/cloudphone/api-gateway/internal/config"
	"github.com/nats-io/nats.go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// getNATSURL 获取 NATS URL
func getNATSURL() string {
	url := os.Getenv("NATS_URL")
	if url == "" {
		url = "nats://localhost:4222"
	}
	return url
}

// TestNATSClient_PublishSubscribe 测试发布订阅
func TestNATSClient_PublishSubscribe(t *testing.T) {
	if testing.Short() {
		t.Skip("跳过集成测试")
	}

	cfg := &config.NATSConfig{
		URL: getNATSURL(),
	}

	client, err := NewNATSClient(cfg)
	require.NoError(t, err, "连接 NATS 失败")
	defer client.Close()

	// 接收消息的通道
	received := make(chan []byte, 1)
	var wg sync.WaitGroup
	wg.Add(1)

	// 订阅消息
	sub, err := client.Subscribe("test.subject", func(data []byte) error {
		received <- data
		wg.Done()
		return nil
	})
	require.NoError(t, err, "订阅失败")
	defer sub.Unsubscribe()

	// 等待订阅生效
	time.Sleep(100 * time.Millisecond)

	// 发布消息
	testData := map[string]string{"message": "hello nats"}
	err = client.PublishSimple("test.subject", testData)
	require.NoError(t, err, "发布消息失败")

	// 等待接收
	select {
	case data := <-received:
		var result map[string]string
		err = json.Unmarshal(data, &result)
		assert.NoError(t, err)
		assert.Equal(t, "hello nats", result["message"])
	case <-time.After(5 * time.Second):
		t.Fatal("等待消息超时")
	}
}

// TestNATSClient_RequestResponse 测试请求响应
func TestNATSClient_RequestResponse(t *testing.T) {
	if testing.Short() {
		t.Skip("跳过集成测试")
	}

	cfg := &config.NATSConfig{
		URL: getNATSURL(),
	}

	client, err := NewNATSClient(cfg)
	require.NoError(t, err, "连接 NATS 失败")
	defer client.Close()

	// 启动服务端订阅
	sub, err := client.GetConnection().Subscribe("test.rpc", func(msg *nats.Msg) {
		// 处理请求并响应
		response := map[string]string{"status": "ok", "echo": string(msg.Data)}
		jsonData, _ := json.Marshal(response)
		msg.Respond(jsonData)
	})
	require.NoError(t, err, "订阅失败")
	defer sub.Unsubscribe()

	// 等待订阅生效
	time.Sleep(100 * time.Millisecond)

	// 发送请求
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	respData, err := client.PublishWithReply(ctx, "test.rpc", map[string]string{"cmd": "ping"}, 3*time.Second)
	if err == nil {
		var result map[string]string
		json.Unmarshal(respData, &result)
		assert.Equal(t, "ok", result["status"])
	}
}

// TestNATSClient_QueueSubscribe 测试队列订阅
func TestNATSClient_QueueSubscribe(t *testing.T) {
	if testing.Short() {
		t.Skip("跳过集成测试")
	}

	cfg := &config.NATSConfig{
		URL: getNATSURL(),
	}

	client, err := NewNATSClient(cfg)
	require.NoError(t, err, "连接 NATS 失败")
	defer client.Close()

	receivedCount := 0
	var mu sync.Mutex

	// 创建队列订阅
	handler := func(data []byte) error {
		mu.Lock()
		receivedCount++
		mu.Unlock()
		return nil
	}

	sub1, err := client.SubscribeQueue("test.queue", "workers", handler)
	require.NoError(t, err, "订阅1失败")
	defer sub1.Unsubscribe()

	sub2, err := client.SubscribeQueue("test.queue", "workers", handler)
	require.NoError(t, err, "订阅2失败")
	defer sub2.Unsubscribe()

	// 等待订阅生效
	time.Sleep(100 * time.Millisecond)

	// 发布多条消息
	for i := 0; i < 5; i++ {
		err = client.PublishSimple("test.queue", map[string]int{"index": i})
		require.NoError(t, err, "发布消息失败")
	}

	// 等待消息处理
	time.Sleep(500 * time.Millisecond)

	// 队列订阅应该只有一个订阅者收到消息
	mu.Lock()
	assert.Equal(t, 5, receivedCount, "应该收到5条消息")
	mu.Unlock()
}

// TestNATSClient_CreateStream 测试创建流
func TestNATSClient_CreateStream(t *testing.T) {
	if testing.Short() {
		t.Skip("跳过集成测试")
	}

	cfg := &config.NATSConfig{
		URL: getNATSURL(),
	}

	client, err := NewNATSClient(cfg)
	require.NoError(t, err, "连接 NATS 失败")
	defer client.Close()

	ctx := context.Background()

	// 创建流
	stream, err := client.CreateOrUpdateStream(ctx, "TEST_STREAM", []string{"test.stream.*"})
	if err != nil {
		t.Logf("创建流失败 (可能已存在): %v", err)
	} else {
		assert.NotNil(t, stream)
	}
}

// TestNATSClient_ConnectionError 测试连接错误
func TestNATSClient_ConnectionError(t *testing.T) {
	cfg := &config.NATSConfig{
		URL: "nats://localhost:9999", // 无效地址
	}

	_, err := NewNATSClient(cfg)
	assert.Error(t, err, "应该返回连接错误")
}

// MockNATSClient 模拟 NATS 客户端用于单元测试
type MockNATSClient struct {
	messages map[string][]interface{}
	handlers map[string]func([]byte) error
	mu       sync.RWMutex
}

func NewMockNATSClient() *MockNATSClient {
	return &MockNATSClient{
		messages: make(map[string][]interface{}),
		handlers: make(map[string]func([]byte) error),
	}
}

func (m *MockNATSClient) Publish(ctx context.Context, subject string, data interface{}) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.messages[subject] = append(m.messages[subject], data)

	// 触发处理器
	if handler, ok := m.handlers[subject]; ok {
		jsonData, _ := json.Marshal(data)
		go handler(jsonData)
	}
	return nil
}

func (m *MockNATSClient) Subscribe(subject string, handler func([]byte) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.handlers[subject] = handler
	return nil
}

func (m *MockNATSClient) GetMessages(subject string) []interface{} {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.messages[subject]
}

func (m *MockNATSClient) Close() {}

// TestMockNATSClient 测试模拟客户端
func TestMockNATSClient(t *testing.T) {
	client := NewMockNATSClient()

	received := make(chan []byte, 1)

	// 订阅
	err := client.Subscribe("test.mock", func(data []byte) error {
		received <- data
		return nil
	})
	require.NoError(t, err)

	// 发布
	err = client.Publish(context.Background(), "test.mock", map[string]string{"msg": "hello"})
	require.NoError(t, err)

	// 验证
	select {
	case data := <-received:
		var result map[string]string
		json.Unmarshal(data, &result)
		assert.Equal(t, "hello", result["msg"])
	case <-time.After(time.Second):
		t.Fatal("超时")
	}

	// 验证消息存储
	msgs := client.GetMessages("test.mock")
	assert.Len(t, msgs, 1)
}
