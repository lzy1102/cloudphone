<template>
  <div class="login-history-page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>登录历史</span>
          <div class="header-actions">
            <el-button size="small" @click="clearHistory" :loading="clearing">
              清除历史
            </el-button>
            <el-button size="small" @click="loadHistory" :loading="loading">
              <el-icon><Refresh /></el-icon>
              刷新
            </el-button>
          </div>
        </div>
      </template>

      <el-alert type="info" :closable="false" show-icon class="info-alert">
        <template #title>
          如发现异常登录记录，请立即修改密码并检查账户安全设置
        </template>
      </el-alert>

      <!-- 登录历史列表 -->
      <el-table :data="history" v-loading="loading" stripe class="history-table">
        <el-table-column prop="login_at" label="登录时间" width="180">
          <template #default="{ row }">
            {{ formatTime(row.login_at) }}
          </template>
        </el-table-column>
        <el-table-column prop="ip_address" label="IP 地址" width="150" />
        <el-table-column prop="location" label="登录地点" width="150">
          <template #default="{ row }">
            {{ row.location || '未知' }}
          </template>
        </el-table-column>
        <el-table-column prop="device" label="设备" min-width="200">
          <template #default="{ row }">
            <span class="device-info">{{ row.device || row.user_agent }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="status" label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="row.status === 'success' ? 'success' : 'danger'" size="small">
              {{ row.status === 'success' ? '成功' : '失败' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="100">
          <template #default="{ row }">
            <el-button
              v-if="!row.is_current"
              size="small"
              text
              type="danger"
              @click="terminateSession(row)"
            >
              强制下线
            </el-button>
            <el-tag v-else type="primary" size="small">当前会话</el-tag>
          </template>
        </el-table-column>
      </el-table>

      <!-- 分页 -->
      <el-pagination
        v-model:current-page="currentPage"
        v-model:page-size="pageSize"
        :total="total"
        :page-sizes="[10, 20, 50]"
        layout="total, sizes, prev, pager, next"
        background
        @current-change="loadHistory"
        @size-change="loadHistory"
      />
    </el-card>

    <!-- 活跃会话 -->
    <el-card class="sessions-card">
      <template #header>
        <div class="card-header">
          <span>活跃会话</span>
          <el-button size="small" type="danger" @click="terminateAllSessions" :loading="terminatingAll">
            登出所有其他设备
          </el-button>
        </div>
      </template>

      <div class="sessions-list" v-loading="loadingSessions">
        <div v-for="session in activeSessions" :key="session.id" class="session-item">
          <div class="session-icon">
            <el-icon v-if="session.device_type === 'mobile'" :size="24"><Iphone /></el-icon>
            <el-icon v-else-if="session.device_type === 'tablet'" :size="24"><Monitor /></el-icon>
            <el-icon v-else :size="24"><Desktop /></el-icon>
          </div>
          <div class="session-info">
            <div class="session-device">{{ session.device_name || '未知设备' }}</div>
            <div class="session-meta">
              <span>{{ session.ip_address }}</span>
              <span v-if="session.location">{{ session.location }}</span>
              <span>最后活动: {{ formatTime(session.last_active) }}</span>
            </div>
          </div>
          <div class="session-actions">
            <el-tag v-if="session.is_current" type="success" size="small">当前设备</el-tag>
            <el-button v-else size="small" type="danger" @click="terminateSession(session)">
              登出
            </el-button>
          </div>
        </div>
      </div>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh, Iphone, Monitor, Monitor as Desktop } from '@element-plus/icons-vue'

interface LoginRecord {
  id: string
  login_at: string
  ip_address: string
  location?: string
  device?: string
  user_agent: string
  status: 'success' | 'failed'
  is_current?: boolean
}

interface ActiveSession {
  id: string
  device_name?: string
  device_type: 'desktop' | 'mobile' | 'tablet'
  ip_address: string
  location?: string
  last_active: string
  is_current: boolean
}

const loading = ref(false)
const clearing = ref(false)
const loadingSessions = ref(false)
const terminatingAll = ref(false)
const history = ref<LoginRecord[]>([])
const activeSessions = ref<ActiveSession[]>([])
const total = ref(0)
const currentPage = ref(1)
const pageSize = ref(20)

// 加载登录历史
async function loadHistory() {
  loading.value = true
  try {
    // const res = await securityApi.getLoginHistory({
    //   page: currentPage.value,
    //   page_size: pageSize.value,
    // })
    // history.value = res.data.items
    // total.value = res.data.total

    // 模拟数据
    history.value = [
      {
        id: '1',
        login_at: new Date().toISOString(),
        ip_address: '192.168.1.100',
        location: '北京市',
        device: 'Windows 10 - Chrome',
        user_agent: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36',
        status: 'success',
        is_current: true,
      },
      {
        id: '2',
        login_at: new Date(Date.now() - 3600000).toISOString(),
        ip_address: '192.168.1.101',
        location: '北京市',
        device: 'iPhone 14 - Safari',
        user_agent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 16_0 like Mac OS X)',
        status: 'success',
        is_current: false,
      },
      {
        id: '3',
        login_at: new Date(Date.now() - 86400000).toISOString(),
        ip_address: '10.0.0.1',
        location: '上海市',
        device: 'MacOS - Firefox',
        user_agent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)',
        status: 'failed',
      },
    ]
    total.value = 3
  } catch (error) {
    ElMessage.error('加载失败')
  } finally {
    loading.value = false
  }
}

