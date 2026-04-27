<template>
  <div class="device-player" ref="containerRef" tabindex="0" @wheel.prevent="handleZoomWheel" @keydown="handleKeyDown" @keyup="handleKeyUp" @mousedown="focusPlayer">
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
    </div>

    <!-- 控制栏 (视频下方，不遮挡视频) -->
    <div class="control-bar" v-show="connected">
      <el-tooltip content="返回键" placement="top">
        <el-button circle size="small" @click="sendBackKey">
          <el-icon><ArrowLeft /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip content="主页键" placement="top">
        <el-button circle size="small" @click="sendHomeKey">
          <el-icon><HomeFilled /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip content="菜单键" placement="top">
        <el-button circle size="small" @click="sendMenuKey">
          <el-icon><Menu /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip content="截图" placement="top">
        <el-button circle size="small" @click="takeScreenshot">
          <el-icon><Camera /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip content="旋转屏幕" placement="top">
        <el-button circle size="small" @click="rotateScreen">
          <el-icon><RefreshRight /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip content="粘贴到设备" placement="top">
        <el-button circle size="small" @click="pasteToClipboard">
          <el-icon><CopyDocument /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip content="模拟定位" placement="top">
        <el-button circle size="small" @click="showLocationDialog">
          <el-icon><Location /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip content="音量+" placement="top">
        <el-button circle size="small" @click="sendVolumeUp">
          <el-icon><Microphone /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip content="音量-" placement="top">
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
import {
  UnifiedDeviceClient,
  createUnifiedDeviceClient,
  ConnectionState,
  UnifiedStats,
  TouchEvent,
} from '@/utils/deviceConnection'
import { FrameDecoder, SmartFrameBuffer, type FrameStats, type FrameDecoderConfig } from '@/utils/frameDecoder'
import { VideoFrame } from '@/utils/websocket'
import { useUserStore } from '@/stores/user'
import { deviceApi, StreamSession } from '@/api/device'
import { getLatencyTracker, type LatencyBreakdown } from '@/utils/latencyTracker'
import { codeToAndroid } from '@/utils/keyCodeMap'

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
const droppedFrames = ref(0)  // 丢帧数
const decoderStats = ref<FrameStats | null>(null)  // 解码器统计

// 缩放控制
const zoomScale = ref(1)
let resizeObserver: ResizeObserver | null = null

// 调试信息 (诊断黑屏)
const debugInfo = ref({
  webCodecsAvailable: false,
  decoderInitAttempted: false,
  decoderInitSuccess: false,
  codecString: '',
  spsFound: false,
  ppsFound: false,
  lastError: '',
  framesDecoded: 0,
})

// 统一客户端
let client: UnifiedDeviceClient | null = null

// 当前会话 ID (用于释放锁)
let currentSessionId: string | null = null

// 帧解码器 (用于 WebSocket) - 优化版本
let frameDecoder: FrameDecoder | null = null
let frameBuffer: SmartFrameBuffer | null = null

// 延迟跟踪器
const latencyTracker = getLatencyTracker({ enableLogging: false, maxSamples: 300 })

// 帧率计算
let fpsCounter = 0
let fpsTimer: ReturnType<typeof setInterval> | null = null

// 断开类型标记
let isUnmounted = false   // 组件已卸载（主动离开页面）
let isReconnecting = false // 正在重连中（防止重复触发）

// 设备锁续期定时器 (每 10 秒续期一次，TTL 30 秒)
let lockRefreshTimer: ReturnType<typeof setInterval> | null = null

// 保存当前连接的设备 ID（避免 disconnect 时 props.deviceId 已经被更新）
let currentDeviceId: string | null = null

// 页面可见性处理
let pageVisibilityHandler: (() => void) | null = null

