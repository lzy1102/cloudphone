<template>
  <div class="billing-page">
    <!-- 余额卡片 -->
    <el-row :gutter="20">
      <el-col :span="8">
        <el-card class="balance-card">
          <el-statistic title="账户余额（分钟）" :value="balance" suffix="分钟" :precision="0" />
          <el-button type="primary" class="recharge-btn" @click="showRechargeDialog">
            <el-icon><Wallet /></el-icon>
            充值
          </el-button>
        </el-card>
      </el-col>
      <el-col :span="8">
        <el-card class="stat-card">
          <el-statistic title="累计消费（分钟）" :value="monthlyCost" suffix="分钟" :precision="0" />
        </el-card>
      </el-col>
      <el-col :span="8">
        <el-card class="stat-card">
          <el-statistic title="累计使用时长" :value="monthlyUsage" suffix="小时" :precision="1" />
        </el-card>
      </el-col>
    </el-row>

    <!-- 计费设置 -->
    <el-card class="settings-card">
      <template #header>
        <div class="card-header">
          <span>计费设置</span>
          <el-button type="primary" size="small" @click="saveSettings" :loading="saving">
            保存设置
          </el-button>
        </div>
      </template>
      <el-form :model="settings" label-width="160px">
        <el-form-item label="余额不足自动停止">
          <el-switch v-model="settings.auto_stop_on_empty" />
          <span class="form-tip">余额不足时自动停止设备（欠费不停机请关闭）</span>
        </el-form-item>
        <el-form-item label="低余额提醒">
          <el-switch v-model="settings.low_balance_alert" />
        </el-form-item>
        <el-form-item label="提醒阈值">
          <el-input-number v-model="settings.low_balance_threshold" :min="0" :step="10" />
          <span class="form-tip">分钟</span>
        </el-form-item>
      </el-form>
    </el-card>

    <!-- 使用明细 -->
    <el-card class="usage-card">
      <template #header>
        <div class="card-header">
          <span>使用明细</span>
          <el-date-picker
            v-model="dateRange"
            type="daterange"
            range-separator="至"
            start-placeholder="开始日期"
            end-placeholder="结束日期"
            @change="fetchTransactions"
          />
        </div>
      </template>

      <el-table :data="transactions" v-loading="loading" stripe>
        <el-table-column prop="created_at" label="时间" width="180">
          <template #default="{ row }">
            {{ formatDate(row.created_at) }}
          </template>
        </el-table-column>
        <el-table-column prop="type" label="类型" width="100">
          <template #default="{ row }">
            <el-tag :type="getTypeColor(row.type)" size="small">
              {{ getTypeText(row.type) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="device_name" label="设备" width="150" />
        <el-table-column prop="description" label="描述" min-width="200" />
        <el-table-column prop="amount" label="数量（分钟）" width="120">
          <template #default="{ row }">
            <span :class="row.amount > 0 ? 'positive' : 'negative'">
              {{ row.amount > 0 ? '+' : '' }}{{ row.amount }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="balance" label="余额（分钟）" width="120">
          <template #default="{ row }">
            {{ row.balance ?? '-' }}
          </template>
        </el-table-column>
      </el-table>

      <el-pagination
        v-model:current-page="pagination.page"
        v-model:page-size="pagination.pageSize"
        :total="pagination.total"
        :page-sizes="[10, 20, 50]"
        layout="total, sizes, prev, pager, next"
        class="pagination"
        @size-change="fetchTransactions"
        @current-change="fetchTransactions"
      />
    </el-card>

    <!-- 使用会话 -->
    <el-card class="sessions-card">
      <template #header>
        <span>使用会话</span>
      </template>
      <el-table :data="sessions" v-loading="sessionsLoading" stripe>
        <el-table-column prop="session_id" label="会话" min-width="200" />
        <el-table-column prop="device_id" label="设备" width="150" />
        <el-table-column prop="status" label="状态" width="100">
          <template #default="{ row }">
            {{ row.status === 'active' ? '进行中' : row.status || '-' }}
          </template>
        </el-table-column>
        <el-table-column prop="started_at" label="开始时间" width="180">
          <template #default="{ row }">
            {{ formatDate(row.started_at) }}
          </template>
        </el-table-column>
        <el-table-column prop="ended_at" label="结束时间" width="180">
          <template #default="{ row }">
            {{ row.ended_at ? formatDate(row.ended_at) : '进行中' }}
          </template>
        </el-table-column>
        <el-table-column prop="duration_min" label="时长" width="100">
          <template #default="{ row }">
            {{ formatDuration((row.duration_min || 0) * 60) }}
          </template>
        </el-table-column>
        <el-table-column prop="duration_min" label="计费（分钟）" width="120">
          <template #default="{ row }">
            {{ row.duration_min ?? '-' }}
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 每日使用统计 -->
    <el-card class="device-stats-card">
      <template #header>
        <div class="card-header">
          <span>每日使用统计（分钟）</span>
          <el-radio-group v-model="statsRange" size="small" @change="loadDeviceStats">
            <el-radio-button value="7d">近7天</el-radio-button>
            <el-radio-button value="30d">近30天</el-radio-button>
          </el-radio-group>
        </div>
      </template>
      <div v-loading="statsLoading" class="device-stats-grid">
        <div v-if="deviceStats.length === 0" class="empty-stats">
          <el-empty description="暂无使用数据" />
        </div>
        <div v-else class="device-stat-item" v-for="stat in deviceStats" :key="stat.device_id">
          <div class="stat-header">
            <span class="stat-device-name">{{ stat.device_name }}</span>
            <span class="stat-device-hours">{{ stat.total_hours.toFixed(1) }} 小时</span>
          </div>
          <div class="stat-bar-bg">
            <div class="stat-bar" :style="{ width: stat.percentage + '%' }" />
          </div>
          <div class="stat-footer">
            <span class="stat-cost">{{ stat.total_cost }} 分钟</span>
            <span class="stat-sessions">{{ stat.session_count }} 天有使用</span>
          </div>
        </div>
      </div>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import { Wallet } from '@element-plus/icons-vue'
import { billingApi } from '@/api/billing'

// 余额
const balance = ref(0)
const monthlyCost = ref(0)
const monthlyUsage = ref(0)

// 设置（与后端 billing_settings 对齐）
const settings = reactive({
  auto_stop_on_empty: false,
  low_balance_alert: false,
  low_balance_threshold: 30,
})
const saving = ref(false)

// 交易记录
const transactions = ref<any[]>([])
const loading = ref(false)
const dateRange = ref<[Date, Date] | null>(null)
const pagination = reactive({
  page: 1,
  pageSize: 20,
  total: 0,
})

// 会话记录
const sessions = ref<any[]>([])
const sessionsLoading = ref(false)

// 设备使用统计
interface DeviceUsageStat {
  device_id: string
  device_name: string
  total_hours: number
  total_cost: number
  session_count: number
  percentage: number
}

const statsRange = ref<'7d' | '30d'>('7d')
const statsLoading = ref(false)
const deviceStats = ref<DeviceUsageStat[]>([])

async function loadDeviceStats() {
  statsLoading.value = true
  try {
    // 后端 daily_usage 为 [{date, usage}]（分钟），按天展示
    const days = statsRange.value === '7d' ? 7 : 30
    const end = new Date()
    const start = new Date(end.getTime() - (days - 1) * 24 * 3600 * 1000)
    const fmt = (d: Date) => d.toISOString().slice(0, 10)
    const res = await billingApi.getUsage(fmt(start), fmt(end))
    const dailyUsage = res.data?.daily_usage || []

    const byDate = new Map<string, number>()
    for (const day of dailyUsage) {
      if (!day?.date) continue
      byDate.set(day.date, (byDate.get(day.date) || 0) + (day.usage || 0))
    }
    // 补齐空日期，保证连续
    const rows: DeviceUsageStat[] = []
    for (let i = 0; i < days; i++) {
      const d = new Date(start.getTime() + i * 24 * 3600 * 1000)
      const key = fmt(d)
      const minutes = byDate.get(key) || 0
      rows.push({
        device_id: key,
        device_name: key,
        total_hours: minutes / 60,
        total_cost: minutes,
        session_count: minutes > 0 ? 1 : 0,
        percentage: 0,
      })
    }
    const maxHours = Math.max(...rows.map(s => s.total_hours), 1)
    deviceStats.value = rows.map(s => ({ ...s, percentage: (s.total_hours / maxHours) * 100 }))
  } catch {
    deviceStats.value = []
  } finally {
    statsLoading.value = false
  }
}

// 充值（在线支付未接入，转管理员充值）

// 获取余额（单位：分钟）
async function fetchBalance() {
  try {
    const res = await billingApi.getBalance()
    const totalUsed = res.data.total_used || 0
    balance.value = res.data.minutes || 0
    monthlyCost.value = totalUsed
    monthlyUsage.value = Math.round((totalUsed / 60) * 10) / 10
  } catch (error) {
    console.error('获取余额失败', error)
  }
}

// 获取设置
async function fetchSettings() {
  try {
    const res = await billingApi.getSettings()
    if (res.data) {
      Object.assign(settings, res.data)
    }
  } catch (error) {
    console.error('获取设置失败', error)
  }
}

// 保存设置
async function saveSettings() {
  saving.value = true
  try {
    await billingApi.updateSettings({
      auto_stop_on_empty: settings.auto_stop_on_empty,
      low_balance_alert: settings.low_balance_alert,
      low_balance_threshold: settings.low_balance_threshold,
    })
    ElMessage.success('设置已保存')
  } catch (error) {
    ElMessage.error('保存失败')
  } finally {
    saving.value = false
  }
}

// 获取交易记录
async function fetchTransactions() {
  loading.value = true
  try {
    const params: any = {
      page: pagination.page,
      page_size: pagination.pageSize,
    }
    if (dateRange.value) {
      // 后端按 YYYY-MM-DD 解析，取日期部分（ISO 会解析失败导致过滤失效）
      params.start_date = dateRange.value[0].toISOString().slice(0, 10)
      params.end_date = dateRange.value[1].toISOString().slice(0, 10)
    }
    const res = await billingApi.getTransactions(params)
    transactions.value = res.data.items || []
    pagination.total = res.data.total || 0
  } catch (error) {
    console.error('获取交易记录失败', error)
  } finally {
    loading.value = false
  }
}

// 获取会话记录
async function fetchSessions() {
  sessionsLoading.value = true
  try {
    const res = await billingApi.getSessions({ page: 1, page_size: 10 })
    sessions.value = res.data.items || []
  } catch (error) {
    console.error('获取会话记录失败', error)
  } finally {
    sessionsLoading.value = false
  }
}

// 显示充值对话框
function showRechargeDialog() {
  ElMessage.info('在线支付未接入，请联系管理员充值')
}

// 类型颜色（后端类型：income/expense）
function getTypeColor(type: string): '' | 'success' | 'primary' | 'warning' | 'info' | 'danger' {
  const map: Record<string, '' | 'success' | 'primary' | 'warning' | 'info' | 'danger'> = {
    income: 'success',
    expense: 'warning',
  }
  return map[type] || ''
}

// 类型文本
function getTypeText(type: string) {
  const map: Record<string, string> = {
    income: '收入',
    expense: '支出',
  }
  return map[type] || type
}

// 日期格式化
function formatDate(date: string) {
  return new Date(date).toLocaleString('zh-CN')
}

// 时长格式化
function formatDuration(seconds: number) {
  if (seconds < 60) return `${seconds}秒`
  if (seconds < 3600) return `${Math.floor(seconds / 60)}分钟`
  const hours = Math.floor(seconds / 3600)
  const mins = Math.floor((seconds % 3600) / 60)
  return `${hours}小时${mins}分钟`
}

onMounted(() => {
  fetchBalance()
  fetchSettings()
  fetchTransactions()
  fetchSessions()
  loadDeviceStats()
})
</script>

<style scoped>
.billing-page {
  padding: 20px;
}

.balance-card {
  text-align: center;
  padding: 20px 0;
}

.recharge-btn {
  margin-top: 20px;
}

.stat-card {
  text-align: center;
  padding: 20px 0;
}

.settings-card,
.usage-card,
.sessions-card {
  margin-top: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.form-tip {
  margin-left: 10px;
  color: var(--el-text-color-secondary);
  font-size: 12px;
}

.positive {
  color: var(--el-color-success);
}

.negative {
  color: var(--el-color-danger);
}

.pagination {
  margin-top: 20px;
  justify-content: flex-end;
}

.device-stats-card {
  margin-top: 20px;
}

.device-stats-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
  gap: 16px;
}

.empty-stats {
  grid-column: 1 / -1;
  padding: 40px 0;
}

.device-stat-item {
  padding: 16px;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 8px;
  background: var(--el-fill-color-light);
}

.stat-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 10px;
}

.stat-device-name {
  font-weight: 500;
  font-size: 14px;
}

.stat-device-hours {
  font-size: 13px;
  color: var(--el-color-primary);
  font-weight: 500;
}

.stat-bar-bg {
  height: 8px;
  background: var(--el-fill-color);
  border-radius: 4px;
  overflow: hidden;
  margin-bottom: 10px;
}

.stat-bar {
  height: 100%;
  background: linear-gradient(90deg, var(--el-color-primary), var(--el-color-primary-light-3));
  border-radius: 4px;
  transition: width 0.3s ease;
}

.stat-footer {
  display: flex;
  justify-content: space-between;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.stat-cost {
  color: var(--el-text-color-regular);
  font-weight: 500;
}
</style>
