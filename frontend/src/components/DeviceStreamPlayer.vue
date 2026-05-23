<template>
  <div class="device-player" :class="{ 'is-mobile': isMobile }" ref="containerRef" tabindex="0" @wheel.prevent="handleZoomWheel" @keydown="handleKeyDown" @keyup="handleKeyUp" @mousedown="focusPlayer">
    <div class="video-wrapper" ref="videoWrapperRef">
    <div class="zoom-container">
    <!-- 视频元素 (WebRTC) -->
    <video
      ref="videoRef"
      v-show="activeProtocol === 'webrtc'"
      class="webrtc-video"
      :class="{ 'video-fade-in': firstFrameRendered }"
      :style="surfaceStyle"
      autoplay
      playsinline
      muted
      @mousedown="handleMouseDown"
      @mousemove="handleMouseMove"
      @mouseup="handleMouseUp"
      @mouseleave="handleMouseLeave"
      @wheel="handleWheel"
      @contextmenu.prevent
    />

    <!-- WebSocket 视频画布 (WebCodecs) -->
    <canvas
      v-show="activeProtocol === 'websocket'"
      ref="canvasRef"
      class="video-canvas"
      :class="{ 'video-fade-in': firstFrameRendered }"
      :style="surfaceStyle"
      @mousedown="handleMouseDown"
      @mousemove="handleMouseMove"
      @mouseup="handleMouseUp"
      @mouseleave="handleMouseLeave"
      @wheel="handleWheel"
      @contextmenu.prevent
    />
    </div>

    <!-- 触摸指示器 -->
    <div
      v-if="touchIndicator.show"
      class="touch-indicator"
      :style="touchIndicator.style"
    />

    <!-- 加载过渡特效 -->
    <transition name="loading-fade">
    <div v-if="loading || !firstFrameRendered" class="loading-overlay">
      <div class="phone-skeleton">
        <div class="phone-frame">
          <div class="phone-screen">
            <div class="screen-glow"></div>
            <div class="screen-scanline"></div>
          </div>
          <div class="phone-notch"></div>
        </div>
      </div>
      <div class="loading-info">
        <div class="loading-steps">
          <div class="step" :class="{ active: loadingStep >= 1, done: loadingStep > 1 }">
            <span class="step-dot"></span>
            <span class="step-text">获取会话</span>
          </div>
          <div class="step-line" :class="{ active: loadingStep >= 2 }"></div>
          <div class="step" :class="{ active: loadingStep >= 2, done: loadingStep > 2 }">
            <span class="step-dot"></span>
            <span class="step-text">建立连接</span>
          </div>
          <div class="step-line" :class="{ active: loadingStep >= 3 }"></div>
          <div class="step" :class="{ active: loadingStep >= 3, done: loadingStep > 3 }">
            <span class="step-dot"></span>
            <span class="step-text">视频流就绪</span>
          </div>
        </div>
        <p class="loading-hint">{{ loadingText }}</p>
      </div>
    </div>
    </transition>

    <!-- 断开连接提示 -->
    <div v-if="!connected && !loading && !firstFrameRendered" class="disconnect-overlay">
      <el-icon :size="48" color="#f56c6c">
        <VideoPause />
      </el-icon>
      <p>设备已断开</p>
      <el-button type="primary" @click="reconnect">重新连接</el-button>
    </div>

    <slot name="overlay"></slot>
    </div>

    <!-- 控制栏 (视频下方，不遮挡视频) -->
    <div class="control-bar" :class="{ 'mobile-control-bar': isMobile }" v-show="connected">
      <el-tooltip :content="isMobile ? '' : '返回键'" :placement="isMobile ? 'top' : 'right'">
        <el-button circle size="small" @click="sendBackKey">
          <el-icon><ArrowLeft /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip :content="isMobile ? '' : '主页键'" :placement="isMobile ? 'top' : 'right'">
        <el-button circle size="small" @click="sendHomeKey">
          <el-icon><HomeFilled /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip :content="isMobile ? '' : '菜单键'" :placement="isMobile ? 'top' : 'right'">
        <el-button circle size="small" @click="sendMenuKey">
          <el-icon><Menu /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip :content="isMobile ? '' : '截图'" :placement="isMobile ? 'top' : 'right'">
        <el-button circle size="small" @click="takeScreenshot">
          <el-icon><Camera /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip :content="isMobile ? '' : '旋转屏幕'" :placement="isMobile ? 'top' : 'right'">
        <el-button circle size="small" @click="rotateScreen">
          <el-icon><RefreshRight /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip :content="isMobile ? '' : '粘贴到设备'" :placement="isMobile ? 'top' : 'right'">
        <el-button circle size="small" @click="pasteToClipboard">
          <el-icon><CopyDocument /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip :content="isMobile ? '' : '模拟定位'" :placement="isMobile ? 'top' : 'right'">
        <el-button circle size="small" @click="showLocationDialog">
          <el-icon><Location /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip :content="isMobile ? '' : '音量+'" :placement="isMobile ? 'top' : 'right'">
        <el-button circle size="small" @click="sendVolumeUp">
          <el-icon><Microphone /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip :content="isMobile ? '' : '音量-'" :placement="isMobile ? 'top' : 'right'">
        <el-button circle size="small" @click="sendVolumeDown">
          <el-icon><Mute /></el-icon>
        </el-button>
      </el-tooltip>
    </div>

    <!-- 剪贴板输入对话框 -->
    <el-dialog v-model="clipboardDialogVisible" title="粘贴到设备" width="400px" :append-to-body="true">
      <el-input
        v-model="clipboardText"
        type="textarea"
        :rows="4"
        placeholder="输入要粘贴到设备的文本"
        @keydown.enter.ctrl="confirmPaste"
      />
      <div style="margin-top: 8px; color: #909399; font-size: 12px;">
        提示：也可以在电脑上复制文本后，直接按 Ctrl+V 粘贴
      </div>
      <template #footer>
        <el-button @click="clipboardDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="confirmPaste" :loading="clipboardLoading">粘贴</el-button>
      </template>
    </el-dialog>

    <!-- 定位模拟对话框 -->
    <el-dialog v-model="locationDialogVisible" title="模拟定位" width="450px" :append-to-body="true">
      <el-form label-width="80px">
        <el-form-item label="纬度">
          <el-input-number v-model="locationLat" :precision="6" :step="0.001" :controls="false" style="width: 100%" />
        </el-form-item>
        <el-form-item label="经度">
          <el-input-number v-model="locationLng" :precision="6" :step="0.001" :controls="false" style="width: 100%" />
        </el-form-item>
        <el-form-item label="快捷选择">
          <div class="location-presets">
            <el-tag v-for="preset in locationPresets" :key="preset.name" @click="selectLocationPreset(preset)" class="location-tag">
              {{ preset.name }}
            </el-tag>
          </div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="locationDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="confirmMockLocation" :loading="locationLoading">设置定位</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, watch, nextTick } from 'vue'
