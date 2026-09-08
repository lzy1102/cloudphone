<template>
  <div class="multi-view-page">
    <!-- 顶部工具栏 -->
    <div class="toolbar">
      <div class="toolbar-left">
        <el-button @click="goBack">
          <el-icon><ArrowLeft /></el-icon>
          返回
        </el-button>
        <el-divider direction="vertical" />
        <el-button @click="showDeviceSelector">
          <el-icon><Plus /></el-icon>
          添加设备
        </el-button>
        <el-button @click="removeSelectedDevices" :disabled="selectedDevices.size === 0">
          <el-icon><Minus /></el-icon>
          移除选中
        </el-button>
        <el-dropdown @command="handleBatchCommand" :disabled="selectedDevices.size === 0">
          <el-button>
            批量操作
            <el-icon class="el-icon--right"><ArrowDown /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item command="start">启动</el-dropdown-item>
              <el-dropdown-item command="stop">停止</el-dropdown-item>
              <el-dropdown-item command="restart">重启</el-dropdown-item>
              <el-dropdown-item command="capture">截图</el-dropdown-item>
              <el-dropdown-item command="installApp">安装应用</el-dropdown-item>
              <el-dropdown-item command="pushFromLib">从文件库推送</el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </div>
      <div class="toolbar-center">
        <el-radio-group v-model="columnsPerRow" size="small">
          <el-radio-button :value="2">2列</el-radio-button>
          <el-radio-button :value="3">3列</el-radio-button>
          <el-radio-button :value="4">4列</el-radio-button>
        </el-radio-group>
      </div>
      <div class="toolbar-right">
        <el-switch
          v-model="syncControlEnabled"
          active-text="同步控制"
          inactive-text="同步控制"
          :disabled="!baseDeviceId || selectedDevices.size <= 1"
        />
        <el-button @click="refreshAll" :loading="refreshing">
          <el-icon><Refresh /></el-icon>
          刷新
        </el-button>
      </div>
    </div>

    <!-- 设备网格 -->
    <div class="device-grid" :class="gridClass">
      <div
        v-for="[deviceId, state] in deviceStates"
        :key="deviceId"
        class="device-cell"
        :class="{ 
          selected: selectedDevices.has(deviceId), 
          error: state.connectionStatus === 'error',
          'base-device': deviceId === baseDeviceId,
          dragging: dragSourceId === deviceId
        }"
        draggable="true"
        @dragstart="handleDragStart($event, deviceId)"
        @dragover.prevent
        @drop="handleDrop($event, deviceId)"
      >
        <div class="device-header" @click="handleDeviceClick(deviceId)">
          <el-checkbox
            :model-value="selectedDevices.has(deviceId)"
            @change="() => handleDeviceClick(deviceId)"
            @click.stop
          />
          <el-icon class="platform-icon-mini" :class="`platform-${state.platform || 'android'}`">
            <Monitor v-if="state.platform !== 'ios'" />
            <Iphone v-else />
          </el-icon>
          <span class="device-name">{{ state.name || deviceId }}</span>
          <el-tag v-if="deviceId === baseDeviceId" type="primary" size="small">
            基准
          </el-tag>
          <el-tag :type="getDeviceStatusTagType(state.deviceStatus)" size="small">
            {{ getDeviceStatusText(state.deviceStatus) }}
          </el-tag>
          <el-button
            v-if="selectedDevices.has(deviceId)"
            size="small"
            @click.stop="setBaseDevice(deviceId)"
            :type="deviceId === baseDeviceId ? 'primary' : 'default'"
          >
            {{ deviceId === baseDeviceId ? '基准设备' : '设为基准' }}
          </el-button>
        </div>
        <div class="device-preview" @click.stop>
          <DevicePreviewPlayer
            v-if="state.session"
            :ref="(el: any) => { if (el) playerRefs[deviceId] = el }"
            :device-id="deviceId"
            :device-name="state.name"
            :session="state.session"
            :show-stats="true"
            @connect="handleDeviceConnect"
            @disconnect="handleDeviceDisconnect"
            @error="handleDeviceError"
            @touch="handleDeviceTouch"
            @swipe="handleDeviceSwipe"
            @key="handleDeviceKey"
            @text="handleDeviceText"
          />
          <div v-else class="preview-placeholder">
            <el-icon :size="32"><VideoCamera /></el-icon>
            <span>{{ getPlaceholderText(state.connectionStatus) }}</span>
          </div>
        </div>
      </div>

      <!-- 空状态 -->
      <div v-if="deviceStates.size === 0" class="empty-state">
        <el-empty description="暂无设备，请点击上方按钮添加设备">
          <el-button type="primary" @click="showDeviceSelector">
            <el-icon><Plus /></el-icon>
            添加设备
          </el-button>
        </el-empty>
      </div>
    </div>

    <!-- 从文件库推送对话框 -->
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

    <!-- 设备选择对话框 -->
    <el-dialog
      v-model="deviceSelectorVisible"
      title="选择设备"
      width="600px"
      destroy-on-close
    >
      <div class="device-selector">
        <el-input
          v-model="deviceSearch"
          placeholder="搜索设备名称"
          clearable
          class="search-input"
        />
        <el-table
          ref="deviceTableRef"
          :data="availableDevices"
          v-loading="loadingDevices"
          @selection-change="handleSelectionChange"
          max-height="400"
        >
          <el-table-column type="selection" width="50" />
          <el-table-column prop="name" label="设备名称" min-width="150">
            <template #default="{ row }">
              <div class="device-name-with-platform">
                <el-icon class="platform-icon" :class="`platform-${row.platform || 'android'}`">
                  <Monitor v-if="row.platform !== 'ios'" />
                  <Iphone v-else />
                </el-icon>
                <span>{{ row.name }}</span>
                <el-tag size="small" :type="getPlatformTagType(row.platform)" class="platform-tag">
                  {{ getPlatformText(row.platform) }}
                </el-tag>
              </div>
            </template>
          </el-table-column>
          <el-table-column prop="status" label="状态" width="100">
            <template #default="{ row }">
              <el-tag :type="getStatusTagType(row.status)" size="small">
                {{ getStatusText(row.status) }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="agent_id" label="节点" width="120">
            <template #default="{ row }">
              <el-tag size="small" type="info">{{ row.agent_id || '未分配' }}</el-tag>
            </template>
          </el-table-column>
        </el-table>
        <div class="selected-info">
          已选择 {{ selectedNewDevices.length }} 个设备
        </div>
      </div>
      <template #footer>
        <el-button @click="deviceSelectorVisible = false">取消</el-button>
        <el-button
          type="primary"
          @click="confirmAddDevices"
          :disabled="selectedNewDevices.length === 0"
        >
          确认添加
        </el-button>
      </template>
    </el-dialog>

  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  Plus, Minus, Refresh, VideoCamera, ArrowDown, Monitor, Iphone, ArrowLeft
} from '@element-plus/icons-vue'
import { deviceApi, type Device, type StreamSession } from '@/api/device'
import { fileLibraryApi } from '@/api/fileLibrary'
import DevicePreviewPlayer from './components/DevicePreviewPlayer.vue'

