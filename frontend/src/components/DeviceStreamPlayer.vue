<template>
  <div class="device-player" ref="containerRef" @wheel.prevent="handleZoomWheel">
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

    <!-- 控制栏 -->
    <div class="control-bar" v-show="connected">
      <div class="control-left">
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
      </div>
      <div class="control-right">
        <!-- 连接状态指示器 -->
        <div class="connection-status" :class="connectionStatusClass">
          <span class="status-dot"></span>
          <span>{{ connectionStatusLabel }}</span>
        </div>
        <!-- 延迟指示器（常驻显示） -->
        <div class="latency-badge" :class="latencyStatusClass" v-show="connected">
          <span class="latency-dot"></span>
          <span>{{ latency }}ms</span>
        </div>
        <el-tooltip :content="protocolTooltip" placement="top">
          <el-tag :type="protocolTagType" size="small">
            {{ protocolLabel }}
          </el-tag>
        </el-tooltip>
        <el-tooltip content="截图" placement="top">
          <el-button circle size="small" @click="takeScreenshot">
            <el-icon><Camera /></el-icon>
          </el-button>
        </el-tooltip>
        <el-tooltip content="全屏" placement="top">
          <el-button circle size="small" @click="toggleFullscreen">
            <el-icon><FullScreen /></el-icon>
          </el-button>
        </el-tooltip>
        <el-tooltip content="缩小" placement="top">
          <el-button circle size="small" @click="zoomOut">
            <el-icon><ZoomOut /></el-icon>
          </el-button>
        </el-tooltip>
        <el-tooltip content="放大" placement="top">
          <el-button circle size="small" @click="zoomIn">
            <el-icon><ZoomIn /></el-icon>
          </el-button>
        </el-tooltip>
        <el-tooltip content="适应窗口" placement="top">
          <el-button circle size="small" @click="zoomReset">
            <el-icon><Rank /></el-icon>
          </el-button>
        </el-tooltip>
      </div>
    </div>

    <!-- 统计信息 -->
    <div class="stats-overlay" v-if="showStats && connected">
      <div>协议: {{ activeProtocol?.toUpperCase() }}</div>
      <div>FPS: {{ fps }}</div>
      <div class="latency-info">
        <span>延迟: {{ latency }}ms</span>
        <span class="latency-indicator" :class="latencyStatusClass"></span>
      </div>
      <div>帧: {{ frameCount }}</div>
      <div v-if="droppedFrames > 0" class="stat-warning">丢帧: {{ droppedFrames }}</div>
      <div v-if="jitter > 0">抖动: {{ jitter.toFixed(2) }}ms</div>
      <div v-if="decoderStats && decoderStats.latency" class="stat-detail">
        P95: {{ decoderStats.latency.p95.toFixed(1) }}ms
      </div>
    </div>

    <!-- 调试覆盖层 (诊断黑屏问题) -->
    <div class="debug-overlay" v-if="connected && activeProtocol === 'websocket'">
      <div :class="useJmuxer ? 'debug-ok' : (debugInfo.webCodecsAvailable ? 'debug-ok' : 'debug-err')">
        {{ useJmuxer ? 'MSE(jmuxer)' : (debugInfo.webCodecsAvailable ? 'WebCodecs' : 'NO Decoder') }}
      </div>
      <div v-if="!useJmuxer" :class="debugInfo.decoderInitSuccess ? 'debug-ok' : 'debug-err'">
        Decoder: {{ debugInfo.decoderInitSuccess ? 'OK' : 'FAIL' }}
      </div>
      <div>Codec: {{ debugInfo.codecString || '---' }}</div>
      <div>SPS: {{ debugInfo.spsFound ? 'OK' : 'NO' }} | PPS: {{ debugInfo.ppsFound ? 'OK' : 'NO' }}</div>
      <div>Frames: {{ frameCount }} | Decoded: {{ debugInfo.framesDecoded }}</div>
      <div v-if="debugInfo.lastError" class="debug-err">ERR: {{ debugInfo.lastError }}</div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, watch, nextTick } from 'vue'
import { Loading, VideoPause, ArrowLeft, HomeFilled, Menu, Camera, FullScreen, ZoomIn, ZoomOut, Rank } from '@element-plus/icons-vue'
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