import { VideoPause, ArrowLeft, HomeFilled, Menu, Camera, Microphone, Mute, RefreshRight, CopyDocument, Location } from '@element-plus/icons-vue'
import { VideoStreamPlayer } from '@/modules/video-stream'
import type { StreamSession as StreamSessionType, ConnectionState, StreamStats, DebugInfo } from '@/modules/video-stream'
import { useUserStore } from '@/stores/user'
import { useMobile } from '@/composables/useMobile'
import { deviceApi, StreamSession } from '@/api/device'
import { codeToAndroid } from '@/utils/keyCodeMap'
import { screenToDeviceWithObjectFit, getObjectFitContentRect } from '@/utils/coords'

// Props
interface Props {
  deviceId: string
  width?: number
  height?: number
  deviceWidth?: number
  deviceHeight?: number
  autoConnect?: boolean
  showStats?: boolean
  protocol?: 'auto' | 'webrtc' | 'websocket'
  webrtcTimeout?: number
}

const props = withDefaults(defineProps<Props>(), {
  width: 720,
  height: 1280,
  deviceWidth: 720,
  deviceHeight: 1280,
  autoConnect: true,
  showStats: false,
  protocol: 'websocket',
  webrtcTimeout: 8000,
})

// Emits
const emit = defineEmits<{
  (e: 'connect', protocol: 'webrtc' | 'websocket'): void
  (e: 'disconnect'): void
  (e: 'error', error: Error): void
  (e: 'screenshot', data: string): void
  (e: 'fallback', reason: string): void
  (e: 'protocolChange', protocol: 'webrtc' | 'websocket'): void
}>()

// Stores
const userStore = useUserStore()
const { isMobile } = useMobile()

// Refs
const containerRef = ref<HTMLDivElement>()
const videoWrapperRef = ref<HTMLDivElement>()
const canvasRef = ref<HTMLCanvasElement>()
const videoRef = ref<HTMLVideoElement>()
const loading = ref(true)
const connected = ref(false)
const loadingText = ref('连接中...')
const loadingStep = ref(0)
const firstFrameRendered = ref(false)
const activeProtocol = ref<'webrtc' | 'websocket' | null>(null)
const connectionState = ref<ConnectionState>('disconnected')