// 解码器配置
const decoderConfig: FrameDecoderConfig = {
  targetLatency: 30,
  maxLatency: 50,
  enableDropping: true,
  monitorStats: true,
}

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

  // 自动适应容器大小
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

  // 启动 FPS 计时器
  fpsTimer = setInterval(() => {
    fps.value = fpsCounter
    fpsCounter = 0

    // 更新解码器统计
    if (frameDecoder) {
      const stats = frameDecoder.getStats()
      decoderStats.value = stats
      droppedFrames.value = stats.totalDropped

      // 更新延迟
      if (stats.latency) {
        latency.value = Math.round(stats.latency.p95)
      }

      // 更新调试信息
      debugInfo.value = { ...frameDecoder.debugInfo }

      if (frameDecoder.debugInfo.decoderInitAttempted && !frameDecoder.debugInfo.decoderInitSuccess) {
        console.error('[Player] VideoDecoder init failed!', JSON.stringify(frameDecoder.debugInfo))
      }
    }

    // 更新帧缓冲统计
    if (frameBuffer && props.showStats) {
      const bufferStats = frameBuffer.getStats()
      // console.log('[FrameBuffer]', bufferStats)
    }
  }, 1000)

  // 绑定页面可见性变化
  bindPageVisibility()
})

// 清理
onUnmounted(() => {
  isUnmounted = true
  disconnect()
  unbindPageVisibility()

  if (fpsTimer) {
    clearInterval(fpsTimer)
  }

  if (resizeObserver) {
    resizeObserver.disconnect()
    resizeObserver = null
  }

  latencyTracker.stopLogging()
})

// 监听设备变化
watch(() => props.deviceId, async (newId, oldId) => {
  if (!newId || newId === oldId) return
  console.log('[Player] deviceId changed:', oldId, '->', newId)
  if (connected.value || client) {
    await disconnect()
  }
  if (props.autoConnect) {
    connect()
  }
})

/**
 * 连接设备
 */
async function connect() {
  console.log('[Player] connect() called, deviceId =', props.deviceId)
  loading.value = true
  connected.value = false
  firstFrameRendered.value = false
  loadingStep.value = 1
  loadingText.value = '获取会话信息...'

  const token = userStore.token
  if (!token) {
    console.error('[Player] No token, user not logged in')
    emit('error', new Error('未登录'))
    return
  }

  if (!props.deviceId) {
    console.error('[Player] deviceId is empty')
    emit('error', new Error('设备 ID 未定义'))
    return
  }

  // 先获取流会话 token
  let session: StreamSession
  try {
    console.log('[Player] Fetching stream session for device', props.deviceId)
    const res = await deviceApi.getStreamSession(props.deviceId)
    session = res.data
    currentSessionId = session.session_id
    currentDeviceId = props.deviceId  // 保存当前连接的设备ID
    console.log('[Player] Got session:', { sessionId: session.session_id, wsUrl: session.user_ws_url, deviceId: currentDeviceId })
  } catch (error: any) {
    loading.value = false
    const msg = error?.response?.data?.message || error?.message || '获取会话失败'
    console.error('[Player] getStreamSession failed:', msg, error?.response?.data)
    emit('error', new Error(msg))
    return
  }

  loadingText.value = '尝试 WebRTC 连接...'
  loadingStep.value = 2

  let wsUrl = `${session.user_ws_url}?session_key=${session.user_token}`
  const isSecure = window.location.protocol === 'https:'
  if (isSecure) {
    if (wsUrl.startsWith('ws://')) {
      wsUrl = 'wss://' + wsUrl.substring(5)
    }
    try {
      const wsUrlObj = new URL(wsUrl)
      if (wsUrlObj.port && wsUrlObj.port !== '443' && wsUrlObj.port !== window.location.port) {
        wsUrl = `${wsUrlObj.protocol}//${window.location.host}${wsUrlObj.pathname}${wsUrlObj.search}`
      }
    } catch {}
  }
  console.log('[Player] Creating unified client, wsUrl =', wsUrl.split('?')[0])

  // 创建统一客户端，使用会话 token
  client = createUnifiedDeviceClient({
    deviceId: props.deviceId,
    token: session.user_token,
    websocketUrl: wsUrl,
    protocol: props.protocol,
    webrtcTimeout: props.webrtcTimeout,
    preferWebRTC: props.protocol === 'auto' || props.protocol === 'webrtc',
    onConnect: handleConnect,
    onDisconnect: handleDisconnect,
    onError: handleError,
    onFrame: handleFrame,
    onTrack: handleTrack,
    onStats: handleStats,
    onFallback: handleFallback,
    onStateChange: handleStateChange,
  })

  try {
    await client.connect()
  } catch (error) {
    console.error('[Player] client.connect() failed:', error)
    loading.value = false
    emit('error', error as Error)
  }
}

