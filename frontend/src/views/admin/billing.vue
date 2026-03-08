<template>
  <div class="admin-billing-page">
    <!-- 统计卡片 -->
    <el-row :gutter="20" class="stat-row">
      <el-col :span="6">
        <el-card shadow="hover" class="stat-card">
          <div class="stat-content">
            <div class="stat-icon" style="background: #409eff">
              <el-icon><Wallet /></el-icon>
            </div>
            <div class="stat-info">
              <div class="stat-value">¥{{ stats.totalRevenue.toFixed(2) }}</div>
              <div class="stat-label">总收入</div>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card shadow="hover" class="stat-card">
          <div class="stat-content">
            <div class="stat-icon" style="background: #67c23a">
              <el-icon><TrendCharts /></el-icon>
            </div>
            <div class="stat-info">
              <div class="stat-value">¥{{ stats.todayRevenue.toFixed(2) }}</div>
              <div class="stat-label">今日收入</div>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card shadow="hover" class="stat-card">
          <div class="stat-content">
            <div class="stat-icon" style="background: #e6a23c">
              <el-icon><CreditCard /></el-icon>
            </div>
            <div class="stat-info">
              <div class="stat-value">{{ stats.pendingWithdrawals }}</div>
              <div class="stat-label">待处理提现</div>
            </div>
          </div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card shadow="hover" class="stat-card">
          <div class="stat-content">
            <div class="stat-icon" style="background: #f56c6c">
              <el-icon><User /></el-icon>
            </div>
            <div class="stat-info">
              <div class="stat-value">{{ stats.activeUsers }}</div>
              <div class="stat-label">活跃用户</div>
            </div>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <el-card>
      <template #header>
        <div class="card-header">
          <span>交易记录</span>
          <div class="header-actions">
            <el-button @click="exportTransactions">
              <el-icon><Download /></el-icon>
              导出
            </el-button>
          </div>
        </div>
      </template>

      <!-- 筛选条件 -->
      <el-form :inline="true" class="filter-form">
        <el-form-item label="交易类型">
          <el-select v-model="filter.type" placeholder="全部" clearable @change="loadTransactions" style="width: 150px">
            <el-option label="充值" value="recharge" />
            <el-option label="消费" value="consume" />
            <el-option label="退款" value="refund" />
            <el-option label="提现" value="withdraw" />
          </el-select>
        </el-form-item>
        <el-form-item label="时间范围">
          <el-date-picker
            v-model="filter.dateRange"
            type="daterange"
            range-separator="至"
            start-placeholder="开始日期"
            end-placeholder="结束日期"
            @change="loadTransactions"
            style="width: 240px"
          />
        </el-form-item>
        <el-form-item label="用户">
          <el-input v-model="filter.username" placeholder="用户名" clearable @keyup.enter="loadTransactions" style="width: 150px" />
        </el-form-item>
      </el-form>

      <!-- 交易列表 -->
      <el-table :data="transactions" v-loading="loading" stripe>
        <el-table-column prop="transaction_id" label="交易号" width="200" />
        <el-table-column prop="username" label="用户" width="120" />
        <el-table-column prop="type" label="类型" width="100">
          <template #default="{ row }">
            <el-tag :type="getTypeTag(row.type)" size="small">
              {{ getTypeText(row.type) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="amount" label="金额" width="120">
          <template #default="{ row }">
            <span :class="{ 'text-danger': row.amount < 0, 'text-success': row.amount > 0 }">
              {{ row.amount > 0 ? '+' : '' }}¥{{ row.amount.toFixed(2) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="balance_after" label="余额" width="120">
          <template #default="{ row }">
            ¥{{ row.balance_after?.toFixed(2) || '0.00' }}
          </template>
        </el-table-column>
        <el-table-column prop="description" label="描述" min-width="200" />
        <el-table-column prop="created_at" label="时间" width="160">
          <template #default="{ row }">
            {{ formatTime(row.created_at) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="100">
          <template #default="{ row }">
            <el-button size="small" text @click="showDetail(row)">详情</el-button>
          </template>
        </el-table-column>
      </el-table>

      <!-- 分页 -->
      <el-pagination
        v-model:current-page="currentPage"
        v-model:page-size="pageSize"
        :total="total"
        :page-sizes="[20, 50, 100]"
        layout="total, sizes, prev, pager, next"
        background
        @current-change="loadTransactions"
        @size-change="loadTransactions"
      />
    </el-card>

    <!-- 交易详情对话框 -->
    <el-dialog v-model="detailVisible" title="交易详情" width="500px">
      <el-descriptions :column="1" border>
        <el-descriptions-item label="交易号">{{ detailTransaction?.transaction_id }}</el-descriptions-item>
        <el-descriptions-item label="用户">{{ detailTransaction?.username }}</el-descriptions-item>
        <el-descriptions-item label="类型">{{ getTypeText(detailTransaction?.type) }}</el-descriptions-item>
        <el-descriptions-item label="金额">
          ¥{{ detailTransaction?.amount?.toFixed(2) }}
        </el-descriptions-item>
        <el-descriptions-item label="描述">{{ detailTransaction?.description }}</el-descriptions-item>
        <el-descriptions-item label="时间">{{ formatTime(detailTransaction?.created_at) }}</el-descriptions-item>
        <el-descriptions-item label="备注">{{ detailTransaction?.remark || '-' }}</el-descriptions-item>
      </el-descriptions>
      <template #footer>
        <el-button type="primary" @click="detailVisible = false">关闭</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import { Wallet, TrendCharts, CreditCard, User, Download } from '@element-plus/icons-vue'

interface Transaction {
  id: string
  transaction_id: string
  user_id: string
  username: string
  type: string
  amount: number
  balance_after?: number
  description: string
  remark?: string
  created_at: string
}

const loading = ref(false)
const transactions = ref<Transaction[]>([])
const total = ref(0)
const currentPage = ref(1)
const pageSize = ref(20)
const detailVisible = ref(false)
const detailTransaction = ref<Transaction | null>(null)

const stats = reactive({
  totalRevenue: 56800.00,
  todayRevenue: 1280.00,
  pendingWithdrawals: 3,
  activeUsers: 156,
})

const filter = reactive({
  type: '',
  dateRange: [] as Date[],
  username: '',
})

// 加载交易记录
async function loadTransactions() {
  loading.value = true
  try {
    // const res = await adminApi.getTransactions({
    //   page: currentPage.value,
    //   page_size: pageSize.value,
    //   type: filter.type,
    //   username: filter.username,
    //   start_date: filter.dateRange[0],
    //   end_date: filter.dateRange[1],
    // })
    // transactions.value = res.data.items
    // total.value = res.data.total

    // 模拟数据
    transactions.value = [
      {
        id: '1',
        transaction_id: 'TXN202401150001',
        user_id: 'u1',
        username: 'user001',
        type: 'recharge',
        amount: 100.00,
        balance_after: 150.00,
        description: '支付宝充值',
        created_at: new Date().toISOString(),
      },
      {
        id: '2',
        transaction_id: 'TXN202401150002',
        user_id: 'u1',
        username: 'user001',
        type: 'consume',
        amount: -10.00,
        balance_after: 140.00,
        description: '设备运行消费',
        created_at: new Date(Date.now() - 3600000).toISOString(),
      },
      {
        id: '3',
        transaction_id: 'TXN202401150003',
        user_id: 'u2',
        username: 'reseller001',
        type: 'withdraw',
        amount: -500.00,
        balance_after: 500.00,
        description: '提现申请',
        remark: '待审核',
        created_at: new Date(Date.now() - 86400000).toISOString(),
      },
    ]
    total.value = 3
  } catch (error) {
    ElMessage.error('加载失败')
  } finally {
    loading.value = false
  }
}

// 导出交易记录
function exportTransactions() {
  ElMessage.info('导出功能开发中')
}

// 显示详情
function showDetail(transaction: Transaction) {
  detailTransaction.value = transaction
  detailVisible.value = true
}

// 格式化时间
function formatTime(date?: string) {
  if (!date) return '-'
  return new Date(date).toLocaleString('zh-CN')
}

// 获取类型标签
function getTypeTag(type: string): '' | 'success' | 'warning' | 'info' | 'danger' | 'primary' {
  const map: Record<string, '' | 'success' | 'warning' | 'info' | 'danger' | 'primary'> = {
    recharge: 'success',
    consume: 'warning',
    refund: 'info',
    withdraw: 'danger',
  }
  return map[type] || ''
}

// 获取类型文本
function getTypeText(type?: string) {
  const map: Record<string, string> = {
    recharge: '充值',
    consume: '消费',
    refund: '退款',
    withdraw: '提现',
  }
  return map[type || ''] || type
}

onMounted(() => {
  loadTransactions()
})
</script>

<style scoped>
.admin-billing-page {
  padding: 20px;
}

.stat-row {
  margin-bottom: 20px;
}

.stat-card .stat-content {
  display: flex;
  align-items: center;
}

.stat-card .stat-icon {
  width: 50px;
  height: 50px;
  border-radius: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #fff;
  font-size: 24px;
}

.stat-card .stat-info {
  margin-left: 15px;
}

.stat-card .stat-value {
  font-size: 20px;
  font-weight: bold;
  color: #303133;
}

.stat-card .stat-label {
  font-size: 13px;
  color: #909399;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.filter-form {
  margin-bottom: 20px;
}

.text-danger {
  color: #f56c6c;
}

.text-success {
  color: #67c23a;
}
</style>
