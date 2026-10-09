<template>
  <div class="device-detail" v-loading="loading">
    <el-page-header @back="goBack" :title="device?.name || '设备详情'">
      <template #content>
        <div class="title-container">
          <el-input
            v-if="editingName"
            v-model="tempName"
            ref="nameInputRef"
            size="small"
            class="name-input"
            @keyup.enter="saveName"
            @keyup.escape="cancelEditName"
            @blur="saveName"
          />
          <span v-else class="title" @dblclick="startEditName">{{ device?.name || '加载中...' }}</span>
          <el-button
            v-if="!editingName && !isMobile"
            type="primary"
            link
            size="small"
            class="edit-name-btn"
            @click="startEditName"
          >
            <el-icon><Edit /></el-icon>
          </el-button>
          <el-tag :type="getStatusType(device?.status)" class="ml-2">
            {{ getStatusText(device?.status) }}
          </el-tag>
        </div>
      </template>
      <template #extra>
        <el-button-group :class="{ 'mobile-btn-group': isMobile }">
          <el-button
            :type="device?.status === 'running' ? 'warning' : 'success'"
            :size="isMobile ? 'small' : 'default'"
            @click="toggleDevice"
          >
            <el-icon>
              <VideoPlay v-if="device?.status !== 'running'" />
              <VideoPause v-else />
            </el-icon>
            {{ isMobile ? '' : (device?.status === 'running' ? '停止' : '启动') }}
          </el-button>
          <el-button type="primary" :size="isMobile ? 'small' : 'default'" @click="restartDevice" :disabled="device?.status !== 'running'">
            <el-icon><RefreshRight /></el-icon>
            {{ isMobile ? '' : '重启' }}
          </el-button>
          <el-button v-if="isAdmin" type="info" :size="isMobile ? 'small' : 'default'" @click="showBackupDialog">
            <el-icon><Folder /></el-icon>
            {{ isMobile ? '' : '备份' }}
          </el-button>
          <el-button type="success" :size="isMobile ? 'small' : 'default'" @click="openPushFromLibrary" :disabled="device?.status !== 'running'">
            <el-icon><Upload /></el-icon>
            {{ isMobile ? '' : '推送文件' }}
          </el-button>
        </el-button-group>
      </template>
    </el-page-header>

    <div class="content" :class="{ 'is-mobile': isMobile }">
      <div class="video-section">
        <el-card class="stream-card">
          <template #header>
            <div class="card-header">
              <span>实时画面</span>
              <div class="stream-actions" :class="{ 'mobile-actions': isMobile }">
                <el-button size="small" @click="takeScreenshot" :disabled="!connected">
                  <el-icon><Camera /></el-icon>
                  截图
                </el-button>
                <el-button size="small" @click="toggleFullscreen">
                  <el-icon><FullScreen /></el-icon>
                  全屏
                </el-button>
              </div>
            </div>
          </template>
          <div v-if="device && device.status === 'running'" class="stream-container">
            <DeviceStreamPlayer
              ref="streamPlayerRef"
              :device-id="deviceId"
              :width="device?.config?.width || 720"
              :height="device?.config?.height || 1280"
              :device-width="device?.config?.width || 720"
              :device-height="device?.config?.height || 1280"
              :show-stats="true"
              @connect="handleStreamConnect"
              @disconnect="handleStreamDisconnect"
              @error="handleStreamError"
              @screenshot="handleScreenshot"
            >
            </DeviceStreamPlayer>
          </div>
          <div v-else class="stream-placeholder">
            <el-icon :size="64" color="#909399"><VideoCamera /></el-icon>
            <p>设备未运行</p>
            <el-button type="primary" @click="toggleDevice">启动设备</el-button>
          </div>
        </el-card>

      </div>

      <!-- 右侧：设备信息 -->
      <div class="info-section">
        <el-card class="info-card">
          <template #header>
            <span>设备信息</span>
          </template>
          <el-descriptions :column="1" border>
            <el-descriptions-item label="设备ID">{{ device?.device_id }}</el-descriptions-item>
            <el-descriptions-item label="平台">
              <el-tag :type="getPlatformTagType(device?.platform)" size="small">
                {{ getPlatformText(device?.platform) }}
              </el-tag>
            </el-descriptions-item>
            <el-descriptions-item label="状态">
              <el-tag :type="getStatusType(device?.status)" size="small">
                {{ getStatusText(device?.status) }}
              </el-tag>
            </el-descriptions-item>
            <el-descriptions-item label="内存">{{ formatMemory(device?.config?.memory) }}</el-descriptions-item>
            <el-descriptions-item label="存储">{{ formatStorage(device?.config?.storage) }}</el-descriptions-item>
            <el-descriptions-item label="系统版本">
              {{ device?.config?.android_version || device?.config?.ios_version || '-' }}
            </el-descriptions-item>
            <el-descriptions-item label="节点">{{ device?.agent_id || '未分配' }}</el-descriptions-item>
            <el-descriptions-item label="创建时间">{{ formatDate(device?.created_at) }}</el-descriptions-item>
          </el-descriptions>
        </el-card>

        <!-- ADB 连接（自动化工具直连：AutoX / 按键精灵 / adb） -->
        <el-card class="info-card" v-if="device?.adb_port">
          <template #header>
            <div class="card-header">
              <span>ADB 调试</span>
              <el-tag :type="adbKeys.length > 0 ? 'success' : 'info'" size="small">
                {{ adbKeys.length > 0 ? `已授权 ${adbKeys.length}` : '未开放' }}
              </el-tag>
            </div>
          </template>
          <el-descriptions :column="1" border>
            <el-descriptions-item label="连接命令">
              <span class="adb-cmd">{{ adbConnectCmd }}</span>
              <el-button size="small" link type="primary" @click="copyAdbCmd">复制</el-button>
            </el-descriptions-item>
          </el-descriptions>
          <div class="adb-keys">
            <div v-for="k in adbKeys" :key="k.fingerprint" class="adb-key-row">
              <span class="adb-fp" :title="k.key">{{ k.fingerprint }}</span>
              <el-button size="small" link type="danger" @click="removeKey(k.fingerprint)">删除</el-button>
            </div>
            <div v-if="adbKeys.length === 0" class="adb-tip">
              当前谁都连不上（含你）。粘贴你的 ADB 公钥并添加后，你的 adb / AutoX / 按键精灵才能连。
            </div>
          </div>
          <el-input
            v-model="newPubkey"
            type="textarea"
            :rows="2"
            placeholder="粘贴 ADB 公钥（adbkey.pub 内容；老版本 adb 的 ssh-rsa 格式可能不被识别，推荐用下方生成）"
          />
          <div style="margin-top: 8px; display: flex; gap: 8px;">
            <el-button size="small" type="primary" :loading="keyAdding" @click="addKey">
              添加公钥并开放
            </el-button>
            <el-button size="small" :loading="keyGenerating" @click="generateKey">
              生成一对钥匙
            </el-button>
          </div>
          <div v-if="generatedPrivate" class="adb-priv">
            <div class="adb-tip">私钥（只显示这一次，请立即复制保存为 adbkey 文件）：</div>
            <el-input v-model="generatedPrivate" type="textarea" :rows="4" readonly />
            <el-button size="small" type="primary" @click="copyPrivate" style="margin-top: 8px">
              复制私钥
            </el-button>
          </div>
          <div class="adb-tip">
            推荐点「生成一对钥匙」，把私钥保存为你工具的 adbkey 文件（如 AutoX/按键精灵自带 adb 目录或本机 ~/.android/），
            公钥会自动授权。自己粘贴的钥匙须是新版 adb 生成的格式。设备需处于运行中。添加/删除后 adbd 会重启，
            当前 ADB 会话会断一次重连。端口不要暴露到公网。
          </div>
        </el-card>

        <!-- 备份信息 (仅管理员可见) -->
        <el-card class="backup-card" v-if="isAdmin">
          <template #header>
            <div class="card-header">
              <span>备份信息</span>
              <el-button size="small" type="primary" link @click="goToBackups">
                查看全部
              </el-button>
            </div>
          </template>
          <div v-if="backups.length === 0" class="empty-backup">
            <el-empty description="暂无备份" :image-size="60" />
          </div>
          <div v-else class="backup-list">
            <div v-for="backup in backups" :key="backup.id" class="backup-item">
              <div class="backup-info">
                <el-tag :type="backup.type === 'latest' ? 'success' : 'info'" size="small">
                  {{ backup.type === 'latest' ? '最新' : '备用' }}
                </el-tag>
                <span class="backup-size">{{ formatSize(backup.size) }}</span>
              </div>
              <div class="backup-time">{{ formatDate(backup.created_at) }}</div>
            </div>
          </div>
        </el-card>

        <!-- 使用统计 -->
        <el-card class="stats-card">
          <template #header>
            <span>使用统计</span>
          </template>
          <el-statistic title="本月使用时长" :value="stats.usageTime" suffix="小时" />
          <el-divider />
          <el-statistic title="本月费用" :value="stats.cost" prefix="¥" :precision="2" />
        </el-card>

        <!-- 文件浏览器 -->
        <el-card class="file-browser-card" v-if="device?.status === 'running'">
          <template #header>
            <span>文件管理</span>
          </template>
          <FileBrowser :device-id="deviceId" :table-height="300" />
        </el-card>
      </div>
    </div>

    <!-- 备份对话框 -->
    <el-dialog v-model="backupDialogVisible" title="创建备份" width="400px">
      <el-form :model="backupForm" label-width="80px">
        <el-form-item label="备份类型">
          <el-radio-group v-model="backupForm.type">
            <el-radio label="manual">手动备份</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="backupForm.description" type="textarea" placeholder="备份备注（可选）" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="backupDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="createBackup" :loading="backingUp">创建备份</el-button>
      </template>
    </el-dialog>

    <!-- 从文件库选择推送对话框 -->
    <el-dialog
      v-model="pushFromLibVisible"
      title="从文件库推送到手机"
      width="600px"
      :close-on-click-modal="!pushFromLibLoading"
    >
      <el-table
        :data="libFiles"
        v-loading="libFilesLoading"
        stripe
        highlight-current-row
        @current-change="onLibFileSelect"
        style="margin-bottom: 16px;"
      >
        <el-table-column label="文件名" min-width="250">
          <template #default="{ row }">
            {{ row.file_name }}
          </template>
        </el-table-column>
        <el-table-column label="大小" width="100">
          <template #default="{ row }">
            {{ formatLibSize(row.file_size) }}
          </template>
        </el-table-column>
      </el-table>
      <el-form label-position="top" v-if="selectedLibFile">
        <el-form-item label="推送到手机的位置：">
          <el-select v-model="pushFromLibPath" style="width: 100%;">
            <el-option
              v-for="opt in pushFromLibPathOptions"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item v-if="pushFromLibPath === 'custom'" label="自定义路径：">
          <el-input v-model="pushFromLibPathCustom" placeholder="/sdcard/Download/" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="pushFromLibVisible = false" :disabled="pushFromLibLoading">取消</el-button>
        <el-button type="primary" @click="confirmPushFromLib" :loading="pushFromLibLoading" :disabled="!selectedLibFile">
          {{ pushFromLibLoading ? '推送中...' : '确认推送' }}
        </el-button>
      </template>
    </el-dialog>

  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted, computed, nextTick, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox, ElInput } from 'element-plus'