/**
 * 断开连接
 */
async function disconnect() {
  // 先保存 session 信息，因为后续会清空
  const sessionIdToRelease = currentSessionId
  const deviceIdToRelease = currentDeviceId

  if (client) {
    client.disconnect()
    client = null
  }
  connected.value = false
  activeProtocol.value = null
  firstFrameRendered.value = false
  loadingStep.value = 0

  if (lockRefreshTimer) {
    clearInterval(lockRefreshTimer)
    lockRefreshTimer = null
  }

  if (frameDecoder) {
    frameDecoder.destroy()
    frameDecoder = null
  }

  if (videoRef.value) {
    videoRef.value.pause()
    videoRef.value.srcObject = null
    videoRef.value.removeAttribute('src')
    videoRef.value.load()
  }

  if (frameBuffer) {
    frameBuffer.clear()
    frameBuffer = null
  }

  currentSessionId = null
  currentDeviceId = null

  if (sessionIdToRelease && deviceIdToRelease) {
    try {
      await deviceApi.releaseSession(deviceIdToRelease, sessionIdToRelease)
      console.log('[DeviceStreamPlayer] Session released for device', deviceIdToRelease, ', session:', sessionIdToRelease)
    } catch (error) {
      console.warn('[DeviceStreamPlayer] Failed to release session:', error)
    }
  }

  droppedFrames.value = 0
  decoderStats.value = null
  videoWidth.value = 0
  videoHeight.value = 0
  frameCount.value = 0
  bytesReceived.value = 0
}

/**
 * 重新连接（获取新session_key后重连）
 */
let reconnectAttempts = 0
const MAX_RECONNECT_ATTEMPTS = 10

function reconnect() {
  if (isUnmounted) {
    console.log('[Player] Component unmounted, skip reconnect')
    return
  }
  if (reconnectAttempts >= MAX_RECONNECT_ATTEMPTS) {
    console.warn('[Player] Max reconnect attempts reached, stopping')
    loading.value = false
    emit('error', new Error('重连次数已达上限'))
    return
  }
  isReconnecting = true
  reconnectAttempts++
  const delay = Math.min(1000 * Math.pow(1.5, reconnectAttempts - 1), 15000)
  console.log(`[Player] Reconnecting in ${delay}ms (attempt ${reconnectAttempts}/${MAX_RECONNECT_ATTEMPTS})`)
  loading.value = true
  loadingText.value = `重新连接中 (${reconnectAttempts}/${MAX_RECONNECT_ATTEMPTS})...`

  // 先完全断开（释放旧session）
  disconnect()

  setTimeout(async () => {
    isReconnecting = false
    if (isUnmounted) {
      console.log('[Player] Component unmounted during reconnect delay, abort')
      return
    }
    // 重新连接时会自动获取新session_key
    await connect()
  }, delay)
}

// 连接成功时重置重连计数器
function wrapHandleConnect(fn: (protocol: 'webrtc' | 'websocket') => void) {
  return function(protocol: 'webrtc' | 'websocket') {
    reconnectAttempts = 0
    isReconnecting = false
    fn(protocol)
  }
}
handleConnect = wrapHandleConnect(handleConnect)