// 触摸指示器
const touchIndicator = ref({
  show: false,
  style: {},
})

// 统计信息
const fps = ref(0)
const latency = ref(0)
const jitter = ref(0)
const frameCount = ref(0)
const videoWidth = ref(0)
const videoHeight = ref(0)
const bytesReceived = ref(0)
const droppedFrames = ref(0)
const debugInfo = ref<DebugInfo>({
  webCodecsAvailable: false,
  decoderInitAttempted: false,
  decoderInitSuccess: false,
  codecString: '',
  spsFound: false,
  ppsFound: false,
  lastError: '',
  framesDecoded: 0,
})

// 缩放控制
const zoomScale = ref(1)
let resizeObserver: ResizeObserver | null = null

// VideoStreamPlayer 实例
let player: VideoStreamPlayer | null = null

// 当前会话 ID (用于释放锁)
let currentSessionId: string | null = null

// 断开类型标记
let isUnmounted = false
let isReconnecting = false

// 设备锁续期定时器
let lockRefreshTimer: ReturnType<typeof setInterval> | null = null

// 页面可见性状态
let isPageVisible = true

// 保存当前连接的设备 ID
let currentDeviceId: string | null = null

// 重连
let reconnectAttempts = 0
const MAX_RECONNECT_ATTEMPTS = 10

// 渲染表面样式
const surfaceStyle = computed(() => {
  return {
    width: '100%',
    height: '100%',
  };
})

// 协议标签
const protocolLabel = computed(() => {
  if (!activeProtocol.value) return '---'
  return activeProtocol.value === 'webrtc' ? 'P2P' : 'WS'
})

const protocolTagType = computed(() => {
  if (!activeProtocol.value) return 'info'
  return activeProtocol.value === 'webrtc' ? 'success' : 'warning'
})

const protocolTooltip = computed(() => {
  if (!activeProtocol.value) return '未连接'
  return activeProtocol.value === 'webrtc'
    ? 'WebRTC P2P 直连 (低延迟)'
    : 'WebSocket 中转 (可靠)'
})

// 延迟状态类
const latencyStatusClass = computed(() => {
  if (latency.value < 100) return 'latency-low'
  if (latency.value < 300) return 'latency-medium'
  return 'latency-high'
})

// 连接状态
const connectionStatusClass = computed(() => {
  if (loading.value) return 'status-connecting'
  if (connected.value) return 'status-connected'
  return 'status-disconnected'
})

const connectionStatusLabel = computed(() => {
  if (loading.value) return '连接中...'
  if (connected.value) return '已连接'
  return '未连接'
})

// 初始化
onMounted(() => {
  if (canvasRef.value) {
    canvasRef.value.width = props.width
    canvasRef.value.height = props.height
  }

  if (videoWrapperRef.value) {
    calculateFitScale()
    resizeObserver = new ResizeObserver(() => {
      calculateFitScale()
    })
    resizeObserver.observe(videoWrapperRef.value)
  }

  if (props.autoConnect) {
    connect()
  }

  // 监听页面可见性变化
  document.addEventListener('visibilitychange', handleVisibilityChange)
})

// 清理
onUnmounted(() => {
  isUnmounted = true
  disconnect()

  if (resizeObserver) {
    resizeObserver.disconnect()
    resizeObserver = null
  }

  document.removeEventListener('visibilitychange', handleVisibilityChange)
})

// 页面可见性变化处理
function handleVisibilityChange() {
  const wasVisible = isPageVisible
  isPageVisible = !document.hidden

  if (isPageVisible && !wasVisible) {
    // 页面从后台切回前台，立即刷新 session
    if (currentSessionId && props.deviceId && connected.value) {
      deviceApi.refreshSession(props.deviceId, currentSessionId).catch((err: any) => {
        const msg = err?.response?.data?.message || err?.message || ''
        if (msg.includes('session expired') || msg.includes('reconnect')) {
          // session 已过期，重新获取
          reconnect()
        }
      })
    }
  }
}

// 监听设备变化
watch(() => props.deviceId, async (newId, oldId) => {
  if (!newId || newId === oldId) return
  console.log('[Player] deviceId changed:', oldId, '->', newId)
  if (connected.value || player) {
    await disconnect()
  }
  if (props.autoConnect) {
    connect()
  }
})

