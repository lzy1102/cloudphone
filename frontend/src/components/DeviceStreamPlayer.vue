<template>
  <div class="device-player" ref="containerRef" tabindex="0" @wheel.prevent="handleZoomWheel" @keydown="handleKeyDown" @keyup="handleKeyUp" @mousedown="focusPlayer">
    <div class="video-wrapper" ref="videoWrapperRef">
    <div class="zoom-container">
    <!-- 视频元素 (WebRTC 或 jmuxer MSE fallback) -->
    <video
      ref="videoRef"
      v-show="activeProtocol === 'webrtc' || useJmuxer"
      class="webrtc-video"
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

    <!-- WebSocket 视频画布 (WebCodecs 模式) -->
    <canvas
      v-show="activeProtocol === 'websocket' && !useJmuxer"
      ref="canvasRef"
      class="video-canvas"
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

    <!-- 加载状态 -->
    <div v-if="loading" class="loading-overlay">
      <el-icon class="is-loading" :size="48">
        <Loading />
      </el-icon>
      <p>{{ loadingText }}</p>
    </div>

    <!-- 断开连接提示 -->
    <div v-if="!connected && !loading" class="disconnect-overlay">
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
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, watch, nextTick } from 'vue'
import { Loading, VideoPause, ArrowLeft, HomeFilled, Menu, Camera, Microphone, Mute } from '@element-plus/icons-vue'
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
import JMuxer from 'jmuxer'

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
  protocol: 'auto',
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

// jmuxer 实例 (WebCodecs 不可用时的 MSE fallback)
let jmuxerInstance: JMuxer | null = null
let useJmuxer = false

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
    }

    // 更新帧缓冲统计
    if (frameBuffer && props.showStats) {
      const bufferStats = frameBuffer.getStats()
      // console.log('[FrameBuffer]', bufferStats)
    }
  }, 1000)
})

// 清理
onUnmounted(() => {
  isUnmounted = true
  disconnect()

  if (fpsTimer) {
    clearInterval(fpsTimer)
  }

  if (resizeObserver) {
    resizeObserver.disconnect()
    resizeObserver = null
  }

  // 停止延迟跟踪日志
  latencyTracker.stopLogging()
})