import { useUserStore } from '@/stores/user'
import {
  VideoPlay, VideoPause, RefreshRight, Folder, Camera, FullScreen,
  VideoCamera, Edit, Upload
} from '@element-plus/icons-vue'
import { deviceApi, type Device } from '@/api/device'
import { fileLibraryApi } from '@/api/fileLibrary'
import { backupApi, type Backup } from '@/api/backup'
import DeviceStreamPlayer from '@/components/DeviceStreamPlayer.vue'
import FileBrowser from '@/components/FileBrowser.vue'
import { useOperationFeedback } from '@/composables/useOperationFeedback'
import { useMobile } from '@/composables/useMobile'

defineOptions({ name: 'DeviceDetail' })

const route = useRoute()
const router = useRouter()
const userStore = useUserStore()
const { isMobile } = useMobile()

// 操作反馈服务
const { executeWithFeedback } = useOperationFeedback()

const deviceId = computed(() => route.params.id as string)
const isAdmin = computed(() => userStore.isAdmin)
const device = ref<Device | null>(null)
const loading = ref(true)
const connected = ref(false)

// ADB 连接命令：host 取页面地址（内网/公网自适应），端口来自设备记录
const adbConnectCmd = computed(() => {
  if (!device.value?.adb_port) return ''
  return `adb connect ${window.location.hostname}:${device.value.adb_port}`
})

