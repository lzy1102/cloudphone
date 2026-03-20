<template>
  <div class="backup-page">
    <!-- 存储配额卡片 -->
    <el-card class="storage-quota-card" shadow="hover">
      <div class="quota-header">
        <span class="title">存储空间</span>
        <el-button
          v-if="storagePercentage > 80"
          type="primary"
          size="small"
          @click="showPurchaseDialog"
        >
          购买空间
        </el-button>
      </div>
      <el-progress
        :percentage="storagePercentage"
        :status="storageStatus"
        :stroke-width="12"
        class="storage-progress"
      />
      <div class="quota-info">
        <span>已使用 {{ formatSize(usedBytes) }} / {{ quota?.max_backup_storage_gb || 0 }} GB</span>
        <span class="backup-count">备份数量: {{ usage?.backups || 0 }} / {{ quota?.max_backups || 0 }}</span>
      </div>
    </el-card>

    <el-row :gutter="20">
      <!-- 左侧：备份列表 -->
      <el-col :span="16">
        <el-card>
          <template #header>
            <div class="card-header">
              <span>备份管理</span>
              <div class="header-actions">
                <el-input
                  v-model="searchDevice"
                  placeholder="搜索设备名称"
                  clearable
                  style="width: 200px"
                  @input="filterBackups"
                >
                  <template #prefix>
                    <el-icon><Search /></el-icon>
                  </template>
                </el-input>
              </div>
            </div>
          </template>

          <el-table :data="filteredBackups" v-loading="loading" stripe>
            <el-table-column prop="device_name" label="设备名称" min-width="150" />
            <el-table-column label="最新备份" min-width="200">
              <template #default="{ row }">
                <div v-if="row.latest" class="backup-info">
                  <el-tag type="success" size="small">Latest</el-tag>
                  <span class="backup-time">{{ formatDate(row.latest.created_at) }}</span>
                  <span class="backup-size">{{ formatSize(row.latest.size) }}</span>
                </div>
                <span v-else class="no-backup">暂无备份</span>
              </template>
            </el-table-column>
            <el-table-column label="备用备份" min-width="200">
              <template #default="{ row }">
                <div v-if="row.standby" class="backup-info">
                  <el-tag type="info" size="small">Standby</el-tag>
                  <span class="backup-time">{{ formatDate(row.standby.created_at) }}</span>
                  <span class="backup-size">{{ formatSize(row.standby.size) }}</span>
                </div>
                <span v-else class="no-backup">-</span>
              </template>
            </el-table-column>
            <el-table-column label="操作" width="200" fixed="right">
              <template #default="{ row }">
                <el-button-group>
                  <el-button size="small" type="primary" @click="createBackup(row)">
                    <el-icon><Plus /></el-icon>
                  </el-button>
                  <el-button size="small" type="success" @click="restoreBackup(row)" :disabled="!row.latest">
                    <el-icon><RefreshRight /></el-icon>
                  </el-button>
                  <el-button size="small" type="info" @click="downloadBackup(row)" :disabled="!row.latest">
                    <el-icon><Download /></el-icon>
                  </el-button>
                </el-button-group>
              </template>
            </el-table-column>
          </el-table>
        </el-card>
      </el-col>

      <!-- 右侧：回收站 -->
      <el-col :span="8">
        <el-card>
          <template #header>
            <div class="card-header">
              <span>回收站</span>
              <el-button type="danger" size="small" link @click="clearRecycleBin" :disabled="recycleItems.length === 0">
                清空
              </el-button>
            </div>
          </template>

          <div v-if="recycleItems.length === 0" class="empty-recycle">
            <el-empty description="回收站为空" :image-size="80" />
          </div>

          <div v-else class="recycle-list">
            <div v-for="item in recycleItems" :key="item.id" class="recycle-item">
              <div class="item-header">
                <span class="device-name">{{ item.device_name }}</span>
                <el-tag size="small" type="info">{{ item.backups?.length || 0 }} 个备份</el-tag>
              </div>
              <div class="item-info">
                <span class="size">{{ formatSize(item.storage_size) }}</span>
                <span class="expires">剩余 {{ getRemainingDays(item.expires_at) }} 天</span>
              </div>
              <div class="item-actions">
                <el-button size="small" type="primary" @click="restoreFromRecycle(item)">
                  恢复
                </el-button>
                <el-button size="small" type="danger" @click="deleteFromRecycle(item)">
                  删除
                </el-button>
              </div>
            </div>
          </div>

          <div class="recycle-stats">
            <span>共 {{ recycleStats.total_items }} 条记录</span>
            <span>{{ formatSize(recycleStats.total_size) }}</span>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <!-- 创建备份对话框 -->
    <el-dialog v-model="createDialogVisible" title="创建备份" width="400px">
      <el-form :model="createForm" label-width="80px">
        <el-form-item label="设备">
          <el-input :value="createForm.deviceName" disabled />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="createForm.description" type="textarea" placeholder="备份备注（可选）" />
        </el-form-item>
        <el-alert type="info" :closable="false" show-icon>
          <template #title>
            备份策略：仅保留 latest 和 standby 两个版本
          </template>
        </el-alert>
      </el-form>
      <template #footer>
        <el-button @click="createDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="confirmCreateBackup" :loading="creating">创建备份</el-button>
      </template>
    </el-dialog>

    <!-- 恢复备份对话框 -->
    <el-dialog v-model="restoreDialogVisible" title="恢复备份" width="450px">
      <el-form :model="restoreForm" label-width="100px">
        <el-form-item label="设备">
          <el-input :value="restoreForm.deviceName" disabled />
        </el-form-item>
        <el-form-item label="备份版本">
          <el-radio-group v-model="restoreForm.version">
            <el-radio value="latest" :disabled="!restoreForm.hasLatest">
              最新备份 {{ restoreForm.hasLatest ? `(${formatSize(restoreForm.latestSize)})` : '' }}
            </el-radio>
            <el-radio value="standby" :disabled="!restoreForm.hasStandby">
              备用备份 {{ restoreForm.hasStandby ? `(${formatSize(restoreForm.standbySize)})` : '' }}
            </el-radio>
          </el-radio-group>
        </el-form-item>
        <el-alert type="warning" :closable="false" show-icon>
          <template #title>
            恢复将覆盖当前设备数据，请谨慎操作
          </template>
        </el-alert>
      </el-form>
      <template #footer>
        <el-button @click="restoreDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="confirmRestore" :loading="restoring">确认恢复</el-button>
      </template>
    </el-dialog>

    <!-- 购买配额对话框 -->
    <el-dialog v-model="purchaseDialogVisible" title="购买存储空间" width="500px">
      <div class="purchase-options">
        <div
          v-for="price in quotaPrices.filter(p => p.type === 'storage')"
          :key="`${price.type}-${price.quantity}`"
          class="purchase-option"
          :class="{ active: purchaseForm.quantity === price.quantity }"
          @click="purchaseForm.quantity = price.quantity"
        >
          <div class="option-name">{{ price.description }}</div>
          <div class="option-price">{{ price.cost_minutes }} 分钟</div>
        </div>
      </div>
      <el-alert type="info" :closable="false" show-icon class="purchase-alert">
        <template #title>
          购买的空间将立即生效，费用将从您的账户余额中扣除
        </template>
      </el-alert>
      <template #footer>
        <el-button @click="purchaseDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="confirmPurchase" :loading="purchasing">确认购买</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Search, Plus, RefreshRight, Download } from '@element-plus/icons-vue'
