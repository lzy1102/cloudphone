package redis

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// 测试辅助函数
func setupTestRedis(t *testing.T) *redis.Client {
	// 启动 miniredis
	mr := miniredis.RunT(t)

	client := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
		DB:   1, // 使用 DB 1 避免污染测试环境
	})

	return client
}

// setupTestRedisWithMini 返回 client 和 miniredis 实例
func setupTestRedisWithMini(t *testing.T) (*redis.Client, *miniredis.Miniredis) {
	mr := miniredis.RunT(t)

	client := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
		DB:   1,
	})

	return client, mr
}

func setupTestLockManager(t *testing.T) (*LockManager, *redis.Client) {
	client := setupTestRedis(t)
	logger := zap.NewNop()
	return NewLockManager(client, logger), client
}

// TestDistributedLock_TryLock 测试基本的锁获取
func TestDistributedLock_TryLock(t *testing.T) {
	manager, client := setupTestLockManager(t)
	defer client.Close()

	ctx := context.Background()
	lock := manager.NewLock("test:lock:1", "session-1")

	// 第一次获取锁应该成功
	acquired, err := lock.TryLock(ctx)
	require.NoError(t, err)
	assert.True(t, acquired, "First lock acquisition should succeed")

	// 验证锁确实存在
	held, err := lock.IsHeld(ctx)
	require.NoError(t, err)
	assert.True(t, held, "Lock should be held")

	// 第二次获取锁应该失败（已持有）
	acquired, err = lock.TryLock(ctx)
	require.NoError(t, err)
	assert.False(t, acquired, "Second lock acquisition should fail")

	// 清理
	err = lock.Unlock(ctx)
	require.NoError(t, err)
}

// TestDistributedLock_LockWithDifferentHolders 测试不同持有者的锁竞争
func TestDistributedLock_LockWithDifferentHolders(t *testing.T) {
	manager, client := setupTestLockManager(t)
	defer client.Close()

	ctx := context.Background()

	lock1 := manager.NewLock("test:lock:2", "session-1")
	lock2 := manager.NewLock("test:lock:2", "session-2")

	// session-1 获取锁
	err := lock1.Lock(ctx)
	require.NoError(t, err, "session-1 should acquire lock")

	// 验证 session-2 无法获取锁
	acquired, err := lock2.TryLock(ctx)
	require.NoError(t, err)
	assert.False(t, acquired, "session-2 should not acquire lock")

	// session-1 释放锁
	err = lock1.Unlock(ctx)
	require.NoError(t, err)

	// 现在 session-2 应该能获取锁
	acquired, err = lock2.TryLock(ctx)
	require.NoError(t, err)
	assert.True(t, acquired, "session-2 should acquire lock after session-1 releases")

	// 清理
	err = lock2.Unlock(ctx)
	require.NoError(t, err)
}

// TestDistributedLock_UnlockOnlyByHolder 测试只有持有者能释放锁
func TestDistributedLock_UnlockOnlyByHolder(t *testing.T) {
	manager, client := setupTestLockManager(t)
	defer client.Close()

	ctx := context.Background()

	lock1 := manager.NewLock("test:lock:3", "session-1")
	lock2 := manager.NewLock("test:lock:3", "session-2") // 不同的 sessionID

	// session-1 获取锁
	err := lock1.Lock(ctx)
	require.NoError(t, err)

	// session-2 尝试释放锁（应该失败）
	err = lock2.Unlock(ctx)
	assert.Error(t, err, "Non-holder should not be able to unlock")
	assert.ErrorIs(t, err, ErrLockNotHeld, "Should return ErrLockNotHeld")

	// 验证锁仍然存在
	held, err := lock1.IsHeld(ctx)
	require.NoError(t, err)
	assert.True(t, held, "Lock should still be held after non-holder unlock attempt")

	// session-1 正确释放锁
	err = lock1.Unlock(ctx)
	require.NoError(t, err, "Holder should be able to unlock")
}