// 加载活跃会话
async function loadActiveSessions() {
  loadingSessions.value = true
  try {
    // const res = await securityApi.getActiveSessions()
    // activeSessions.value = res.data

    // 模拟数据
    activeSessions.value = [
      {
        id: 's1',
        device_name: 'Windows 10 - Chrome',
        device_type: 'desktop',
        ip_address: '192.168.1.100',
        location: '北京市',
        last_active: new Date().toISOString(),
        is_current: true,
      },
      {
        id: 's2',
        device_name: 'iPhone 14 Pro',
        device_type: 'mobile',
        ip_address: '192.168.1.101',
        location: '北京市',
        last_active: new Date(Date.now() - 3600000).toISOString(),
        is_current: false,
      },
    ]
  } catch (error) {
    ElMessage.error('加载会话失败')
  } finally {
    loadingSessions.value = false
  }
}

// 清除历史
async function clearHistory() {
  try {
    await ElMessageBox.confirm('确定要清除所有登录历史记录吗？', '清除确认', { type: 'warning' })
    clearing.value = true
    // await securityApi.clearLoginHistory()
    history.value = []
    ElMessage.success('清除成功')
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('清除失败')
    }
  } finally {
    clearing.value = false
  }
}

// 终止会话
async function terminateSession(session: LoginRecord | ActiveSession) {
  try {
    await ElMessageBox.confirm('确定要将此设备强制下线吗？', '确认操作', { type: 'warning' })
    // await securityApi.terminateSession(session.id)
    ElMessage.success('已强制下线')
    loadActiveSessions()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('操作失败')
    }
  }
}

// 终止所有会话
async function terminateAllSessions() {
  try {
    await ElMessageBox.confirm('确定要登出所有其他设备吗？当前设备将保持登录。', '确认操作', { type: 'warning' })
    terminatingAll.value = true
    // await securityApi.terminateAllSessions()
    ElMessage.success('已登出所有其他设备')
    loadActiveSessions()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('操作失败')
    }
  } finally {
    terminatingAll.value = false
  }
}

// 格式化时间
function formatTime(date?: string) {
  if (!date) return '-'
  return new Date(date).toLocaleString('zh-CN')
}

onMounted(() => {
  loadHistory()
  loadActiveSessions()
})
</script>

<style scoped>
.login-history-page {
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

.info-alert {
  margin-bottom: 20px;
}

.history-table {
  margin-bottom: 20px;
}

.device-info {
  font-size: 13px;
  color: var(--el-text-color-regular);
}

.sessions-card {
  margin-top: 20px;
}

.sessions-list {
  min-height: 200px;
}

.session-item {
  display: flex;
  align-items: center;
  padding: 16px;
  border-radius: 8px;
  margin-bottom: 12px;
  background: var(--el-fill-color-light);
}

.session-item:last-child {
  margin-bottom: 0;
}

.session-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 48px;
  height: 48px;
  border-radius: 50%;
  background: var(--el-color-primary-light-8);
  color: var(--el-color-primary);
  margin-right: 16px;
}

.session-info {
  flex: 1;
  min-width: 0;
}

.session-device {
  font-weight: 500;
  margin-bottom: 4px;
}

.session-meta {
  display: flex;
  gap: 16px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.session-actions {
  margin-left: 16px;
}
</style>