async function connect() {
  console.log('[Player] connect() called, deviceId =', props.deviceId)
  loading.value = true
  connected.value = false
  firstFrameRendered.value = false
  loadingStep.value = 1
  loadingText.value = '获取会话信息...'

  const token = userStore.token
  if (!token) {
    emit('error', new Error('未登录'))
    return
  }

  if (!props.deviceId) {
    emit('error', new Error('设备 ID 未定义'))
    return
  }

  let session: StreamSession
  try {
    const res = await deviceApi.getStreamSession(props.deviceId)
    session = res.data
    currentSessionId = session.session_id
    currentDeviceId = props.deviceId
  } catch (error: any) {
    loading.value = false
    const msg = error?.response?.data?.message || error?.message || '获取会话失败'
    emit('error', new Error(msg))
    return
  }

  loadingText.value = '尝试连接...'
  loadingStep.value = 2

  if (!canvasRef.value) {
    loading.value = false
    emit('error', new Error('视频画布未就绪'))
    return
  }

  player = new VideoStreamPlayer(props.deviceId, canvasRef.value, props.protocol)

  player.on('connect', (protocol: 'webrtc' | 'websocket') => {
    loading.value = false
    connected.value = true
    activeProtocol.value = protocol
    loadingStep.value = 3
    loadingText.value = '等待视频流...'
    reconnectAttempts = 0
    isReconnecting = false
    emit('connect', protocol)
    emit('protocolChange', protocol)

    if (currentSessionId) {
      lockRefreshTimer = setInterval(() => {
        if (currentSessionId && props.deviceId) {
          deviceApi.refreshSession(props.deviceId, currentSessionId).catch((err: any) => {
            const msg = err?.response?.data?.message || err?.message || ''
            if (msg.includes('session expired') || msg.includes('reconnect')) {
              reconnect()
            }
          })
        }
      }, 10000)
    }
  })

  player.on('disconnect', () => {
    connected.value = false
    activeProtocol.value = null
    emit('disconnect')

    if (!isUnmounted && !isReconnecting) {
      reconnect()
    }
  })

  player.on('error', (error: Error) => {
    loading.value = false
    emit('error', error)
  })

  player.on('firstFrame', () => {
    firstFrameRendered.value = true
    loadingStep.value = 4
    videoWidth.value = player?.videoWidth ?? 0
    videoHeight.value = player?.videoHeight ?? 0
  })

  player.on('stats', (stats: StreamStats) => {
    fps.value = stats.fps
    latency.value = Math.round(stats.latency)
    bytesReceived.value = stats.bytesReceived
    droppedFrames.value = stats.framesDropped
    frameCount.value = stats.framesDecoded
    videoWidth.value = stats.videoWidth
    videoHeight.value = stats.videoHeight
    debugInfo.value = player?.debugInfo ?? debugInfo.value
  })

  try {
    await player.connect({
      session_id: session.session_id,
      user_ws_url: session.user_ws_url,
      user_token: session.user_token,
    })
  } catch (error) {
    loading.value = false
    emit('error', error as Error)
  }
}

async function disconnect() {
  const sessionIdToRelease = currentSessionId
  const deviceIdToRelease = currentDeviceId

  if (player) {
    player.disconnect()
    player = null
  }

  connected.value = false
  activeProtocol.value = null
  firstFrameRendered.value = false
  loadingStep.value = 0

  if (lockRefreshTimer) {
    clearInterval(lockRefreshTimer)
    lockRefreshTimer = null
  }

  if (videoRef.value) {
    videoRef.value.pause()
    videoRef.value.srcObject = null
    videoRef.value.removeAttribute('src')
    videoRef.value.load()
  }

  currentSessionId = null
  currentDeviceId = null

  if (sessionIdToRelease && deviceIdToRelease) {
    try {
      await deviceApi.releaseSession(deviceIdToRelease, sessionIdToRelease)
    } catch (error) {
      console.warn('[Player] Failed to release session:', error)
    }
  }

  droppedFrames.value = 0
  videoWidth.value = 0
  videoHeight.value = 0
  frameCount.value = 0
  bytesReceived.value = 0
}

function reconnect() {
  if (isUnmounted) return
  if (reconnectAttempts >= MAX_RECONNECT_ATTEMPTS) {
    loading.value = false
    emit('error', new Error('重连次数已达上限'))
    return
  }
  isReconnecting = true
  reconnectAttempts++
  const delay = Math.min(1000 * Math.pow(1.5, reconnectAttempts - 1), 15000)
  loading.value = true
  loadingText.value = `重新连接中 (${reconnectAttempts}/${MAX_RECONNECT_ATTEMPTS})...`

  disconnect()

  setTimeout(async () => {
    isReconnecting = false
    if (isUnmounted) return
    await connect()
  }, delay)
}