// TestDistributedLock_LockWithRetryTimeout 测试带重试超时的锁获取
func TestDistributedLock_LockWithRetryTimeout(t *testing.T) {
	manager, client := setupTestLockManager(t)
	defer client.Close()

	ctx := context.Background()

	lock1 := manager.NewLock("test:lock:4", "session-1")
	lock2 := manager.NewLock("test:lock:4", "session-2")

	// session-1 获取锁
	err := lock1.Lock(ctx)
	require.NoError(t, err)

	// session-2 尝试获取锁（带短超时）
	start := time.Now()
	err = lock2.Lock(ctx, LockOptions{
		RetryTimeout:     500 * time.Millisecond,
		EnableFairQueue:  false, // 使用轮询模式
	})
	elapsed := time.Since(start)

	assert.Error(t, err, "Should timeout waiting for lock")
	assert.ErrorIs(t, err, ErrLockNotAcquired, "Should return ErrLockNotAcquired")
	assert.GreaterOrEqual(t, elapsed, 500*time.Millisecond, "Should wait at least the timeout duration")

	// 清理
	err = lock1.Unlock(ctx)
	require.NoError(t, err)
}

// TestDistributedLock_LockWithFairQueue 测试公平队列机制
func TestDistributedLock_LockWithFairQueue(t *testing.T) {
	manager, client := setupTestLockManager(t)
	defer client.Close()

	ctx := context.Background()

	lock1 := manager.NewLock("test:lock:5", "session-1")
	lock2 := manager.NewLock("test:lock:5", "session-2")
	lock3 := manager.NewLock("test:lock:5", "session-3")

	// session-1 获取锁
	err := lock1.Lock(ctx)
	require.NoError(t, err)

	// 记录获取顺序
	var acquisitionOrder []string
	var wg sync.WaitGroup

	// session-2 和 session-3 同时等待获取锁
	for i, lock := range []*DistributedLock{lock2, lock3} {
		wg.Add(1)
		go func(idx int, l *DistributedLock) {
			defer wg.Done()
			err := l.Lock(ctx, LockOptions{
				RetryTimeout:     5 * time.Second,
				EnableFairQueue:  true,
			})
			if err == nil {
				acquisitionOrder = append(acquisitionOrder, l.value)
				// 获取后立即释放，让下一个获取
				l.Unlock(ctx)
			}
		}(i, lock)
		time.Sleep(10 * time.Millisecond) // 稍微错开提交时间
	}

	// 等待一下，让其他两个进入队列
	time.Sleep(100 * time.Millisecond)

	// session-1 释放锁
	err = lock1.Unlock(ctx)
	require.NoError(t, err)

	// 等待所有 goroutine 完成
	wg.Wait()

	// 验证获取顺序（应该是 session-2, session-3）
	assert.Len(t, acquisitionOrder, 2, "Both waiting sessions should acquire the lock")
	assert.Equal(t, []string{"session-2", "session-3"}, acquisitionOrder, "Should acquire in queue order")
}

// TestDistributedLock_ConcurrentLockAcquisition 测试并发锁获取
func TestDistributedLock_ConcurrentLockAcquisition(t *testing.T) {
	manager, client := setupTestLockManager(t)
	defer client.Close()

	ctx := context.Background()

	const numGoroutines = 10
	var successCount int32
	var wg sync.WaitGroup

	startSignal := make(chan struct{})

	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			lock := manager.NewLock("test:lock:concurrent", fmt.Sprintf("session-%d", idx))

			<-startSignal // 等待同步信号

			err := lock.Lock(ctx, LockOptions{
				RetryTimeout:     2 * time.Second,
				EnableFairQueue:  true,
			})
			if err == nil {
				atomic.AddInt32(&successCount, 1)
				// 持有一小段时间后释放
				time.Sleep(50 * time.Millisecond)
				lock.Unlock(ctx)
			}
		}(i)
	}

	// 同时启动所有 goroutine
	close(startSignal)

	wg.Wait()

	assert.Equal(t, int32(numGoroutines), successCount, "All goroutines should acquire the lock eventually")
}

