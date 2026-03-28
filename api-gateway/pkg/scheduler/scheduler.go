// Package scheduler Agent 调度器
// 支持多种调度策略：最少设备、资源感知、标签匹配
package scheduler

import (
	"fmt"
	"math"
	"sort"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.uber.org/zap"
)

// Strategy 调度策略
type Strategy string

const (
	StrategyLeastDevices  Strategy = "least_devices"  // 最少设备数
	StrategyResourceAware Strategy = "resource_aware" // 资源感知
	StrategyRoundRobin    Strategy = "round_robin"    // 轮询
	StrategyWeighted      Strategy = "weighted"       // 加权
)

// AgentInfo Agent 信息 (用于调度)
type AgentInfo struct {
	AgentID       string                 `json:"agent_id"`
	Name          string                 `json:"name"`
	Status        string                 `json:"status"`
	MaxDevices    int                    `json:"max_devices"`
	DeviceCount   int                    `json:"device_count"`
	RunningCount  int                    `json:"running_count"`
	LastHeartbeat time.Time              `json:"last_heartbeat"`
	Labels        map[string]interface{} `json:"labels"`
	Resources     *AgentResources        `json:"resources"`
}

// AgentResources Agent 资源信息
type AgentResources struct {
	CPUCores      int     `json:"cpu_cores"`
	MemoryMB      int     `json:"memory_mb"`
	UsedCPU       int     `json:"used_cpu"`
	UsedMemory    int     `json:"used_memory"`
	CPUPercent    float64 `json:"cpu_percent"`
	MemoryPercent float64 `json:"memory_percent"`
	DiskPercent   float64 `json:"disk_percent"`
}

// Config 调度器配置
type Config struct {
	Strategy           Strategy
	HeartbeatTimeout   time.Duration // 心跳超时时间
	MaxDevicesPerAgent int           // 每个 Agent 最大设备数 (默认值)
	ResourceWeights    ResourceWeights
}

// ResourceWeights 资源权重配置
type ResourceWeights struct {
	CPUScore      float64 // CPU 权重 (0-40)
	MemoryScore   float64 // 内存权重 (0-40)
	CapacityScore float64 // 容量权重 (0-20)
}

// DefaultConfig 默认配置
func DefaultConfig() Config {
	return Config{
		Strategy:           StrategyResourceAware,
		HeartbeatTimeout:   60 * time.Second,
		MaxDevicesPerAgent: 50,
		ResourceWeights: ResourceWeights{
			CPUScore:      30,
			MemoryScore:   30,
			CapacityScore: 20,
		},
	}
}

// SelectRequest 选择请求
type SelectRequest struct {
	UserID      primitive.ObjectID
	Labels      map[string]string // 要求的标签
	RequiredCPU int               // 要求的 CPU
	RequiredMem int               // 要求的内存
}

// SelectResult 选择结果
type SelectResult struct {
	Agent      *AgentInfo
	Score      float64
	Strategy   Strategy
	SelectTime time.Time
}

// Scheduler Agent 调度器
type Scheduler struct {
	config Config
	logger *zap.Logger

	// 轮询计数器
	roundRobinIndex int
	roundRobinLock  sync.Mutex
}

// NewScheduler 创建调度器
func NewScheduler(config Config, logger *zap.Logger) *Scheduler {
	return &Scheduler{
		config: config,
		logger: logger,
	}
}

// Select 从 Agent 列表中选择最佳 Agent
func (s *Scheduler) Select(agents []*AgentInfo, req *SelectRequest) (*SelectResult, error) {
	// 过滤可用 Agent
	available := s.filterAvailable(agents, req)

	// 如果没有匹配标签的 Agent，回退到忽略标签
	if len(available) == 0 && len(req.Labels) > 0 {
		// 创建不带标签的请求副本
		reqNoLabels := &SelectRequest{
			UserID:      req.UserID,
			Labels:      nil, // 忽略标签
			RequiredCPU: req.RequiredCPU,
			RequiredMem: req.RequiredMem,
		}
		available = s.filterAvailable(agents, reqNoLabels)
		if s.logger != nil {
			s.logger.Warn("No agent matched labels, falling back to ignore labels",
				zap.Any("requested_labels", req.Labels),
				zap.Int("available_agents", len(available)),
			)
		}
	}

	if len(available) == 0 {
		return nil, fmt.Errorf("no available agent")
	}

	// 根据策略选择
	var selected *AgentInfo
	var score float64

	switch s.config.Strategy {
	case StrategyLeastDevices:
		selected, score = s.selectLeastDevices(available)

	case StrategyResourceAware:
		selected, score = s.selectResourceAware(available)

	case StrategyRoundRobin:
		selected, score = s.selectRoundRobin(available)

	case StrategyWeighted:
		selected, score = s.selectWeighted(available, req)

	default:
		selected, score = s.selectResourceAware(available)
	}

	if selected == nil {
		return nil, fmt.Errorf("no suitable agent found")
	}

	if s.logger != nil {
		s.logger.Info("Agent selected",
			zap.String("agent_id", selected.AgentID),
			zap.String("strategy", string(s.config.Strategy)),
			zap.Float64("score", score),
			zap.Int("device_count", selected.DeviceCount),
		)
	}

	return &SelectResult{
		Agent:      selected,
		Score:      score,
		Strategy:   s.config.Strategy,
		SelectTime: time.Now(),
	}, nil
}