function copyAdbCmd() {
  if (!adbConnectCmd.value) return
  navigator.clipboard.writeText(adbConnectCmd.value).then(
    () => ElMessage.success('已复制到剪贴板'),
    () => ElMessage.warning('复制失败，请手动复制'),
  )
}

// ADB 授权钥匙
const adbKeys = ref<{ fingerprint: string; key: string }[]>([])
const newPubkey = ref('')
const keyAdding = ref(false)
const keyGenerating = ref(false)
const generatedPrivate = ref('')

async function generateKey() {
  keyGenerating.value = true
  generatedPrivate.value = ''
  try {
    const res = await deviceApi.generateADBKey(deviceId.value)
    const data = res.data as unknown as { private: string; public: string }
    generatedPrivate.value = data.private || ''
    if (data.public) {
      try {
        await deviceApi.addADBKey(deviceId.value, data.public)
        ElMessage.success('钥匙已生成并自动授权，请复制保存私钥（只显示这一次）')
      } catch (e: any) {
        ElMessage.warning('钥匙已生成但自动授权失败，请手动添加公钥')
      }
      setTimeout(fetchADBKeys, 12000)
    }
  } catch (e: any) {
    ElMessage.error(e?.message || '生成失败')
  } finally {
    keyGenerating.value = false
  }
}

