// Package redis Redis 分布式锁实现
package redis

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// 分布式锁错误
var (
	ErrLockNotAcquired = errors.New("lock not acquired")
	ErrLockNotHeld      = errors.New("lock not held by this client")
	ErrLockExpired      = errors.New("lock has expired")
)

// LockOptions 锁选项
type LockOptions struct {
	// TTL 锁的过期时间
	TTL time.Duration
	// RetryInterval 获取锁失败时的重试间隔
	RetryInterval time.Duration
	// RetryTimeout 获取锁的最大等待时间
	RetryTimeout time.Duration
}

// DefaultLockOptions 默认锁选项
var DefaultLockOptions = LockOptions{
	TTL:           30 * time.Second,
	RetryInterval: 100 * time.Millisecond,
	RetryTimeout:  5 * time.Second,
}

// DistributedLock 分布式锁
type DistributedLock struct {
	client *redis.Client
	key    string
	value  string // 锁持有者标识（通常是 UUID）
	ttl    time.Duration
	logger *zap.Logger
}

// LockManager 锁管理器
type LockManager struct {
	client *redis.Client
	logger *zap.Logger
}

// NewLockManager 创建锁管理器
func NewLockManager(client *redis.Client, logger *zap.Logger) *LockManager {
	return &LockManager{
		client: client,
		logger: logger,
	}
}

// NewLock 创建分布式锁
// key: 锁的键名
// value: 锁持有者标识（用于安全释放锁）
func (m *LockManager) NewLock(key string, value string) *DistributedLock {
	return &DistributedLock{
		client: m.client,
		key:    key,
		value:  value,
		ttl:    DefaultLockOptions.TTL,
		logger: m.logger,
	}
}

// SetTTL 设置锁的过期时间
func (l *DistributedLock) SetTTL(ttl time.Duration) *DistributedLock {
	l.ttl = ttl
	return l
}

// TryLock 尝试获取锁（不重试）
func (l *DistributedLock) TryLock(ctx context.Context) (bool, error) {
	// 使用 SET NX EX 原子操作
	acquired, err := l.client.SetNX(ctx, l.key, l.value, l.ttl).Result()
	if err != nil {
		return false, err
	}

	if acquired {
		l.logger.Debug("Lock acquired",
			zap.String("key", l.key),
			zap.String("value", l.value),
			zap.Duration("ttl", l.ttl),
		)
	}

	return acquired, nil
}

// Lock 获取锁（带重试）
func (l *DistributedLock) Lock(ctx context.Context, opts ...LockOptions) error {
	opt := DefaultLockOptions
	if len(opts) > 0 {
		opt = opts[0]
	}

	timeout := time.Now().Add(opt.RetryTimeout)
	retryInterval := opt.RetryInterval
	if retryInterval == 0 {
		retryInterval = DefaultLockOptions.RetryInterval
	}

	for {
		acquired, err := l.TryLock(ctx)
		if err != nil {
			return err
		}
		if acquired {
			return nil
		}

		// 检查是否超时
		if time.Now().After(timeout) {
			l.logger.Warn("Lock acquisition timeout",
				zap.String("key", l.key),
				zap.Duration("timeout", opt.RetryTimeout),
			)
			return ErrLockNotAcquired
		}

		// 等待重试
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(retryInterval):
			continue
		}
	}
}

// Unlock 释放锁（使用 Lua 脚本确保原子性）
// 只有持有锁的客户端才能释放锁
func (l *DistributedLock) Unlock(ctx context.Context) error {
	// Lua 脚本：只有当锁的值匹配时才删除
	script := `
		if redis.call("get", KEYS[1]) == ARGV[1] then
			return redis.call("del", KEYS[1])
		else
			return 0
		end
	`

	result, err := l.client.Eval(ctx, script, []string{l.key}, l.value).Int64()
	if err != nil {
		return err
	}

	if result == 0 {
		l.logger.Warn("Lock not held or already released",
			zap.String("key", l.key),
			zap.String("value", l.value),
		)
		return ErrLockNotHeld
	}

	l.logger.Debug("Lock released",
		zap.String("key", l.key),
		zap.String("value", l.value),
	)
	return nil
}

