<template>
  <div class="device-player" ref="containerRef">
    <!-- WebRTC 视频元素 (隐藏，用于捕获帧) -->
    <video
      ref="videoRef"
      class="webrtc-video"
      :style="{ display: activeProtocol === 'webrtc' ? 'block' : 'none' }"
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

    <!-- WebSocket 视频画布 -->
    <canvas
      v-show="activeProtocol === 'websocket'"
      ref="canvasRef"
      class="video-canvas"
      :style="canvasStyle"
      @mousedown="handleMouseDown"
      @mousemove="handleMouseMove"
      @mouseup="handleMouseUp"
      @mouseleave="handleMouseLeave"
      @wheel="handleWheel"
      @contextmenu.prevent
    />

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
      </div>
    </div>

    <!-- 统计信息 -->
    <div class="stats-overlay" v-if="showStats && connected">
      <div>协议: {{ activeProtocol?.toUpperCase() }}</div>
      <div>FPS: {{ fps }}</div>
      <div>延迟: {{ latency }}ms</div>
      <div>帧: {{ frameCount }}</div>
      <div v-if="droppedFrames > 0" class="stat-warning">丢帧: {{ droppedFrames }}</div>
      <div v-if="jitter > 0">抖动: {{ jitter.toFixed(2) }}ms</div>
      <div v-if="decoderStats && decoderStats.latency" class="stat-detail">
        P95: {{ decoderStats.latency.p95.toFixed(1) }}ms
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'
import { Loading, VideoPause, ArrowLeft, HomeFilled, Menu, Camera, FullScreen } from '@element-plus/icons-vue'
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

// Props
interface Props {
  deviceId: string
  width?: number
  height?: number
  autoConnect?: boolean
  showStats?: boolean
  protocol?: 'auto' | 'webrtc' | 'websocket'
  webrtcTimeout?: number
}

const props = withDefaults(defineProps<Props>(), {
  width: 720,
  height: 1280,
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

// 解码器配置
const decoderConfig: FrameDecoderConfig = {
  targetLatency: 30,
  maxLatency: 50,
  enableDropping: true,
  monitorStats: true,
}

// Canvas 样式
const canvasStyle = computed(() => ({
  width: `${props.width}px`,
  height: `${props.height}px`,
  aspectRatio: `${props.width} / ${props.height}`,
}))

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

// 初始化
onMounted(() => {
  if (canvasRef.value) {
    canvasRef.value.width = props.width
    canvasRef.value.height = props.height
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

  // 停止延迟跟踪日志
  latencyTracker.stopLogging()
})

// 监听设备变化
watch(() => props.deviceId, () => {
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
  loading.value = true
  connected.value = false
  loadingText.value = '获取会话信息...'

  const token = userStore.token
  if (!token) {
    emit('error', new Error('未登录'))
    return
  }

  // 先获取流会话 token
  let session: StreamSession
  try {
    const res = await deviceApi.getStreamSession(props.deviceId)
    session = res.data
    // 保存 session_id 用于释放锁
    currentSessionId = session.session_id
  } catch (error: any) {
    loading.value = false
    const msg = error?.response?.data?.message || error?.message || '获取会话失败'
    emit('error', new Error(msg))
    return
  }

  loadingText.value = '尝试 WebRTC 连接...'

  // 创建统一客户端，使用会话 token
  client = createUnifiedDeviceClient({
    deviceId: props.deviceId,
    token: session.user_token,
    websocketUrl: `${session.user_ws_url}?session_key=${session.user_token}`,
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

  // 销毁帧解码器
  if (frameDecoder) {
    frameDecoder.destroy()
    frameDecoder = null
  }

  // 清理帧缓冲
  if (frameBuffer) {
    frameBuffer.clear()
    frameBuffer = null
  }

  // 释放设备锁
  if (currentSessionId) {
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
 * 重新连接
 */
function reconnect() {
  disconnect()
  setTimeout(() => {
    connect()
  }, 500)
}

/**
 * 处理连接成功
 */
function handleConnect(protocol: 'webrtc' | 'websocket') {
  loading.value = false
  connected.value = true
  activeProtocol.value = protocol
  emit('connect', protocol)
  emit('protocolChange', protocol)

  // WebSocket 模式需要初始化帧解码器和智能缓冲
  if (protocol === 'websocket' && canvasRef.value) {
    // 创建优化后的帧解码器
    frameDecoder = new FrameDecoder(canvasRef.value, decoderConfig)

    // 创建智能帧缓冲
    frameBuffer = new SmartFrameBuffer(
      decoderConfig.targetLatency,
      decoderConfig.maxLatency,
      3 // 最大缓冲 3 帧
    )

    console.log('[DevicePlayer] Optimized frame decoder initialized')
  }

  console.log(`[DevicePlayer] Connected via ${protocol.toUpperCase()}`)
}

/**
 * 处理断开连接
 */
function handleDisconnect() {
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

  // 使用延迟跟踪器标记接收时间
  // 注意：这里使用 frameId 如果需要精确跟踪，可以添加到 VideoFrame 结构

  if (frameDecoder) {
    // 解码器内部会处理丢帧策略
    frameDecoder.decode(frame)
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
  console.log('[DevicePlayer] Falling back to WebSocket:', reason)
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
  const targetEl = activeProtocol.value === 'webrtc' ? videoRef.value : canvasRef.value
  if (!targetEl) return { x: 0, y: 0 }

  const rect = targetEl.getBoundingClientRect()
  const scaleX = props.width / rect.width
  const scaleY = props.height / rect.height

  return {
    x: Math.round((screenX - rect.left) * scaleX),
    y: Math.round((screenY - rect.top) * scaleY),
  }
}

/**
 * 显示触摸指示器
 */
function showTouchIndicator(x: number, y: number) {
  if (!containerRef.value) return

  const rect = containerRef.value.getBoundingClientRect()
  const scaleX = rect.width / props.width
  const scaleY = rect.height / props.height

  touchIndicator.value = {
    show: true,
    style: {
      left: `${x * scaleX}px`,
      top: `${y * scaleY}px`,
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

// 按键事件
function sendBackKey() {
  client?.sendKeyEvent({ keycode: 4, action: 'press' })
}

function sendHomeKey() {
  client?.sendKeyEvent({ keycode: 3, action: 'press' })
}

function sendMenuKey() {
  client?.sendKeyEvent({ keycode: 82, action: 'press' })
}

// 截图
function takeScreenshot() {
  const targetEl = activeProtocol.value === 'webrtc' ? videoRef.value : canvasRef.value
  if (!targetEl) return

  let dataUrl: string

  if (activeProtocol.value === 'webrtc') {
    // WebRTC 模式：从视频帧截图
    const tempCanvas = document.createElement('canvas')
    tempCanvas.width = props.width
    tempCanvas.height = props.height
    const ctx = tempCanvas.getContext('2d')
    if (ctx) {
      ctx.drawImage(targetEl, 0, 0, props.width, props.height)
      dataUrl = tempCanvas.toDataURL('image/png')
    } else {
      return
    }
  } else {
    // WebSocket 模式：从 canvas 截图
    dataUrl = (targetEl as HTMLCanvasElement).toDataURL('image/png')
  }

  emit('screenshot', dataUrl)

  // 下载截图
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

// 暴露方法
defineExpose({
  connect,
  disconnect,
  reconnect,
  sendTouchEvent,
  takeScreenshot,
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
}

.webrtc-video {
  display: block;
  width: 100%;
  height: auto;
  cursor: pointer;
  object-fit: contain;
}

.video-canvas {
  display: block;
  width: 100%;
  height: auto;
  cursor: pointer;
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
</style>
