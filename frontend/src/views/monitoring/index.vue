<template>
  <div class="monitoring-container">
    <el-card shadow="hover">
      <template #header>
        <div class="card-header">
          <span>性能监控</span>
          <el-button type="primary" size="small" @click="refreshData">
            刷新数据
          </el-button>
        </div>
      </template>
      
      <div class="metrics-grid">
        <!-- CPU使用情况 -->
        <el-card class="metric-card">
          <template #header>
            <div class="metric-header">
              <span>CPU使用率</span>
              <span class="metric-value">{{ cpuUsage }}%</span>
            </div>
          </template>
          <div class="chart-container">
            <div ref="cpuChartRef" class="chart"></div>
          </div>
        </el-card>
        
        <!-- 内存使用情况 -->
        <el-card class="metric-card">
          <template #header>
            <div class="metric-header">
              <span>内存使用率</span>
              <span class="metric-value">{{ memoryUsage }}%</span>
            </div>
          </template>
          <div class="chart-container">
            <div ref="memoryChartRef" class="chart"></div>
          </div>
        </el-card>
        
        <!-- 网络使用情况 -->
        <el-card class="metric-card">
          <template #header>
            <div class="metric-header">
              <span>网络流量</span>
              <span class="metric-value">{{ networkUsage }} MB/s</span>
            </div>
          </template>
          <div class="chart-container">
            <div ref="networkChartRef" class="chart"></div>
          </div>
        </el-card>
        
        <!-- 设备连接状态 -->
        <el-card class="metric-card">
          <template #header>
            <div class="metric-header">
              <span>设备连接状态</span>
              <el-tag :type="connectionStatus === 'online' ? 'success' : 'danger'">
                {{ connectionStatus === 'online' ? '在线' : '离线' }}
              </el-tag>
            </div>
          </template>
          <div class="status-info">
            <el-descriptions :column="2" border>
              <el-descriptions-item label="设备数量">
                {{ totalDevices }}
              </el-descriptions-item>
              <el-descriptions-item label="在线设备">
                {{ onlineDevices }}
              </el-descriptions-item>
              <el-descriptions-item label="离线设备">
                {{ offlineDevices }}
              </el-descriptions-item>
              <el-descriptions-item label="连接率">
                {{ connectionRate }}%
              </el-descriptions-item>
            </el-descriptions>
          </div>
        </el-card>
        
        <!-- 系统健康度 -->
        <el-card class="metric-card">
          <template #header>
            <div class="metric-header">
              <span>系统健康度</span>
              <el-tag :type="healthStatus.type" effect="dark">
                {{ healthStatus.text }}
              </el-tag>
            </div>
          </template>
          <div class="health-gauge">
            <div ref="healthChartRef" class="gauge-chart"></div>
          </div>
        </el-card>
        
        <!-- 告警信息 -->
        <el-card class="metric-card">
          <template #header>
            <div class="metric-header">
              <span>告警信息</span>
              <el-badge :value="alerts.length" :max="99" type="danger" />
            </div>
          </template>
          <div class="alerts-container">
            <el-empty v-if="alerts.length === 0" description="暂无告警" />
            <el-timeline v-else>
              <el-timeline-item
                v-for="alert in alerts"
                :key="alert.id"
                :type="alert.type"
                :timestamp="alert.timestamp"
              >
                <el-card>
                  <h4>{{ alert.title }}</h4>
                  <p>{{ alert.message }}</p>
                </el-card>
              </el-timeline-item>
            </el-timeline>
          </div>
        </el-card>
      </div>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted, watch } from 'vue'
import * as echarts from 'echarts'

// 性能数据
const cpuUsage = ref(0)
const memoryUsage = ref(0)
const networkUsage = ref(0)
const connectionStatus = ref('online')
const totalDevices = ref(10)
const onlineDevices = ref(8)
const offlineDevices = ref(2)
const connectionRate = ref(80)
const healthStatus = ref({ type: 'success', text: '健康' })
const alerts = ref([])

// 图表引用
const cpuChartRef = ref(null)
const memoryChartRef = ref(null)
const networkChartRef = ref(null)
const healthChartRef = ref(null)

// 图表实例
let cpuChart = null
let memoryChart = null
let networkChart = null
let healthChart = null

// 定时器引用（供 onUnmounted 清理）
let refreshInterval: ReturnType<typeof setInterval> | null = null

// 历史数据
const cpuData = ref([])
const memoryData = ref([])
const networkData = ref([])
const timeData = ref([])

// 告警阈值
const thresholds = {
  cpu: 80,
  memory: 85,
  network: 100
}