// Refresh 刷新锁的过期时间（续期）
// 只有持有锁的客户端才能续期
func (l *DistributedLock) Refresh(ctx context.Context, ttl time.Duration) error {
	// Lua 脚本：只有当锁的值匹配时才续期
	script := `
		if redis.call("get", KEYS[1]) == ARGV[1] then
			return redis.call("expire", KEYS[1], ARGV[2])
		else
			return 0
		end
	`

	result, err := l.client.Eval(ctx, script, []string{l.key}, l.value, int(ttl/time.Second)).Int64()
	if err != nil {
		return err
	}

	if result == 0 {
		return ErrLockNotHeld
	}

	l.ttl = ttl
	l.logger.Debug("Lock refreshed",
		zap.String("key", l.key),
		zap.Duration("ttl", ttl),
	)
	return nil
}

// IsHeld 检查是否持有锁
func (l *DistributedLock) IsHeld(ctx context.Context) (bool, error) {
	value, err := l.client.Get(ctx, l.key).Result()
	if err == redis.Nil {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return value == l.value, nil
}

// GetTTL 获取锁的剩余过期时间
func (l *DistributedLock) GetTTL(ctx context.Context) (time.Duration, error) {
	return l.client.TTL(ctx, l.key).Result()
}

// ForceUnlock 强制释放锁（不管持有者是谁）
// ⚠️ 仅在特殊情况使用，如清理过期会话
func (l *DistributedLock) ForceUnlock(ctx context.Context) error {
	err := l.client.Del(ctx, l.key).Err()
	if err != nil {
		return err
	}

	l.logger.Warn("Lock force released",
		zap.String("key", l.key),
	)
	return nil
}

// DeviceLock 设备锁（便捷封装）
type DeviceLock struct {
	manager *LockManager
}

// NewDeviceLock 创建设备锁
func NewDeviceLock(manager *LockManager) *DeviceLock {
	return &DeviceLock{manager: manager}
}

// LockDevice 锁定设备
// deviceID: 设备 ID
// sessionID: 会话 ID（锁持有者标识）
// ttl: 锁的过期时间
func (d *DeviceLock) LockDevice(ctx context.Context, deviceID, sessionID string, ttl time.Duration) error {
	key := "device:lock:" + deviceID
	lock := d.manager.NewLock(key, sessionID).SetTTL(ttl)
	return lock.Lock(ctx)
}

// TryLockDevice 尝试锁定设备（不重试）
func (d *DeviceLock) TryLockDevice(ctx context.Context, deviceID, sessionID string, ttl time.Duration) (bool, error) {
	key := "device:lock:" + deviceID
	lock := d.manager.NewLock(key, sessionID).SetTTL(ttl)
	return lock.TryLock(ctx)
}

// UnlockDevice 解锁设备
func (d *DeviceLock) UnlockDevice(ctx context.Context, deviceID, sessionID string) error {
	key := "device:lock:" + deviceID
	lock := d.manager.NewLock(key, sessionID)
	return lock.Unlock(ctx)
}

// IsDeviceLocked 检查设备是否被锁定
func (d *DeviceLock) IsDeviceLocked(ctx context.Context, deviceID string) (bool, string, error) {
	key := "device:lock:" + deviceID
	value, err := d.manager.client.Get(ctx, key).Result()
	if err == redis.Nil {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	return true, value, nil
}

// RefreshDeviceLock 刷新设备锁
func (d *DeviceLock) RefreshDeviceLock(ctx context.Context, deviceID, sessionID string, ttl time.Duration) error {
	key := "device:lock:" + deviceID
	lock := d.manager.NewLock(key, sessionID).SetTTL(ttl)
	return lock.Refresh(ctx, ttl)
}
