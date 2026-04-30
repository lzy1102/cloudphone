// Package redis Redis 分布式锁实现（优化版：公平队列 + Pub/Sub + 自动续期）
package redis

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// 分布式锁错误
var (
	ErrLockNotAcquired = errors.New("lock not acquired")
	ErrLockNotHeld     = errors.New("lock not held by this client")
	ErrLockExpired     = errors.New("lock has expired")
	ErrLockCancelled   = errors.New("lock acquisition cancelled")
)

const (
	// 锁相关键后缀
	lockQueueSuffix    = ":queue"    // 等待队列（Sorted Set）
	lockChannelSuffix  = ":channel"  // Pub/Sub 频道
	lockHolderSuffix   = ":holder"   // 当前持有者（用于验证）

	// 默认值
	defaultTTL           = 30 * time.Second
	defaultRetryInterval = 100 * time.Millisecond
	defaultRetryTimeout  = 5 * time.Second
	// 自动续期：TTL 的 1/3 时开始续期
	refreshRatio = 3.0
)

// LockOptions 锁选项
type LockOptions struct {
	// TTL 锁的过期时间
	TTL time.Duration
	// RetryInterval 获取锁失败时的重试间隔（仅用于降级场景）
	RetryInterval time.Duration
	// RetryTimeout 获取锁的最大等待时间
	RetryTimeout time.Duration
	// EnableAutoRefresh 是否启用自动续期
	EnableAutoRefresh bool
	// EnableFairQueue 是否启用公平队列（默认启用）
	EnableFairQueue bool
}

// DefaultLockOptions 默认锁选项
var DefaultLockOptions = LockOptions{
	TTL:              defaultTTL,
	RetryInterval:    defaultRetryInterval,
	RetryTimeout:     defaultRetryTimeout,
	EnableAutoRefresh: false, // 默认不启用自动续期（需要显式开启）
	EnableFairQueue:  true,   // 默认启用公平队列
}

// LockWaiter 锁等待者信息
type LockWaiter struct {
	ID        string    // 唯一标识
	Timestamp int64     // 请求时间戳（微秒）
	SessionID string    // 会话 ID（用于验证）
}