function copyPrivate() {
  if (!generatedPrivate.value) return
  navigator.clipboard.writeText(generatedPrivate.value).then(
    () => ElMessage.success('私钥已复制，请保存为 adbkey 文件'),
    () => ElMessage.warning('复制失败，请手动复制'),
  )
}

async function fetchADBKeys() {
  if (!deviceId.value) return
  try {
    const res = await deviceApi.listADBKeys(deviceId.value)
    adbKeys.value = res.data || []
  } catch {
    adbKeys.value = []
  }
}

async function addKey() {
  if (!newPubkey.value.trim()) {
    ElMessage.warning('请先粘贴 ADB 公钥')
    return
  }
  keyAdding.value = true
  try {
    await deviceApi.addADBKey(deviceId.value, newPubkey.value.trim())
    ElMessage.success('已添加，adbd 重启后生效（约 10 秒）')
    newPubkey.value = ''
    setTimeout(fetchADBKeys, 12000)
  } catch (e: any) {
    ElMessage.error(e?.message || '添加失败')
  } finally {
    keyAdding.value = false
  }
}

async function removeKey(fingerprint: string) {
  try {
    await ElMessageBox.confirm('删除该公钥后，对应电脑将无法再连接，确定？', '删除公钥', { type: 'warning' })
  } catch {
    return
  }
  try {
    await deviceApi.removeADBKey(deviceId.value, fingerprint)
    ElMessage.success('已删除')
    setTimeout(fetchADBKeys, 12000)
  } catch (e: any) {
    ElMessage.error(e?.message || '删除失败')
  }
}

// 备份
const backups = ref<Backup[]>([])
const backupDialogVisible = ref(false)
const backupForm = reactive({
  type: 'manual',
  description: '',
})
const backingUp = ref(false)

// 统计
const stats = reactive({
  usageTime: 0,
  cost: 0,
})

// 设备名称编辑
const editingName = ref(false)
const tempName = ref('')
const nameInputRef = ref<InstanceType<typeof ElInput>>()
const savingName = ref(false)

function startEditName() {
  if (!device.value) return
  tempName.value = device.value.name
  editingName.value = true
  nextTick(() => {
    nameInputRef.value?.focus()
  })
}