import { backupApi, recycleApi, type DeviceBackupInfo, type RecycleItem, type RecycleStats } from '@/api/backup'
import { authApi, type UserQuota, type UserUsage } from '@/api/auth'
import { billingApi, type QuotaPrice } from '@/api/billing'

// 用户配额和使用量
const quota = ref<UserQuota | null>(null)
const usage = ref<UserUsage | null>(null)

// 计算已使用字节数
const usedBytes = computed(() => {
  return (usage.value?.backup_storage_gb || 0) * 1024 * 1024 * 1024
})

// 计算存储百分比
const storagePercentage = computed(() => {
  if (!quota.value || quota.value.max_backup_storage_gb === 0) return 0
  const usedGB = usage.value?.backup_storage_gb || 0
  return Math.min(100, Math.round((usedGB / quota.value.max_backup_storage_gb) * 100))
})

// 存储状态
const storageStatus = computed(() => {
  if (storagePercentage.value >= 90) return 'exception'
  if (storagePercentage.value >= 80) return 'warning'
  return 'success'
})

// 配额价格表
const quotaPrices = ref<QuotaPrice[]>([])
const purchaseDialogVisible = ref(false)
const purchasing = ref(false)
const purchaseForm = reactive({
  type: 'storage',
  quantity: 10,
})

// 备份列表
const backups = ref<DeviceBackupInfo[]>([])
const loading = ref(false)
const searchDevice = ref('')