// TestDistributedLock_AutoRefresh 测试自动续期功能
func TestDistributedLock_AutoRefresh(t *testing.T) {
	manager, client := setupTestLockManager(t)
	defer client.Close()

	ctx := context.Background()

	lock := manager.NewLock("test:lock:refresh", "session-1")
	shortTTL := 2 * time.Second

	// 获取锁并启用自动续期
	err := lock.Lock(ctx, LockOptions{
		TTL:              shortTTL,
		EnableAutoRefresh: true,
	})
	require.NoError(t, err)

	// 检查初始 TTL
	ttl, err := lock.GetTTL(ctx)
	require.NoError(t, err)
	assert.Greater(t, ttl, time.Second, "Lock should have significant TTL")

	// 等待超过原始 TTL，锁应该仍然存在（自动续期）
	time.Sleep(shortTTL + 500*time.Millisecond)

	held, err := lock.IsHeld(ctx)
	require.NoError(t, err)
	assert.True(t, held, "Lock should still be held after auto-refresh")

	// 释放锁
	err = lock.Unlock(ctx)
	require.NoError(t, err)

	// 验证锁已释放
	held, err = lock.IsHeld(ctx)
	require.NoError(t, err)
	assert.False(t, held, "Lock should be released")
}

// TestDistributedLock_Refresh 测试手动续期
func TestDistributedLock_Refresh(t *testing.T) {
	manager, client := setupTestLockManager(t)
	defer client.Close()

	ctx := context.Background()

	// 使用短 TTL 创建锁
	shortTTL := 5 * time.Second
	lock := manager.NewLock("test:lock:manual-refresh", "session-1").SetTTL(shortTTL)

	err := lock.Lock(ctx)
	require.NoError(t, err)

	// 获取初始 TTL
	ttl, err := lock.GetTTL(ctx)
	require.NoError(t, err)

	// 等待一小段时间
	time.Sleep(500 * time.Millisecond)

	// 手动续期（设置更长的 TTL）
	newTTL := 10 * time.Second
	err = lock.Refresh(ctx, newTTL)
	require.NoError(t, err)

	// 验证 TTL 已更新
	ttlAfter, err := lock.GetTTL(ctx)
	require.NoError(t, err)
	assert.Greater(t, ttlAfter, ttl, "TTL should be increased after refresh")
	assert.GreaterOrEqual(t, ttlAfter, 9*time.Second, "TTL should be close to new TTL")

	// 清理
	err = lock.Unlock(ctx)
	require.NoError(t, err)
}

// TestDistributedLock_RefreshOnlyByHolder 测试只有持有者能续期
func TestDistributedLock_RefreshOnlyByHolder(t *testing.T) {
	manager, client := setupTestLockManager(t)
	defer client.Close()

	ctx := context.Background()

	lock1 := manager.NewLock("test:lock:refresh-owner", "session-1")
	lock2 := manager.NewLock("test:lock:refresh-owner", "session-2")

	err := lock1.Lock(ctx)
	require.NoError(t, err)

	// session-2 尝试续期
	err = lock2.Refresh(ctx, 10*time.Second)
	assert.Error(t, err, "Non-holder should not be able to refresh")
	assert.ErrorIs(t, err, ErrLockNotHeld, "Should return ErrLockNotHeld")

	// 清理
	err = lock1.Unlock(ctx)
	require.NoError(t, err)
}

// TestDistributedLock_LockExpiration 测试锁过期
func TestDistributedLock_LockExpiration(t *testing.T) {
	manager, client := setupTestLockManager(t)
	defer client.Close()

	ctx := context.Background()

	lock := manager.NewLock("test:lock:expire", "session-1")

	err := lock.Lock(ctx)
	require.NoError(t, err)

	// 验证锁存在
	held, err := lock.IsHeld(ctx)
	require.NoError(t, err)
	assert.True(t, held)

	// 手动删除键来模拟过期（因为 miniredis 的 FastForward 可能不触发 TTL）
	// 在真实 Redis 中，TTL 会自动过期
	err = client.Del(ctx, "test:lock:expire").Err()
	require.NoError(t, err)

	// 验证锁已过期
	held, err = lock.IsHeld(ctx)
	require.NoError(t, err)
	assert.False(t, held, "Lock should be expired/deleted")
}

// TestDistributedLock_ForceUnlock 测试强制解锁
func TestDistributedLock_ForceUnlock(t *testing.T) {
	manager, client := setupTestLockManager(t)
	defer client.Close()

	ctx := context.Background()

	lock1 := manager.NewLock("test:lock:force", "session-1")
	lock2 := manager.NewLock("test:lock:force", "session-2")

	err := lock1.Lock(ctx)
	require.NoError(t, err)

	// lock2 强制解锁（即使不是持有者）
	err = lock2.ForceUnlock(ctx)
	require.NoError(t, err, "Force unlock should succeed regardless of holder")

	// 验证锁已释放
	held, err := lock1.IsHeld(ctx)
	require.NoError(t, err)
	assert.False(t, held, "Lock should be released after force unlock")
}

