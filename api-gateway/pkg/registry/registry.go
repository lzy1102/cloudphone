// Package registry 服务注册与发现
// 基于 NATS 实现轻量级服务发现
package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/cloudphone/api-gateway/pkg/loadbalancer"
	"github.com/nats-io/nats.go"
	"go.uber.org/zap"
)

// ServiceInstance 服务实例
type ServiceInstance struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Address  string            `json:"address"`
	Metadata map[string]string `json:"metadata,omitempty"`
}

// ToLBInstance 转换为负载均衡器实例
func (s *ServiceInstance) ToLBInstance() *loadbalancer.Instance {
	return &loadbalancer.Instance{
		ID:      s.ID,
		Name:    s.Name,
		Address: s.Address,
	}
}

// Registry 服务注册中心
type Registry struct {
	nc        *nats.Conn
	log       *zap.Logger
	mu        sync.RWMutex
	local     map[string]*ServiceInstance // 本地缓存
	sub       *nats.Subscription
	self      *ServiceInstance // 自身注册信息，用于重连后重新注册
}

// NewRegistry 创建注册中心
func NewRegistry(natsURL string, log *zap.Logger) *Registry {
	r := &Registry{
		log:   log,
		local: make(map[string]*ServiceInstance),
	}

	nc, err := nats.Connect(natsURL,
		nats.ReconnectWait(2*time.Second),
		nats.MaxReconnects(-1),
		nats.ReconnectHandler(func(_ *nats.Conn) {
			r.log.Info("NATS reconnected, re-registering services")
			r.subscribe()
			if r.self != nil {
				if err := r.Register(context.Background(), r.self); err != nil {
					r.log.Error("Failed to re-register service after reconnect", zap.Error(err))
				} else {
					r.log.Info("Service re-registered after NATS reconnect",
						zap.String("id", r.self.ID),
						zap.String("name", r.self.Name),
					)
				}
			}
		}),
		nats.DisconnectErrHandler(func(_ *nats.Conn, err error) {
			if err != nil {
				log.Warn("NATS disconnected", zap.Error(err))
			}
		}),
	)
	if err != nil {
		log.Warn("Failed to connect to NATS, using local registry only", zap.Error(err))
		return r
	}

	r.nc = nc
	r.subscribe()

	return r
}

// subscribe 订阅服务发现消息
func (r *Registry) subscribe() {
	if r.nc == nil {
		return
	}

	// 订阅服务注册消息
	r.nc.Subscribe("service.register", func(msg *nats.Msg) {
		var instance ServiceInstance
		if err := json.Unmarshal(msg.Data, &instance); err != nil {
			return
		}
		r.mu.Lock()
		r.local[instance.ID] = &instance
		r.mu.Unlock()
		r.log.Debug("Service registered",
			zap.String("id", instance.ID),
			zap.String("name", instance.Name),
		)
	})

	// 订阅服务注销消息
	r.nc.Subscribe("service.deregister", func(msg *nats.Msg) {
		id := string(msg.Data)
		r.mu.Lock()
		delete(r.local, id)
		r.mu.Unlock()
		r.log.Debug("Service deregistered", zap.String("id", id))
	})

	// 订阅服务发现请求
	r.nc.Subscribe("service.discover", func(msg *nats.Msg) {
		serviceName := string(msg.Data)
		instances := r.getInstancesByName(serviceName)
		data, _ := json.Marshal(instances)
		r.nc.Publish(msg.Reply, data)
	})

	// 订阅心跳
	r.nc.Subscribe("service.heartbeat", func(msg *nats.Msg) {
		var heartbeat struct {
			ID        string `json:"id"`
			Timestamp int64  `json:"timestamp"`
		}
		if err := json.Unmarshal(msg.Data, &heartbeat); err != nil {
			return
		}
		r.mu.Lock()
		if instance, ok := r.local[heartbeat.ID]; ok {
			// 更新心跳时间（存储在 metadata 中）
			if instance.Metadata == nil {
				instance.Metadata = make(map[string]string)
			}
			instance.Metadata["last_heartbeat"] = fmt.Sprintf("%d", heartbeat.Timestamp)
		}
		r.mu.Unlock()
	})
}

// Register 注册服务
func (r *Registry) Register(ctx context.Context, instance *ServiceInstance) error {
	r.mu.Lock()
	r.local[instance.ID] = instance
	r.self = instance
	r.mu.Unlock()

	if r.nc != nil {
		data, err := json.Marshal(instance)
		if err != nil {
			return err
		}
		return r.nc.Publish("service.register", data)
	}

	return nil
}

// Deregister 注销服务
func (r *Registry) Deregister(ctx context.Context, id string) error {
	r.mu.Lock()
	delete(r.local, id)
	r.mu.Unlock()

	if r.nc != nil {
		return r.nc.Publish("service.deregister", []byte(id))
	}

	return nil
}

// GetConn 获取 NATS 连接
func (r *Registry) GetConn() *nats.Conn {
	return r.nc
}

// Discover 发现服务
func (r *Registry) Discover(ctx context.Context, serviceName string) ([]*ServiceInstance, error) {
	// 先从本地缓存查找
	instances := r.getInstancesByName(serviceName)
	if len(instances) > 0 {
		return instances, nil
	}

	// 如果连接了 NATS，发送发现请求
	if r.nc != nil {
		msg, err := r.nc.Request("service.discover", []byte(serviceName), 2*time.Second)
		if err == nil {
			var discovered []*ServiceInstance
			if err := json.Unmarshal(msg.Data, &discovered); err == nil {
				// 更新本地缓存
				r.mu.Lock()
				for _, inst := range discovered {
					r.local[inst.ID] = inst
				}
				r.mu.Unlock()
				return discovered, nil
			}
		}
	}

	return nil, fmt.Errorf("no instances found for service: %s", serviceName)
}

// getInstancesByName 根据服务名获取实例
func (r *Registry) getInstancesByName(name string) []*ServiceInstance {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var instances []*ServiceInstance
	for _, inst := range r.local {
		if inst.Name == name {
			instances = append(instances, inst)
		}
	}
	return instances
}

// SendHeartbeat 发送心跳
func (r *Registry) SendHeartbeat(id string) error {
	if r.nc == nil {
		return nil
	}

	heartbeat := struct {
		ID        string `json:"id"`
		Timestamp int64  `json:"timestamp"`
	}{
		ID:        id,
		Timestamp: time.Now().Unix(),
	}

	data, err := json.Marshal(heartbeat)
	if err != nil {
		return err
	}

	return r.nc.Publish("service.heartbeat", data)
}

// Close 关闭连接
func (r *Registry) Close() {
	if r.nc != nil {
		r.nc.Close()
	}
}

// DiscoverLB 发现服务（返回负载均衡器实例格式）
// 实现 loadbalancer.Discoverer 接口
func (r *Registry) DiscoverLB(ctx context.Context, serviceName string) ([]*loadbalancer.Instance, error) {
	instances, err := r.Discover(ctx, serviceName)
	if err != nil {
		return nil, err
	}

	result := make([]*loadbalancer.Instance, len(instances))
	for i, inst := range instances {
		result[i] = inst.ToLBInstance()
	}
	return result, nil
}
