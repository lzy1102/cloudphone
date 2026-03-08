<template>
  <div class="notifications-page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>通知中心</span>
          <div class="header-actions">
            <el-button size="small" @click="markAllAsRead" :loading="markingAll">
              全部标记已读
            </el-button>
            <el-button size="small" @click="openSettings">
              <el-icon><Setting /></el-icon>
              通知设置
            </el-button>
          </div>
        </div>
      </template>

      <!-- 通知筛选 -->
      <div class="filter-bar">
        <el-radio-group v-model="filter.type" @change="loadNotifications">
          <el-radio-button value="all">全部</el-radio-button>
          <el-radio-button value="unread">未读</el-radio-button>
          <el-radio-button value="system">系统</el-radio-button>
          <el-radio-button value="device">设备</el-radio-button>
          <el-radio-button value="billing">计费</el-radio-button>
          <el-radio-button value="security">安全</el-radio-button>
        </el-radio-group>
      </div>

      <!-- 通知列表 -->
      <div class="notifications-list" v-loading="loading">
        <el-empty v-if="notifications.length === 0" description="暂无通知" />
        <div v-else class="notification-item" :class="{ unread: !n.is_read }" v-for="n in notifications" :key="n.id">
          <div class="notification-icon" :class="n.type">
            <el-icon v-if="n.type === 'system'" :size="24"><Bell /></el-icon>
            <el-icon v-else-if="n.type === 'device'" :size="24"><Iphone /></el-icon>
            <el-icon v-else-if="n.type === 'billing'" :size="24"><Wallet /></el-icon>
            <el-icon v-else-if="n.type === 'security'" :size="24"><Lock /></el-icon>
            <el-icon v-else :size="24"><Notification /></el-icon>
          </div>
          <div class="notification-content">
            <div class="notification-header">
              <span class="notification-title">{{ n.title }}</span>
              <span class="notification-time">{{ formatTime(n.created_at) }}</span>
            </div>
            <div class="notification-body">{{ n.content }}</div>
          </div>
          <div class="notification-actions">
            <el-button size="small" text @click="markAsRead(n)" v-if="!n.is_read">
              标记已读
            </el-button>
            <el-button size="small" text type="danger" @click="deleteNotification(n)">
              删除
            </el-button>
          </div>
        </div>
      </div>

      <!-- 分页 -->
      <el-pagination
        v-if="total > 0"
        v-model:current-page="currentPage"
        v-model:page-size="pageSize"
        :total="total"
        :page-sizes="[10, 20, 50]"
        layout="prev, pager, next"
        background
        @current-change="loadNotifications"
      />
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Bell, Iphone, Wallet, Lock, Notification, Setting } from '@element-plus/icons-vue'
import { useRouter } from 'vue-router'

interface Notification {
  id: string
  type: string
  title: string
  content: string
  is_read: boolean
  priority: number
  created_at: string
}

const router = useRouter()
const loading = ref(false)
const markingAll = ref(false)
const notifications = ref<Notification[]>([])
const total = ref(0)
const currentPage = ref(1)
const pageSize = ref(20)

const filter = reactive({
  type: 'all',
})

// 加载通知
async function loadNotifications() {
  loading.value = true
  try {
    // const res = await notificationApi.list({
    //   page: currentPage.value,
    //   page_size: pageSize.value,
    //   type: filter.type === 'all' ? undefined : filter.type,
    //   is_read: filter.type === 'unread' ? false : undefined,
    // })
    // notifications.value = res.data.items
    // total.value = res.data.total

    // 模拟数据
    notifications.value = [
      {
        id: '1',
        type: 'system',
        title: '系统维护通知',
        content: '系统将于今晚 22:00-23:00 进行例行维护，请提前保存您的工作。',
        is_read: false,
        priority: 1,
        created_at: new Date().toISOString(),
      },
      {
        id: '2',
        type: 'device',
        title: '设备状态变更',
        content: '设备 Device-001 已从运行状态变为停止状态。',
        is_read: false,
        priority: 2,
        created_at: new Date(Date.now() - 3600000).toISOString(),
      },
      {
        id: '3',
        type: 'billing',
        title: '余额不足提醒',
        content: '您的账户余额已不足 10 元，请及时充值以避免服务中断。',
        is_read: true,
        priority: 3,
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

// 标记已读
async function markAsRead(notification: Notification) {
  try {
    // await notificationApi.markAsRead(notification.id)
    notification.is_read = true
    ElMessage.success('已标记为已读')
  } catch (error) {
    ElMessage.error('操作失败')
  }
}

// 全部标记已读
async function markAllAsRead() {
  try {
    await ElMessageBox.confirm('确定将所有未读通知标记为已读吗？')
    markingAll.value = true
    // await notificationApi.markAllAsRead()
    notifications.value.forEach(n => n.is_read = true)
    ElMessage.success('操作成功')
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('操作失败')
    }
  } finally {
    markingAll.value = false
  }
}

// 删除通知
async function deleteNotification(notification: Notification) {
  try {
    await ElMessageBox.confirm('确定删除此通知吗？')
    // await notificationApi.delete(notification.id)
    notifications.value = notifications.value.filter(n => n.id !== notification.id)
    ElMessage.success('删除成功')
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('删除失败')
    }
  }
}

// 打开设置
function openSettings() {
  router.push('/settings?tab=notifications')
}

// 格式化时间
function formatTime(date?: string) {
  if (!date) return '-'
  const d = new Date(date)
  const now = new Date()
  const diff = now.getTime() - d.getTime()

  if (diff < 60000) return '刚刚'
  if (diff < 3600000) return `${Math.floor(diff / 60000)} 分钟前`
  if (diff < 86400000) return `${Math.floor(diff / 3600000)} 小时前`
  if (diff < 604800000) return `${Math.floor(diff / 86400000)} 天前`
  return d.toLocaleDateString('zh-CN')
}

onMounted(() => {
  loadNotifications()
})
</script>

<style scoped>
.notifications-page {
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

.filter-bar {
  margin-bottom: 20px;
}

.notifications-list {
  min-height: 400px;
}

.notification-item {
  display: flex;
  align-items: flex-start;
  padding: 16px;
  border-radius: 8px;
  margin-bottom: 12px;
  background: var(--el-fill-color-light);
  transition: all 0.3s;
}

.notification-item:hover {
  background: var(--el-fill-color);
}

.notification-item.unread {
  background: var(--el-color-primary-light-9);
  border-left: 3px solid var(--el-color-primary);
}

.notification-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 48px;
  height: 48px;
  border-radius: 50%;
  margin-right: 16px;
  flex-shrink: 0;
}

.notification-icon.system {
  background: var(--el-color-primary-light-8);
  color: var(--el-color-primary);
}

.notification-icon.device {
  background: var(--el-color-success-light-8);
  color: var(--el-color-success);
}

.notification-icon.billing {
  background: var(--el-color-warning-light-8);
  color: var(--el-color-warning);
}

.notification-icon.security {
  background: var(--el-color-danger-light-8);
  color: var(--el-color-danger);
}

.notification-content {
  flex: 1;
  min-width: 0;
}

.notification-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
}

.notification-title {
  font-weight: 500;
  font-size: 15px;
}

.notification-time {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.notification-body {
  font-size: 14px;
  color: var(--el-text-color-regular);
  line-height: 1.6;
}

.notification-actions {
  display: flex;
  gap: 8px;
  margin-left: 16px;
  flex-shrink: 0;
}
</style>
