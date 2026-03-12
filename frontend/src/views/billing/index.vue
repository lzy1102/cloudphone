<template>
  <div class="billing-page">
    <!-- 余额卡片 -->
    <el-row :gutter="20">
      <el-col :span="8">
        <el-card class="balance-card">
          <el-statistic title="账户余额" :value="balance" prefix="¥" :precision="2" />
          <el-button type="primary" class="recharge-btn" @click="showRechargeDialog">
            <el-icon><Wallet /></el-icon>
            充值
          </el-button>
        </el-card>
      </el-col>
      <el-col :span="8">
        <el-card class="stat-card">
          <el-statistic title="本月消费" :value="monthlyCost" prefix="¥" :precision="2" />
        </el-card>
      </el-col>
      <el-col :span="8">
        <el-card class="stat-card">
          <el-statistic title="本月使用时长" :value="monthlyUsage" suffix="小时" />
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
      <el-form :model="settings" label-width="140px">
        <el-form-item label="自动续费">
          <el-switch v-model="settings.auto_recharge" />
          <span class="form-tip">余额不足时自动充值</span>
        </el-form-item>
        <el-form-item label="最低余额提醒">
          <el-input-number v-model="settings.min_balance" :min="0" :step="10" />
          <span class="form-tip">元</span>
        </el-form-item>
        <el-form-item label="自动充值金额">
          <el-input-number v-model="settings.auto_recharge_amount" :min="10" :step="10" :disabled="!settings.auto_recharge" />
          <span class="form-tip">元</span>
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
        <el-table-column prop="amount" label="金额" width="120">
          <template #default="{ row }">
            <span :class="row.amount > 0 ? 'positive' : 'negative'">
              {{ row.amount > 0 ? '+' : '' }}{{ row.amount.toFixed(2) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="balance" label="余额" width="120">
          <template #default="{ row }">
            ¥{{ row.balance.toFixed(2) }}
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
        <el-table-column prop="device_name" label="设备" width="150" />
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
        <el-table-column prop="duration" label="时长" width="100">
          <template #default="{ row }">
            {{ formatDuration(row.duration) }}
          </template>
        </el-table-column>
        <el-table-column prop="cost" label="费用" width="100">
          <template #default="{ row }">
            ¥{{ row.cost.toFixed(2) }}
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 充值对话框 -->
    <el-dialog v-model="rechargeDialogVisible" title="账户充值" width="400px">
      <el-form :model="rechargeForm" label-width="80px">
        <el-form-item label="充值金额">
          <el-radio-group v-model="rechargeForm.amount">
            <el-radio :value="50">¥50</el-radio>
            <el-radio :value="100">¥100</el-radio>
            <el-radio :value="200">¥200</el-radio>
            <el-radio :value="500">¥500</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="自定义">
          <el-input-number v-model="rechargeForm.amount" :min="10" :max="10000" />
        </el-form-item>
        <el-form-item label="支付方式">
          <el-radio-group v-model="rechargeForm.method">
            <el-radio value="alipay">支付宝</el-radio>
            <el-radio value="wechat">微信</el-radio>
          </el-radio-group>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="rechargeDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="recharge" :loading="recharging">
          确认充值 ¥{{ rechargeForm.amount }}
        </el-button>
      </template>
    </el-dialog>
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

// 设置
const settings = reactive({
  auto_recharge: false,
  min_balance: 10,
  auto_recharge_amount: 100,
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

// 充值
const rechargeDialogVisible = ref(false)
const rechargeForm = reactive({
  amount: 100,
  method: 'alipay',
})
const recharging = ref(false)

// 获取余额
async function fetchBalance() {
  try {
    const res = await billingApi.getBalance()
    balance.value = res.data.minutes || 0
    monthlyCost.value = res.data.total_used || 0
    monthlyUsage.value = res.data.total_used || 0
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
      params.start_date = dateRange.value[0].toISOString()
      params.end_date = dateRange.value[1].toISOString()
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
  rechargeForm.amount = 100
  rechargeForm.method = 'alipay'
  rechargeDialogVisible.value = true
}

// 充值
async function recharge() {
  recharging.value = true
  try {
    const res = await billingApi.recharge({
      amount: rechargeForm.amount,
      method: rechargeForm.method,
    })
    // 跳转支付页面
    window.open(res.data.pay_url, '_blank')
    rechargeDialogVisible.value = false
    ElMessage.success('请在支付页面完成支付')
  } catch (error) {
    ElMessage.error('充值失败')
  } finally {
    recharging.value = false
  }
}

// 类型颜色
function getTypeColor(type: string): '' | 'success' | 'primary' | 'warning' | 'info' | 'danger' {
  const map: Record<string, '' | 'success' | 'primary' | 'warning' | 'info' | 'danger'> = {
    recharge: 'success',
    consume: 'warning',
    refund: 'info',
    gift: 'primary',
  }
  return map[type] || ''
}

// 类型文本
function getTypeText(type: string) {
  const map: Record<string, string> = {
    recharge: '充值',
    consume: '消费',
    refund: '退款',
    gift: '赠送',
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
</style>