// DistributedLock 分布式锁
type DistributedLock struct {
	client   *redis.Client
	key      string        // 锁的基础键名
	value    string        // 锁持有者标识（通常是 sessionID）
	ttl      time.Duration // 锁的过期时间
	logger   *zap.Logger
	mu       sync.Mutex

	// 公平队列相关
	waiterID    string       // 当前等待者 ID
	queueKey    string       // 队列键
	channel     string       // Pub/Sub 频道
	subscription *redis.PubSub // Pub/Sub 订阅

	// 自动续期相关
	cancelFunc   context.CancelFunc     // 取消自动续期
	refreshDone  chan struct{}         // 续期 goroutine 完成信号
	isHeld       bool                  // 是否持有锁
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
		client:    m.client,
		key:       key,
		value:     value,
		ttl:       DefaultLockOptions.TTL,
		logger:    m.logger,
		waiterID:  generateWaiterID(),
		queueKey:  key + lockQueueSuffix,
		channel:   "lock:" + key + lockChannelSuffix,
		refreshDone: make(chan struct{}),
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

// Lock 获取锁（带重试，支持公平队列）
func (l *DistributedLock) Lock(ctx context.Context, opts ...LockOptions) error {
	opt := DefaultLockOptions
	if len(opts) > 0 {
		opt = opts[0]
	}

	// 标准化选项
	if opt.TTL == 0 {
		opt.TTL = defaultTTL
	}
	if opt.RetryTimeout == 0 {
		opt.RetryTimeout = defaultRetryTimeout
	}

	// 尝试快速获取锁
	acquired, err := l.TryLock(ctx)
	if err != nil {
		return fmt.Errorf("try lock failed: %w", err)
	}
	if acquired {
		// 获取锁成功，启动自动续期
		if opt.EnableAutoRefresh {
			l.startAutoRefresh(ctx, opt.TTL)
		}
		return nil
	}

	// 未获取到锁，进入等待流程
	if opt.EnableFairQueue {
		return l.lockWithFairQueue(ctx, opt)
	}

	// 降级到轮询模式
	return l.lockWithPolling(ctx, opt)
}

// lockWithFairQueue 使用公平队列获取锁
func (l *DistributedLock) lockWithFairQueue(ctx context.Context, opt LockOptions) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	// 创建带超时的上下文
	timeoutCtx, cancel := context.WithTimeout(ctx, opt.RetryTimeout)
	defer cancel()

	// 1. 加入等待队列
	timestamp := time.Now().UnixMicro()
	err := l.client.ZAdd(timeoutCtx, l.queueKey, redis.Z{
		Score:  float64(timestamp),
		Member: l.waiterID,
	}).Err()
	if err != nil {
		return fmt.Errorf("failed to join wait queue: %w", err)
	}

	// 设置队列过期时间（防止内存泄漏）
	l.client.Expire(timeoutCtx, l.queueKey, opt.RetryTimeout+opt.TTL)

	l.logger.Debug("Joined lock wait queue",
		zap.String("key", l.key),
		zap.String("waiter_id", l.waiterID),
	)

	// 确保退出队列
	defer func() {
		l.client.ZRem(context.Background(), l.queueKey, l.waiterID)
	}()

	// 2. 订阅锁释放通知
	ps := l.client.Subscribe(ctx, l.channel)
	defer func() {
		ps.Close()
	}()

	// 3. 等待循环 - 事件驱动为主，轮询为兜底
	// 使用更长的轮询间隔（3秒），因为 Pub/Sub 会主动通知
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	// 立即检查一次是否可以获取锁
	if l.tryAcquireLock(timeoutCtx, opt.EnableAutoRefresh, opt.TTL) {
		return nil
	}

	for {
		select {
		case <-timeoutCtx.Done():
			return ErrLockNotAcquired

		case msg, ok := <-ps.Channel():
			if !ok {
				// Pub/Sub 连接关闭，降级到轮询模式
				l.logger.Warn("Pub/Sub channel closed, falling back to polling",
					zap.String("key", l.key),
				)
				return l.lockWithPolling(ctx, opt)
			}
			// 收到锁释放通知，检查是否轮到自己
			l.logger.Debug("Received lock release notification",
				zap.String("key", l.key),
				zap.String("payload", msg.Payload),
			)
			if l.tryAcquireLock(timeoutCtx, opt.EnableAutoRefresh, opt.TTL) {
				return nil
			}

		case <-ticker.C:
			// 定期检查（兜底机制，防止 Pub/Sub 消息丢失）
			if l.tryAcquireLock(timeoutCtx, opt.EnableAutoRefresh, opt.TTL) {
				return nil
			}
		}
	}
}

// isMyTurn 检查是否轮到当前等待者
func (l *DistributedLock) isMyTurn(ctx context.Context) bool {
	// 获取队列中排名
	rank, err := l.client.ZRank(ctx, l.queueKey, l.waiterID).Result()
	if err != nil {
		return false
	}

	// 排名从 0 开始，0 表示第一个
	// 但还需要检查锁是否真的被释放了
	if rank > 0 {
		return false
	}

	// 检查锁是否还存在
	exists, err := l.client.Exists(ctx, l.key).Result()
	if err != nil || exists > 0 {
		return false
	}

	return true
}

// tryAcquireLock 尝试获取锁（封装了 isMyTurn 检查和 TryLock）
func (l *DistributedLock) tryAcquireLock(ctx context.Context, enableAutoRefresh bool, ttl time.Duration) bool {
	// 先检查是否轮到自己（避免不必要的 TryLock 调用）
	if !l.isMyTurn(ctx) {
		return false
	}

	acquired, err := l.TryLock(ctx)
	if err != nil {
		l.logger.Warn("Failed to try acquire lock",
			zap.String("key", l.key),
			zap.Error(err),
		)
		return false
	}

	if acquired {
		if enableAutoRefresh {
			l.startAutoRefresh(context.Background(), ttl)
		}
		return true
	}

	return false
}