// 设备锁续期定时器 (每 10 秒续期一次，TTL 30 秒)
let lockRefreshTimer: ReturnType<typeof setInterval> | null = null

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
  if (containerRef.value) {
    calculateFitScale()
    resizeObserver = new ResizeObserver(() => {
      calculateFitScale()
    })
    resizeObserver.observe(containerRef.value)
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
    console.log('[Player] Got session:', { sessionId: session.session_id, wsUrl: session.user_ws_url })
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

  // 释放设备锁
  if (currentSessionId && props.deviceId) {
    try {
      await deviceApi.releaseSession(props.deviceId, currentSessionId)
      console.log('[DeviceStreamPlayer] Session released:', currentSessionId)
    } catch (error) {
      console.warn('[DeviceStreamPlayer] Failed to release session:', error)
    }
    currentSessionId = null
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
  if (reconnectAttempts >= MAX_RECONNECT_ATTEMPTS) {
    console.warn('[Player] Max reconnect attempts reached, stopping')
    emit('error', new Error('重连次数已达上限'))
    return
  }
  reconnectAttempts++
  const delay = Math.min(1000 * Math.pow(1.5, reconnectAttempts - 1), 15000)
  console.log(`[Player] Reconnecting in ${delay}ms (attempt ${reconnectAttempts}/${MAX_RECONNECT_ATTEMPTS})`)

  // 先完全断开（释放旧session）
  disconnect()

  setTimeout(async () => {
    // 重新连接时会自动获取新session_key
    await connect()
  }, delay)
}

// 连接成功时重置重连计数器
const originalHandleConnect = handleConnect
handleConnect = function(protocol: 'webrtc' | 'websocket') {
  reconnectAttempts = 0
  originalHandleConnect(protocol)
}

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
 */
function handleDisconnect() {
  console.log('[Player] handleDisconnect')
  connected.value = false
  activeProtocol.value = null
  emit('disconnect')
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
 * 坐标转换：屏幕坐标 -> 设备坐标
 */
function screenToDevice(screenX: number, screenY: number): { x: number; y: number } {
  const targetEl = (activeProtocol.value === 'webrtc' || useJmuxer) ? videoRef.value : canvasRef.value
  if (!targetEl) return { x: 0, y: 0 }

  const rect = targetEl.getBoundingClientRect()
  if (rect.width <= 0 || rect.height <= 0) return { x: 0, y: 0 }

  const x = Math.max(0, Math.min(rect.width, screenX - rect.left))
  const y = Math.max(0, Math.min(rect.height, screenY - rect.top))

  return {
    x: Math.round((x / rect.width) * props.deviceWidth),
    y: Math.round((y / rect.height) * props.deviceHeight),
  }
}

/**
 * 显示触摸指示器
 */
function showTouchIndicator(x: number, y: number) {
  if (!containerRef.value) return

  const targetEl = (activeProtocol.value === 'webrtc' || useJmuxer) ? videoRef.value : canvasRef.value
  if (!targetEl) return

  const containerRect = containerRef.value.getBoundingClientRect()
  const targetRect = targetEl.getBoundingClientRect()
  const relX = Math.max(0, Math.min(1, x / props.deviceWidth))
  const relY = Math.max(0, Math.min(1, y / props.deviceHeight))

  touchIndicator.value = {
    show: true,
    style: {
      left: `${targetRect.left - containerRect.left + relX * targetRect.width}px`,
      top: `${targetRect.top - containerRect.top + relY * targetRect.height}px`,
    },
  }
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

function takeScreenshot() {
  const targetEl = (activeProtocol.value === 'webrtc' || useJmuxer) ? videoRef.value : canvasRef.value
  if (!targetEl) return

  let dataUrl: string

  if (targetEl instanceof HTMLVideoElement) {
    const tempCanvas = document.createElement('canvas')
    tempCanvas.width = props.width
    tempCanvas.height = props.height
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
  if (!containerRef.value) return
  nextTick(() => {
    if (!containerRef.value) return
    const rect = containerRef.value.getBoundingClientRect()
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
  overflow: hidden;
  user-select: none;
  width: 100%;
  margin: 0 auto;
  display: flex;
  justify-content: center;
  align-items: center;
  aspect-ratio: 9/16;
  max-width: 320px;
  max-height: 568px;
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
  object-fit: contain;
  width: 100%;
  height: 100%;
}

.video-canvas {
  display: block;
  cursor: pointer;
  object-fit: contain;
  width: 100%;
  height: 100%;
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
  0% {
    transform: translate(-50%, -50%) scale(0.5);
    opacity: 1;
  }
  100% {
    transform: translate(-50%, -50%) scale(1);
    opacity: 0.5;
  }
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
  position: absolute;
  bottom: 0;
  left: 0;
  right: 0;
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 8px 16px;
  background: linear-gradient(transparent, rgba(0, 0, 0, 0.7));
  opacity: 0;
  transition: opacity 0.3s;
}

.device-player:hover .control-bar {
  opacity: 1;
}

.control-left,
.control-right {
  display: flex;
  align-items: center;
  gap: 8px;
}

.stats-overlay {
  position: absolute;
  top: 8px;
  right: 8px;
  padding: 8px 12px;
  background: rgba(0, 0, 0, 0.6);
  border-radius: 4px;
  font-size: 12px;
  color: #fff;
  font-family: monospace;
  line-height: 1.6;
}

.stat-warning {
  color: #ff9800;
}

.stat-detail {
  color: #4caf50;
  font-size: 11px;
}

.latency-info {
  display: flex;
  align-items: center;
  gap: 8px;
}

.latency-indicator {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  display: inline-block;
}

/* 连接状态指示器 */
.connection-status {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border-radius: 12px;
  font-size: 12px;
  font-weight: 600;
  color: #fff;
  transition: all 0.3s ease;
}

.status-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  animation: pulse 2s infinite;
}

.status-connecting {
  background-color: #ff9800;
}
.status-connecting .status-dot {
  background-color: #fff;
  animation: pulse 1s infinite;
}

.status-connected {
  background-color: #4caf50;
}
.status-connected .status-dot {
  background-color: #fff;
  animation: none;
}

.status-disconnected {
  background-color: #f44336;
}
.status-disconnected .status-dot {
  background-color: #fff;
  animation: pulse 1.5s infinite;
}

.latency-low {
  background-color: #4caf50;
  box-shadow: 0 0 5px #4caf50;
}

.latency-medium {
  background-color: #ff9800;
  box-shadow: 0 0 5px #ff9800;
}

.latency-high {
  background-color: #f44336;
  box-shadow: 0 0 5px #f44336;
  animation: pulse 1.5s infinite;
}

/* 控制栏延迟徽章（常驻显示） */
.latency-badge {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border-radius: 12px;
  font-size: 12px;
  font-weight: 600;
  font-family: monospace;
  color: #fff;
  transition: all 0.3s ease;
}

.latency-badge .latency-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  animation: pulse-dot 2s infinite;
}

.latency-badge.latency-low {
  background: rgba(76, 175, 80, 0.85);
}
.latency-badge.latency-low .latency-dot {
  background: #a5d6a7;
}

.latency-badge.latency-medium {
  background: rgba(255, 152, 0, 0.85);
}
.latency-badge.latency-medium .latency-dot {
  background: #ffcc80;
}

.latency-badge.latency-high {
  background: rgba(244, 67, 54, 0.85);
}
.latency-badge.latency-high .latency-dot {
  background: #ef9a9a;
}

@keyframes pulse {
  0% {
    transform: scale(1);
    opacity: 1;
  }
  50% {
    transform: scale(1.2);
    opacity: 0.8;
  }
  100% {
    transform: scale(1);
    opacity: 1;
  }
}

.debug-overlay {
  position: absolute;
  top: 8px;
  left: 8px;
  padding: 6px 10px;
  background: rgba(0, 0, 0, 0.75);
  border-radius: 4px;
  font-size: 11px;
  color: #ccc;
  font-family: monospace;
  line-height: 1.5;
  pointer-events: none;
  z-index: 10;
}

.debug-ok {
  color: #4caf50;
}

.debug-err {
  color: #f44336;
}
</style>
