package service

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.uber.org/zap"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/repository"
	"github.com/cloudphone/api-gateway/pkg/scheduler"
)

// AgentService Agent 服务
type AgentService struct {
	repo      *repository.AgentRepository
	scheduler *scheduler.Scheduler
	logger    *zap.Logger
}

// NewAgentService 创建 Agent 服务
func NewAgentService(repo *repository.AgentRepository, logger *zap.Logger) *AgentService {
	// 使用默认配置创建调度器
	schedCfg := scheduler.DefaultConfig()
	sched := scheduler.NewScheduler(schedCfg, logger)

	return &AgentService{
		repo:      repo,
		scheduler: sched,
		logger:    logger,
	}
}

// NewAgentServiceWithScheduler 创建带自定义调度器的 Agent 服务
func NewAgentServiceWithScheduler(repo *repository.AgentRepository, sched *scheduler.Scheduler, logger *zap.Logger) *AgentService {
	return &AgentService{
		repo:      repo,
		scheduler: sched,
		logger:    logger,
	}
}

// AgentHeartbeat 心跳数据
type AgentHeartbeat struct {
	AgentID      string                 `json:"agent_id"`
	Status       string                 `json:"status"`
	DeviceCount  int                    `json:"device_count"`
	RunningCount int                    `json:"running_count"`
	Timestamp    string                 `json:"timestamp"`
	Resources    map[string]interface{} `json:"resources"`
}

// RegisterAgent 注册或更新 Agent
func (s *AgentService) RegisterAgent(ctx context.Context, agent *model.Agent) error {
	now := time.Now()
	agent.UpdatedAt = now

	filter := bson.M{"agent_id": agent.AgentID}
	update := bson.M{
		"$set": bson.M{
			"name":           agent.Name,
			"host":           agent.Host,
			"port":           agent.Port,
			"status":         agent.Status,
			"max_devices":    agent.MaxDevices,
			"device_count":   agent.DeviceCount,
			"running_count":  agent.RunningCount,
			"version":        agent.Version,
			"last_heartbeat": agent.LastHeartbeat,
			"labels":         agent.Labels,
			"ip_address":     agent.IPAddress,
			"resources":      agent.Resources,
			"updated_at":     now,
		},
		"$setOnInsert": bson.M{
			"created_at": now,
		},
	}

	opts := options.Update().SetUpsert(true)
	_, err := s.repo.Collection().UpdateOne(ctx, filter, update, opts)
	if err != nil {
		s.logger.Error("Failed to register agent", zap.Error(err), zap.String("agent_id", agent.AgentID))
		return err
	}

	s.logger.Info("Agent registered", zap.String("agent_id", agent.AgentID))
	return nil
}

// UpdateHeartbeat 更新 Agent 心跳
func (s *AgentService) UpdateHeartbeat(ctx context.Context, heartbeat *AgentHeartbeat) error {
	timestamp, _ := time.Parse(time.RFC3339, heartbeat.Timestamp)
	if timestamp.IsZero() {
		timestamp = time.Now()
	}

	resources := s.parseResources(heartbeat.Resources)

	filter := bson.M{"agent_id": heartbeat.AgentID}
	update := bson.M{
		"$set": bson.M{
			"status":         "online",
			"device_count":   heartbeat.DeviceCount,
			"running_count":  heartbeat.RunningCount,
			"last_heartbeat": timestamp,
			"resources":      resources,
			"updated_at":     time.Now(),
		},
		"$setOnInsert": bson.M{
			"name":       heartbeat.AgentID,
			"created_at": time.Now(),
		},
	}

	opts := options.Update().SetUpsert(true)
	_, err := s.repo.Collection().UpdateOne(ctx, filter, update, opts)
	if err != nil {
		s.logger.Error("Failed to update heartbeat", zap.Error(err), zap.String("agent_id", heartbeat.AgentID))
		return err
	}

	return nil
}

// parseResources 解析资源信息
func (s *AgentService) parseResources(raw map[string]interface{}) *model.AgentResources {
	if raw == nil {
		return nil
	}

	res := &model.AgentResources{}

	if v, ok := raw["cpu_cores"].(int32); ok {
		res.CPUCores = int(v)
	}
	if v, ok := raw["cpu_cores"].(int); ok {
		res.CPUCores = v
	}
	if v, ok := raw["memory_mb"].(int32); ok {
		res.MemoryMB = int(v)
	}
	if v, ok := raw["memory_mb"].(int); ok {
		res.MemoryMB = v
	}
	if v, ok := raw["used_cpu"].(int32); ok {
		res.UsedCPU = int(v)
	}
	if v, ok := raw["used_cpu"].(int); ok {
		res.UsedCPU = v
	}
	if v, ok := raw["used_memory"].(int32); ok {
		res.UsedMemory = int(v)
	}
	if v, ok := raw["used_memory"].(int); ok {
		res.UsedMemory = v
	}
	if v, ok := raw["cpu_percent"].(float64); ok {
		res.CPUPercent = v
	}
	if v, ok := raw["memory_percent"].(float64); ok {
		res.MemoryPercent = v
	}
	if v, ok := raw["disk_percent"].(float64); ok {
		res.DiskPercent = v
	}

	return res
}

// UnregisterAgent 注销 Agent
func (s *AgentService) UnregisterAgent(ctx context.Context, agentID string) error {
	filter := bson.M{"agent_id": agentID}
	update := bson.M{
		"$set": bson.M{
			"status":     "offline",
			"updated_at": time.Now(),
		},
	}

	_, err := s.repo.Collection().UpdateOne(ctx, filter, update)
	if err != nil {
		s.logger.Error("Failed to unregister agent", zap.Error(err), zap.String("agent_id", agentID))
		return err
	}

	s.logger.Info("Agent unregistered", zap.String("agent_id", agentID))
	return nil
}

