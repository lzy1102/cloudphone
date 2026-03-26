<template>
  <div class="dashboard">
    <!-- 统计卡片 -->
    <el-row :gutter="20">
      <el-col :xs="24" :sm="12" :lg="6">
        <el-card shadow="hover" class="stat-card">
          <div class="stat-content">
            <div class="stat-icon" style="background: #409eff">
              <el-icon><Monitor /></el-icon>
            </div>
            <div class="stat-info">
              <div class="stat-value">{{ stats.totalDevices }}</div>
              <div class="stat-label">设备总数</div>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :xs="24" :sm="12" :lg="6">
        <el-card shadow="hover" class="stat-card">
          <div class="stat-content">
            <div class="stat-icon" style="background: #67c23a">
              <el-icon><VideoPlay /></el-icon>
            </div>
            <div class="stat-info">
              <div class="stat-value">{{ stats.runningDevices }}</div>
              <div class="stat-label">运行中</div>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :xs="24" :sm="12" :lg="6">
        <el-card shadow="hover" class="stat-card">
          <div class="stat-content">
            <div class="stat-icon" style="background: #e6a23c">
              <el-icon><Timer /></el-icon>
            </div>
            <div class="stat-info">
              <div class="stat-value">{{ formatMinutes(userStore.balance) }}</div>
              <div class="stat-label">剩余时长</div>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :xs="24" :sm="12" :lg="6">
        <el-card shadow="hover" class="stat-card">
          <div class="stat-content">
            <div class="stat-icon" style="background: #f56c6c">
              <el-icon><Folder /></el-icon>
            </div>
            <div class="stat-info">
              <div class="stat-value">{{ stats.totalBackups }}</div>
              <div class="stat-label">备份数量</div>
            </div>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <!-- 快捷操作 -->
    <el-card shadow="hover" class="section-card">
      <template #header>
        <span>快捷操作</span>
      </template>
      <el-row :gutter="20">
        <el-col :xs="12" :sm="8" :md="6" :lg="4" v-for="action in quickActions" :key="action.name">
          <div class="quick-action" @click="handleAction(action)">
            <el-icon :size="32" :color="action.color">
              <component :is="action.icon" />
            </el-icon>
            <div class="action-name">{{ action.name }}</div>
          </div>
        </el-col>
      </el-row>
    </el-card>

    <!-- 设备列表 -->
    <el-card shadow="hover" class="section-card">
      <template #header>
        <div class="card-header">
          <span>我的设备</span>
          <el-button type="primary" size="small" @click="goDevices">
            查看全部
          </el-button>
        </div>
      </template>
      <el-table :data="recentDevices" style="width: 100%">
        <el-table-column prop="name" label="设备名称" min-width="150">
          <template #default="{ row }">
            <div class="device-name-cell">
              <span>{{ row.name }}</span>
              <el-tag size="small" :type="getPlatformTagType(row.platform)" class="ml-2">
                {{ getPlatformText(row.platform) }}
              </el-tag>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="status" label="状态" width="120">
          <template #default="{ row }">
            <el-tag :type="getStatusType(row.status)">
              {{ getStatusText(row.status) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="config.android_version" label="Android" width="100" />
        <el-table-column prop="last_active_at" label="最后活跃" width="180">
          <template #default="{ row }">
            {{ formatTime(row.last_active_at) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="150" fixed="right">
          <template #default="{ row }">
            <el-button
              v-if="row.status !== 'running'"
              type="primary"
              size="small"
              link
              @click="startDevice(row)"
            >
              启动
            </el-button>
            <el-button
              v-else
              type="danger"
              size="small"
              link
              @click="stopDevice(row)"
            >
              停止
            </el-button>
            <el-button type="primary" size="small" link @click="viewDevice(row)">
              详情
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 使用趋势和最近活动 -->
    <el-row :gutter="20">
      <el-col :span="16">
        <el-card shadow="hover" class="section-card">
          <template #header>
            <div class="card-header">
              <span>使用趋势</span>
              <el-radio-group v-model="chartRange" size="small">
                <el-radio-button value="7d">近7天</el-radio-button>
                <el-radio-button value="30d">近30天</el-radio-button>
              </el-radio-group>
            </div>
          </template>
          <div class="chart-container">
            <div class="usage-chart">
              <div class="chart-bar" v-for="(item, index) in usageData" :key="index">
                <div class="bar-fill" :style="{ height: item.percentage + '%' }"></div>
                <span class="bar-label">{{ item.label }}</span>
              </div>
            </div>
            <div class="chart-legend">
              <div class="legend-item">
                <span class="legend-color" style="background: #409eff"></span>
                <span>使用时长 (小时)</span>
              </div>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :span="8">
        <el-card shadow="hover" class="section-card">
          <template #header>
            <span>最近活动</span>
          </template>
          <el-timeline class="activity-timeline">
            <el-timeline-item
              v-for="activity in recentActivities"
              :key="activity.id"
              :timestamp="activity.time"
              placement="top"
              :type="activity.type"
            >
              {{ activity.content }}
            </el-timeline-item>
          </el-timeline>
          <el-empty v-if="recentActivities.length === 0" description="暂无活动记录" :image-size="60" />
        </el-card>
      </el-col>
    </el-row>

    <!-- 系统公告 -->
    <el-card shadow="hover" class="section-card" v-if="announcements.length > 0">
      <template #header>
        <div class="card-header">
          <span>系统公告</span>
          <el-button type="primary" size="small" text @click="showAllAnnouncements">
            查看全部
          </el-button>
        </div>
      </template>
      <div class="announcement-list">
        <div class="announcement-item" v-for="item in announcements" :key="item.id">
          <el-tag :type="item.important ? 'danger' : 'info'" size="small">
            {{ item.important ? '重要' : '公告' }}
          </el-tag>
          <span class="announcement-title">{{ item.title }}</span>
          <span class="announcement-date">{{ item.date }}</span>
        </div>
      </div>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useUserStore, useDeviceStore } from '@/stores'
import { deviceApi } from '@/api'
import dayjs from 'dayjs'

const router = useRouter()
const userStore = useUserStore()
const deviceStore = useDeviceStore()

const stats = reactive({
  totalDevices: 0,
  runningDevices: 0,
  totalBackups: 0,
})

const recentDevices = ref<any[]>([])
const chartRange = ref('7d')

const usageData = ref<{ label: string; value: number; percentage: number }[]>([])

const recentActivities = ref<{ id: string; content: string; time: string; type: string }[]>([])

const announcements = ref<{ id: string; title: string; date: string; important: boolean }[]>([])

const quickActions = [
  { name: '创建设备', icon: 'Plus', color: '#409eff', action: 'create' },
  { name: '批量启动', icon: 'VideoPlay', color: '#67c23a', action: 'batchStart' },
  { name: '创建备份', icon: 'FolderAdd', color: '#e6a23c', action: 'backup' },
  { name: '上传应用', icon: 'Upload', color: '#f56c6c', action: 'upload' },
  { name: '新建脚本', icon: 'DocumentAdd', color: '#909399', action: 'script' },
  { name: '充值续费', icon: 'Wallet', color: '#409eff', action: 'recharge' },
]

onMounted(async () => {
  await fetchData()
})

async function fetchData() {
  try {
    // 获取设备列表
    const res = await deviceApi.list({ page: 1, page_size: 5 })
    recentDevices.value = res.data.items || []
    stats.totalDevices = res.data.total
    stats.runningDevices = (res.data.items || []).filter((d: any) => d.status === 'running').length

    // TODO: 获取备份数量
    stats.totalBackups = 5 // 模拟数据

    // 加载使用趋势数据
    loadUsageData()

    // 加载最近活动
    loadActivities()

    // 加载系统公告
    loadAnnouncements()
  } catch (error) {
    console.error('Failed to fetch data:', error)
  }
}

function loadUsageData() {
  // 模拟使用趋势数据
  const days = chartRange.value === '7d' ? 7 : 30
  const labels = []
  const now = new Date()

  for (let i = days - 1; i >= 0; i--) {
    const date = new Date(now)
    date.setDate(date.getDate() - i)
    labels.push(`${date.getMonth() + 1}/${date.getDate()}`)
  }

  // 生成模拟数据
  const maxValue = 24
  usageData.value = labels.map(label => {
    const value = Math.floor(Math.random() * maxValue)
    return {
      label,
      value,
      percentage: (value / maxValue) * 100,
    }
  })
}

function loadActivities() {
  // 模拟最近活动数据
  recentActivities.value = [
    {
      id: '1',
      content: '设备 Device-001 已启动',
      time: '10分钟前',
      type: 'success',
    },
    {
      id: '2',
      content: '创建备份 backup-20240101',
      time: '1小时前',
      type: 'primary',
    },
    {
      id: '3',
      content: '充值成功 ¥100',
      time: '2小时前',
      type: 'warning',
    },
    {
      id: '4',
      content: '设备 Device-002 已停止',
      time: '3小时前',
      type: 'info',
    },
  ]
}

function loadAnnouncements() {
  // 模拟系统公告数据
  announcements.value = [
    {
      id: '1',
      title: '系统升级公告 - 新增多项功能',
      date: '2024-01-15',
      important: true,
    },
    {
      id: '2',
      title: '春节期间服务正常运营',
      date: '2024-01-10',
      important: false,
    },
  ]
}

function showAllAnnouncements() {
  router.push('/notifications')
}

function formatMinutes(minutes: number): string {
  if (minutes < 60) {
    return `${minutes}分钟`
  }
  const hours = Math.floor(minutes / 60)
  const mins = minutes % 60
  return mins > 0 ? `${hours}小时${mins}分钟` : `${hours}小时`
}

function formatTime(time: string): string {
  if (!time) return '-'
  return dayjs(time).format('YYYY-MM-DD HH:mm')
}

function getStatusType(status: string): '' | 'success' | 'warning' | 'info' | 'danger' | 'primary' {
  const map: Record<string, '' | 'success' | 'warning' | 'info' | 'danger' | 'primary'> = {
    running: 'success',
    stopped: 'info',
    starting: 'warning',
    stopping: 'warning',
    error: 'danger',
  }
  return map[status] || 'info'
}

function getStatusText(status: string): string {
  const map: Record<string, string> = {
    creating: '创建中',
    pending: '等待中',
    starting: '启动中',
    running: '运行中',
    stopping: '停止中',
    stopped: '已停止',
    error: '错误',
  }
  return map[status] || status
}

// Platform helper functions
function getPlatformText(platform?: string): string {
  if (platform === 'ios') return 'iOS'
  if (platform === 'android') return 'Android'
  return 'Android'
}

function getPlatformTagType(platform?: string): '' | 'success' | 'warning' | 'info' | 'danger' | 'primary' {
  if (platform === 'ios') return 'primary'
  return 'success'
}

function handleAction(action: any) {
  switch (action.action) {
    case 'create':
      router.push('/devices')
      break
    case 'batchStart':
      router.push('/devices')
      break
    case 'backup':
      router.push('/backups')
      break
    case 'upload':
      router.push('/devices')
      break
    case 'script':
      router.push('/scripts')
      break
    case 'recharge':
      router.push('/billing')
      break
  }
}

function goDevices() {
  router.push('/devices')
}

async function startDevice(device: any) {
  try {
    await deviceStore.startDevice(device.device_id)
    ElMessage.success('设备启动中')
    await fetchData()
  } catch (error) {
    ElMessage.error('启动失败')
  }
}

async function stopDevice(device: any) {
  try {
    await deviceStore.stopDevice(device.device_id)
    ElMessage.success('设备停止中')
    await fetchData()
  } catch (error) {
    ElMessage.error('停止失败')
  }
}

function viewDevice(device: any) {
  router.push(`/devices/${device.device_id}`)
}
</script>

<style lang="scss" scoped>
.dashboard {
  .stat-card {
    margin-bottom: 20px;

    .stat-content {
      display: flex;
      align-items: center;
    }

    .stat-icon {
      width: 60px;
      height: 60px;
      border-radius: 10px;
      display: flex;
      align-items: center;
      justify-content: center;
      color: #fff;
      font-size: 28px;
    }

    .stat-info {
      margin-left: 15px;

      .stat-value {
        font-size: 24px;
        font-weight: bold;
        color: #333;
      }

      .stat-label {
        font-size: 14px;
        color: #999;
      }
    }
  }

  .section-card {
    margin-bottom: 20px;

    .card-header {
      display: flex;
      justify-content: space-between;
      align-items: center;
    }
  }

  .quick-action {
    display: flex;
    flex-direction: column;
    align-items: center;
    padding: 20px;
    cursor: pointer;
    border-radius: 8px;
    transition: all 0.3s;

    &:hover {
      background: #f5f7fa;
    }

    .action-name {
      margin-top: 10px;
      font-size: 14px;
      color: #666;
    }
  }

  .chart-container {
    padding: 20px 0;
  }

  .usage-chart {
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    height: 200px;
    padding: 0 10px;
    border-bottom: 1px solid #ebeef5;
  }

  .chart-bar {
    display: flex;
    flex-direction: column;
    align-items: center;
    flex: 1;
    max-width: 40px;
  }

  .bar-fill {
    width: 20px;
    background: linear-gradient(180deg, #409eff, #79bbff);
    border-radius: 4px 4px 0 0;
    transition: height 0.3s ease;
  }

  .bar-label {
    margin-top: 8px;
    font-size: 12px;
    color: #909399;
  }

  .chart-legend {
    display: flex;
    justify-content: center;
    margin-top: 16px;
  }

  .legend-item {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 12px;
    color: #606266;
  }

  .legend-color {
    width: 12px;
    height: 12px;
    border-radius: 2px;
  }

  .activity-timeline {
    padding: 10px 0;
    max-height: 300px;
    overflow-y: auto;
  }

  .announcement-list {
    .announcement-item {
      display: flex;
      align-items: center;
      padding: 12px 0;
      border-bottom: 1px solid #ebeef5;

      &:last-child {
        border-bottom: none;
      }
    }

    .announcement-title {
      flex: 1;
      margin-left: 12px;
      color: #303133;
      cursor: pointer;

      &:hover {
        color: #409eff;
      }
    }

    .announcement-date {
      font-size: 12px;
      color: #909399;
    }
  }

  .device-name-cell {
    display: flex;
    align-items: center;
    gap: 8px;
  }
}
</style>