defineOptions({ name: 'DeviceMultiView' })

const router = useRouter()

function goBack() {
  router.push('/devices')
}

// 设备状态
interface DeviceState {
  id: string
  deviceId: string
  name: string
  platform?: string
  deviceStatus: string
  connectionStatus: 'connecting' | 'connected' | 'disconnected' | 'error'
  session?: StreamSession
  error?: string
}

// Columns per row
const columnsPerRow = ref(2)

// Device states
const deviceStates = reactive<Map<string, DeviceState>>(new Map())

// Selected devices for batch operations (reactive Set: ref<Set> mutations don't trigger updates)
const selectedDevices = reactive<Set<string>>(new Set())

// Base device for sync control
const baseDeviceId = ref<string>('')

// Sync control enabled
const syncControlEnabled = ref(false)

// Refreshing
const refreshing = ref(false)

// Device selector
const deviceSelectorVisible = ref(false)
const deviceSearch = ref('')
const availableDevices = ref<Device[]>([])
const loadingDevices = ref(false)
const selectedNewDevices = ref<Device[]>([])

// Grid class - dynamic columns
const gridClass = computed(() => `grid-cols-${columnsPerRow.value}`)

// 预览尺寸由aspect-ratio自动调整

// Show device selector
async function showDeviceSelector() {
  deviceSelectorVisible.value = true
  await fetchAvailableDevices()
}