// 过滤后的备份
const filteredBackups = computed(() => {
  if (!searchDevice.value) return backups.value
  return backups.value.filter(b =>
    b.device_name.toLowerCase().includes(searchDevice.value.toLowerCase())
  )
})

// 回收站
const recycleItems = ref<RecycleItem[]>([])
const recycleStats = ref<RecycleStats>({
  total_items: 0,
  total_size: 0,
  max_items: 10,
})

// 创建备份
const createDialogVisible = ref(false)
const createForm = reactive({
  deviceId: '',
  deviceName: '',
  description: '',
})
const creating = ref(false)

// 恢复备份
const restoreDialogVisible = ref(false)
const restoreForm = reactive({
  deviceId: '',
  deviceName: '',
  version: 'latest',
  hasLatest: false,
  hasStandby: false,
  latestSize: 0,
  standbySize: 0,
})
const restoring = ref(false)

// 获取备份列表
async function fetchBackups() {
  loading.value = true
  try {
    const res = await backupApi.listDeviceBackups({ page: 1, page_size: 100 })
    backups.value = res.data.items || []
  } catch (error) {
    ElMessage.error('获取备份列表失败')
  } finally {
    loading.value = false
  }
}

// 获取回收站
async function fetchRecycleBin() {
  try {
    const [itemsRes, statsRes] = await Promise.all([
      recycleApi.list({ page: 1, page_size: 20 }),
      recycleApi.stats(),
    ])
    recycleItems.value = itemsRes.data.items || []
    recycleStats.value = statsRes.data
  } catch (error) {
    console.error('获取回收站失败', error)
  }
}

// 获取用户配额和使用量
async function fetchUserQuota() {
  try {
    const res = await authApi.getCurrentUser()
    quota.value = res.data.quota || null
    usage.value = res.data.usage || null
  } catch (error) {
    console.error('获取配额信息失败', error)
  }
}

// 显示购买对话框
async function showPurchaseDialog() {
  try {
    const res = await billingApi.getQuotaPrices()
    quotaPrices.value = res.data || []
    purchaseDialogVisible.value = true
  } catch (error) {
    ElMessage.error('获取价格表失败')
  }
}

// 购买配额
async function confirmPurchase() {
  purchasing.value = true
  try {
    await billingApi.purchaseQuota({
      type: purchaseForm.type,
      quantity: purchaseForm.quantity,
    })
    ElMessage.success('购买成功')
    purchaseDialogVisible.value = false
    fetchUserQuota()
  } catch (error: any) {
    ElMessage.error(error.response?.data?.message || '购买失败')
  } finally {
    purchasing.value = false
  }
}

// 过滤备份
function filterBackups() {
  // 由 computed 自动处理
}

// 创建备份
function createBackup(device: DeviceBackupInfo) {
  createForm.deviceId = device.device_id
  createForm.deviceName = device.device_name
  createForm.description = ''
  createDialogVisible.value = true
}

async function confirmCreateBackup() {
  creating.value = true
  try {
    await backupApi.create({
      device_id: createForm.deviceId,
      description: createForm.description,
    })
    ElMessage.success('备份任务已创建')
    createDialogVisible.value = false
    fetchBackups()
  } catch (error) {
    ElMessage.error('创建备份失败')
  } finally {
    creating.value = false
  }
}

// 恢复备份
function restoreBackup(device: DeviceBackupInfo) {
  restoreForm.deviceId = device.device_id
  restoreForm.deviceName = device.device_name
  restoreForm.hasLatest = !!device.latest
  restoreForm.hasStandby = !!device.standby
  restoreForm.latestSize = device.latest?.size || 0
  restoreForm.standbySize = device.standby?.size || 0
  restoreForm.version = device.latest ? 'latest' : 'standby'
  restoreDialogVisible.value = true
}

async function confirmRestore() {
  try {
    await ElMessageBox.confirm(
      '恢复将覆盖当前设备数据，确定要继续吗？',
      '确认恢复',
      { type: 'warning' }
    )
  } catch {
    return
  }

  restoring.value = true
  try {
    const backup = restoreForm.version === 'latest'
      ? backups.value.find(b => b.device_id === restoreForm.deviceId)?.latest
      : backups.value.find(b => b.device_id === restoreForm.deviceId)?.standby

    if (!backup) {
      ElMessage.error('备份不存在')
      return
    }

    await backupApi.restore({
      backup_id: backup.id,
      device_id: restoreForm.deviceId,
    })
    ElMessage.success('恢复任务已创建')
    restoreDialogVisible.value = false
  } catch (error) {
    ElMessage.error('恢复失败')
  } finally {
    restoring.value = false
  }
}