// 告警自增ID计数器
let alertIdCounter = 0
function nextAlertId(): number {
  return ++alertIdCounter
}

// 模拟获取性能数据
const fetchPerformanceData = () => {
  // 模拟CPU使用率
  const newCpu = Math.floor(Math.random() * 100)
  cpuUsage.value = newCpu
  
  // 模拟内存使用率
  const newMemory = Math.floor(Math.random() * 100)
  memoryUsage.value = newMemory
  
  // 模拟网络使用率
  const newNetwork = (Math.random() * 150).toFixed(2)
  networkUsage.value = parseFloat(newNetwork)
  
  // 模拟设备连接状态
  totalDevices.value = 10
  onlineDevices.value = Math.floor(Math.random() * 10) + 1
  offlineDevices.value = totalDevices.value - onlineDevices.value
  connectionRate.value = Math.floor((onlineDevices.value / totalDevices.value) * 100)
  
  // 计算系统健康度
  const healthScore = Math.floor(
    (100 - newCpu) * 0.3 + 
    (100 - newMemory) * 0.3 + 
    connectionRate.value * 0.4
  )
  
  if (healthScore >= 80) {
    healthStatus.value = { type: 'success', text: '健康' }
  } else if (healthScore >= 60) {
    healthStatus.value = { type: 'warning', text: '警告' }
  } else {
    healthStatus.value = { type: 'danger', text: '危险' }
  }
  
  // 检查告警
  checkAlerts(newCpu, newMemory, parseFloat(newNetwork))
  
  // 更新历史数据
  updateHistoryData(newCpu, newMemory, parseFloat(newNetwork))
  
  // 更新图表
  updateCharts()
}

// 检查告警
const checkAlerts = (cpu, memory, network) => {
  const now = new Date().toLocaleString()
  
  if (cpu > thresholds.cpu) {
    alerts.value.unshift({
      id: nextAlertId(),
      type: 'danger',
      title: 'CPU使用率过高',
      message: `CPU使用率达到 ${cpu}%，超过阈值 ${thresholds.cpu}%`,
      timestamp: now
    })
  }
  
  if (memory > thresholds.memory) {
    alerts.value.unshift({
      id: nextAlertId(),
      type: 'danger',
      title: '内存使用率过高',
      message: `内存使用率达到 ${memory}%，超过阈值 ${thresholds.memory}%`,
      timestamp: now
    })
  }
  
  if (network > thresholds.network) {
    alerts.value.unshift({
      id: nextAlertId(),
      type: 'warning',
      title: '网络流量过高',
      message: `网络流量达到 ${network} MB/s，超过阈值 ${thresholds.network} MB/s`,
      timestamp: now
    })
  }
  
  if (connectionRate.value < 70) {
    alerts.value.unshift({
      id: nextAlertId(),
      type: 'warning',
      title: '设备连接率过低',
      message: `设备连接率仅为 ${connectionRate.value}%，可能存在网络问题`,
      timestamp: now
    })
  }
  
  // 限制告警数量（使用 splice 保持响应式）
  while (alerts.value.length > 10) {
    alerts.value.pop()
  }
}

// 更新历史数据
const updateHistoryData = (cpu, memory, network) => {
  const now = new Date().toLocaleTimeString()
  
  timeData.value.push(now)
  cpuData.value.push(cpu)
  memoryData.value.push(memory)
  networkData.value.push(network)
  
  // 保持数据点数量为10
  if (timeData.value.length > 10) {
    timeData.value.shift()
    cpuData.value.shift()
    memoryData.value.shift()
    networkData.value.shift()
  }
}

// 初始化图表
const initCharts = () => {
  // 初始化CPU图表
  if (cpuChartRef.value) {
    cpuChart = echarts.init(cpuChartRef.value)
  }
  
  // 初始化内存图表
  if (memoryChartRef.value) {
    memoryChart = echarts.init(memoryChartRef.value)
  }
  
  // 初始化网络图表
  if (networkChartRef.value) {
    networkChart = echarts.init(networkChartRef.value)
  }
  
  // 初始化健康度图表
  if (healthChartRef.value) {
    healthChart = echarts.init(healthChartRef.value)
  }
  
  updateCharts()
}