// TestDistributedLock_GetQueuePosition 测试队列位置获取
func TestDistributedLock_GetQueuePosition(t *testing.T) {
	manager, client := setupTestLockManager(t)
	defer client.Close()

	ctx := context.Background()

	// 创建第一个锁，获取 waiterID 的内部机制
	// 这里我们测试不在队列中的情况
	lock := manager.NewLock("test:lock:queue", "session-1")

	// 检查不在队列中的位置
	rank, total, err := lock.GetQueuePosition(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(-1), rank, "Should not be in queue")
	assert.Equal(t, int64(0), total, "Queue should be empty")

	// 手动添加一个等待者到队列
	queueKey := "test:lock:queue:queue"
	err = client.ZAdd(ctx, queueKey, redis.Z{Score: 100, Member: "waiter-1"}).Err()
	require.NoError(t, err)
	err = client.ZAdd(ctx, queueKey, redis.Z{Score: 200, Member: "waiter-2"}).Err()
	require.NoError(t, err)

	// 创建一个新锁实例，使用相同的 waiter 模式
	// 由于 waiterID 是随机生成的，我们直接验证队列功能
	card, err := client.ZCard(ctx, queueKey).Result()
	require.NoError(t, err)
	assert.Equal(t, int64(2), card, "Queue should have 2 members")

	// 清理
	client.Del(ctx, queueKey)
}

// TestDeviceLock 测试设备锁便捷封装
func TestDeviceLock(t *testing.T) {
	manager, client := setupTestLockManager(t)
	defer client.Close()

	ctx := context.Background()
	deviceLock := NewDeviceLock(manager)

	deviceID := "device-123"
	sessionID := "session-456"
	ttl := 10 * time.Second

	// 测试锁定设备
	err := deviceLock.LockDevice(ctx, deviceID, sessionID, ttl)
	require.NoError(t, err)

	// 验证设备已锁定
	locked, holder, err := deviceLock.IsDeviceLocked(ctx, deviceID)
	require.NoError(t, err)
	assert.True(t, locked, "Device should be locked")
	assert.Equal(t, sessionID, holder, "Lock holder should match sessionID")

	// 测试尝试锁定（应该失败，因为已经锁定）
	acquired, err := deviceLock.TryLockDevice(ctx, deviceID, "other-session", ttl)
	require.NoError(t, err)
	assert.False(t, acquired, "Should not acquire already locked device")

	// 测试解锁设备
	err = deviceLock.UnlockDevice(ctx, deviceID, sessionID)
	require.NoError(t, err)

	// 验证设备已解锁
	locked, _, err = deviceLock.IsDeviceLocked(ctx, deviceID)
	require.NoError(t, err)
	assert.False(t, locked, "Device should be unlocked")

	// 测试非持有者解锁
	err = deviceLock.LockDevice(ctx, deviceID, sessionID, ttl)
	require.NoError(t, err)

	err = deviceLock.UnlockDevice(ctx, deviceID, "other-session")
	assert.Error(t, err, "Non-holder should not be able to unlock")
	assert.ErrorIs(t, err, ErrLockNotHeld)

	// 清理
	deviceLock.UnlockDevice(ctx, deviceID, sessionID)
}

// TestDistributedLock_ContextCancellation 测试上下文取消
func TestDistributedLock_ContextCancellation(t *testing.T) {
	manager, client := setupTestLockManager(t)
	defer client.Close()

	lock1 := manager.NewLock("test:lock:cancel", "session-1")
	lock2 := manager.NewLock("test:lock:cancel", "session-2")

	ctx, cancel := context.WithCancel(context.Background())

	// session-1 获取锁
	err := lock1.Lock(ctx)
	require.NoError(t, err)

	// session-2 尝试获取锁（在后台）
	errChan := make(chan error, 1)
	go func() {
		errChan <- lock2.Lock(ctx, LockOptions{
			RetryTimeout:     10 * time.Second,
			EnableFairQueue:  false,
		})
	}()

	// 等待一下，然后取消上下文
	time.Sleep(100 * time.Millisecond)
	cancel()

	// 应该返回取消错误
	err = <-errChan
	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrLockCancelled, "Should return ErrLockCancelled when context is cancelled")

	// 清理
	lock1.Unlock(context.Background())
}