async function saveName() {
  if (!editingName.value || !device.value) return
  
  const newName = tempName.value.trim()
  if (!newName) {
    ElMessage.warning('设备名称不能为空')
    tempName.value = device.value.name
    editingName.value = true
    return
  }
  
  if (newName === device.value.name) {
    editingName.value = false
    return
  }
  
  savingName.value = true
  try {
    await deviceApi.update(device.value.id, { name: newName })
    device.value.name = newName
    editingName.value = false
    ElMessage.success('设备名称已更新')
  } catch (error: any) {
    ElMessage.error(error?.message || '更新设备名称失败')
    tempName.value = device.value.name
    editingName.value = true
  } finally {
    savingName.value = false
  }
}

function cancelEditName() {
  editingName.value = false
  tempName.value = ''
}

// 流播放器引用
const streamPlayerRef = ref<InstanceType<typeof DeviceStreamPlayer>>()

// 获取设备详情
async function fetchDevice() {
  loading.value = true
  try {
    const res = await deviceApi.get(deviceId.value)
    device.value = res.data
    fetchADBKeys()
  } catch (error: any) {
    ElMessage.error(error?.message || '获取设备信息失败')
  } finally {
    loading.value = false
  }
}

// 获取备份列表
async function fetchBackups() {
  try {
    const res = await backupApi.getDeviceBackups(deviceId.value)
    backups.value = res.data || []
  } catch (error) {
    console.error('获取备份失败', error)
  }
}

// 启动/停止设备（异步，不阻塞 UI）
async function toggleDevice() {
  if (!device.value) return

  const id = device.value.id
  if (device.value.status === 'running') {
    try {
      await deviceApi.stop(id)
      ElMessage.info('设备停止中')
      fetchDevice()
      pollDeviceUntilStatus(id, 'stopped', '设备已停止')
    } catch (e: any) {
      ElMessage.error(e?.message || '设备停止失败')
    }
  } else {
    try {
      await deviceApi.start(id)
      ElMessage.info('设备启动中')
      fetchDevice()
      pollDeviceUntilStatus(id, 'running', '设备已启动')
    } catch (e: any) {
      ElMessage.error(e?.message || '设备启动失败')
    }
  }
}

// 重启设备（异步，不阻塞 UI）
async function restartDevice() {
  if (!device.value) return

  try {
    await deviceApi.restart(device.value.id)
    ElMessage.info('设备重启中')
    fetchDevice()
    pollDeviceUntilStatus(device.value.id, 'running', '设备已重启')
  } catch (e: any) {
    ElMessage.error(e?.message || '设备重启失败')
  }
}

async function pollDeviceUntilStatus(deviceId: string, targetStatus: string, successMessage: string) {
  const maxAttempts = 30
  for (let i = 0; i < maxAttempts; i++) {
    await new Promise(r => setTimeout(r, 3000))
    try {
      const res = await deviceApi.get(deviceId)
      if (res.data?.status === targetStatus) {
        ElMessage.success(successMessage)
        fetchDevice()
        return
      }
      if (res.data?.status === 'error') {
        ElMessage.error('设备操作失败')
        return
      }
    } catch {
      // 忽略轮询期间的临时错误
    }
  }
}

// 截图
function takeScreenshot() {
  streamPlayerRef.value?.takeScreenshot()
}

// 全屏
function toggleFullscreen() {
  streamPlayerRef.value?.toggleFullscreen?.()
}

// 显示备份对话框
function showBackupDialog() {
  backupForm.description = ''
  backupDialogVisible.value = true
}

// 创建备份
async function createBackup() {
  backingUp.value = true
  try {
    const result = await executeWithFeedback('create-backup', () => backupApi.create({
      device_id: deviceId.value,
      type: backupForm.type,
      description: backupForm.description,
    }), {
      title: '创建备份',
      successMessage: '备份任务已创建',
      errorMessage: '创建备份失败'
    })
    if (result) {
      backupDialogVisible.value = false
      fetchBackups()
    }
  } finally {
    backingUp.value = false
  }
}

// 流连接回调
function handleStreamConnect() {
  connected.value = true
}

function handleStreamDisconnect() {
  connected.value = false
}

function handleStreamError(error: Error) {
  ElMessage.error(`连接失败: ${error.message}`)
}

function handleScreenshot(_dataUrl: string) {
  ElMessage.success('截图已保存')
}