// 更新图表
const updateCharts = () => {
  // 更新CPU图表
  if (cpuChart) {
    cpuChart.setOption({
      tooltip: {
        trigger: 'axis'
      },
      xAxis: {
        type: 'category',
        data: timeData.value
      },
      yAxis: {
        type: 'value',
        max: 100
      },
      series: [{
        data: cpuData.value,
        type: 'line',
        smooth: true,
        itemStyle: {
          color: '#409EFF'
        },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: 'rgba(64, 158, 255, 0.5)' },
            { offset: 1, color: 'rgba(64, 158, 255, 0.1)' }
          ])
        }
      }]
    })
  }
  
  // 更新内存图表
  if (memoryChart) {
    memoryChart.setOption({
      tooltip: {
        trigger: 'axis'
      },
      xAxis: {
        type: 'category',
        data: timeData.value
      },
      yAxis: {
        type: 'value',
        max: 100
      },
      series: [{
        data: memoryData.value,
        type: 'line',
        smooth: true,
        itemStyle: {
          color: '#67C23A'
        },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: 'rgba(103, 194, 58, 0.5)' },
            { offset: 1, color: 'rgba(103, 194, 58, 0.1)' }
          ])
        }
      }]
    })
  }
  
  // 更新网络图表
  if (networkChart) {
    networkChart.setOption({
      tooltip: {
        trigger: 'axis'
      },
      xAxis: {
        type: 'category',
        data: timeData.value
      },
      yAxis: {
        type: 'value'
      },
      series: [{
        data: networkData.value,
        type: 'line',
        smooth: true,
        itemStyle: {
          color: '#E6A23C'
        },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: 'rgba(230, 162, 60, 0.5)' },
            { offset: 1, color: 'rgba(230, 162, 60, 0.1)' }
          ])
        }
      }]
    })
  }
  
  // 更新健康度图表
  if (healthChart) {
    const healthScore = Math.floor(
      (100 - cpuUsage.value) * 0.3 + 
      (100 - memoryUsage.value) * 0.3 + 
      connectionRate.value * 0.4
    )
    
    healthChart.setOption({
      series: [{
        type: 'gauge',
        startAngle: 180,
        endAngle: 0,
        radius: '100%',
        pointer: {
          show: true
        },
        progress: {
          show: true,
          overlap: false,
          roundCap: true,
          clip: false,
          itemStyle: {
            color: healthScore >= 80 ? '#67C23A' : healthScore >= 60 ? '#E6A23C' : '#F56C6C'
          }
        },
        axisLine: {
          lineStyle: {
            width: 20
          }
        },
        splitLine: {
          show: false
        },
        axisTick: {
          show: false
        },
        axisLabel: {
          show: false
        },
        data: [{
          value: healthScore,
          name: '健康度',
          title: {
            show: false
          },
          detail: {
            valueAnimation: true,
            fontSize: 24,
            offsetCenter: [0, 0],
            formatter: '{value}%'
          }
        }]
      }]
    })
  }
}

// 刷新数据
const refreshData = () => {
  fetchPerformanceData()
}

// 响应式调整图表
const handleResize = () => {
  cpuChart?.resize()
  memoryChart?.resize()
  networkChart?.resize()
  healthChart?.resize()
}

// 生命周期钩子
onMounted(() => {
  // 初始化数据
  fetchPerformanceData()
  
  // 初始化图表
  initCharts()
  
  // 设置定时刷新（每5秒）
  refreshInterval = setInterval(fetchPerformanceData, 5000)
  
  // 监听窗口大小变化
  window.addEventListener('resize', handleResize)
})

onUnmounted(() => {
  if (refreshInterval) {
    clearInterval(refreshInterval)
    refreshInterval = null
  }
  window.removeEventListener('resize', handleResize)
  cpuChart?.dispose()
  cpuChart = null
  memoryChart?.dispose()
  memoryChart = null
  networkChart?.dispose()
  networkChart = null
  healthChart?.dispose()
  healthChart = null
})
</script>

<style scoped lang="scss">
.monitoring-container {
  padding: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.metrics-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(400px, 1fr));
  gap: 20px;
  margin-top: 20px;
}

.metric-card {
  height: 300px;
}

.metric-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.metric-value {
  font-size: 18px;
  font-weight: bold;
  color: #409EFF;
}

.chart-container {
  height: 220px;
  margin-top: 10px;
}

.chart {
  width: 100%;
  height: 100%;
}

.gauge-chart {
  width: 100%;
  height: 200px;
}

.status-info {
  margin-top: 20px;
}

.alerts-container {
  height: 220px;
  overflow-y: auto;
  margin-top: 10px;
}

.el-timeline {
  padding: 0;
}

.el-timeline-item {
  padding-bottom: 15px;
}

.el-card {
  margin-bottom: 10px;
}

@media (max-width: 768px) {
  .metrics-grid {
    grid-template-columns: 1fr;
  }
  
  .metric-card {
    height: 280px;
  }
}
</style>