// Fetch available devices
async function fetchAvailableDevices() {
  loadingDevices.value = true
  try {
    const res = await deviceApi.list({ status: 'running', page_size: 100 })
    // Filter out already added devices
    const addedIds = new Set(deviceStates.keys())
    availableDevices.value = (res.data.items || []).filter(d => !addedIds.has(d.id))
  } catch (error) {
    ElMessage.error('获取设备列表失败')
  } finally{
    loadingDevices.value = false
  }
}

// Handle selection change
function handleSelectionChange(selection: Device[]){
  selectedNewDevices.value = selection
}

// Confirm add devices
async function confirmAddDevices(){
  if (selectedNewDevices.value.length === 0) return

  deviceSelectorVisible.value = false

  // Get batch stream sessions
  const deviceIds = selectedNewDevices.value.map(d => d.id)
  try{
    const res = await deviceApi.getBatchStreamSessions(deviceIds)
    const sessions = res.data.sessions || {}
    const errors = res.data.errors || {}

    // Add devices
    for (const device of selectedNewDevices.value){
      const session = sessions[device.id]
      // 新加入设备默认选中，否则同步目标为空
      selectedDevices.add(device.id)
      if (session){
        deviceStates.set(device.id, {
          id: device.id,
          deviceId: device.device_id,
          name: device.name,
          platform: device.platform,
          deviceStatus: device.status || 'running',
          connectionStatus: 'connecting',
          session: {
            session_id: session.session_id,
            user_token: session.user_token,
            user_ws_url: session.user_ws_url,
            expires_at: session.expires_at,
          } as StreamSession,
        })
      } else{
        const errorMsg = errors[device.id] || '获取会话失败'
        deviceStates.set(device.id, {
          id: device.id,
          deviceId: device.device_id,
          name: device.name,
          platform: device.platform,
          deviceStatus: device.status || 'error',
          connectionStatus: 'error',
          error: errorMsg,
        })
      }
    }

    if (Object.keys(errors).length > 0){
      ElMessage.warning(`${Object.keys(errors).length} 个设备获取会话失败`)
    }

    selectedNewDevices.value = []
    deviceSearch.value = ''
  } catch (error){
    ElMessage.error('获取流会话失败')
  }
}

// Remove selected devices
function removeSelectedDevices(){
  for (const deviceId of Array.from(selectedDevices)){
    deviceStates.delete(deviceId)
    delete playerRefs[deviceId]
    if (baseDeviceId.value === deviceId) {
      baseDeviceId.value = ''
      syncControlEnabled.value = false
    }
  }
  selectedDevices.clear()
}

// Handle device click
function handleDeviceClick(deviceId: string){
  if (selectedDevices.has(deviceId)){
    selectedDevices.delete(deviceId)
    if (baseDeviceId.value === deviceId) {
      baseDeviceId.value = ''
      syncControlEnabled.value = false
    }
  } else{
    selectedDevices.add(deviceId)
  }
}

// 拖拽排序
const dragSourceId = ref<string>('')

function handleDragStart(event: DragEvent, deviceId: string) {
  dragSourceId.value = deviceId
  event.dataTransfer?.setData('text/plain', deviceId)
}

function handleDrop(event: DragEvent, targetId: string) {
  event.preventDefault()
  const sourceId = dragSourceId.value
  if (!sourceId || sourceId === targetId) return

  const entries = Array.from(deviceStates.entries())
  const sourceIdx = entries.findIndex(([id]) => id === sourceId)
  const targetIdx = entries.findIndex(([id]) => id === targetId)
  if (sourceIdx < 0 || targetIdx < 0) return

  const [movedEntry] = entries.splice(sourceIdx, 1)
  entries.splice(targetIdx, 0, movedEntry)

  deviceStates.clear()
  entries.forEach(([id, state]) => deviceStates.set(id, state))

  ElMessage.success('设备位置已调整')
}

// Set base device
function setBaseDevice(deviceId: string){
  baseDeviceId.value = deviceId
  // 基准设备必须处于选中集合，否则同步目标为空
  selectedDevices.add(deviceId)
  ElMessage.success(`已设置 ${deviceStates.get(deviceId)?.name || deviceId} 为基准设备`)
}

