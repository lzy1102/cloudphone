<template>
  <div class="audit-logs-page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>审计日志</span>
          <div class="header-actions">
            <el-button size="small" @click="exportLogs">
              <el-icon><Download /></el-icon>
              导出日志
            </el-button>
            <el-button size="small" @click="refreshLogs" :loading="loading">
              <el-icon><Refresh /></el-icon>
              刷新
            </el-button>
          </div>
        </div>
      </template>

      <!-- 筛选条件 -->
      <el-form :inline="true" class="filter-form">
        <el-form-item label="操作类型">
          <el-select v-model="filter.action" placeholder="全部" clearable @change="loadLogs" style="width: 150px">
            <el-option label="登录" value="login" />
            <el-option label="登出" value="logout" />
            <el-option label="设备操作" value="device" />
            <el-option label="备份操作" value="backup" />
            <el-option label="计费操作" value="billing" />
            <el-option label="安全设置" value="security" />
          </el-select>
        </el-form-item>
        <el-form-item label="时间范围">
          <el-date-picker
            v-model="filter.dateRange"
            type="daterange"
            range-separator="至"
            start-placeholder="开始日期"
            end-placeholder="结束日期"
            format="YYYY-MM-DD"
            @change="loadLogs"
            style="width: 240px"
          />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="filter.status" placeholder="全部" clearable @change="loadLogs" style="width: 100px">
            <el-option label="成功" value="success" />
            <el-option label="失败" value="failed" />
          </el-select>
        </el-form-item>
      </el-form>

      <!-- 日志列表 -->
      <el-table :data="logs" v-loading="loading" stripe>
        <el-table-column prop="created_at" label="时间" width="180">
          <template #default="{ row }">
            {{ formatTime(row.created_at) }}
          </template>
        </el-table-column>
        <el-table-column prop="action" label="操作" width="120">
          <template #default="{ row }">
            <el-tag :type="getActionType(row.action)" size="small">
              {{ getActionText(row.action) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="resource_type" label="资源类型" width="100" />
        <el-table-column prop="resource_id" label="资源ID" min-width="150" show-overflow-tooltip />
        <el-table-column prop="ip_address" label="IP 地址" width="140" />
        <el-table-column prop="status" label="状态" width="80">
          <template #default="{ row }">
            <el-tag :type="row.status === 'success' ? 'success' : 'danger'" size="small">
              {{ row.status === 'success' ? '成功' : '失败' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="详情" width="80">
          <template #default="{ row }">
            <el-button size="small" text @click="showDetail(row)">
              查看
            </el-button>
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
        @current-change="loadLogs"
        @size-change="loadLogs"
      />
    </el-card>

    <!-- 详情对话框 -->
    <el-dialog v-model="detailVisible" title="日志详情" width="600px">
      <el-descriptions :column="1" border>
        <el-descriptions-item label="时间">{{ detailLog?.created_at }}</el-descriptions-item>
        <el-descriptions-item label="操作">{{ getActionText(detailLog?.action) }}</el-descriptions-item>
        <el-descriptions-item label="资源类型">{{ detailLog?.resource_type }}</el-descriptions-item>
        <el-descriptions-item label="资源ID">{{ detailLog?.resource_id }}</el-descriptions-item>
        <el-descriptions-item label="IP 地址">{{ detailLog?.ip_address }}</el-descriptions-item>
        <el-descriptions-item label="状态">{{ detailLog?.status }}</el-descriptions-item>
        <el-descriptions-item label="User Agent">{{ detailLog?.user_agent }}</el-descriptions-item>
        <el-descriptions-item label="错误信息" v-if="detailLog?.error">
          <el-text type="danger">{{ detailLog?.error }}</el-text>
        </el-descriptions-item>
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
import { Download, Refresh } from '@element-plus/icons-vue'
import type { AuditLog } from '@/api/settings'

const loading = ref(false)
const logs = ref<AuditLog[]>([])
const total = ref(0)
const currentPage = ref(1)
const pageSize = ref(20)
const detailVisible = ref(false)
const detailLog = ref<AuditLog | null>(null)

const filter = reactive({
  action: '',
  status: '',
  dateRange: [] as Date[],
})

// 加载日志
async function loadLogs() {
  loading.value = true
  try {
    // const res = await settingsApi.getAuditLogs({
    //   page: currentPage.value,
    //   page_size: pageSize.value,
    //   action: filter.action || undefined,
    //   status: filter.status || undefined,
    //   start_date: filter.dateRange[0],
    //   end_date: filter.dateRange[1],
    // })
    // logs.value = res.data.items
    // total.value = res.data.total

    // 模拟数据
    logs.value = [
      {
        id: '1',
        action: 'login',
        resource_type: 'session',
        resource_id: '-',
        ip_address: '192.168.1.100',
        status: 'success',
        user_agent: 'Mozilla/5.0 (Windows NT 10.0)',
        created_at: new Date().toISOString(),
      },
      {
        id: '2',
        action: 'device_start',
        resource_type: 'device',
        resource_id: 'D001',
        ip_address: '192.168.1.100',
        status: 'success',
        user_agent: 'Mozilla/5.0 (Windows NT 10.0)',
        created_at: new Date(Date.now() - 3600000).toISOString(),
      },
      {
        id: '3',
        action: 'backup_create',
        resource_type: 'backup',
        resource_id: 'B001',
        ip_address: '192.168.1.100',
        status: 'success',
        user_agent: 'Mozilla/5.0 (Windows NT 10.0)',
        created_at: new Date(Date.now() - 7200000).toISOString(),
      },
    ]
    total.value = 3
  } catch (error) {
    ElMessage.error('加载失败')
  } finally {
    loading.value = false
  }
}

// 刷新日志
function refreshLogs() {
  loadLogs()
}

// 导出日志
async function exportLogs() {
  ElMessage.info('导出功能开发中')
}

// 显示详情
function showDetail(log: AuditLog) {
  detailLog.value = log
  detailVisible.value = true
}

// 格式化时间
function formatTime(date?: string) {
  if (!date) return '-'
  return new Date(date).toLocaleString('zh-CN')
}

// 获取操作类型
function getActionType(action: string) {
  if (action.includes('login') || action.includes('logout')) return 'primary'
  if (action.includes('device')) return 'success'
  if (action.includes('backup')) return 'warning'
  if (action.includes('billing')) return 'danger'
  return 'info'
}

// 获取操作文本
function getActionText(action?: string) {
  if (!action) return '-'
  const map: Record<string, string> = {
    login: '登录',
    logout: '登出',
    register: '注册',
    password_change: '修改密码',
    '2fa_enable': '启用2FA',
    '2fa_disable': '禁用2FA',
    device_create: '创建设备',
    device_start: '启动设备',
    device_stop: '停止设备',
    device_delete: '删除设备',
    device_backup: '备份设备',
    device_restore: '恢复设备',
    balance_recharge: '充值',
    balance_consume: '消费',
    api_key_create: '创建API Key',
    api_key_delete: '删除API Key',
  }
  return map[action] || action
}

onMounted(() => {
  loadLogs()
})
</script>

<style scoped>
.audit-logs-page {
  padding: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.header-actions {
  display: flex;
  gap: 10px;
}

.filter-form {
  margin-bottom: 20px;
}
</style>
