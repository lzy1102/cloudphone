// Package loadbalancer 负载均衡
package loadbalancer

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// Instance 实例信息
type Instance struct {
	ID      string
	Name    string
	Address string
}

// Strategy 负载均衡策略
type Strategy string

const (
	// RoundRobin 轮询
	RoundRobin Strategy = "round_robin"
	// LeastConnections 最少连接数
	LeastConnections Strategy = "least_connections"
)

// Discoverer 服务发现接口
type Discoverer interface {
	Discover(ctx context.Context, serviceName string) ([]*Instance, error)
}

// RoundRobinLoadBalancer 轮询负载均衡器
type RoundRobinLoadBalancer struct {
	counter uint64
}

// NewRoundRobinLoadBalancer 创建轮询负载均衡器
func NewRoundRobinLoadBalancer() *RoundRobinLoadBalancer {
	return &RoundRobinLoadBalancer{}
}

// Select 选择实例
func (lb *RoundRobinLoadBalancer) Select(instances []*Instance) *Instance {
	if len(instances) == 0 {
		return nil
	}

	idx := atomic.AddUint64(&lb.counter, 1) - 1
	return instances[idx%uint64(len(instances))]
}

// LeastConnectionsLoadBalancer 最少连接数负载均衡器
type LeastConnectionsLoadBalancer struct {
	connections sync.Map // instance_id -> *int64
}

// NewLeastConnectionsLoadBalancer 创建最少连接数负载均衡器
func NewLeastConnectionsLoadBalancer() *LeastConnectionsLoadBalancer {
	return &LeastConnectionsLoadBalancer{}
}

// Select 选择实例
func (lb *LeastConnectionsLoadBalancer) Select(instances []*Instance) *Instance {
	if len(instances) == 0 {
		return nil
	}

	var selected *Instance
	minConns := int64(^uint64(0) >> 1) // Max int64

	for _, inst := range instances {
		conns := lb.getConnections(inst.ID)
		if conns < minConns {
			minConns = conns
			selected = inst
		}
	}

	return selected
}

// getConnections 获取连接数
func (lb *LeastConnectionsLoadBalancer) getConnections(instanceID string) int64 {
	if v, ok := lb.connections.Load(instanceID); ok {
		return atomic.LoadInt64(v.(*int64))
	}
	return 0
}

// Increment 增加连接数
func (lb *LeastConnectionsLoadBalancer) Increment(instanceID string) {
	if v, ok := lb.connections.Load(instanceID); ok {
		atomic.AddInt64(v.(*int64), 1)
	} else {
		conns := int64(1)
		lb.connections.Store(instanceID, &conns)
	}
}

// Decrement 减少连接数
func (lb *LeastConnectionsLoadBalancer) Decrement(instanceID string) {
	if v, ok := lb.connections.Load(instanceID); ok {
		atomic.AddInt64(v.(*int64), -1)
	}
}

// StreamLoadBalancer 流服务器负载均衡器
type StreamLoadBalancer struct {
	discoverer Discoverer
	strategy   Strategy
	roundRobin *RoundRobinLoadBalancer
	lc         *LeastConnectionsLoadBalancer
	mu         sync.RWMutex
	cache      []*Instance
}

// NewStreamLoadBalancer 创建流服务器负载均衡器
func NewStreamLoadBalancer(discoverer Discoverer, strategy Strategy) *StreamLoadBalancer {
	lb := &StreamLoadBalancer{
		discoverer: discoverer,
		strategy:   strategy,
		roundRobin: NewRoundRobinLoadBalancer(),
		lc:         NewLeastConnectionsLoadBalancer(),
	}

	// 启动后台刷新
	go lb.refreshLoop()

	return lb
}

// refreshLoop 定期刷新实例列表
func (lb *StreamLoadBalancer) refreshLoop() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		lb.refresh()
	}
}

// refresh 刷新实例列表
func (lb *StreamLoadBalancer) refresh() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	instances, err := lb.discoverer.Discover(ctx, "stream-server")
	if err != nil {
		return
	}

	lb.mu.Lock()
	lb.cache = instances
	lb.mu.Unlock()
}

// Select 选择一个流服务器
func (lb *StreamLoadBalancer) Select() *Instance {
	lb.mu.RLock()
	instances := lb.cache
	lb.mu.RUnlock()

	if len(instances) == 0 {
		// 尝试刷新
		lb.refresh()
		lb.mu.RLock()
		instances = lb.cache
		lb.mu.RUnlock()
	}

	if len(instances) == 0 {
		return nil
	}

	switch lb.strategy {
	case LeastConnections:
		return lb.lc.Select(instances)
	default:
		return lb.roundRobin.Select(instances)
	}
}

// GetAll 获取所有实例
func (lb *StreamLoadBalancer) GetAll() []*Instance {
	lb.mu.RLock()
	defer lb.mu.RUnlock()

	// 返回副本
	result := make([]*Instance, len(lb.cache))
	copy(result, lb.cache)
	return result
}

// IncrementConnections 增加连接数
func (lb *StreamLoadBalancer) IncrementConnections(instanceID string) {
	lb.lc.Increment(instanceID)
}

// DecrementConnections 减少连接数
func (lb *StreamLoadBalancer) DecrementConnections(instanceID string) {
	lb.lc.Decrement(instanceID)
}