// filterAvailable 过滤可用的 Agent
func (s *Scheduler) filterAvailable(agents []*AgentInfo, req *SelectRequest) []*AgentInfo {
	var available []*AgentInfo
	threshold := time.Now().Add(-s.config.HeartbeatTimeout)

	if s.logger != nil {
		s.logger.Debug("filterAvailable: starting filter",
			zap.Int("total_agents", len(agents)),
			zap.Time("threshold", threshold),
			zap.Any("requested_labels", req.Labels),
		)
	}

	for _, agent := range agents {
		// 检查状态
		if agent.Status != "online" {
			if s.logger != nil {
				s.logger.Debug("filterAvailable: agent not online", zap.String("agent_id", agent.AgentID), zap.String("status", agent.Status))
			}
			continue
		}

		// 检查心跳
		if agent.LastHeartbeat.Before(threshold) {
			if s.logger != nil {
				s.logger.Debug("filterAvailable: agent heartbeat timeout",
					zap.String("agent_id", agent.AgentID),
					zap.Time("last_heartbeat", agent.LastHeartbeat),
					zap.Time("threshold", threshold),
				)
			}
			continue
		}

		// 检查容量
		maxDevices := agent.MaxDevices
		if maxDevices == 0 {
			maxDevices = s.config.MaxDevicesPerAgent
		}
		if agent.DeviceCount >= maxDevices {
			if s.logger != nil {
				s.logger.Debug("filterAvailable: agent at capacity", zap.String("agent_id", agent.AgentID), zap.Int("device_count", agent.DeviceCount), zap.Int("max_devices", maxDevices))
			}
			continue
		}

		// 检查标签
		if len(req.Labels) > 0 {
			match := true
			for k, v := range req.Labels {
				if agent.Labels == nil {
					match = false
					break
				}
				agentVal, ok := agent.Labels[k]
				if !ok {
					match = false
					break
				}
				// 将 interface{} 值转换为字符串进行比较
				if fmt.Sprintf("%v", agentVal) != v {
					match = false
					break
				}
			}
			if !match {
				if s.logger != nil {
					s.logger.Debug("filterAvailable: agent labels mismatch", zap.String("agent_id", agent.AgentID), zap.Any("agent_labels", agent.Labels), zap.Any("requested_labels", req.Labels))
				}
				continue
			}
		}

		// 检查资源
		if req.RequiredCPU > 0 || req.RequiredMem > 0 {
			if !s.checkResources(agent, req) {
				continue
			}
		}

		available = append(available, agent)
	}

	return available
}

// checkResources 检查资源是否足够
func (s *Scheduler) checkResources(agent *AgentInfo, req *SelectRequest) bool {
	if agent.Resources == nil {
		return true
	}

	// 检查 CPU
	if req.RequiredCPU > 0 {
		availableCPU := agent.Resources.CPUCores - agent.Resources.UsedCPU
		if availableCPU < req.RequiredCPU {
			return false
		}
	}

	// 检查内存
	if req.RequiredMem > 0 {
		availableMem := agent.Resources.MemoryMB - agent.Resources.UsedMemory
		if availableMem < req.RequiredMem {
			return false
		}
	}

	return true
}

// selectLeastDevices 最少设备数策略
func (s *Scheduler) selectLeastDevices(agents []*AgentInfo) (*AgentInfo, float64) {
	var selected *AgentInfo
	minDevices := math.MaxInt32

	for _, agent := range agents {
		if agent.DeviceCount < minDevices {
			minDevices = agent.DeviceCount
			selected = agent
		}
	}

	if selected == nil {
		return nil, 0
	}

	// 计算得分
	maxDevices := selected.MaxDevices
	if maxDevices == 0 {
		maxDevices = s.config.MaxDevicesPerAgent
	}
	score := 100 - float64(selected.DeviceCount)/float64(maxDevices)*100

	return selected, score
}

// selectResourceAware 资源感知策略
func (s *Scheduler) selectResourceAware(agents []*AgentInfo) (*AgentInfo, float64) {
	var selected *AgentInfo
	bestScore := -1.0

	for _, agent := range agents {
		score := s.calculateResourceScore(agent)
		if score > bestScore {
			bestScore = score
			selected = agent
		}
	}

	return selected, bestScore
}