/**
 * 处理连接成功
 */
function handleConnect(protocol: 'webrtc' | 'websocket') {
  console.log('[Player] handleConnect:', protocol)
  loading.value = false
  connected.value = true
  activeProtocol.value = protocol
  loadingStep.value = 3
  loadingText.value = '等待视频流...'
  emit('connect', protocol)
  emit('protocolChange', protocol)

  // WebSocket 模式需要初始化帧解码器和智能缓冲
  if (protocol === 'websocket') {
    const webCodecsAvailable = 'VideoDecoder' in window
    const isSecure = window.isSecureContext
    console.log('[Player] WebSocket mode, WebCodecs available:', webCodecsAvailable,
      'isSecureContext:', isSecure, 'canvasRef:', !!canvasRef.value)

    if (!webCodecsAvailable) {
      console.error('[Player] WebCodecs API not available, isSecureContext:', isSecure)
      if (!isSecure) {
        emit('error', new Error('WebCodecs 需要 HTTPS 安全连接才能使用。请通过 https:// 访问，或使用 localhost 访问'))
      } else {
        emit('error', new Error('浏览器不支持 WebCodecs，请使用 Chrome 94+ 或 Edge 94+'))
      }
    } else if (!canvasRef.value) {
      console.warn('[Player] canvasRef not ready, retrying...')
      let retries = 0
      const maxRetries = 10
      const initDecoder = () => {
        if (canvasRef.value) {
          frameDecoder = new FrameDecoder(canvasRef.value, decoderConfig)
          frameDecoder.onFirstRender = () => {
            firstFrameRendered.value = true
            loadingStep.value = 4
            console.log('[Player] First frame rendered to canvas')
          }
          frameBuffer = new SmartFrameBuffer(
            decoderConfig.targetLatency,
            decoderConfig.maxLatency,
            3
          )
          console.log('[Player] WebCodecs decoder initialized (retry)')
        } else if (retries < maxRetries) {
          retries++
          setTimeout(initDecoder, 100)
        } else {
          console.error('[Player] canvasRef still not available after retries')
          emit('error', new Error('视频画布初始化失败，请刷新页面重试'))
        }
      }
      setTimeout(initDecoder, 100)
    } else {
      frameDecoder = new FrameDecoder(canvasRef.value, decoderConfig)
      frameDecoder.onFirstRender = () => {
        firstFrameRendered.value = true
        loadingStep.value = 4
        console.log('[Player] First frame rendered to canvas')
      }

      frameBuffer = new SmartFrameBuffer(
        decoderConfig.targetLatency,
        decoderConfig.maxLatency,
        3
      )

      console.log('[Player] WebCodecs decoder initialized')
    }

    // 启动设备锁续期
    if (currentSessionId) {
      lockRefreshTimer = setInterval(() => {
        if (currentSessionId && props.deviceId) {
          deviceApi.refreshSession(props.deviceId, currentSessionId).catch(() => {})
        }
      }, 10000)
    }
  }

  console.log(`[Player] Connected via ${protocol.toUpperCase()}`)
}

/**
 * 页面可见性变化处理
 * 浏览器在页面失焦时会节流 setInterval 和停止 requestAnimationFrame
 * 页面重新可见时需要：1) 检查连接是否存活 2) 强制渲染最新帧
 */
function bindPageVisibility() {
  if (typeof document === 'undefined') return
  pageVisibilityHandler = () => {
    if (document.hidden) {
      console.log('[Player] Page hidden, connection may be throttled by browser')
    } else {
      console.log('[Player] Page visible again, checking connection...')
      if (isUnmounted) return

      if (client && client.isConnected()) {
        if (frameDecoder) {
          frameDecoder.flushPendingFrame()
        }
        try {
          client.requestKeyFrame()
        } catch (e) {
          console.warn('[Player] requestKeyFrame failed:', e)
        }
      } else if (connected.value && !isReconnecting) {
        console.log('[Player] Connection lost while page was hidden, reconnecting...')
        connected.value = false
        activeProtocol.value = null
        reconnect()
      }
    }
  }
  document.addEventListener('visibilitychange', pageVisibilityHandler)
}