function screenToDevice(screenX: number, screenY: number): { x: number; y: number } {
  const targetEl = activeProtocol.value === 'webrtc' ? videoRef.value : canvasRef.value
  if (!targetEl) return { x: 0, y: 0 }
  return screenToDeviceWithObjectFit(screenX, screenY, targetEl, videoWidth.value || props.width, videoHeight.value || props.height)
}

/**
 * 显示触摸指示器
 */
function showTouchIndicator(x: number, y: number) {
  if (!videoWrapperRef.value) return
  const targetEl = activeProtocol.value === 'webrtc' ? videoRef.value : canvasRef.value
  if (!targetEl) return
  const wrapperRect = videoWrapperRef.value.getBoundingClientRect()
  const targetRect = targetEl.getBoundingClientRect()
  const relX = Math.max(0, Math.min(1, x / 10000))
  const relY = Math.max(0, Math.min(1, y / 10000))
  let indicatorX: number, indicatorY: number
  if (targetEl instanceof HTMLVideoElement) {
    const naturalW = targetEl.videoWidth || videoWidth.value || props.width
    const naturalH = targetEl.videoHeight || videoHeight.value || props.height
    const contentRect = getObjectFitContentRect(targetEl, naturalW, naturalH)
    indicatorX = targetRect.left - wrapperRect.left + contentRect.left + relX * contentRect.width
    indicatorY = targetRect.top - wrapperRect.top + contentRect.top + relY * contentRect.height
  } else {
    indicatorX = targetRect.left - wrapperRect.left + relX * targetRect.width
    indicatorY = targetRect.top - wrapperRect.top + relY * targetRect.height
  }
  touchIndicator.value = { show: true, style: { left: `${indicatorX}px`, top: `${indicatorY}px` } }
}

/**
 * 隐藏触摸指示器
 */
function hideTouchIndicator() {
  touchIndicator.value.show = false
}

/**
 * 发送触摸事件
 */
function sendTouchEvent(event: { action: string; x: number; y: number; pointer?: number; duration?: number }) {
  if (!player || !connected.value) return
  player.sendTouch({
    action: event.action as any,
    x: event.x,
    y: event.y,
    pointer: event.pointer,
    duration: event.duration,
  })
}

// 鼠标事件处理
let isMouseDown = false
let lastMousePos = { x: 0, y: 0 }

function handleMouseDown(e: MouseEvent) {
  isMouseDown = true
  const pos = screenToDevice(e.clientX, e.clientY)
  lastMousePos = pos

  showTouchIndicator(pos.x, pos.y)

  sendTouchEvent({
    action: 'down',
    x: pos.x,
    y: pos.y,
    pointer: 0,
  })
}

function handleMouseMove(e: MouseEvent) {
  if (!isMouseDown) return

  const pos = screenToDevice(e.clientX, e.clientY)

  sendTouchEvent({
    action: 'move',
    x: pos.x,
    y: pos.y,
    pointer: 0,
  })

  lastMousePos = pos
  showTouchIndicator(pos.x, pos.y)
}

function handleMouseUp(e: MouseEvent) {
  if (!isMouseDown) return
  isMouseDown = false

  const pos = screenToDevice(e.clientX, e.clientY)

  sendTouchEvent({
    action: 'up',
    x: pos.x,
    y: pos.y,
    pointer: 0,
  })

  hideTouchIndicator()
}

function handleMouseLeave() {
  if (isMouseDown) {
    isMouseDown = false
    sendTouchEvent({
      action: 'up',
      x: lastMousePos.x,
      y: lastMousePos.y,
      pointer: 0,
    })
    hideTouchIndicator()
  }
}

function handleWheel(e: WheelEvent) {
  e.preventDefault()

  const pos = screenToDevice(e.clientX, e.clientY)
  const deltaY = e.deltaY > 0 ? 100 : -100

  sendTouchEvent({
    action: 'scroll',
    x: pos.x,
    y: pos.y + deltaY,
  } as any)
}

function sendKeyEvent(event: { keycode: number; action: 'down' | 'up' | 'press' }) {
  if (!player || !connected.value) return
  player.sendKey(event)
}

function sendBackKey() {
  sendKeyEvent({ keycode: 4, action: 'press' })
}

function sendHomeKey() {
  sendKeyEvent({ keycode: 3, action: 'press' })
}

function sendMenuKey() {
  sendKeyEvent({ keycode: 187, action: 'press' })
}

