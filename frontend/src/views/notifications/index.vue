<template>
  <div class="notifications-page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>通知中心</span>
          <div class="header-actions">
            <el-badge :value="unreadCount" :hidden="unreadCount === 0" class="unread-badge">
              <el-button size="small" @click="markAllAsRead" :loading="markingAll">
                全部标记已读
              </el-button>
            </el-badge>
            <el-button size="small" @click="openSettings">
              <el-icon><Setting /></el-icon>
              通知设置
            </el-button>
          </div>
        </div>
      </template>

      <div class="filter-bar">
        <el-radio-group v-model="filterType" @change="onFilterChange">
          <el-radio-button value="all">全部</el-radio-button>
          <el-radio-button value="unread">未读</el-radio-button>
          <el-radio-button value="system">系统</el-radio-button>
          <el-radio-button value="device">设备</el-radio-button>
          <el-radio-button value="billing">计费</el-radio-button>
          <el-radio-button value="security">安全</el-radio-button>
        </el-radio-group>
      </div>

      <div class="notifications-list" v-loading="loading">
        <el-empty v-if="notifications.length === 0" description="暂无通知" />
        <div v-else class="notification-item" :class="{ unread: !n.is_read }" v-for="n in notifications" :key="n.id">
          <div class="notification-icon" :class="n.type">
            <el-icon v-if="n.type === 'system'" :size="24"><Bell /></el-icon>
            <el-icon v-else-if="n.type === 'device'" :size="24"><Iphone /></el-icon>
            <el-icon v-else-if="n.type === 'billing'" :size="24"><Wallet /></el-icon>
            <el-icon v-else-if="n.type === 'security'" :size="24"><Lock /></el-icon>
            <el-icon v-else :size="24"><BellIcon /></el-icon>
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

      <el-pagination
        v-if="total > 0"
        v-model:current-page="currentPage"
        v-model:page-size="pageSize"
        :total="total"
        :page-sizes="[10, 20, 50]"
        layout="total, prev, pager, next"
        background
        @current-change="loadNotifications"
        @size-change="onPageSizeChange"
      />
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Bell, Iphone, Wallet, Lock, Notification as BellIcon, Setting } from '@element-plus/icons-vue'
import { useRouter } from 'vue-router'
import { notificationApi, type Notification } from '@/api/notification'

const router = useRouter()
const loading = ref(false)
const markingAll = ref(false)
const notifications = ref<Notification[]>([])
const total = ref(0)
const currentPage = ref(1)
const pageSize = ref(20)
const unreadCount = ref(0)
const filterType = ref('all')

async function loadNotifications() {
  loading.value = true
  try {
    const params: Record<string, unknown> = {
      page: currentPage.value,
      page_size: pageSize.value,
    }
    if (filterType.value !== 'all') {
      if (filterType.value === 'unread') {
        params.is_read = false
      } else {
        params.type = filterType.value
      }
    }
    const res = await notificationApi.list(params)
    notifications.value = res.data.items || []
    total.value = res.data.total || 0
    updateUnreadCount()
  } catch (error) {
    ElMessage.error('加载通知失败')
  } finally {
    loading.value = false
  }
}

async function markAsRead(notification: Notification) {
  try {
    await notificationApi.markAsRead([notification.id])
    notification.is_read = true
    unreadCount.value = Math.max(0, unreadCount.value - 1)
    ElMessage.success('已标记为已读')
  } catch (error) {
    ElMessage.error('操作失败')
  }
}

async function markAllAsRead() {
  if (unreadCount.value === 0) {
    ElMessage.info('没有未读通知')
    return
  }
  try {
    await ElMessageBox.confirm('确定将所有未读通知标记为已读吗？')
    markingAll.value = true
    await notificationApi.markAllAsRead()
    notifications.value.forEach(n => n.is_read = true)
    unreadCount.value = 0
    ElMessage.success('操作成功')
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('操作失败')
    }
  } finally {
    markingAll.value = false
  }
}

async function deleteNotification(notification: Notification) {
  try {
    await ElMessageBox.confirm('确定删除此通知吗？')
    await notificationApi.delete(notification.id)
    if (!notification.is_read) {
      unreadCount.value = Math.max(0, unreadCount.value - 1)
    }
    notifications.value = notifications.value.filter(n => n.id !== notification.id)
    total.value = Math.max(0, total.value - 1)
    ElMessage.success('删除成功')
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('删除失败')
    }
  }
}

function onFilterChange() {
  currentPage.value = 1
  loadNotifications()
}

function onPageSizeChange() {
  currentPage.value = 1
  loadNotifications()
}

function updateUnreadCount() {
  unreadCount.value = notifications.value.filter(n => !n.is_read).length
}

function openSettings() {
  router.push('/settings?tab=notifications')
}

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

.unread-badge {
  margin-right: 8px;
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
