<template>
  <div class="multi-view-page">
    <!-- 顶部工具栏 -->
    <div class="toolbar">
      <div class="toolbar-left">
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
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </div>
      <div class="toolbar-center">
        <el-radio-group v-model="gridSize" size="small">
          <el-radio-button value="4">2x2</el-radio-button>
          <el-radio-button value="9">3x3</el-radio-button>
          <el-radio-button value="16">4x4</el-radio-button>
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
        <el-button @click="showExpandedView(null)" type="primary">
          <el-icon><FullScreen /></el-icon>
          全屏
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
          error: state.status === 'error',
          'base-device': deviceId === baseDeviceId
        }"
        @click="handleDeviceClick(deviceId)"
      >
        <div class="device-header">
          <el-checkbox
            v-model="selectedDevices"
            :value="deviceId"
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
          <el-tag :type="getStatusTagType(state.status)" size="small">
            {{ getStatusText(state.status) }}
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
        <div class="device-preview">
          <DevicePreviewPlayer
            v-if="state.session"
            :device-id="deviceId"
            :device-name="state.name"
            :session="state.session"
            :width="previewWidth"
            :height="previewHeight"
            :show-stats="true"
            @connect="handleDeviceConnect"
            @disconnect="handleDeviceDisconnect"
            @error="handleDeviceError"
            @click="handlePreviewClick"
            @touch="handleDeviceTouch"
            @swipe="handleDeviceSwipe"
            @key="handleDeviceKey"
          />
          <div v-else class="preview-placeholder">
            <el-icon :size="32"><VideoCamera /></el-icon>
            <span>{{ getPlaceholderText(state.status) }}</span>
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
          <span v-if="selectedNewDevices.length + deviceStates.size > maxDevices" class="warning">
            (超出最大限制 {{ maxDevices }} 个)
          </span>
        </div>
      </div>
      <template #footer>
        <el-button @click="deviceSelectorVisible = false">取消</el-button>
        <el-button
          type="primary"
          @click="confirmAddDevices"
          :disabled="selectedNewDevices.length === 0 || selectedNewDevices.length + deviceStates.size > maxDevices"
        >
          确认添加
        </el-button>
      </template>
    </el-dialog>

    <!-- 展开视图 -->
    <el-dialog
      v-model="expandedViewVisible"
      :title="expandedDevice?.name || '设备详情'"
      width="90%"
      top="5vh"
      destroy-on-close
      class="expanded-dialog"
    >
      <div v-if="expandedDevice" class="expanded-content">
        <DeviceStreamPlayer
          :device-id="expandedDevice.deviceId"
          :width="720"
          :height="1280"
          :show-stats="true"
          :auto-connect="true"
          @connect="handleExpandedConnect"
          @disconnect="handleExpandedDisconnect"
          @error="handleExpandedError"
        />
      </div>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onUnmounted } from 'vue'
import { ElMessage } from 'element-plus'
import {
  Plus, Minus, Refresh, FullScreen, VideoCamera, ArrowDown, Monitor, Iphone
} from '@element-plus/icons-vue'
import { deviceApi, type Device, type StreamSession } from '@/api/device'
import DevicePreviewPlayer from './components/DevicePreviewPlayer.vue'
import DeviceStreamPlayer from '@/components/DeviceStreamPlayer.vue'

// 设备连接状态
interface DeviceState {
  deviceId: string
  name: string
  platform?: string
  status: 'connecting' | 'connected' | 'disconnected' | 'error'
  session?: StreamSession
  error?: string
}

// Grid size
const gridSize = ref<4 | 9 | 16>(4)
const maxDevices = 9

// Device states
const deviceStates = reactive<Map<string, DeviceState>>(new Map())

// Selected devices for batch operations
const selectedDevices = ref<Set<string>>(new Set())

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

// Expanded view
const expandedViewVisible = ref(false)
const expandedDevice = ref<DeviceState | null>(null)