function sendVolumeUp() {
  sendKeyEvent({ keycode: 24, action: 'press' })
}

function sendVolumeDown() {
  sendKeyEvent({ keycode: 25, action: 'press' })
}

const clipboardDialogVisible = ref(false)
const clipboardText = ref('')
const clipboardLoading = ref(false)

async function rotateScreen() {
  try {
    await deviceApi.rotateDevice(props.deviceId)
  } catch (e) {
    console.error('旋转设备失败:', e)
  }
}

function pasteToClipboard() {
  clipboardText.value = ''
  clipboardDialogVisible.value = true
}

async function confirmPaste() {
  if (!clipboardText.value.trim()) return
  clipboardLoading.value = true
  try {
    await deviceApi.setClipboard(props.deviceId, clipboardText.value, true)
    clipboardDialogVisible.value = false
    clipboardText.value = ''
  } catch (e) {
    console.error('粘贴失败:', e)
  } finally {
    clipboardLoading.value = false
  }
}

async function handleCtrlV() {
  try {
    const text = await navigator.clipboard.readText()
    if (text) {
      await deviceApi.setClipboard(props.deviceId, text, true)
    }
  } catch (e) {
    console.error('读取剪贴板失败:', e)
  }
}

const locationDialogVisible = ref(false)
const locationLat = ref(39.9042)
const locationLng = ref(116.4074)
const locationLoading = ref(false)

const locationPresets = [
  { name: '北京', lat: 39.9042, lng: 116.4074 },
  { name: '上海', lat: 31.2304, lng: 121.4737 },
  { name: '广州', lat: 23.1291, lng: 113.2644 },
  { name: '深圳', lat: 22.5431, lng: 114.0579 },
  { name: '杭州', lat: 30.2741, lng: 120.1551 },
  { name: '成都', lat: 30.5728, lng: 104.0668 },
  { name: '东京', lat: 35.6762, lng: 139.6503 },
  { name: '纽约', lat: 40.7128, lng: -74.006 },
]

function showLocationDialog() {
  locationDialogVisible.value = true
}

function selectLocationPreset(preset: { lat: number; lng: number }) {
  locationLat.value = preset.lat
  locationLng.value = preset.lng
}

async function confirmMockLocation() {
  locationLoading.value = true
  try {
    await deviceApi.mockLocation(props.deviceId, locationLat.value, locationLng.value)
    locationDialogVisible.value = false
  } catch (e) {
    console.error('设置定位失败:', e)
  } finally {
    locationLoading.value = false
  }
}

function focusPlayer() {
  containerRef.value?.focus()
}

function handleKeyDown(e: KeyboardEvent) {
  if (!player || !connected.value) return
  if ((e.ctrlKey || e.metaKey) && e.key === 'v') {
    e.preventDefault()
    handleCtrlV()
    return
  }
  if (e.ctrlKey || e.metaKey) {
    e.preventDefault()
    return
  }
  // 可打印字符：只用 sendText，首次 keydown 发送，忽略 repeat
  if (e.key.length === 1 && !e.altKey && !e.ctrlKey && !e.metaKey) {
    e.preventDefault()
    if (!e.repeat) {
      player.sendText({ text: e.key })
    }
    return
  }
  // 特殊键：用 sendKeyEvent
  const keycode = codeToAndroid(e.code)
  if (keycode !== null) {
    e.preventDefault()
    sendKeyEvent({ keycode, action: 'down' })
  }
}

function handleKeyUp(e: KeyboardEvent) {
  if (!player || !connected.value) return
  if (e.ctrlKey || e.metaKey) return
  // 可打印字符：忽略（已由 keydown 的 sendText 处理）
  if (e.key.length === 1) return
  // 特殊键：用 sendKeyEvent
  const keycode = codeToAndroid(e.code)
  if (keycode !== null) {
    e.preventDefault()
    sendKeyEvent({ keycode, action: 'up' })
  }
}

function takeScreenshot() {
  const targetEl = activeProtocol.value === 'webrtc' ? videoRef.value : canvasRef.value
  if (!targetEl) return

  let dataUrl: string

  if (targetEl instanceof HTMLVideoElement) {
    const tempCanvas = document.createElement('canvas')
    tempCanvas.width = videoWidth.value || props.width
    tempCanvas.height = videoHeight.value || props.height
    const ctx = tempCanvas.getContext('2d')
    if (!ctx) return

    ctx.drawImage(targetEl, 0, 0, props.width, props.height)
    dataUrl = tempCanvas.toDataURL('image/png')
  } else {
    dataUrl = targetEl.toDataURL('image/png')
  }

  emit('screenshot', dataUrl)

  const link = document.createElement('a')
  link.download = `screenshot_${props.deviceId}_${Date.now()}.png`
  link.href = dataUrl
  link.click()
}

