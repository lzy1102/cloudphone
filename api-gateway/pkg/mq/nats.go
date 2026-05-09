// Package mq 消息队列
package mq

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/cloudphone/api-gateway/internal/config"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

// NATSClient NATS 客户端
type NATSClient struct {
	nc       *nats.Conn
	js       jetstream.JetStream
	config   *config.NATSConfig
	onReconnect func()
}

// NewNATSClient 创建 NATS 客户端
func NewNATSClient(cfg *config.NATSConfig, opts ...NATSClientOption) (*NATSClient, error) {
	client := &NATSClient{
		config: cfg,
	}

	nc, err := nats.Connect(cfg.URL,
		nats.ReconnectWait(2*time.Second),
		nats.MaxReconnects(-1),
		nats.Timeout(5*time.Second),
		nats.ReconnectHandler(func(_ *nats.Conn) {
			if client.onReconnect != nil {
				client.onReconnect()
			}
		}),
		nats.DisconnectErrHandler(func(_ *nats.Conn, err error) {
			if err != nil {
				fmt.Printf("NATS disconnected: %v\n", err)
			}
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to NATS: %w", err)
	}

	js, err := jetstream.New(nc)
	if err != nil {
		nc.Close()
		return nil, fmt.Errorf("failed to create JetStream: %w", err)
	}

	client.nc = nc
	client.js = js

	for _, opt := range opts {
		opt(client)
	}

	return client, nil
}

// NATSClientOption 客户端选项
type NATSClientOption func(*NATSClient)

// WithReconnectHandler 设置重连回调
func WithReconnectHandler(fn func()) NATSClientOption {
	return func(c *NATSClient) {
		c.onReconnect = fn
	}
}

// Close 关闭连接
func (c *NATSClient) Close() {
	if c.nc != nil {
		c.nc.Close()
	}
}

// Publish 发布消息 (JetStream)
func (c *NATSClient) Publish(ctx context.Context, subject string, data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to marshal message: %w", err)
	}

	_, err = c.js.Publish(ctx, subject, jsonData)
	return err
}

// PublishSimple 发布消息 (普通发布，不使用 JetStream)
func (c *NATSClient) PublishSimple(subject string, data interface{}) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to marshal message: %w", err)
	}

	return c.nc.Publish(subject, jsonData)
}

// PublishWithReply 发布消息并等待回复
func (c *NATSClient) PublishWithReply(ctx context.Context, subject string, data interface{}, timeout time.Duration) ([]byte, error) {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal message: %w", err)
	}

	msg, err := c.nc.RequestWithContext(ctx, subject, jsonData)
	if err != nil {
		return nil, err
	}

	return msg.Data, nil
}

// Subscribe 订阅消息
func (c *NATSClient) Subscribe(subject string, handler func(data []byte) error) (*nats.Subscription, error) {
	return c.nc.Subscribe(subject, func(msg *nats.Msg) {
		if err := handler(msg.Data); err != nil {
			// 处理错误
			fmt.Printf("Error handling message: %v\n", err)
		}
	})
}

// SubscribeQueue 队列订阅
func (c *NATSClient) SubscribeQueue(subject, queue string, handler func(data []byte) error) (*nats.Subscription, error) {
	return c.nc.QueueSubscribe(subject, queue, func(msg *nats.Msg) {
		if err := handler(msg.Data); err != nil {
			fmt.Printf("Error handling message: %v\n", err)
		}
	})
}

// CreateStream 创建流
func (c *NATSClient) CreateStream(ctx context.Context, name string, subjects []string) (jetstream.Stream, error) {
	return c.js.CreateStream(ctx, jetstream.StreamConfig{
		Name:      name,
		Subjects:  subjects,
		Storage:   jetstream.FileStorage,
		Retention: jetstream.LimitsPolicy,
		MaxAge:    7 * 24 * time.Hour, // 保留7天
	})
}

// CreateOrUpdateStream 创建或更新流
func (c *NATSClient) CreateOrUpdateStream(ctx context.Context, name string, subjects []string) (jetstream.Stream, error) {
	return c.js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:      name,
		Subjects:  subjects,
		Storage:   jetstream.FileStorage,
		Retention: jetstream.LimitsPolicy,
		MaxAge:    7 * 24 * time.Hour,
	})
}

// GetStream 获取流
func (c *NATSClient) GetStream(ctx context.Context, name string) (jetstream.Stream, error) {
	return c.js.Stream(ctx, name)
}

// CreateConsumer 创建消费者
func (c *NATSClient) CreateConsumer(ctx context.Context, streamName string, cfg jetstream.ConsumerConfig) (jetstream.Consumer, error) {
	stream, err := c.GetStream(ctx, streamName)
	if err != nil {
		return nil, err
	}
	return stream.CreateOrUpdateConsumer(ctx, cfg)
}

// Consume 消费消息
func (c *NATSClient) Consume(ctx context.Context, consumer jetstream.Consumer, handler func(msg jetstream.Msg) error) (jetstream.ConsumeContext, error) {
	return consumer.Consume(func(msg jetstream.Msg) {
		if err := handler(msg); err != nil {
			fmt.Printf("Error consuming message: %v\n", err)
			msg.Nak()
		} else {
			msg.Ack()
		}
	})
}

// GetConnection 获取原始连接
func (c *NATSClient) GetConnection() *nats.Conn {
	return c.nc
}

// GetJetStream 获取 JetStream
func (c *NATSClient) GetJetStream() jetstream.JetStream {
	return c.js
}