function unbindPageVisibility() {
  if (pageVisibilityHandler && typeof document !== 'undefined') {
    document.removeEventListener('visibilitychange', pageVisibilityHandler)
    pageVisibilityHandler = null
  }
}

/**
 * 处理断开连接
 * 被动断开（网络问题）时自动重连，主动断开（离开页面）时不重连
 */
function handleDisconnect() {
  console.log('[Player] handleDisconnect, isUnmounted:', isUnmounted, ', isReconnecting:', isReconnecting)
  connected.value = false
  activeProtocol.value = null
  emit('disconnect')

  // 自动重连条件：组件未卸载 且 非正在重连中的断开
  if (!isUnmounted && !isReconnecting) {
    console.log('[Player] Passive disconnect detected, auto-reconnecting...')
    reconnect()
  }
}

/**
 * 处理错误
 */
function handleError(error: Error) {
  loading.value = false
  emit('error', error)
}

/**
 * 处理帧数据 (WebSocket 模式)
 */
function handleFrame(frame: VideoFrame) {
  if (activeProtocol.value !== 'websocket') return

  if (frameCount.value < 5) {
    console.log(`[Player] handleFrame #${frameCount.value}: type=${frame.frame_type} size=${frame.data.byteLength} ${frame.width}x${frame.height} codec=${frame.codec} decoder=${!!frameDecoder}`)
  }

  if (frame.width && frame.height && !videoWidth.value) {
    videoWidth.value = frame.width
    videoHeight.value = frame.height
    if (canvasRef.value) {
      canvasRef.value.width = frame.width
      canvasRef.value.height = frame.height
      console.log(`[Player] Canvas resized to ${frame.width}x${frame.height}`)
    }
  }

  if (frameDecoder) {
    frameDecoder.decode(frame)
    if (frameCount.value < 5) {
      console.log(`[Player] FrameDecoder debug:`, JSON.stringify(frameDecoder.debugInfo))
    }
  } else {
    if (frameCount.value === 0) {
      console.warn('[Player] Frame received but no decoder available')
    }
  }

  fpsCounter++
  frameCount.value++
  bytesReceived.value += frame.data.byteLength
}

/**
 * 处理视频轨道 (WebRTC 模式)
 */
function handleTrack(track: MediaStreamTrack, stream: MediaStream) {
  if (track.kind === 'video' && videoRef.value) {
    videoRef.value.srcObject = stream
    const markFirstFrame = () => {
      firstFrameRendered.value = true
      loadingStep.value = 4
      console.log('[DevicePlayer] WebRTC first frame rendered')
    }
    videoRef.value.onloadeddata = markFirstFrame
    videoRef.value.onplaying = markFirstFrame
    console.log('[DevicePlayer] WebRTC video track attached')
  }
}

/**
 * 处理统计信息
 */
function handleStats(stats: UnifiedStats) {
  if (stats.latency !== undefined) {
    latency.value = Math.round(stats.latency)
  }
  if (stats.fps !== undefined) {
    fps.value = Math.round(stats.fps)
  }
  if (stats.jitter !== undefined) {
    jitter.value = stats.jitter * 1000 // 转换为毫秒
  }
  bytesReceived.value = stats.bytesReceived
}

/**
 * 处理回退
 */
function handleFallback(reason: string) {
  loadingText.value = `WebRTC 失败，切换 WebSocket...`
  console.log('[Player] WebRTC fallback, reason:', reason)
  emit('fallback', reason)
}

/**
 * 处理状态变化
 */