// lockWithPolling 降级：使用轮询获取锁
func (l *DistributedLock) lockWithPolling(ctx context.Context, opt LockOptions) error {
	retryInterval := opt.RetryInterval
	if retryInterval == 0 {
		retryInterval = defaultRetryInterval
	}

	timeout := time.Now().Add(opt.RetryTimeout)

	for {
		acquired, err := l.TryLock(ctx)
		if err != nil {
			return err
		}
		if acquired {
			if opt.EnableAutoRefresh {
				l.startAutoRefresh(ctx, opt.TTL)
			}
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
			return ErrLockCancelled
		case <-time.After(retryInterval):
			continue
		}
	}
}

// startAutoRefresh 启动自动续期
func (l *DistributedLock) startAutoRefresh(ctx context.Context, ttl time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.cancelFunc != nil {
		return // 已经在续期
	}

	l.isHeld = true
	refreshCtx, cancel := context.WithCancel(context.Background())
	l.cancelFunc = cancel

	// 续期间隔 = TTL / refreshRatio，确保在锁过期前续期
	interval := time.Duration(float64(ttl) / refreshRatio)
	if interval < time.Second {
		interval = time.Second
	}
	if interval > ttl/2 {
		interval = ttl / 2 // 最长不超过 TTL 的一半
	}

	l.logger.Debug("Starting lock auto-refresh",
		zap.String("key", l.key),
		zap.Duration("ttl", ttl),
		zap.Duration("interval", interval),
	)

	go func() {
		defer close(l.refreshDone)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		// 首次延迟：在 interval 的 80% 处首次续期，让锁先"稳定"一下
		initialDelay := time.Duration(float64(interval) * 0.8)
		select {
		case <-time.After(initialDelay):
			err := l.Refresh(context.Background(), ttl)
			if err != nil {
				l.logger.Warn("Failed initial lock refresh",
					zap.String("key", l.key),
					zap.Error(err),
				)
				cancel()
				return
			}
		case <-refreshCtx.Done():
			return
		}

		// 后续定期续期
		for {
			select {
			case <-refreshCtx.Done():
				l.logger.Debug("Stopping lock auto-refresh",
					zap.String("key", l.key),
				)
				return

			case <-ticker.C:
				err := l.Refresh(context.Background(), ttl)
				if err != nil {
					l.logger.Warn("Failed to refresh lock",
						zap.String("key", l.key),
						zap.Error(err),
					)
					// 续期失败，停止续期
					cancel()
					return
				}
			}
		}
	}()
}

// stopAutoRefresh 停止自动续期
func (l *DistributedLock) stopAutoRefresh() {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.cancelFunc != nil {
		l.cancelFunc()
		l.cancelFunc = nil
		l.isHeld = false
	}

	// 等待续期 goroutine 结束
	select {
	case <-l.refreshDone:
		// 重置 channel
		l.refreshDone = make(chan struct{})
	default:
	}
}

// Unlock 释放锁（使用 Lua 脚本确保原子性）
// 只有持有锁的客户端才能释放锁
func (l *DistributedLock) Unlock(ctx context.Context) error {
	// 停止自动续期
	l.stopAutoRefresh()

	// Lua 脚本：只有当锁的值匹配时才删除，并通知下一个等待者
	script := `
		local holder = redis.call("get", KEYS[1])
		if holder == ARGV[1] then
			redis.call("del", KEYS[1])
			-- 通知下一个等待者
			redis.call("publish", KEYS[2], "unlocked")
			return 1
		else
			return 0
		end
	`

	result, err := l.client.Eval(ctx, script, []string{l.key, l.channel}, l.value).Int64()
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
	// 停止自动续期
	l.stopAutoRefresh()

	err := l.client.Del(ctx, l.key).Err()
	if err != nil {
		return err
	}

	// 通知等待者
	l.client.Publish(ctx, l.channel, "unlocked")

	l.logger.Warn("Lock force released",
		zap.String("key", l.key),
	)
	return nil
}