// 返回
function goBack() {
  router.push('/devices')
}

// 跳转备份页
function goToBackups() {
  router.push('/backups')
}

// 状态样式
function getStatusType(status?: string): '' | 'success' | 'warning' | 'info' | 'danger' | 'primary' {
  const map: Record<string, '' | 'success' | 'warning' | 'info' | 'danger' | 'primary'> = {
    running: 'success',
    stopped: 'info',
    creating: 'warning',
    starting: 'warning',
    stopping: 'warning',
    pending: 'info',
    error: 'danger',
    deleted: 'info',
  }
  return map[status || ''] || 'info'
}

function getStatusText(status?: string) {
  const map: Record<string, string> = {
    running: '运行中',
    stopped: '已停止',
    creating: '创建中',
    starting: '启动中',
    stopping: '停止中',
    pending: '等待中',
    error: '错误',
    deleted: '已删除',
  }
  return map[status || ''] || status || '-'
}

// 日期格式化
function formatDate(date?: string) {
  if (!date) return '-'
  return new Date(date).toLocaleString('zh-CN')
}

// 平台文本
function getPlatformText(platform?: string): string {
  if (platform === 'ios') return 'iOS'
  if (platform === 'android') return 'Android'
  return 'Android'
}

// 平台标签类型
function getPlatformTagType(platform?: string): '' | 'success' | 'warning' | 'info' | 'danger' | 'primary' {
  if (platform === 'ios') return 'primary'
  return 'success'
}

// 大小格式化
function formatSize(size?: number) {
  if (!size) return '-'
  if (size < 1024) return `${size} B`
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`
  if (size < 1024 * 1024 * 1024) return `${(size / 1024 / 1024).toFixed(1)} MB`
  return `${(size / 1024 / 1024 / 1024).toFixed(2)} GB`
}

function formatMemory(memory?: number) {
  if (!memory) return '2 GB'
  if (memory < 100) return `${memory} GB`
  return `${(memory / 1024).toFixed(0)} GB`
}

function formatStorage(storage?: number) {
  if (!storage) return '8 GB'
  if (storage < 200) return `${storage} GB`
  return `${(storage / 1024).toFixed(0)} GB`
}

onMounted(() => {
  fetchDevice()
  if (isAdmin.value) {
    fetchBackups()
  }
})

const pushFromLibVisible = ref(false)
const pushFromLibLoading = ref(false)
const libFiles = ref<any[]>([])
const libFilesLoading = ref(false)
const selectedLibFile = ref<any>(null)
const pushFromLibPath = ref('/sdcard/Download/')
const pushFromLibPathCustom = ref('')
const pushFromLibPathOptions = [
  { label: 'Download（下载目录）', value: '/sdcard/Download/' },
  { label: 'Pictures（图片目录）', value: '/sdcard/Pictures/' },
  { label: 'Music（音乐目录）', value: '/sdcard/Music/' },
  { label: 'Movies（视频目录）', value: '/sdcard/Movies/' },
  { label: 'Documents（文档目录）', value: '/sdcard/Documents/' },
  { label: '自定义路径', value: 'custom' },
]

async function openPushFromLibrary() {
  pushFromLibVisible.value = true
  selectedLibFile.value = null
  pushFromLibPath.value = '/sdcard/Download/'
  libFilesLoading.value = true
  try {
    const res = await fileLibraryApi.list({ page: 1, page_size: 100 })
    libFiles.value = res.data?.items || res.data?.list || []
  } catch {
    libFiles.value = []
  } finally {
    libFilesLoading.value = false
  }
}

function onLibFileSelect(row: any) {
  selectedLibFile.value = row
}

function formatLibSize(bytes: number): string {
  if (!bytes) return '0 B'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(1)} GB`
}

