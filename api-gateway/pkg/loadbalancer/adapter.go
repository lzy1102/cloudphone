// Package loadbalancer 负载均衡适配器
package loadbalancer

import (
	"context"
)

// RegistryAdapter 注册中心适配器
// 将 Registry 转换为 Discoverer 接口
type RegistryAdapter struct {
	discoverFunc func(ctx context.Context, serviceName string) ([]*Instance, error)
}

// NewRegistryAdapter 创建注册中心适配器
func NewRegistryAdapter(fn func(ctx context.Context, serviceName string) ([]*Instance, error)) *RegistryAdapter {
	return &RegistryAdapter{discoverFunc: fn}
}

// Discover 实现 Discoverer 接口
func (a *RegistryAdapter) Discover(ctx context.Context, serviceName string) ([]*Instance, error) {
	return a.discoverFunc(ctx, serviceName)
}