// GetAgent 获取 Agent 信息
func (s *AgentService) GetAgent(ctx context.Context, agentID string) (*model.Agent, error) {
	return s.repo.FindByAgentID(ctx, agentID)
}

// ListAgents 列出所有 Agent
func (s *AgentService) ListAgents(ctx context.Context, status string) ([]*model.Agent, error) {
	filter := bson.M{}
	if status != "" {
		filter["status"] = status
	}
	return s.repo.FindAll(ctx, filter)
}

// SelectBestAgent 选择最佳 Agent (使用调度器)
func (s *AgentService) SelectBestAgent(ctx context.Context) (*model.Agent, error) {
	return s.SelectBestAgentWithLabels(ctx, nil)
}

// SelectBestAgentWithLabels 根据标签选择最佳 Agent
func (s *AgentService) SelectBestAgentWithLabels(ctx context.Context, labels map[string]string) (*model.Agent, error) {
	// 获取所有在线 Agent
	agents, err := s.repo.FindAll(ctx, bson.M{"status": "online"})
	if err != nil {
		s.logger.Error("Failed to find agents", zap.Error(err))
		return nil, err
	}

	s.logger.Info("SelectBestAgentWithLabels: found agents from DB",
		zap.Int("count", len(agents)),
		zap.Any("labels", labels),
	)

	// 转换为调度器格式
	agentInfos := s.toSchedulerAgents(agents)

	s.logger.Info("SelectBestAgentWithLabels: converted to scheduler format",
		zap.Int("agent_infos_count", len(agentInfos)),
	)

	// 构建选择请求
	req := &scheduler.SelectRequest{
		Labels: labels,
	}

	// 使用调度器选择
	result, err := s.scheduler.Select(agentInfos, req)
	if err != nil {
		s.logger.Error("Scheduler select failed", zap.Error(err))
		return nil, err
	}

	// 查找对应的 Agent
	for _, agent := range agents {
		if agent.AgentID == result.Agent.AgentID {
			return agent, nil
		}
	}

	return nil, nil
}

// SelectBestAgentWithResources 根据资源需求选择最佳 Agent
func (s *AgentService) SelectBestAgentWithResources(ctx context.Context, req *scheduler.SelectRequest) (*model.Agent, *scheduler.SelectResult, error) {
	// 获取所有在线 Agent
	agents, err := s.repo.FindAll(ctx, bson.M{"status": "online"})
	if err != nil {
		return nil, nil, err
	}

	// 转换为调度器格式
	agentInfos := s.toSchedulerAgents(agents)

	// 使用调度器选择
	result, err := s.scheduler.Select(agentInfos, req)
	if err != nil {
		return nil, nil, err
	}

	// 查找对应的 Agent
	for _, agent := range agents {
		if agent.AgentID == result.Agent.AgentID {
			return agent, result, nil
		}
	}

	return nil, nil, nil
}

// toSchedulerAgents 转换为调度器格式
func (s *AgentService) toSchedulerAgents(agents []*model.Agent) []*scheduler.AgentInfo {
	result := make([]*scheduler.AgentInfo, 0, len(agents))

	for _, agent := range agents {
		info := &scheduler.AgentInfo{
			AgentID:       agent.AgentID,
			Name:          agent.Name,
			Status:        agent.Status,
			MaxDevices:    agent.MaxDevices,
			DeviceCount:   agent.DeviceCount,
			RunningCount:  agent.RunningCount,
			LastHeartbeat: agent.LastHeartbeat,
			Labels:        agent.Labels,
		}

		if agent.Resources != nil {
			info.Resources = &scheduler.AgentResources{
				CPUCores:      agent.Resources.CPUCores,
				MemoryMB:      agent.Resources.MemoryMB,
				UsedCPU:       agent.Resources.UsedCPU,
				UsedMemory:    agent.Resources.UsedMemory,
				CPUPercent:    agent.Resources.CPUPercent,
				MemoryPercent: agent.Resources.MemoryPercent,
				DiskPercent:   agent.Resources.DiskPercent,
			}
		}

		result = append(result, info)
	}

	return result
}

// SetSchedulerStrategy 设置调度策略
func (s *AgentService) SetSchedulerStrategy(strategy scheduler.Strategy) {
	s.scheduler.SetStrategy(strategy)
	s.logger.Info("Agent scheduler strategy changed", zap.String("strategy", string(strategy)))
}

// GetSchedulerStrategy 获取当前调度策略
func (s *AgentService) GetSchedulerStrategy() scheduler.Strategy {
	return s.scheduler.GetStrategy()
}

// GetAgentStats 获取 Agent 统计信息
func (s *AgentService) GetAgentStats(ctx context.Context) (*scheduler.AgentStats, error) {
	agents, err := s.repo.FindAll(ctx, bson.M{})
	if err != nil {
		return nil, err
	}

	agentInfos := s.toSchedulerAgents(agents)
	return s.scheduler.CalculateStats(agentInfos), nil
}

// MarkOfflineAgents 将超时的 Agent 标记为离线
func (s *AgentService) MarkOfflineAgents(ctx context.Context, timeout time.Duration) error {
	threshold := time.Now().Add(-timeout)
	filter := bson.M{
		"status":         "online",
		"last_heartbeat": bson.M{"$lt": threshold},
	}
	update := bson.M{
		"$set": bson.M{
			"status":     "offline",
			"updated_at": time.Now(),
		},
	}

	result, err := s.repo.Collection().UpdateMany(ctx, filter, update)
	if err != nil {
		return err
	}

	if result.ModifiedCount > 0 {
		s.logger.Info("Marked offline agents", zap.Int64("count", result.ModifiedCount))
	}

	return nil
}