// calculateResourceScore 计算资源得分
func (s *Scheduler) calculateResourceScore(agent *AgentInfo) float64 {
	var score float64
	weights := s.config.ResourceWeights

	// 1. 容量得分 (0-20)
	maxDevices := agent.MaxDevices
	if maxDevices == 0 {
		maxDevices = s.config.MaxDevicesPerAgent
	}
	capacityRatio := float64(maxDevices-agent.DeviceCount) / float64(maxDevices)
	score += capacityRatio * weights.CapacityScore

	// 2. CPU 得分 (0-30)
	if agent.Resources != nil {
		cpuScore := (100 - agent.Resources.CPUPercent) / 100 * weights.CPUScore
		score += cpuScore

		// 3. 内存得分 (0-30)
		memScore := (100 - agent.Resources.MemoryPercent) / 100 * weights.MemoryScore
		score += memScore
	} else {
		// 没有资源信息，给一半分数
		score += weights.CPUScore * 0.5
		score += weights.MemoryScore * 0.5
	}

	// 4. 新近心跳加分 (0-20)
	heartbeatAge := time.Since(agent.LastHeartbeat)
	if heartbeatAge < 10*time.Second {
		score += 20
	} else if heartbeatAge < 30*time.Second {
		score += 10
	} else {
		score += 5
	}

	return score
}

// selectRoundRobin 轮询策略
func (s *Scheduler) selectRoundRobin(agents []*AgentInfo) (*AgentInfo, float64) {
	if len(agents) == 0 {
		return nil, 0
	}

	s.roundRobinLock.Lock()
	defer s.roundRobinLock.Unlock()

	selected := agents[s.roundRobinIndex%len(agents)]
	s.roundRobinIndex++

	score := 100.0 / float64(len(agents))

	return selected, score
}

// selectWeighted 加权策略
func (s *Scheduler) selectWeighted(agents []*AgentInfo, req *SelectRequest) (*AgentInfo, float64) {
	type agentScore struct {
		agent *AgentInfo
		score float64
	}

	scores := make([]agentScore, 0, len(agents))

	for _, agent := range agents {
		score := s.calculateWeightedScore(agent, req)
		scores = append(scores, agentScore{agent: agent, score: score})
	}

	// 按分数排序
	sort.Slice(scores, func(i, j int) bool {
		return scores[i].score > scores[j].score
	})

	if len(scores) == 0 {
		return nil, 0
	}

	return scores[0].agent, scores[0].score
}

// calculateWeightedScore 计算加权得分
func (s *Scheduler) calculateWeightedScore(agent *AgentInfo, req *SelectRequest) float64 {
	var score float64

	// 1. 容量权重 40%
	maxDevices := agent.MaxDevices
	if maxDevices == 0 {
		maxDevices = s.config.MaxDevicesPerAgent
	}
	capacityScore := float64(maxDevices-agent.DeviceCount) / float64(maxDevices) * 40
	score += capacityScore

	// 2. 资源权重 40%
	if agent.Resources != nil {
		resourceScore := (100-agent.Resources.CPUPercent)/100*20 + (100-agent.Resources.MemoryPercent)/100*20
		score += resourceScore
	} else {
		score += 20 // 默认给一半
	}

	// 3. 标签匹配权重 20%
	if len(req.Labels) > 0 && len(agent.Labels) > 0 {
		matchCount := 0
		for k, v := range req.Labels {
			if agent.Labels[k] == v {
				matchCount++
			}
		}
		labelScore := float64(matchCount) / float64(len(req.Labels)) * 20
		score += labelScore
	} else {
		score += 10 // 没有标签要求，给一半
	}

	return score
}

// SetStrategy 设置调度策略
func (s *Scheduler) SetStrategy(strategy Strategy) {
	s.config.Strategy = strategy
	if s.logger != nil {
		s.logger.Info("Scheduler strategy changed", zap.String("strategy", string(strategy)))
	}
}

// GetStrategy 获取当前策略
func (s *Scheduler) GetStrategy() Strategy {
	return s.config.Strategy
}

// AgentStats Agent 统计
type AgentStats struct {
	TotalAgents    int            `json:"total_agents"`
	OnlineAgents   int            `json:"online_agents"`
	OfflineAgents  int            `json:"offline_agents"`
	TotalDevices   int            `json:"total_devices"`
	RunningDevices int            `json:"running_devices"`
	ByRegion       map[string]int `json:"by_region"`
}

// CalculateStats 计算统计信息
func (s *Scheduler) CalculateStats(agents []*AgentInfo) *AgentStats {
	threshold := time.Now().Add(-s.config.HeartbeatTimeout)

	stats := &AgentStats{
		TotalAgents: len(agents),
		ByRegion:    make(map[string]int),
	}

	for _, agent := range agents {
		if agent.Status == "online" && agent.LastHeartbeat.After(threshold) {
			stats.OnlineAgents++
		} else {
			stats.OfflineAgents++
		}

		stats.TotalDevices += agent.DeviceCount
		stats.RunningDevices += agent.RunningCount

		// 按区域统计
		if region, ok := agent.Labels["region"]; ok {
			if regionStr, ok := region.(string); ok {
				stats.ByRegion[regionStr]++
			} else {
				stats.ByRegion[fmt.Sprintf("%v", region)]++
			}
		}
	}

	return stats
}