// 监听设备变化
watch(() => props.deviceId, (newId) => {
  if (!newId) return // 路由离开时 id 为空，不重连
  if (connected.value) {
    disconnect()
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

  const wsUrl = `${session.user_ws_url}?session_key=${session.user_token}`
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
  if (client) {
    client.disconnect()
    client = null
  }
  connected.value = false
  activeProtocol.value = null

  // 停止设备锁续期
  if (lockRefreshTimer) {
    clearInterval(lockRefreshTimer)
    lockRefreshTimer = null
  }

  // 销毁帧解码器
  if (frameDecoder) {
    frameDecoder.destroy()
    frameDecoder = null
  }

  // 销毁 jmuxer
  if (jmuxerInstance) {
    jmuxerInstance.destroy()
    jmuxerInstance = null
  }
  useJmuxer = false
  if (videoRef.value) {
    videoRef.value.pause()
    videoRef.value.srcObject = null
    videoRef.value.removeAttribute('src')
    videoRef.value.load()
  }

  // 清理帧缓冲
  if (frameBuffer) {
    frameBuffer.clear()
    frameBuffer = null
  }

  // 释放设备锁 - 使用保存的 currentDeviceId，确保 device_id 和 session_id 配对
  if (currentSessionId && currentDeviceId) {
    try {
      await deviceApi.releaseSession(currentDeviceId, currentSessionId)
      console.log('[DeviceStreamPlayer] Session released for device', currentDeviceId, ', session:', currentSessionId)
    } catch (error) {
      console.warn('[DeviceStreamPlayer] Failed to release session:', error)
    }
    currentSessionId = null
    currentDeviceId = null
  }

  // 重置统计
  droppedFrames.value = 0
  decoderStats.value = null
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
  emit('connect', protocol)
  emit('protocolChange', protocol)

  // WebSocket 模式需要初始化帧解码器和智能缓冲
  if (protocol === 'websocket') {
    const webCodecsAvailable = 'VideoDecoder' in window
    console.log('[Player] WebSocket mode, WebCodecs available:', webCodecsAvailable,
      'canvasRef:', !!canvasRef.value, 'videoRef:', !!videoRef.value)

    if (webCodecsAvailable && canvasRef.value) {
      // WebCodecs 可用 → 使用 FrameDecoder + Canvas
      frameDecoder = new FrameDecoder(canvasRef.value, decoderConfig)

      frameBuffer = new SmartFrameBuffer(
        decoderConfig.targetLatency,
        decoderConfig.maxLatency,
        3
      )

      console.log('[Player] WebCodecs decoder initialized')
    } else if (videoRef.value) {
      // WebCodecs 不可用 → 使用 jmuxer + MSE (不需要 HTTPS)
      useJmuxer = true
      console.log('[Player] Using jmuxer MSE fallback')

      videoRef.value.srcObject = null
      videoRef.value.removeAttribute('src')
      videoRef.value.load()

      jmuxerInstance = new JMuxer({
        node: videoRef.value,
        mode: 'video',
        flushingTime: 0,
        clearBuffer: true,
        fps: 30,
        debug: true,
        onError: (e: any) => {
          console.error('[Player] jmuxer error:', e)
        },
      })
      console.log('[Player] jmuxer initialized')
    } else {
      console.error('[Player] No videoRef or canvasRef available!')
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

  // 记录视频实际分辨率
  if (frame.width && frame.height && !videoWidth.value) {
    videoWidth.value = frame.width
    videoHeight.value = frame.height
    if (canvasRef.value) {
      canvasRef.value.width = frame.width
      canvasRef.value.height = frame.height
    }
  }

  if (useJmuxer && jmuxerInstance) {
    // jmuxer MSE fallback — 直接喂 Annex B 数据（参考 manatee 项目用法，不传 duration）
    const data = new Uint8Array(frame.data)
    if (frameCount.value <= 3 || frameCount.value % 200 === 0) {
      const hex = Array.from(data.slice(0, 24)).map(b => b.toString(16).padStart(2, '0')).join(' ')
      console.log(`[Player] jmuxer feed #${frameCount.value}: type=${frame.frame_type} size=${data.length} hex=${hex}`)
    }
    try {
      jmuxerInstance.feed({ video: data })
    } catch (e) {
      console.error('[Player] jmuxer.feed() error:', e)
    }
  } else if (frameDecoder) {
    // WebCodecs 解码器
    frameDecoder.decode(frame)
  } else {
    if (frameCount.value === 0) {
      console.warn('[Player] Frame received but no decoder (useJmuxer=', useJmuxer, ', jmuxer=', !!jmuxerInstance, ', frameDecoder=', !!frameDecoder, ')')
    }
  }

  // 统计
  fpsCounter++
  frameCount.value++
  bytesReceived.value += frame.data.byteLength

  // 更新延迟（粗略估计）
  const frameLatency = Date.now() - frame.timestamp
  latency.value = Math.round(frameLatency)
}

/**
 * 处理视频轨道 (WebRTC 模式)
 */
function handleTrack(track: MediaStreamTrack, stream: MediaStream) {
  if (track.kind === 'video' && videoRef.value) {
    videoRef.value.srcObject = stream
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
  const targetEl = (activeProtocol.value === 'webrtc' || useJmuxer) ? videoRef.value : canvasRef.value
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
  const targetEl = (activeProtocol.value === 'webrtc' || useJmuxer) ? videoRef.value : canvasRef.value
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

const AndroidKey: Record<string, number> = {
  A: 29, B: 30, C: 31, D: 32, E: 33, F: 34, G: 35, H: 36,
  I: 37, J: 38, K: 39, L: 40, M: 41, N: 42, O: 43, P: 44,
  Q: 45, R: 46, S: 47, T: 48, U: 49, V: 50, W: 51, X: 52,
  Y: 53, Z: 54,
  KEY_0: 7, KEY_1: 8, KEY_2: 9, KEY_3: 10, KEY_4: 11,
  KEY_5: 12, KEY_6: 13, KEY_7: 14, KEY_8: 15, KEY_9: 16,
  ENTER: 66, BACKSPACE: 67, TAB: 61, SPACE: 62,
  DPAD_UP: 19, DPAD_DOWN: 20, DPAD_LEFT: 21, DPAD_RIGHT: 22,
  DEL: 112, FORWARD_DEL: 112, MOVE_HOME: 122, MOVE_END: 123,
  ESCAPE: 111,
  F1: 131, F2: 132, F3: 133, F4: 134, F5: 135,
  F6: 136, F7: 137, F8: 138, F9: 139, F10: 140, F11: 141, F12: 142,
  PAGE_UP: 92, PAGE_DOWN: 93,
  COMMA: 55, PERIOD: 56, SLASH: 76, SEMICOLON: 74,
  APOSTROPHE: 75, GRAVE: 68, LEFT_BRACKET: 71, RIGHT_BRACKET: 72,
  BACKSLASH: 73, MINUS: 69, EQUALS: 70,
}

function codeToAndroid(code: string): number | null {
  const map: Record<string, number> = {
    KeyA: AndroidKey.A, KeyB: AndroidKey.B, KeyC: AndroidKey.C, KeyD: AndroidKey.D,
    KeyE: AndroidKey.E, KeyF: AndroidKey.F, KeyG: AndroidKey.G, KeyH: AndroidKey.H,
    KeyI: AndroidKey.I, KeyJ: AndroidKey.J, KeyK: AndroidKey.K, KeyL: AndroidKey.L,
    KeyM: AndroidKey.M, KeyN: AndroidKey.N, KeyO: AndroidKey.O, KeyP: AndroidKey.P,
    KeyQ: AndroidKey.Q, KeyR: AndroidKey.R, KeyS: AndroidKey.S, KeyT: AndroidKey.T,
    KeyU: AndroidKey.U, KeyV: AndroidKey.V, KeyW: AndroidKey.W, KeyX: AndroidKey.X,
    KeyY: AndroidKey.Y, KeyZ: AndroidKey.Z,
    Digit0: AndroidKey.KEY_0, Digit1: AndroidKey.KEY_1, Digit2: AndroidKey.KEY_2,
    Digit3: AndroidKey.KEY_3, Digit4: AndroidKey.KEY_4, Digit5: AndroidKey.KEY_5,
    Digit6: AndroidKey.KEY_6, Digit7: AndroidKey.KEY_7, Digit8: AndroidKey.KEY_8,
    Digit9: AndroidKey.KEY_9,
    Enter: AndroidKey.ENTER, Backspace: AndroidKey.BACKSPACE, Tab: AndroidKey.TAB,
    Space: AndroidKey.SPACE,
    ArrowUp: AndroidKey.DPAD_UP, ArrowDown: AndroidKey.DPAD_DOWN,
    ArrowLeft: AndroidKey.DPAD_LEFT, ArrowRight: AndroidKey.DPAD_RIGHT,
    Delete: AndroidKey.DEL, Home: AndroidKey.MOVE_HOME, End: AndroidKey.MOVE_END,
    Escape: AndroidKey.ESCAPE,
    F1: AndroidKey.F1, F2: AndroidKey.F2, F3: AndroidKey.F3, F4: AndroidKey.F4,
    F5: AndroidKey.F5, F6: AndroidKey.F6, F7: AndroidKey.F7, F8: AndroidKey.F8,
    F9: AndroidKey.F9, F10: AndroidKey.F10, F11: AndroidKey.F11, F12: AndroidKey.F12,
    PageUp: AndroidKey.PAGE_UP, PageDown: AndroidKey.PAGE_DOWN,
    Comma: AndroidKey.COMMA, Period: AndroidKey.PERIOD, Slash: AndroidKey.SLASH,
    Semicolon: AndroidKey.SEMICOLON, Quote: AndroidKey.APOSTROPHE,
    BracketLeft: AndroidKey.LEFT_BRACKET, BracketRight: AndroidKey.RIGHT_BRACKET,
    Backslash: AndroidKey.BACKSLASH, Minus: AndroidKey.MINUS, Equal: AndroidKey.EQUALS,
    Backquote: AndroidKey.GRAVE,
  }
  return map[code] ?? null
}

function focusPlayer() {
  containerRef.value?.focus()
}

function handleKeyDown(e: KeyboardEvent) {
  if (!client || !connected.value) return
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
  const targetEl = (activeProtocol.value === 'webrtc' || useJmuxer) ? videoRef.value : canvasRef.value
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
    const maxHeight = window.innerHeight - 200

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
  max-width: 320px;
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
}
.video-canvas {
  display: block;
  cursor: pointer;
  max-width: 100%;
  max-height: 100%;
  object-fit: contain;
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
  background: rgba(0, 0, 0, 0.8);
  color: #fff;
  gap: 16px;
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
</style>