async function confirmPushFromLib() {
  if (!selectedLibFile.value) return
  const remotePath = pushFromLibPath.value === 'custom'
    ? (pushFromLibPathCustom.value || '/sdcard/Download/')
    : pushFromLibPath.value
  pushFromLibLoading.value = true
  try {
    const resp = await fileLibraryApi.pushToDevice(selectedLibFile.value.id, deviceId.value, remotePath)
    const actualPath = resp.data?.remote_path || remotePath
    ElMessage.success(`${selectedLibFile.value.file_name} 已推送到手机 ${actualPath}`)
    pushFromLibVisible.value = false
  } catch (e: any) {
    ElMessage.error(`推送失败: ${e?.message || e}`)
  } finally {
    pushFromLibLoading.value = false
  }
}

watch(deviceId, (newId, oldId) => {
  if (!newId || newId === oldId) return
  console.log('[DeviceDetail] deviceId changed:', oldId, '->', newId)
  fetchDevice()
  if (isAdmin.value) {
    fetchBackups()
  }
})
</script>

<style scoped>
.device-detail {
  padding: 20px;
}

.title {
  font-size: 18px;
  font-weight: 600;
}

.title-container {
  display: flex;
  align-items: center;
  gap: 8px;
}

.name-input {
  width: 200px;
}

.edit-name-btn {
  padding: 4px;
  cursor: pointer;
  opacity: 0.6;
  transition: opacity 0.2s;
}

.edit-name-btn:hover {
  opacity: 1;
}

.title {
  cursor: pointer;
  user-select: none;
}

.title:hover {
  color: var(--el-color-primary);
}

.ml-2 {
  margin-left: 8px;
}

.content {
  margin-top: 20px;
  display: flex;
  justify-content: center;
  gap: 20px;
  align-items: flex-start;
}

.content.is-mobile {
  flex-direction: column;
  align-items: center;
}

.video-section {
  flex: 0 0 auto;
}

.info-section {
  flex: 0 0 auto;
  min-width: 280px;
  max-width: 380px;
}

.content.is-mobile .info-section {
  width: 100%;
  max-width: 100%;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.stream-card {
  margin-bottom: 20px;
}

.stream-card :deep(.el-card__body) {
  padding: 0;
}

.stream-actions {
  display: flex;
  gap: 8px;
}

.stream-placeholder {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  height: 400px;
  background: #f5f7fa;
  border-radius: 4px;
}

.stream-container {
  position: relative;
  overflow: hidden;
}

.stream-placeholder p {
  margin: 16px 0;
  color: #909399;
}

.info-card,
.backup-card,
.stats-card {
  margin-bottom: 20px;
}

.backup-list {
  max-height: 200px;
  overflow-y: auto;
}

.backup-item {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 10px 0;
  border-bottom: 1px solid var(--el-border-color-lighter);
}

.backup-item:last-child {
  border-bottom: none;
}

.backup-info {
  display: flex;
  align-items: center;
  gap: 8px;
}

.backup-size {
  color: var(--el-text-color-secondary);
  font-size: 12px;
}

.backup-time {
  color: var(--el-text-color-secondary);
  font-size: 12px;
}

.empty-backup {
  padding: 20px 0;
}

.mobile-btn-group {
  .el-button {
    padding: 5px 8px;
  }
}

.mobile-actions {
  flex-wrap: wrap;
  gap: 4px;

  .el-button {
    padding: 4px 8px;
    font-size: 12px;
  }
}

.adb-cmd {
  font-family: monospace;
  margin-right: 8px;
}

.adb-tip {
  margin-top: 8px;
  font-size: 12px;
  color: #909399;
}

.adb-keys {
  margin: 8px 0;
}

.adb-key-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 4px 0;
  border-bottom: 1px solid #f0f0f0;
}

.adb-fp {
  font-family: monospace;
  font-size: 12px;
}

.adb-priv {
  margin-top: 8px;
}

@media (max-width: 768px) {
  .device-detail {
    padding: 8px;
  }

  .title {
    font-size: 15px;
    max-width: 120px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .content {
    margin-top: 12px;
    flex-direction: column;
    align-items: center;
    gap: 12px;
  }
  .info-section {
    width: 100%;
    max-width: 100%;
    min-width: auto;
  }

  .stream-card :deep(.el-card__header) {
    padding: 8px 12px;
  }

  .stream-placeholder {
    height: 300px;
  }

  .info-card,
  .backup-card,
  .stats-card,
  .file-browser-card {
    margin-bottom: 12px;
  }
}
</style>