// Grid class
const gridClass = computed(() => {
  if (gridSize.value === 4) return 'grid-2x2'
  if (gridSize.value === 9) return 'grid-3x3'
  return 'grid-4x4'
})

// Preview dimensions
const previewWidth = computed(() => {
  if (gridSize.value === 4) return 320
  if (gridSize.value === 9) return 240
  return 180
})

const previewHeight = computed(() => {
  if (gridSize.value === 4) return 568
  if (gridSize.value === 9) return 426
  return 320
})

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

  const totalDevices = deviceStates.size + selectedNewDevices.value.length
  if (totalDevices > maxDevices){
    ElMessage.warning(`最多同时查看 ${maxDevices} 个设备`)
    return
  }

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
      if (session){
        deviceStates.set(device.id, {
          deviceId: device.device_id,
          name: device.name,
          platform: device.platform,
          status: 'connecting',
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
          deviceId: device.device_id,
          name: device.name,
          platform: device.platform,
          status: 'error',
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
  for (const deviceId of selectedDevices.value){
    deviceStates.delete(deviceId)
    if (baseDeviceId.value === deviceId) {
      baseDeviceId.value = ''
      syncControlEnabled.value = false
    }
  }
  selectedDevices.value = new Set()
}

// Handle device click
function handleDeviceClick(deviceId: string){
  if (selectedDevices.value.has(deviceId)){
    selectedDevices.value.delete(deviceId)
    if (baseDeviceId.value === deviceId) {
      baseDeviceId.value = ''
      syncControlEnabled.value = false
    }
  } else{
    selectedDevices.value.add(deviceId)
  }
}

// Set base device
function setBaseDevice(deviceId: string){
  baseDeviceId.value = deviceId
  ElMessage.success(`已设置 ${deviceStates.get(deviceId)?.name || deviceId} 为基准设备`)
}

// Handle preview click ( expand)
function handlePreviewClick(deviceId: string){
  const state = deviceStates.get(deviceId)
  if (state){
    expandedDevice.value = state
    expandedViewVisible.value = true
  }
}

// Handle device connect
function handleDeviceConnect(deviceId: string, protocol: 'webrtc' | 'websocket'){
  const state = deviceStates.get(deviceId)
  if (state){
    state.status = 'connected'
  }
}

// Handle device disconnect
function handleDeviceDisconnect(deviceId: string){
  const state = deviceStates.get(deviceId)
  if (state){
    state.status = 'disconnected'
  }
}

// Handle device error
function handleDeviceError(deviceId: string, error: Error){
  const state = deviceStates.get(deviceId)
  if (state){
    state.status = 'error'
    state.error = error.message
  }
}

// Handle expanded connect
function handleExpandedConnect(deviceId: string, protocol: 'webrtc' | 'websocket'){
  console.log('Expanded device connected:', deviceId, protocol)
}

// Handle expanded disconnect
function handleExpandedDisconnect(deviceId: string){
  console.log('Expanded device disconnected:', deviceId)
}

// Handle expanded error
function handleExpandedError(deviceId: string, error: Error){
  console.error('Expanded device error:', deviceId, error)
}

// Handle device touch event
async function handleDeviceTouch(deviceId: string, event: any){
  if (syncControlEnabled.value && deviceId === baseDeviceId.value) {
    // Get target devices (excluding base device)
    const targetDeviceIds = Array.from(selectedDevices.value).filter(id => id !== baseDeviceId.value)
    if (targetDeviceIds.length > 0) {
      try {
        await deviceApi.batchControl({
          device_ids: targetDeviceIds,
          control_type: 'touch',
          x: event.x,
          y: event.y
        })
      } catch (error) {
        console.error('Failed to sync touch event:', error)
      }
    }
  }
}

// Handle device swipe event
async function handleDeviceSwipe(deviceId: string, event: any){
  if (syncControlEnabled.value && deviceId === baseDeviceId.value) {
    // Get target devices (excluding base device)
    const targetDeviceIds = Array.from(selectedDevices.value).filter(id => id !== baseDeviceId.value)
    if (targetDeviceIds.length > 0) {
      try {
        await deviceApi.batchControl({
          device_ids: targetDeviceIds,
          control_type: 'swipe',
          x: event.x1,
          y: event.y1,
          x2: event.x2,
          y2: event.y2,
          duration: event.duration || 500
        })
      } catch (error) {
        console.error('Failed to sync swipe event:', error)
      }
    }
  }
}

// Handle device key event
async function handleDeviceKey(deviceId: string, event: any){
  if (syncControlEnabled.value && deviceId === baseDeviceId.value) {
    // Get target devices (excluding base device)
    const targetDeviceIds = Array.from(selectedDevices.value).filter(id => id !== baseDeviceId.value)
    if (targetDeviceIds.length > 0) {
      try {
        await deviceApi.batchControl({
          device_ids: targetDeviceIds,
          control_type: 'key',
          key_code: event.keyCode
        })
      } catch (error) {
        console.error('Failed to sync key event:', error)
      }
    }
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
        state.status = 'connecting'
        state.error = undefined
      }
    }
  } catch (error){
    ElMessage.error('刷新失败')
  } finally{
    refreshing.value = false
  }
}

