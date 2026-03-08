// Package scheduler Agent 调度器测试
package scheduler

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func newTestScheduler(t *testing.T) *Scheduler {
	logger := zap.NewNop()
	config := DefaultConfig()
	return NewScheduler(config, logger)
}

func newTestAgents() []*AgentInfo {
	return []*AgentInfo{
		{
			AgentID:       "agent-001",
			Name:          "Agent 1",
			Status:        "online",
			MaxDevices:    50,
			DeviceCount:   5,
			RunningCount:  3,
			LastHeartbeat: time.Now(),
			Labels:        map[string]string{"region": "cn-east", "gpu": "true"},
			Resources: &AgentResources{
				CPUCores:      8,
				MemoryMB:      16384,
				UsedCPU:       2,
				UsedMemory:    4096,
				CPUPercent:    25.0,
				MemoryPercent: 25.0,
			},
		},
		{
			AgentID:       "agent-002",
			Name:          "Agent 2",
			Status:        "online",
			MaxDevices:    50,
			DeviceCount:   10,
			RunningCount:  8,
			LastHeartbeat: time.Now(),
			Labels:        map[string]string{"region": "cn-east"},
			Resources: &AgentResources{
				CPUCores:      8,
				MemoryMB:      16384,
				UsedCPU:       4,
				UsedMemory:    8192,
				CPUPercent:    50.0,
				MemoryPercent: 50.0,
			},
		},
		{
			AgentID:       "agent-003",
			Name:          "Agent 3",
			Status:        "online",
			MaxDevices:    30,
			DeviceCount:   3,
			RunningCount:  2,
			LastHeartbeat: time.Now().Add(-5 * time.Minute), // 心跳超时
			Labels:        map[string]string{"region": "cn-west"},
			Resources: &AgentResources{
				CPUCores:      4,
				MemoryMB:      8192,
				UsedCPU:       1,
				UsedMemory:    2048,
				CPUPercent:    30.0,
				MemoryPercent: 30.0,
			},
		},
		{
			AgentID:       "agent-004",
			Name:          "Agent 4",
			Status:        "offline",
			MaxDevices:    50,
			DeviceCount:   0,
			RunningCount:  0,
			LastHeartbeat: time.Now(),
			Labels:        map[string]string{"region": "cn-north"},
			Resources:     nil,
		},
		{
			AgentID:       "agent-005",
			Name:          "Agent 5",
			Status:        "online",
			MaxDevices:    50,
			DeviceCount:   50, // 已满
			RunningCount:  50,
			LastHeartbeat: time.Now(),
			Labels:        map[string]string{"region": "cn-south"},
			Resources: &AgentResources{
				CPUCores:      8,
				MemoryMB:      16384,
				UsedCPU:       8,
				UsedMemory:    16384,
				CPUPercent:    100.0,
				MemoryPercent: 100.0,
			},
		},
	}
}

func TestDefaultConfig(t *testing.T) {
	config := DefaultConfig()

	assert.Equal(t, StrategyResourceAware, config.Strategy)
	assert.Equal(t, 60*time.Second, config.HeartbeatTimeout)
	assert.Equal(t, 50, config.MaxDevicesPerAgent)
	assert.Equal(t, 30.0, config.ResourceWeights.CPUScore)
	assert.Equal(t, 30.0, config.ResourceWeights.MemoryScore)
	assert.Equal(t, 20.0, config.ResourceWeights.CapacityScore)
}

func TestSelectLeastDevices(t *testing.T) {
	scheduler := newTestScheduler(t)
	scheduler.config.Strategy = StrategyLeastDevices

	agents := newTestAgents()
	req := &SelectRequest{}

	result, err := scheduler.Select(agents, req)
	require.NoError(t, err)
	require.NotNil(t, result)

	// 应该选择设备数最少的 agent-001 (5 设备)
	// agent-003 心跳超时, agent-004 离线, agent-005 已满
	assert.Equal(t, "agent-001", result.Agent.AgentID)
}

func TestSelectResourceAware(t *testing.T) {
	scheduler := newTestScheduler(t)
	scheduler.config.Strategy = StrategyResourceAware

	agents := newTestAgents()
	req := &SelectRequest{}

	result, err := scheduler.Select(agents, req)
	require.NoError(t, err)
	require.NotNil(t, result)

	// 应该选择资源最充足的 agent-001 (CPU 25%, Memory 25%)
	assert.Equal(t, "agent-001", result.Agent.AgentID)
}

func TestSelectRoundRobin(t *testing.T) {
	scheduler := newTestScheduler(t)
	scheduler.config.Strategy = StrategyRoundRobin

	agents := newTestAgents()
	req := &SelectRequest{}

	// 第一次选择
	result1, err := scheduler.Select(agents, req)
	require.NoError(t, err)

	// 第二次选择应该是下一个
	result2, err := scheduler.Select(agents, req)
	require.NoError(t, err)

	// 两次选择的 AgentID 应该不同
	assert.NotEqual(t, result1.Agent.AgentID, result2.Agent.AgentID)
}