// 下载备份
async function downloadBackup(device: DeviceBackupInfo) {
  const backup = device.latest
  if (!backup) return

  try {
    const res = await backupApi.download(backup.id)
    window.open(res.data.url, '_blank')
  } catch (error) {
    ElMessage.error('下载失败')
  }
}

// 从回收站恢复
async function restoreFromRecycle(item: RecycleItem) {
  try {
    await ElMessageBox.confirm(
      `确定要恢复设备 "${item.device_name}" 吗？`,
      '恢复设备',
      { type: 'info' }
    )
    await recycleApi.restore(item.id)
    ElMessage.success('设备已恢复')
    fetchRecycleBin()
    fetchBackups()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('恢复失败')
    }
  }
}

// 从回收站删除
async function deleteFromRecycle(item: RecycleItem) {
  try {
    await ElMessageBox.confirm(
      `确定要永久删除设备 "${item.device_name}" 吗？此操作不可恢复。`,
      '永久删除',
      { type: 'warning' }
    )
    await recycleApi.delete(item.id)
    ElMessage.success('已永久删除')
    fetchRecycleBin()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('删除失败')
    }
  }
}

// 清空回收站
async function clearRecycleBin() {
  try {
    await ElMessageBox.confirm(
      '确定要清空回收站吗？此操作不可恢复。',
      '清空回收站',
      { type: 'warning' }
    )
    await recycleApi.clear()
    ElMessage.success('回收站已清空')
    fetchRecycleBin()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('清空失败')
    }
  }
}

// 格式化
function formatDate(date?: string) {
  if (!date) return '-'
  return new Date(date).toLocaleString('zh-CN')
}

function formatSize(size?: number) {
  if (!size) return '-'
  if (size < 1024) return `${size} B`
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`
  if (size < 1024 * 1024 * 1024) return `${(size / 1024 / 1024).toFixed(1)} MB`
  return `${(size / 1024 / 1024 / 1024).toFixed(2)} GB`
}

function getRemainingDays(expiresAt: string) {
  const now = new Date()
  const expires = new Date(expiresAt)
  const diff = expires.getTime() - now.getTime()
  return Math.max(0, Math.ceil(diff / (1000 * 60 * 60 * 24)))
}

onMounted(() => {
  fetchBackups()
  fetchRecycleBin()
  fetchUserQuota()
})
</script>

<style scoped>
.backup-page {
  padding: 20px;
}

.storage-quota-card {
  margin-bottom: 20px;
}

.quota-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 12px;
}

.quota-header .title {
  font-weight: 500;
  font-size: 16px;
}

.storage-progress {
  margin-bottom: 8px;
}

.quota-info {
  display: flex;
  justify-content: space-between;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.backup-count {
  color: var(--el-text-color-regular);
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.backup-info {
  display: flex;
  align-items: center;
  gap: 8px;
}

.backup-time {
  color: var(--el-text-color-secondary);
  font-size: 12px;
}

.backup-size {
  color: var(--el-text-color-regular);
  font-size: 12px;
}

.no-backup {
  color: var(--el-text-color-placeholder);
  font-size: 12px;
}

.empty-recycle {
  padding: 40px 0;
}

.recycle-list {
  max-height: 400px;
  overflow-y: auto;
}

.recycle-item {
  padding: 12px;
  border-bottom: 1px solid var(--el-border-color-lighter);
}

.recycle-item:last-child {
  border-bottom: none;
}

.item-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
}

.device-name {
  font-weight: 500;
}

.item-info {
  display: flex;
  justify-content: space-between;
  margin-bottom: 8px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.item-actions {
  display: flex;
  gap: 8px;
}

.recycle-stats {
  display: flex;
  justify-content: space-between;
  margin-top: 15px;
  padding-top: 15px;
  border-top: 1px solid var(--el-border-color-lighter);
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.purchase-options {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 12px;
  margin-bottom: 16px;
}

.purchase-option {
  padding: 16px;
  border: 1px solid var(--el-border-color);
  border-radius: 8px;
  text-align: center;
  cursor: pointer;
  transition: all 0.2s;
}

.purchase-option:hover {
  border-color: var(--el-color-primary);
}

.purchase-option.active {
  border-color: var(--el-color-primary);
  background-color: var(--el-color-primary-light-9);
}

.option-name {
  font-size: 14px;
  font-weight: 500;
  margin-bottom: 8px;
}

.option-price {
  font-size: 16px;
  color: var(--el-color-primary);
  font-weight: 600;
}

.purchase-alert {
  margin-top: 12px;
}
</style>