// GetQueuePosition 获取当前在队列中的位置
// 返回值：排名（0-based）、队列总长度、错误
func (l *DistributedLock) GetQueuePosition(ctx context.Context) (int64, int64, error) {
	rank, err := l.client.ZRank(ctx, l.queueKey, l.waiterID).Result()
	if err != nil {
		if err == redis.Nil {
			return -1, 0, nil // 不在队列中
		}
		return -1, 0, err
	}

	total, err := l.client.ZCard(ctx, l.queueKey).Result()
	if err != nil {
		return rank, 0, err
	}

	return rank, total, nil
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
	return lock.Lock(ctx, LockOptions{
		TTL:              ttl,
		RetryTimeout:     3 * time.Second,
		EnableFairQueue:  true,
		EnableAutoRefresh: false, // 设备锁默认不自动续期，由调用方控制
	})
}

// LockDeviceWithRetry 锁定设备（带重试和自动续期）
func (d *DeviceLock) LockDeviceWithRetry(ctx context.Context, deviceID, sessionID string, ttl time.Duration, enableAutoRefresh bool) error {
	key := "device:lock:" + deviceID
	lock := d.manager.NewLock(key, sessionID).SetTTL(ttl)
	return lock.Lock(ctx, LockOptions{
		TTL:              ttl,
		RetryTimeout:     3 * time.Second,
		EnableFairQueue:  true,
		EnableAutoRefresh: enableAutoRefresh,
	})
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

// ForceUnlockDevice 强制释放设备锁（不管持有者是谁）
// 用于页面刷新等场景：旧锁的 session 心跳已停止，但 TTL 未过期
func (d *DeviceLock) ForceUnlockDevice(ctx context.Context, deviceID string) error {
	key := "device:lock:" + deviceID
	lock := d.manager.NewLock(key, "")
	return lock.ForceUnlock(ctx)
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

// SetLockOwner 设置设备锁持有者的用户 ID
func (d *DeviceLock) SetLockOwner(ctx context.Context, deviceID, userID string, ttl time.Duration) error {
	key := "device:lock:owner:" + deviceID
	return d.manager.client.Set(ctx, key, userID, ttl).Err()
}

// GetLockOwner 获取设备锁持有者的用户 ID
func (d *DeviceLock) GetLockOwner(ctx context.Context, deviceID string) (string, error) {
	key := "device:lock:owner:" + deviceID
	value, err := d.manager.client.Get(ctx, key).Result()
	if err == redis.Nil {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return value, nil
}

// DeleteLockOwner 删除设备锁持有者记录
func (d *DeviceLock) DeleteLockOwner(ctx context.Context, deviceID string) error {
	key := "device:lock:owner:" + deviceID
	return d.manager.client.Del(ctx, key).Err()
}

// RefreshDeviceLock 刷新设备锁
func (d *DeviceLock) RefreshDeviceLock(ctx context.Context, deviceID, sessionID string, ttl time.Duration) error {
	key := "device:lock:" + deviceID
	lock := d.manager.NewLock(key, sessionID).SetTTL(ttl)
	if err := lock.Refresh(ctx, ttl); err != nil {
		return err
	}
	ownerKey := "device:lock:owner:" + deviceID
	return d.manager.client.Expire(ctx, ownerKey, ttl).Err()
}

// generateWaiterID 生成唯一的等待者 ID
func generateWaiterID() string {
	return fmt.Sprintf("%d-%s", time.Now().UnixNano(), randomString(8))
}

// randomString 生成随机字符串
func randomString(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = letters[time.Now().UnixNano()%int64(len(letters))]
	}
	return string(b)
}