func TestSelectWithLabels(t *testing.T) {
	scheduler := newTestScheduler(t)
	scheduler.config.Strategy = StrategyLeastDevices

	agents := newTestAgents()

	// 选择有 gpu 标签的 Agent
	req := &SelectRequest{
		Labels: map[string]string{"gpu": "true"},
	}

	result, err := scheduler.Select(agents, req)
	require.NoError(t, err)
	require.NotNil(t, result)

	// 应该选择 agent-001 (唯一有 gpu=true 标签的在线 Agent)
	assert.Equal(t, "agent-001", result.Agent.AgentID)
}

func TestSelectWithRegionLabel(t *testing.T) {
	scheduler := newTestScheduler(t)
	scheduler.config.Strategy = StrategyLeastDevices

	agents := newTestAgents()

	// 选择 cn-east 区域的 Agent
	req := &SelectRequest{
		Labels: map[string]string{"region": "cn-east"},
	}

	result, err := scheduler.Select(agents, req)
	require.NoError(t, err)
	require.NotNil(t, result)

	// 应该选择 agent-001 (5 设备) 而不是 agent-002 (10 设备)
	assert.Equal(t, "agent-001", result.Agent.AgentID)
}

func TestSelectWithResourceRequirements(t *testing.T) {
	scheduler := newTestScheduler(t)
	scheduler.config.Strategy = StrategyResourceAware

	agents := newTestAgents()

	// 需要 4 核 CPU 和 8GB 内存
	req := &SelectRequest{
		RequiredCPU: 4,
		RequiredMem: 8192,
	}

	result, err := scheduler.Select(agents, req)
	require.NoError(t, err)
	require.NotNil(t, result)

	// agent-001 有 8-2=6 核可用，8192 有 16384-4096=12288MB 可用
	// agent-002 有 8-4=4 核可用，8192 有 16384-8192=8192MB 可用
	// 都满足要求，但 agent-001 资源更充足
	assert.Equal(t, "agent-001", result.Agent.AgentID)
}

func TestSelectNoAvailableAgent(t *testing.T) {
	scheduler := newTestScheduler(t)

	agents := newTestAgents()

	// 需要不可能满足的资源
	req := &SelectRequest{
		RequiredCPU: 100,
		RequiredMem: 100000,
	}

	result, err := scheduler.Select(agents, req)
	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "no available agent")
}

func TestSelectNoMatchingLabels(t *testing.T) {
	scheduler := newTestScheduler(t)

	agents := newTestAgents()

	// 不存在的标签
	req := &SelectRequest{
		Labels: map[string]string{"nonexistent": "value"},
	}

	result, err := scheduler.Select(agents, req)
	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "no available agent")
}

func TestFilterAvailable(t *testing.T) {
	scheduler := newTestScheduler(t)

	agents := newTestAgents()
	req := &SelectRequest{}

	available := scheduler.filterAvailable(agents, req)

	// 应该只有 agent-001 和 agent-002 (在线、心跳正常、未满)
	assert.Len(t, available, 2)

	agentIDs := make(map[string]bool)
	for _, a := range available {
		agentIDs[a.AgentID] = true
	}
	assert.True(t, agentIDs["agent-001"])
	assert.True(t, agentIDs["agent-002"])
}

func TestCalculateResourceScore(t *testing.T) {
	scheduler := newTestScheduler(t)

	agent := &AgentInfo{
		AgentID:       "test-agent",
		Status:        "online",
		MaxDevices:    50,
		DeviceCount:   10,
		LastHeartbeat: time.Now(),
		Resources: &AgentResources{
			CPUPercent:    30.0,
			MemoryPercent: 40.0,
		},
	}

	score := scheduler.calculateResourceScore(agent)

	// 容量得分: (50-10)/50 * 20 = 16
	// CPU 得分: (100-30)/100 * 30 = 21
	// 内存得分: (100-40)/100 * 30 = 18
	// 心跳得分: 20 (最近)
	// 总分: 16 + 21 + 18 + 20 = 75
	assert.InDelta(t, 75.0, score, 0.1)
}

func TestCalculateResourceScoreNoResources(t *testing.T) {
	scheduler := newTestScheduler(t)

	agent := &AgentInfo{
		AgentID:       "test-agent",
		Status:        "online",
		MaxDevices:    50,
		DeviceCount:   10,
		LastHeartbeat: time.Now(),
		Resources:     nil, // 无资源信息
	}

	score := scheduler.calculateResourceScore(agent)

	// 容量得分: (50-10)/50 * 20 = 16
	// CPU 得分: 15 (无资源信息，给一半)
	// 内存得分: 15 (无资源信息，给一半)
	// 心跳得分: 20
	// 总分: 16 + 15 + 15 + 20 = 66
	assert.InDelta(t, 66.0, score, 0.1)
}