// 全屏
function toggleFullscreen() {
  if (!containerRef.value) return

  if (document.fullscreenElement) {
    document.exitFullscreen()
  } else {
    containerRef.value.requestFullscreen()
  }
}

// 自动适应容器大小
function calculateFitScale() {
  if (!videoWrapperRef.value) return
  nextTick(() => {
    if (!videoWrapperRef.value) return
    const rect = videoWrapperRef.value.getBoundingClientRect()
    if (rect.width <= 0) return

    // 可用最大高度 (视口减去 UI 元素占用)
    const maxHeight = window.innerHeight - 280

    // 设备宽高比 (宽/高)
    const deviceAspectRatio = props.deviceWidth / props.deviceHeight

    // 按宽度缩放：视频宽度 = 容器宽度
    const scaleByWidth = rect.width / props.deviceWidth
    // 缩放后的高度
    const scaledHeight = props.deviceHeight * scaleByWidth

    // 如果缩放后高度超出可用高度，按高度缩放
    if (scaledHeight > maxHeight) {
      zoomScale.value = Math.round((maxHeight / props.deviceHeight) * 100) / 100
    } else {
      zoomScale.value = Math.round(scaleByWidth * 100) / 100
    }

    console.log(`[DeviceStreamPlayer] calculateFitScale: container=${rect.width}px, maxHeight=${maxHeight}px, device=${props.deviceWidth}x${props.deviceHeight}, zoomScale=${zoomScale.value}`)
  })
}

// 缩放
function zoomIn() {
  zoomScale.value = Math.min(zoomScale.value + 0.25, 3)
}

function zoomOut() {
  zoomScale.value = Math.max(zoomScale.value - 0.25, 0.1)
}

function zoomReset() {
  calculateFitScale()
}

function handleZoomWheel(e: WheelEvent) {
  if (e.ctrlKey || e.metaKey) {
    e.preventDefault()
    if (e.deltaY < 0) {
      zoomIn()
    } else {
      zoomOut()
    }
  }
}

// 暴露方法
defineExpose({
  connect,
  disconnect,
  reconnect,
  sendTouchEvent,
  sendKeyEvent,
  takeScreenshot,
  toggleFullscreen,
  getActiveProtocol: () => activeProtocol.value,
  getConnectionState: () => connectionState.value,
})
</script>