// Handle device connect
function handleDeviceConnect(deviceId: string, protocol: 'webrtc' | 'websocket'){
  const state = deviceStates.get(deviceId)
  if (state){
    state.connectionStatus = 'connected'
  }
}

// Handle device disconnect
function handleDeviceDisconnect(deviceId: string){
  const state = deviceStates.get(deviceId)
  if (state){
    state.connectionStatus = 'disconnected'
  }
}

// Handle device error
function handleDeviceError(deviceId: string, error: Error){
  const state = deviceStates.get(deviceId)
  if (state){
    state.connectionStatus = 'error'
    state.error = error.message
  }
}

// Player refs for WebSocket-based sync control
const playerRefs = reactive<Record<string, any>>({})

// 同步目标：优先已选设备（排除基准），未选时回退到所有已连接设备
function getSyncTargets(): string[] {
  const selected = Array.from(selectedDevices).filter(id => id !== baseDeviceId.value)
  if (selected.length > 0) return selected
  return Array.from(deviceStates.keys()).filter(id => {
    if (id === baseDeviceId.value) return false
    return deviceStates.get(id)?.connectionStatus === 'connected'
  })
}

// Handle device touch event
function handleDeviceTouch(deviceId: string, event: any){
  if (!syncControlEnabled.value || deviceId !== baseDeviceId.value) return
  for (const targetId of getSyncTargets()) {
    const player = playerRefs[targetId]
    if (player?.sendTouchEvent) {
      player.sendTouchEvent({
        action: event.action || 'down',
        x: event.x,
        y: event.y,
      })
    } else {
      console.warn(`[sync] target ${targetId} player not ready, skip touch`)
    }
  }
}

// Handle device swipe event
function handleDeviceSwipe(deviceId: string, event: any){
  if (!syncControlEnabled.value || deviceId !== baseDeviceId.value) return
  const payload = {
    start_x: event.x1 ?? event.start_x,
    start_y: event.y1 ?? event.start_y,
    end_x: event.x2 ?? event.end_x,
    end_y: event.y2 ?? event.end_y,
    duration: event.duration || 300,
  }
  const missing: string[] = []
  for (const targetId of getSyncTargets()) {
    const player = playerRefs[targetId]
    if (player?.sendSwipeEvent) {
      player.sendSwipeEvent(payload)
    } else {
      missing.push(targetId)
    }
  }
  // WS 未就绪时回退走后端 NATS/ADB 通道
  if (missing.length > 0) {
    deviceApi.batchControl({
      device_ids: missing,
      control_type: 'swipe',
      x: payload.start_x, y: payload.start_y,
      x2: payload.end_x, y2: payload.end_y,
      duration: payload.duration,
      coord_system: 'normalized',
    }).catch(err => console.warn('[sync] batch swipe fallback failed:', err))
  }
}

// Handle device key event
function handleDeviceKey(deviceId: string, event: any){
  if (!syncControlEnabled.value || deviceId !== baseDeviceId.value) return
  const keycode = event.keycode ?? event.keyCode
  if (keycode == null) return
  const payload = { keycode, action: event.action || 'down' }
  const missing: string[] = []
  for (const targetId of getSyncTargets()) {
    const player = playerRefs[targetId]
    if (player?.sendKeyEvent) {
      player.sendKeyEvent(payload)
    } else {
      missing.push(targetId)
    }
  }
  if (missing.length > 0) {
    deviceApi.batchControl({
      device_ids: missing,
      control_type: 'key',
      key_code: keycode,
    }).catch(err => console.warn('[sync] batch key fallback failed:', err))
  }
}

// Handle device text event
function handleDeviceText(deviceId: string, event: any){
  if (!syncControlEnabled.value || deviceId !== baseDeviceId.value) return
  if (!event.text) return
  const missing: string[] = []
  for (const targetId of getSyncTargets()) {
    const player = playerRefs[targetId]
    if (player?.sendTextEvent) {
      player.sendTextEvent({ text: event.text })
    } else if (player?.sendKeyEvent) {
      // 旧版本 preview 无 sendTextEvent 时忽略，由后端兜底
      missing.push(targetId)
    } else {
      missing.push(targetId)
    }
  }
  if (missing.length > 0) {
    deviceApi.batchControl({
      device_ids: missing,
      control_type: 'text',
      text: event.text,
    }).catch(err => console.warn('[sync] batch text fallback failed:', err))
  }
}

