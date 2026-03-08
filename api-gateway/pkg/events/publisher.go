// Package events 事件发布器
// 发布事件到 NATS JetStream
package events

import (
	"context"
	"encoding/json"

	"github.com/nats-io/nats.go"
	"go.uber.org/zap"
)

// Publisher 事件发布器
type Publisher struct {
	nc    *nats.Conn
	js    nats.JetStreamContext
	log   *zap.Logger
}

// NewPublisher 创建事件发布器
func NewPublisher(nc *nats.Conn, log *zap.Logger) (*Publisher, error) {
	js, err := nc.JetStream()
	if err != nil {
		return nil, err
	}

	// 确保 EVENTS 流存在
	_, err = js.StreamInfo("EVENTS")
	if err != nil {
		_, err = js.AddStream(&nats.StreamConfig{
			Name:     "EVENTS",
			Subjects: []string{"event.>"},
			Storage:  nats.FileStorage,
			MaxAge:   7 * 24 * 3600 * 1000 * 1000 * 1000, // 7 天 (纳秒)
		})
		if err != nil {
			log.Warn("Failed to create EVENTS stream", zap.Error(err))
		}
	}

	return &Publisher{
		nc:  nc,
		js:  js,
		log: log,
	}, nil
}

// Publish 发布事件
func (p *Publisher) Publish(ctx context.Context, event *Event) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}

	subject := "event." + event.EventType
	_, err = p.js.Publish(subject, data)
	if err != nil {
		p.log.Error("Failed to publish event",
			zap.String("event_id", event.EventID),
			zap.String("event_type", event.EventType),
			zap.Error(err),
		)
		return err
	}

	p.log.Debug("Event published",
		zap.String("event_id", event.EventID),
		zap.String("event_type", event.EventType),
		zap.String("aggregate_id", event.AggregateID),
	)

	return nil
}

// PublishAsync 异步发布事件
func (p *Publisher) PublishAsync(event *Event) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}

	subject := "event." + event.EventType
	_, err = p.js.PublishAsync(subject, data)
	if err != nil {
		p.log.Error("Failed to publish event async",
			zap.String("event_id", event.EventID),
			zap.String("event_type", event.EventType),
			zap.Error(err),
		)
		return err
	}

	return nil
}