// Show expanded view
function showExpandedView(device: DeviceState | null){
  if (device){
    expandedDevice.value = device
    expandedViewVisible.value = true
  } else if (deviceStates.size > 0){
    // Show first device
    const firstDevice = deviceStates.values().next().value
    if (firstDevice){
      expandedDevice.value = firstDevice
      expandedViewVisible.value = true
    }
  }
}

// Get status tag type
function getStatusTagType(status: string): '' | 'success' | 'warning' | 'info' | 'danger'{
  const map: Record<string, '' | 'success' | 'warning' | 'info' | 'danger'> = {
    connected: 'success',
    connecting: 'warning',
    disconnected: 'info',
    error: 'danger',
  }
  return map[status] || 'info'
}

// Get status text
function getStatusText(status: string): string{
  const map: Record<string, string> = {
    connected: '已连接',
    connecting: '连接中',
    disconnected: '已断开',
    error: '错误',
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
  const selectedIds = Array.from(selectedDevices.value)
  if (selectedIds.length === 0) return

  try {
    switch (command) {
      case 'start':
        await deviceApi.batchStart(selectedIds)
        break
      case 'stop':
        await deviceApi.batchStop(selectedIds)
        break
      case 'restart':
        await deviceApi.batchRestart(selectedIds)
        break
      case 'capture':
        const result = await deviceApi.batchCapture(selectedIds)
        ElMessage.success(`成功截取 ${Object.keys(result.data).length} 个设备的截图`)
        break
      case 'installApp':
        // 这里可以添加安装应用的逻辑，例如弹出文件选择对话框
        ElMessage.info('请在弹出的对话框中选择应用文件')
        break
      default:
        ElMessage.warning('未知命令')
        return
    }
    ElMessage.success('批量操作成功')
    
    // 刷新设备状态
    setTimeout(() => {
      refreshAll()
    }, 1000)
  } catch (error) {
    ElMessage.error('批量操作失败')
    console.error('批量操作失败:', error)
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
}

.grid-2x2{
  grid-template-columns: repeat(2, 1fr);
}

.grid-3x3{
  grid-template-columns: repeat(3, 1fr);
}

.grid-4x4{
  grid-template-columns: repeat(4, 1fr);
}

.device-cell{
  background: #fff;
  border-radius: 8px;
  overflow: hidden;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.1);
  transition: box-shadow 0.2s, border-color 0.2s;
  border: 2px solid transparent;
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
  aspect-ratio: 9/16;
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

.expanded-dialog :deep(.el-dialog__body){
  height: 80vh;
}

.expanded-content{
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
  background: #000;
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