// Refresh all devices
async function refreshAll(){
  refreshing.value = true

  // Get all device IDs
  const deviceIds = Array.from(deviceStates.keys())
  if (deviceIds.length === 0){
    refreshing.value = false
    return
  }

  try{
    // Get new sessions
    const res = await deviceApi.getBatchStreamSessions(deviceIds)
    const sessions = res.data.sessions || {}

    // Update sessions
    for (const [id, state] of deviceStates){
      const session = sessions[id]
      if (session){
        state.session = {
          session_id: session.session_id,
          user_token: session.user_token,
          user_ws_url: session.user_ws_url,
          expires_at: session.expires_at,
        } as StreamSession
        state.connectionStatus = 'connecting'
        state.error = undefined
      }
    }
  } catch (error){
    ElMessage.error('刷新失败')
  } finally{
    refreshing.value = false
  }
}

// Get status tag type (connection status)
function getStatusTagType(status: string): '' | 'success' | 'warning' | 'info' | 'danger'{
  const map: Record<string, '' | 'success' | 'warning' | 'info' | 'danger'> = {
    connected: 'success',
    connecting: 'warning',
    disconnected: 'info',
    error: 'danger',
  }
  return map[status] || 'info'
}

// Get status text (connection status)
function getStatusText(status: string): string{
  const map: Record<string, string> = {
    connected: '已连接',
    connecting: '连接中',
    disconnected: '已断开',
    error: '错误',
  }
  return map[status] || status
}

// Get device status tag type
function getDeviceStatusTagType(status: string): '' | 'success' | 'warning' | 'info' | 'danger' {
  const map: Record<string, '' | 'success' | 'warning' | 'info' | 'danger'> = {
    running: 'success',
    stopped: 'info',
    creating: 'warning',
    starting: 'warning',
    stopping: 'warning',
    pending: 'info',
    error: 'danger',
    deleted: 'info',
  }
  return map[status] || 'info'
}

// Get device status text
function getDeviceStatusText(status: string): string {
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
  return map[status] || status
}

