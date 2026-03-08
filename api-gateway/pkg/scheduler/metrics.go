// Package scheduler Agent 调度器指标
package scheduler

import (
	"sync"

	"github.com/prometheus/client_golang/prometheus"
)

// Metrics 调度器指标
type Metrics struct {
	// 调度次数
	ScheduleTotal *prometheus.CounterVec
	// 调度成功次数
	ScheduleSuccess *prometheus.CounterVec
	// 调度失败次数
	ScheduleFailures *prometheus.CounterVec
	// 调度延迟
	ScheduleDuration *prometheus.HistogramVec
	// 当前策略
	CurrentStrategy *prometheus.GaugeVec
	// Agent 得分
	AgentScore *prometheus.GaugeVec
	// 在线 Agent 数量
	OnlineAgents prometheus.Gauge
	// 离线 Agent 数量
	OfflineAgents prometheus.Gauge
	// 总设备数
	TotalDevices prometheus.Gauge
	// 运行设备数
	RunningDevices prometheus.Gauge
}

var (
	metrics     *Metrics
	metricsOnce sync.Once
)

// InitMetrics 初始化指标
func InitMetrics() *Metrics {
	metricsOnce.Do(func() {
		metrics = &Metrics{
			ScheduleTotal: prometheus.NewCounterVec(
				prometheus.CounterOpts{
					Name: "cloudphone_scheduler_schedule_total",
					Help: "Total number of schedule attempts",
				},
				[]string{"strategy"},
			),
			ScheduleSuccess: prometheus.NewCounterVec(
				prometheus.CounterOpts{
					Name: "cloudphone_scheduler_schedule_success_total",
					Help: "Total number of successful schedules",
				},
				[]string{"strategy", "agent_id"},
			),
			ScheduleFailures: prometheus.NewCounterVec(
				prometheus.CounterOpts{
					Name: "cloudphone_scheduler_schedule_failures_total",
					Help: "Total number of failed schedules",
				},
				[]string{"strategy", "reason"},
			),
			ScheduleDuration: prometheus.NewHistogramVec(
				prometheus.HistogramOpts{
					Name:    "cloudphone_scheduler_schedule_duration_seconds",
					Help:    "Duration of schedule operations",
					Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1},
				},
				[]string{"strategy"},
			),
			CurrentStrategy: prometheus.NewGaugeVec(
				prometheus.GaugeOpts{
					Name: "cloudphone_scheduler_current_strategy",
					Help: "Current scheduler strategy (1=least_devices, 2=resource_aware, 3=round_robin, 4=weighted)",
				},
				[]string{"strategy"},
			),
			AgentScore: prometheus.NewGaugeVec(
				prometheus.GaugeOpts{
					Name: "cloudphone_scheduler_agent_score",
					Help: "Score of each agent during scheduling",
				},
				[]string{"agent_id", "strategy"},
			),
			OnlineAgents: prometheus.NewGauge(
				prometheus.GaugeOpts{
					Name: "cloudphone_scheduler_online_agents",
					Help: "Number of online agents",
				},
			),
			OfflineAgents: prometheus.NewGauge(
				prometheus.GaugeOpts{
					Name: "cloudphone_scheduler_offline_agents",
					Help: "Number of offline agents",
				},
			),
			TotalDevices: prometheus.NewGauge(
				prometheus.GaugeOpts{
					Name: "cloudphone_scheduler_total_devices",
					Help: "Total number of devices across all agents",
				},
			),
			RunningDevices: prometheus.NewGauge(
				prometheus.GaugeOpts{
					Name: "cloudphone_scheduler_running_devices",
					Help: "Number of running devices",
				},
			),
		}

		// 注册指标
		prometheus.MustRegister(
			metrics.ScheduleTotal,
			metrics.ScheduleSuccess,
			metrics.ScheduleFailures,
			metrics.ScheduleDuration,
			metrics.CurrentStrategy,
			metrics.AgentScore,
			metrics.OnlineAgents,
			metrics.OfflineAgents,
			metrics.TotalDevices,
			metrics.RunningDevices,
		)
	})

	return metrics
}

// GetMetrics 获取指标实例
func GetMetrics() *Metrics {
	if metrics == nil {
		return InitMetrics()
	}
	return metrics
}

// RecordSchedule 记录调度
func (m *Metrics) RecordSchedule(strategy Strategy, success bool, agentID string, duration float64) {
	m.ScheduleTotal.WithLabelValues(string(strategy)).Inc()

	if success {
		m.ScheduleSuccess.WithLabelValues(string(strategy), agentID).Inc()
	} else {
		m.ScheduleFailures.WithLabelValues(string(strategy), "no_agent").Inc()
	}

	m.ScheduleDuration.WithLabelValues(string(strategy)).Observe(duration)
}

// RecordScheduleFailure 记录调度失败
func (m *Metrics) RecordScheduleFailure(strategy Strategy, reason string) {
	m.ScheduleTotal.WithLabelValues(string(strategy)).Inc()
	m.ScheduleFailures.WithLabelValues(string(strategy), reason).Inc()
}

// SetCurrentStrategy 设置当前策略
func (m *Metrics) SetCurrentStrategy(strategy Strategy) {
	// 先清除所有策略
	m.CurrentStrategy.Reset()
	// 设置当前策略
	m.CurrentStrategy.WithLabelValues(string(strategy)).Set(1)
}

// SetAgentScore 设置 Agent 得分
func (m *Metrics) SetAgentScore(agentID string, strategy Strategy, score float64) {
	m.AgentScore.WithLabelValues(agentID, string(strategy)).Set(score)
}

// UpdateAgentStats 更新 Agent 统计
func (m *Metrics) UpdateAgentStats(stats *AgentStats) {
	m.OnlineAgents.Set(float64(stats.OnlineAgents))
	m.OfflineAgents.Set(float64(stats.OfflineAgents))
	m.TotalDevices.Set(float64(stats.TotalDevices))
	m.RunningDevices.Set(float64(stats.RunningDevices))
}

// Describe 实现 prometheus.Collector 接口
func (m *Metrics) Describe(ch chan<- *prometheus.Desc) {
	m.ScheduleTotal.Describe(ch)
	m.ScheduleSuccess.Describe(ch)
	m.ScheduleFailures.Describe(ch)
	m.ScheduleDuration.Describe(ch)
	m.CurrentStrategy.Describe(ch)
	m.AgentScore.Describe(ch)
	m.OnlineAgents.Describe(ch)
	m.OfflineAgents.Describe(ch)
	m.TotalDevices.Describe(ch)
	m.RunningDevices.Describe(ch)
}

// Collect 实现 prometheus.Collector 接口
func (m *Metrics) Collect(ch chan<- prometheus.Metric) {
	m.ScheduleTotal.Collect(ch)
	m.ScheduleSuccess.Collect(ch)
	m.ScheduleFailures.Collect(ch)
	m.ScheduleDuration.Collect(ch)
	m.CurrentStrategy.Collect(ch)
	m.AgentScore.Collect(ch)
	m.OnlineAgents.Collect(ch)
	m.OfflineAgents.Collect(ch)
	m.TotalDevices.Collect(ch)
	m.RunningDevices.Collect(ch)
}