<style scoped>
.device-player {
  position: relative;
  border-radius: 8px;
  overflow: visible;
  user-select: none;
  width: 100%;
  margin: 0 auto;
  display: flex;
  flex-direction: row;
  align-items: flex-start;
  gap: 0;
}
.device-player:focus {
  outline: 2px solid #409eff;
  outline-offset: 2px;
}
.video-wrapper {
  position: relative;
  width: 100%;
  height: auto;
  max-height: min(85vh, 960px);
  background: #000;
  border-radius: 8px;
  overflow: hidden;
  display: flex;
  justify-content: center;
  align-items: center;
}
.zoom-container {
  width: 100%;
  height: 100%;
  display: flex;
  justify-content: center;
  align-items: center;
  aspect-ratio: 9 / 16;
  max-height: inherit;
}
.webrtc-video {
  display: block;
  cursor: pointer;
  width: 100%;
  height: 100%;
  object-fit: contain;
  opacity: 0;
  transition: opacity 0.4s ease;
}
.webrtc-video.video-fade-in {
  opacity: 1;
}
.video-canvas {
  display: block;
  cursor: pointer;
  width: 100%;
  height: 100%;
  object-fit: contain;
  opacity: 0;
  transition: opacity 0.4s ease;
}
.video-canvas.video-fade-in {
  opacity: 1;
}
.touch-indicator {
  position: absolute;
  width: 40px;
  height: 40px;
  border-radius: 50%;
  background: rgba(255, 255, 255, 0.3);
  border: 2px solid rgba(255, 255, 255, 0.6);
  transform: translate(-50%, -50%);
  pointer-events: none;
  animation: touch-pulse 0.3s ease-out;
}
@keyframes touch-pulse {
  0% { transform: translate(-50%, -50%) scale(0.5); opacity: 1; }
  100% { transform: translate(-50%, -50%) scale(1); opacity: 0.5; }
}
.loading-overlay,
.disconnect-overlay {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  background: rgba(0, 0, 0, 0.85);
  color: #fff;
  gap: 16px;
  z-index: 10;
}
.loading-overlay {
  gap: 24px;
}
.loading-fade-leave-active {
  transition: opacity 0.6s ease;
}
.loading-fade-leave-to {
  opacity: 0;
}
.phone-skeleton {
  display: flex;
  justify-content: center;
  align-items: center;
}
.phone-frame {
  position: relative;
  width: 80px;
  height: 140px;
  border: 2px solid rgba(64, 158, 255, 0.5);
  border-radius: 14px;
  background: rgba(0, 0, 0, 0.6);
  overflow: hidden;
}
.phone-screen {
  position: absolute;
  top: 8px;
  left: 6px;
  right: 6px;
  bottom: 8px;
  border-radius: 6px;
  background: rgba(64, 158, 255, 0.05);
  overflow: hidden;
}
.screen-glow {
  position: absolute;
  inset: 0;
  background: linear-gradient(135deg, rgba(64, 158, 255, 0.15), rgba(103, 194, 58, 0.1), rgba(64, 158, 255, 0.15));
  background-size: 200% 200%;
  animation: glow-shift 2s ease-in-out infinite;
  border-radius: 6px;
}
@keyframes glow-shift {
  0%, 100% { background-position: 0% 50%; }
  50% { background-position: 100% 50%; }
}
.screen-scanline {
  position: absolute;
  left: 0;
  right: 0;
  height: 30%;
  background: linear-gradient(180deg, transparent, rgba(64, 158, 255, 0.12), transparent);
  animation: scanline-move 1.8s ease-in-out infinite;
}
@keyframes scanline-move {
  0% { top: -30%; }
  100% { top: 100%; }
}
.phone-notch {
  position: absolute;
  top: 0;
  left: 50%;
  transform: translateX(-50%);
  width: 24px;
  height: 4px;
  background: rgba(64, 158, 255, 0.4);
  border-radius: 0 0 4px 4px;
}
.loading-info {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
}
.loading-steps {
  display: flex;
  align-items: center;
  gap: 0;
}
.step {
  display: flex;
  align-items: center;
  gap: 6px;
  opacity: 0.3;
  transition: opacity 0.3s ease;
}
.step.active {
  opacity: 1;
}
.step-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: rgba(255, 255, 255, 0.3);
  transition: all 0.3s ease;
  flex-shrink: 0;
}
.step.active .step-dot {
  background: #409eff;
  box-shadow: 0 0 8px rgba(64, 158, 255, 0.6);
  animation: dot-pulse 1s ease-in-out infinite;
}
.step.done .step-dot {
  background: #67c23a;
  box-shadow: 0 0 6px rgba(103, 194, 58, 0.5);
  animation: none;
}
@keyframes dot-pulse {
  0%, 100% { transform: scale(1); }
  50% { transform: scale(1.3); }
}
.step-text {
  font-size: 12px;
  white-space: nowrap;
  color: rgba(255, 255, 255, 0.7);
}
.step.active .step-text {
  color: #fff;
}
.step.done .step-text {
  color: #67c23a;
}
.step-line {
  width: 20px;
  height: 1px;
  background: rgba(255, 255, 255, 0.15);
  margin: 0 6px;
  transition: background 0.3s ease;
}
.step-line.active {
  background: rgba(64, 158, 255, 0.5);
}
.loading-hint {
  font-size: 12px;
  color: rgba(255, 255, 255, 0.5);
  margin: 0;
}
.control-bar {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  align-items: center;
  padding: 8px 4px;
  gap: 4px;
  background: rgba(30, 30, 30, 0.95);
  border-radius: 0 8px 8px 0;
  border-left: 1px solid rgba(255, 255, 255, 0.08);
  align-self: stretch;
}
.mobile-control-bar {
  flex-direction: row;
  border-radius: 0 0 8px 8px;
  border-left: none;
  border-top: 1px solid rgba(255, 255, 255, 0.08);
  padding: 6px 8px;
  gap: 4px;
  overflow-x: auto;
  -webkit-overflow-scrolling: touch;

  .el-button {
    flex-shrink: 0;
  }
}
.device-player.is-mobile {
  flex-direction: column;
  align-items: center;

  .video-wrapper {
    width: 100%;
    height: auto;
    max-height: calc(100vh - 200px);
  }
}
.stats-overlay {
  display: none;
}
.location-presets {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}
.location-tag {
  cursor: pointer;
}
.location-tag:hover {
  opacity: 0.8;
}
</style>