func TestCalculateWeightedScore(t *testing.T) {
	scheduler := newTestScheduler(t)

	agent := &AgentInfo{
		AgentID:       "test-agent",
		Status:        "online",
		MaxDevices:    50,
		DeviceCount:   10,
		LastHeartbeat: time.Now(),
		Labels:        map[string]string{"region": "cn-east"},
		Resources: &AgentResources{
			CPUPercent:    30.0,
			MemoryPercent: 40.0,
		},
	}

	req := &SelectRequest{
		Labels: map[string]string{"region": "cn-east"},
	}

	score := scheduler.calculateWeightedScore(agent, req)

	// 容量权重 40%: (50-10)/50 * 40 = 32
	// 资源权重 40%: (100-30)/100*20 + (100-40)/100*20 = 14 + 12 = 26
	// 标签权重 20%: 1/1 * 20 = 20 (完全匹配)
	// 总分: 32 + 26 + 20 = 78
	assert.InDelta(t, 78.0, score, 0.1)
}

func TestSetStrategy(t *testing.T) {
	scheduler := newTestScheduler(t)

	// 初始策略
	assert.Equal(t, StrategyResourceAware, scheduler.GetStrategy())

	// 更改策略
	scheduler.SetStrategy(StrategyRoundRobin)
	assert.Equal(t, StrategyRoundRobin, scheduler.GetStrategy())

	// 再次更改
	scheduler.SetStrategy(StrategyWeighted)
	assert.Equal(t, StrategyWeighted, scheduler.GetStrategy())
}

func TestCalculateStats(t *testing.T) {
	scheduler := newTestScheduler(t)

	agents := newTestAgents()
	stats := scheduler.CalculateStats(agents)

	assert.Equal(t, 5, stats.TotalAgents)
	assert.Equal(t, 3, stats.OnlineAgents)  // agent-001, agent-002, agent-005 (心跳超时的 agent-003 被视为离线)
	assert.Equal(t, 2, stats.OfflineAgents) // agent-003 (心跳超时), agent-004
	assert.Equal(t, 68, stats.TotalDevices) // 5 + 10 + 3 + 0 + 50
	assert.Equal(t, 63, stats.RunningDevices) // 3 + 8 + 2 + 0 + 50
}

func TestCheckResources(t *testing.T) {
	scheduler := newTestScheduler(t)

	agent := &AgentInfo{
		Resources: &AgentResources{
			CPUCores:   8,
			MemoryMB:   16384,
			UsedCPU:    2,
			UsedMemory: 4096,
		},
	}

	// 满足要求
	req := &SelectRequest{
		RequiredCPU: 4,
		RequiredMem: 8192,
	}
	assert.True(t, scheduler.checkResources(agent, req))

	// CPU 不满足
	req = &SelectRequest{
		RequiredCPU: 10,
		RequiredMem: 8192,
	}
	assert.False(t, scheduler.checkResources(agent, req))

	// 内存不满足
	req = &SelectRequest{
		RequiredCPU: 4,
		RequiredMem: 20000,
	}
	assert.False(t, scheduler.checkResources(agent, req))

	// 无资源信息时默认满足
	agentNoRes := &AgentInfo{Resources: nil}
	req = &SelectRequest{RequiredCPU: 100, RequiredMem: 100000}
	assert.True(t, scheduler.checkResources(agentNoRes, req))
}

// 基准测试
func BenchmarkSelectResourceAware(b *testing.B) {
	logger := zap.NewNop()
	config := DefaultConfig()
	scheduler := NewScheduler(config, logger)

	agents := newTestAgents()
	req := &SelectRequest{}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		scheduler.Select(agents, req)
	}
}

func BenchmarkSelectRoundRobin(b *testing.B) {
	logger := zap.NewNop()
	config := DefaultConfig()
	config.Strategy = StrategyRoundRobin
	scheduler := NewScheduler(config, logger)

	agents := newTestAgents()
	req := &SelectRequest{}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		scheduler.Select(agents, req)
	}
}

func BenchmarkCalculateResourceScore(b *testing.B) {
	logger := zap.NewNop()
	config := DefaultConfig()
	scheduler := NewScheduler(config, logger)

	agent := &AgentInfo{
		MaxDevices:    50,
		DeviceCount:   10,
		LastHeartbeat: time.Now(),
		Resources: &AgentResources{
			CPUPercent:    30.0,
			MemoryPercent: 40.0,
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		scheduler.calculateResourceScore(agent)
	}
}