// Get placeholder text
function getPlaceholderText(status: string): string{
  const map: Record<string, string> = {
    connecting: '连接中...',
    disconnected: '重新连接中...',
    error: '连接失败',
  }
  return map[status] || '等待连接'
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

// Cleanup on unmount
onUnmounted(() => {
  // Release all sessions
  for (const [id, state] of deviceStates){
    if (state.session){
      deviceApi.releaseSession(id, state.session.session_id).catch(() => {})
    }
  }
})

// Handle batch commands
async function handleBatchCommand(command: string){
  const selectedIds = Array.from(selectedDevices)
  if (selectedIds.length === 0) return

  try {
    switch (command) {
      case 'start':
        await deviceApi.batchStart(selectedIds)
        ElMessage.success('批量启动命令已提交')
        break
      case 'stop':
        await deviceApi.batchStop(selectedIds)
        ElMessage.success('批量停止命令已提交')
        break
      case 'restart':
        await deviceApi.batchRestart(selectedIds)
        ElMessage.success('批量重启命令已提交')
        break
      case 'capture':
        const result = await deviceApi.batchCapture(selectedIds)
        ElMessage.success(`成功截取 ${Object.keys(result.data).length} 个设备的截图`)
        break
      case 'installApp':
        ElMessage.info('请在弹出的对话框中选择应用文件')
        break
      case 'pushFromLib':
        openPushFromLibDialog()
        return
      default:
        ElMessage.warning('未知命令')
        return
    }
    
    setTimeout(() => {
      refreshAll()
    }, 1000)
  } catch (error) {
    ElMessage.error('批量操作失败')
    console.error('批量操作失败:', error)
  }
}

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

async function openPushFromLibDialog() {
  const selectedIds = Array.from(selectedDevices)
  if (selectedIds.length === 0) {
    ElMessage.warning('请先选择设备')
    return
  }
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

  const selectedIds = Array.from(selectedDevices)
  if (selectedIds.length === 0) {
    ElMessage.warning('请先选择设备')
    return
  }

  const remotePath = pushFromLibPath.value === 'custom'
    ? (pushFromLibPathCustom.value || '/sdcard/Download/')
    : pushFromLibPath.value

  pushFromLibLoading.value = true
  let successCount = 0
  let failCount = 0
  let lastRemotePath = ''

  try {
    for (const deviceId of selectedIds) {
      try {
        const resp = await fileLibraryApi.pushToDevice(selectedLibFile.value.id, deviceId, remotePath)
        lastRemotePath = resp.data?.remote_path || remotePath
        successCount++
      } catch (e) {
        failCount++
        console.error(`推送到设备 ${deviceId} 失败:`, e)
      }
    }

    if (successCount > 0) {
      ElMessage.success(`已推送 ${selectedLibFile.value.file_name} 到 ${successCount} 个设备的 ${lastRemotePath}${failCount > 0 ? `，${failCount} 个失败` : ''}`)
      pushFromLibVisible.value = false
    } else {
      ElMessage.error('文件推送失败')
    }
  } finally {
    pushFromLibLoading.value = false
  }
}
</script>

<style scoped>
.multi-view-page {
  height: 100%;
  display: flex;
  flex-direction: column;
  background: #f5f7fa;
}

.toolbar{
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 12px 16px;
  background: #fff;
  border-bottom: 1px solid #e4e7ed;
}

.toolbar-left,
.toolbar-center,
.toolbar-right{
  display: flex;
  gap: 8px;
  align-items: center;
}

.device-grid{
  flex: 1;
  padding: 16px;
  display: grid;
  gap: 16px;
  overflow: auto;
  align-content: start;
  align-items: start;
}

.grid-cols-2{
  grid-template-columns: repeat(2, 1fr);
}

.grid-cols-3{
  grid-template-columns: repeat(3, 1fr);
}

.grid-cols-4{
  grid-template-columns: repeat(4, 1fr);
}

.device-cell{
  background: #fff;
  border-radius: 8px;
  overflow: hidden;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.1);
  transition: box-shadow 0.2s, border-color 0.2s, transform 0.2s;
  border: 2px solid transparent;
  display: flex;
  flex-direction: column;
  min-height: 0;
  cursor: grab;
}

.device-cell:active{
  cursor: grabbing;
}

.device-cell.dragging{
  opacity: 0.5;
  transform: scale(0.95);
  border-color: var(--el-color-primary);
  border-style: dashed;
}

.device-cell:hover{
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.15);
}

.device-cell.selected{
  border-color: var(--el-color-primary);
}

.device-cell.error{
  border-color: var(--el-color-danger);
}

.device-cell.base-device{
  border-color: var(--el-color-success);
  box-shadow: 0 0 0 2px var(--el-color-success-light);
}

.device-header{
  display: flex;
  align-items: center;
  padding: 8px 12px;
  background: #f5f7fa;
  gap: 8px;
  flex-wrap: wrap;
}

.device-name{
  flex: 1;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.platform-icon-mini {
  font-size: 14px;
}

.platform-icon-mini.platform-android {
  color: #67C23A;
}

.platform-icon-mini.platform-ios {
  color: #409EFF;
}

.device-preview{
  position: relative;
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: center;
  justify-content: center;
}

.preview-placeholder{
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  background: #f0f2f5;
  color: #909399;
  gap: 8px;
}

.empty-state{
  grid-column: 1 / -1;
  display: flex;
  align-items: center;
  justify-content: center;
}

.device-selector{
  min-height: 300px;
}

.search-input{
  margin-bottom: 12px;
}

.selected-info{
  margin-top: 12px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.selected-info .warning{
  color: var(--el-color-warning);
  margin-left: 8px;
}

.device-name-with-platform {
  display: flex;
  align-items: center;
  gap: 6px;
}

.platform-icon {
  font-size: 16px;
}

.platform-icon.platform-android {
  color: #67C23A;
}

.platform-icon.platform-ios {
  color: #409EFF;
}

.platform-tag {
  margin-left: 4px;
}
</style>