function handleStateChange(state: ConnectionState) {
  connectionState.value = state

  if (state === 'connecting') {
    loadingText.value = '连接中...'
    if (loadingStep.value < 2) loadingStep.value = 2
  } else if (state === 'connected') {
    loadingText.value = '等待视频流...'
    if (loadingStep.value < 3) loadingStep.value = 3
  }
}

/**
 * 坐标转换：屏幕坐标 -> 设备相对坐标 (0.0-1.0)
 * 返回相对坐标，Agent 会根据实际设备尺寸进行转换
 */
function getObjectFitContentRect(el: HTMLElement, naturalWidth: number, naturalHeight: number) {
  const rect = el.getBoundingClientRect()
  const elWidth = rect.width
  const elHeight = rect.height
  if (naturalWidth <= 0 || naturalHeight <= 0 || elWidth <= 0 || elHeight <= 0) {
    return { left: 0, top: 0, width: elWidth, height: elHeight }
  }
  const elRatio = elWidth / elHeight
  const contentRatio = naturalWidth / naturalHeight
  let contentWidth: number, contentHeight: number
  if (contentRatio > elRatio) {
    contentWidth = elWidth
    contentHeight = elWidth / contentRatio
  } else {
    contentHeight = elHeight
    contentWidth = elHeight * contentRatio
  }
  return { left: (elWidth - contentWidth) / 2, top: (elHeight - contentHeight) / 2, width: contentWidth, height: contentHeight }
}

function screenToDevice(screenX: number, screenY: number): { x: number; y: number } {
  const targetEl = activeProtocol.value === 'webrtc' ? videoRef.value : canvasRef.value
  if (!targetEl) return { x: 0, y: 0 }
  const rect = targetEl.getBoundingClientRect()
  if (rect.width <= 0 || rect.height <= 0) return { x: 0, y: 0 }
  const relX = screenX - rect.left
  const relY = screenY - rect.top
  let contentX: number, contentY: number, contentW: number, contentH: number
  if (targetEl instanceof HTMLVideoElement) {
    const naturalW = targetEl.videoWidth || videoWidth.value || props.width
    const naturalH = targetEl.videoHeight || videoHeight.value || props.height
    const contentRect = getObjectFitContentRect(targetEl, naturalW, naturalH)
    contentX = relX - contentRect.left
    contentY = relY - contentRect.top
    contentW = contentRect.width
    contentH = contentRect.height
  } else {
    contentX = relX
    contentY = relY
    contentW = rect.width
    contentH = rect.height
  }
  if (contentW <= 0 || contentH <= 0) return { x: 0, y: 0 }
  if (contentX < 0 || contentY < 0 || contentX > contentW || contentY > contentH) return { x: 0, y: 0 }
  // 返回归一化坐标 (0-10000)，Agent 用 scrcpy 真实分辨率转换为像素
  return {
    x: Math.round((contentX / contentW) * 10000),
    y: Math.round((contentY / contentH) * 10000),
  }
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
function sendTouchEvent(event: Partial<TouchEvent>) {
  if (!client || !connected.value) return

  client.sendTouchEvent({
    action: 'tap',
    x: 0,
    y: 0,
    ...event,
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
  if (!client || !connected.value) return
  client.sendKeyEvent(event)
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
  if (!client || !connected.value) return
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
      client.sendText({ text: e.key })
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
  if (!client || !connected.value) return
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
  background: #000;
  border-radius: 8px;
  overflow: visible;
  user-select: none;
  width: 100%;
  max-width: 270px;
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
}
.device-player:focus {
  outline: 2px solid #409eff;
  outline-offset: 2px;
}
.video-wrapper {
  position: relative;
  width: 100%;
  aspect-ratio: 9 / 16;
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
}
.webrtc-video {
  display: block;
  cursor: pointer;
  max-width: 100%;
  max-height: 100%;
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
  max-width: 100%;
  max-height: 100%;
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
  justify-content: center;
  align-items: center;
  padding: 4px 8px;
  width: 100%;
  gap: 8px;
  flex-wrap: wrap;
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