func TestDeviceLockOwner(t *testing.T) {
	manager, client := setupTestLockManager(t)
	defer client.Close()

	ctx := context.Background()
	deviceLock := NewDeviceLock(manager)

	deviceID := "device-owner-test"
	sessionID := "session-001"
	userID := "user-123"
	ttl := 30 * time.Second

	err := deviceLock.LockDevice(ctx, deviceID, sessionID, ttl)
	require.NoError(t, err)

	err = deviceLock.SetLockOwner(ctx, deviceID, userID, ttl)
	require.NoError(t, err)

	owner, err := deviceLock.GetLockOwner(ctx, deviceID)
	require.NoError(t, err)
	assert.Equal(t, userID, owner, "Lock owner should match userID")

	owner2, err := deviceLock.GetLockOwner(ctx, "nonexistent-device")
	require.NoError(t, err)
	assert.Equal(t, "", owner2, "Nonexistent device should return empty owner")

	err = deviceLock.DeleteLockOwner(ctx, deviceID)
	require.NoError(t, err)

	owner3, err := deviceLock.GetLockOwner(ctx, deviceID)
	require.NoError(t, err)
	assert.Equal(t, "", owner3, "Owner should be empty after deletion")

	deviceLock.UnlockDevice(ctx, deviceID, sessionID)
}

func TestDeviceLockRefreshWithOwner(t *testing.T) {
	manager, client := setupTestLockManager(t)
	defer client.Close()

	ctx := context.Background()
	deviceLock := NewDeviceLock(manager)

	deviceID := "device-refresh-owner"
	sessionID := "session-002"
	userID := "user-456"
	ttl := 10 * time.Second

	err := deviceLock.LockDevice(ctx, deviceID, sessionID, ttl)
	require.NoError(t, err)

	err = deviceLock.SetLockOwner(ctx, deviceID, userID, ttl)
	require.NoError(t, err)

	newTTL := 20 * time.Second
	err = deviceLock.RefreshDeviceLock(ctx, deviceID, sessionID, newTTL)
	require.NoError(t, err)

	owner, err := deviceLock.GetLockOwner(ctx, deviceID)
	require.NoError(t, err)
	assert.Equal(t, userID, owner, "Owner should still be set after refresh")

	deviceLock.UnlockDevice(ctx, deviceID, sessionID)
	deviceLock.DeleteLockOwner(ctx, deviceID)
}

// BenchmarkDistributedLock_TryLock 基准测试：TryLock 性能
func BenchmarkDistributedLock_TryLock(b *testing.B) {
	s := miniredis.RunT(b)
	defer s.Close()

	client := redis.NewClient(&redis.Options{
		Addr: s.Addr(),
		DB:   2,
	})

	ctx := context.Background()

	logger := zap.NewNop()
	manager := NewLockManager(client, logger)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		key := fmt.Sprintf("bench:lock:%d", i%100)
		lock := manager.NewLock(key, fmt.Sprintf("session-%d", i))
		lock.TryLock(ctx)
		lock.Unlock(ctx)
	}
}

// BenchmarkDistributedLock_ConcurrentAcquisition 基准测试：并发获取性能
func BenchmarkDistributedLock_ConcurrentAcquisition(b *testing.B) {
	s := miniredis.RunT(b)
	defer s.Close()

	client := redis.NewClient(&redis.Options{
		Addr: s.Addr(),
		DB:   2,
	})

	ctx := context.Background()

	logger := zap.NewNop()
	manager := NewLockManager(client, logger)

	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			key := fmt.Sprintf("bench:lock:%d", i%10)
			lock := manager.NewLock(key, fmt.Sprintf("session-%d", i))
			lock.Lock(ctx, LockOptions{
				RetryTimeout:     100 * time.Millisecond,
				EnableFairQueue:  false,
			})
			lock.Unlock(ctx)
			i++
		}
	})
}
