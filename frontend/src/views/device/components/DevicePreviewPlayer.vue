<template>
  <div
    class="preview-player"
    ref="containerRef"
    @mousedown="onMouseDown"
    @mousemove="onMouseMove"
    @mouseup="onMouseUp"
    @mouseleave="onMouseUp"
    @touchstart.prevent="onTouchStart"
    @touchmove.prevent="onTouchMove"
    @touchend.prevent="onTouchEnd"
    tabindex="0"
    @keydown="onKeyDown"
    @keyup="onKeyUp"
  >
    <video
      ref="videoRef"
      class="preview-video"
      v-show="connected"
      autoplay
      playsinline
      muted
    />

    <canvas
      v-show="false"
      ref="canvasRef"
      class="preview-canvas"
    />

    <div v-if="loading" class="loading-overlay">
      <el-icon class="is-loading" :size="32">
        <Loading />
      </el-icon>
    </div>

    <div v-if="!loading && !connected" class="disconnect-overlay">
      <el-icon :size="32" color="#f56c6c">
        <VideoPause />
      </el-icon>
    </div>

    <div class="status-indicator" :class="statusClass">
      {{ statusText }}
    </div>

    <div v-if="showStats && connected" class="stats-mini">
      <span>{{ fps }} FPS</span>
      <span>{{ latency }}ms</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, watch, getCurrentInstance } from 'vue'
import { Loading, VideoPause } from '@element-plus/icons-vue'
import JMuxer from 'jmuxer'
import { StreamSession } from '@/api/device'

// 组件实例引用，用于检查组件是否已卸载
const instance = getCurrentInstance()
let isComponentUnmounted = false

interface Props {
  deviceId: string
  deviceName?: string
  session: StreamSession
  width?: number
  height?: number
  deviceWidth?: number
  deviceHeight?: number
  showStats?: boolean
  autoConnect?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  width: 240,
  height: 426,
  deviceWidth: 720,
  deviceHeight: 1280,
  showStats: false,
  autoConnect: true,
})

const emit = defineEmits<{
  (e: 'connect', deviceId: string, protocol: 'webrtc' | 'websocket'): void
  (e: 'disconnect', deviceId: string): void
  (e: 'error', deviceId: string, error: Error): void
  (e: 'click', deviceId: string): void
  (e: 'touch', deviceId: string, event: any): void
  (e: 'swipe', deviceId: string, event: any): void
  (e: 'key', deviceId: string, event: any): void
}>()

const containerRef = ref<HTMLDivElement>()
const canvasRef = ref<HTMLCanvasElement>()
const videoRef = ref<HTMLVideoElement>()
const loading = ref(true)
const connected = ref(false)

const fps = ref(0)
const latency = ref(0)
const frameCount = ref(0)

let ws: WebSocket | null = null
let jmuxerInstance: JMuxer | null = null
let pingTimer: ReturnType<typeof setInterval> | null = null
let fpsTimer: ReturnType<typeof setInterval> | null = null
let fpsCounter = 0
let intentionallyClosed = false
let reconnectTimer: ReturnType<typeof setTimeout> | null = null
let reconnectAttempts = 0
const MAX_RECONNECT_ATTEMPTS = 3

// 组件挂载/卸载生命周期
onMounted(() => {
  isComponentUnmounted = false
})

onUnmounted(() => {
  isComponentUnmounted = true
  clearReconnectTimer()
  stopPing()
  if (ws) {
    ws.close(1000, 'Component unmounted')
    ws = null
  }
  if (jmuxerInstance) {
    jmuxerInstance.destroy()
    jmuxerInstance = null
  }
})

interface InputState {
  isDown: boolean
  startX: number
  startY: number
  startTime: number
  lastX: number
  lastY: number
}

const inputState: InputState = {
  isDown: false,
  startX: 0,
  startY: 0,
  startTime: 0,
  lastX: 0,
  lastY: 0,
}

const SWIPE_THRESHOLD = 10
const SWIPE_MIN_DURATION = 50
const SWIPE_MAX_DURATION = 1000

const statusClass = computed(() => {
  if (loading.value) return 'connecting'
  if (!connected.value) return 'disconnected'
  return 'websocket'
})

const statusText = computed(() => {
  if (loading.value) return '连接中'
  if (!connected.value) return '断开'
  return 'WS'
})

function initJmuxer() {
  if (jmuxerInstance) {
    jmuxerInstance.destroy()
    jmuxerInstance = null
  }

  if (!videoRef.value) return

  // 完全重置 video 元素状态
  const video = videoRef.value
  video.pause()
  video.srcObject = null
  video.removeAttribute('src')
  video.load()

  // 强制重新创建 video 元素以清理内部 MSE 状态
  const parent = video.parentNode
  if (parent) {
    const newVideo = document.createElement('video')
    newVideo.className = video.className
    newVideo.autoplay = true
    newVideo.playsInline = true
    newVideo.muted = true
    newVideo.style.width = '100%'
    newVideo.style.height = '100%'
    parent.replaceChild(newVideo, video)
    videoRef.value = newVideo
  }

  jmuxerInstance = new JMuxer({
    node: videoRef.value,
    mode: 'video',
    flushingTime: 0,
    clearBuffer: true,
    fps: 30,
    debug: false,
    onError: (e: any) => {
      console.error('[PreviewPlayer] jmuxer error:', e)
    },
  })
}

function connect() {
  if (ws && ws.readyState === WebSocket.OPEN) return
  if (ws && ws.readyState === WebSocket.CONNECTING) return

  loading.value = true
  connected.value = false
  intentionallyClosed = false

  initJmuxer()

  const url = `${props.session.user_ws_url}?session_key=${props.session.user_token}`
  console.log('[PreviewPlayer] Connecting to:', url.split('?')[0])

  try {
    ws = new WebSocket(url)
    ws.binaryType = 'arraybuffer'

    ws.onopen = () => {
      console.log('[PreviewPlayer] WebSocket connected for device:', props.deviceId)
      loading.value = false
      connected.value = true
      reconnectAttempts = 0

      startPing()

      emit('connect', props.deviceId, 'websocket')
    }

    ws.onmessage = (event) => {
      if (event.data instanceof ArrayBuffer) {
        handleBinaryFrame(event.data)
      } else {
        handleTextMessage(event.data)
      }
    }

    ws.onerror = (error) => {
      console.error('[PreviewPlayer] WebSocket error:', error)
      loading.value = false
      emit('error', props.deviceId, new Error('WebSocket connection error'))
    }

    ws.onclose = (event) => {
      console.log('[PreviewPlayer] WebSocket closed:', event.code, event.reason)
      stopPing()
      connected.value = false

      if (!intentionallyClosed) {
        emit('disconnect', props.deviceId)
        attemptReconnect()
      }
    }
  } catch (error) {
    loading.value = false
    emit('error', props.deviceId, error as Error)
  }
}

function handleBinaryFrame(data: ArrayBuffer) {
  try {
    const view = new DataView(data)
    if (data.byteLength < 4) return

    const headerLen = view.getUint32(0, false)
    if (data.byteLength < 4 + headerLen) return

    const headerBytes = new Uint8Array(data, 4, headerLen)
    const header = JSON.parse(new TextDecoder().decode(headerBytes))

    const frameData = new Uint8Array(data, 4 + headerLen)

    if (jmuxerInstance) {
      try {
        jmuxerInstance.feed({ video: frameData })
      } catch (e) {
        if (frameCount.value < 10) {
          console.error('[PreviewPlayer] jmuxer feed error:', e)
        }
      }
    }

    fpsCounter++
    frameCount.value++
    if (header.timestamp) {
      latency.value = Math.round(Date.now() - header.timestamp)
    }
  } catch (error) {
    if (frameCount.value < 5) {
      console.error('[PreviewPlayer] Failed to parse binary frame:', error)
    }
  }
}

function handleTextMessage(data: string) {
  try {
    const msg = JSON.parse(data)
    if (msg.type === 'pong') {
      return
    }
  } catch {
    // ignore
  }
}

function startPing() {
  stopPing()
  pingTimer = setInterval(() => {
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify({ type: 'ping', timestamp: Date.now() }))
    }
  }, 10000)
}

function stopPing() {
  if (pingTimer) {
    clearInterval(pingTimer)
    pingTimer = null
  }
}

function attemptReconnect() {
  if (intentionallyClosed || isComponentUnmounted) return
  if (reconnectAttempts >= MAX_RECONNECT_ATTEMPTS) {
    console.error('[PreviewPlayer] Max reconnect attempts reached')
    return
  }

  reconnectAttempts++
  const delay = Math.min(1000 * Math.pow(2, reconnectAttempts - 1), 10000)

  console.log(`[PreviewPlayer] Reconnecting in ${delay}ms (attempt ${reconnectAttempts}/${MAX_RECONNECT_ATTEMPTS})`)

  clearReconnectTimer()
  reconnectTimer = setTimeout(() => {
    if (isComponentUnmounted) {
      console.log('[PreviewPlayer] Component unmounted, skip reconnect')
      return
    }
    connect()
  }, delay)
}

function clearReconnectTimer() {
  if (reconnectTimer) {
    clearTimeout(reconnectTimer)
    reconnectTimer = null
  }
}

function disconnect() {
  intentionallyClosed = true
  clearReconnectTimer()
  stopPing()

  if (ws) {
    try {
      ws.send(JSON.stringify({ type: 'disconnect' }))
    } catch {
      // ignore
    }
    ws.close(1000, 'User disconnect')
    ws = null
  }

  if (jmuxerInstance) {
    jmuxerInstance.destroy()
    jmuxerInstance = null
  }

  connected.value = false
}

function sendInputMessage(type: string, data: Record<string, any>) {
  if (!ws || ws.readyState !== WebSocket.OPEN) return
  try {
    ws.send(JSON.stringify({
      type,
      ...data,
      timestamp: Date.now(),
    }))
  } catch {
    // ignore
  }
}

/**
 * 计算视频元素在 object-fit: contain 模式下的实际内容区域
 * 考虑 aspect ratio 差异导致的黑边
 */
function getVideoContentRect(videoEl: HTMLVideoElement) {
  const rect = videoEl.getBoundingClientRect()
  const elWidth = rect.width
  const elHeight = rect.height

  // 获取视频实际分辨率
  const videoWidth = videoEl.videoWidth || props.deviceWidth
  const videoHeight = videoEl.videoHeight || props.deviceHeight

  if (videoWidth <= 0 || videoHeight <= 0 || elWidth <= 0 || elHeight <= 0) {
    return { left: 0, top: 0, width: elWidth, height: elHeight }
  }

  const elRatio = elWidth / elHeight
  const videoRatio = videoWidth / videoHeight

  let contentWidth: number, contentHeight: number
  if (videoRatio > elRatio) {
    // 视频更宽，左右填满，上下有黑边
    contentWidth = elWidth
    contentHeight = elWidth / videoRatio
  } else {
    // 视频更高，上下填满，左右有黑边
    contentHeight = elHeight
    contentWidth = elHeight * videoRatio
  }

  return {
    left: (elWidth - contentWidth) / 2,
    top: (elHeight - contentHeight) / 2,
    width: contentWidth,
    height: contentHeight,
  }
}

function screenToDeviceCoords(screenX: number, screenY: number) {
  const videoEl = videoRef.value
  if (!containerRef.value) return { x: 0, y: 0 }

  const containerRect = containerRef.value.getBoundingClientRect()
  if (containerRect.width <= 0 || containerRect.height <= 0) return { x: 0, y: 0 }

  if (!videoEl) {
    const relX = screenX - containerRect.left
    const relY = screenY - containerRect.top
    return {
      x: Math.round((relX / containerRect.width) * 10000),
      y: Math.round((relY / containerRect.height) * 10000),
    }
  }

  const contentRect = getVideoContentRect(videoEl)
  if (contentRect.width <= 0 || contentRect.height <= 0) {
    const relX = screenX - containerRect.left
    const relY = screenY - containerRect.top
    return {
      x: Math.round((relX / containerRect.width) * 10000),
      y: Math.round((relY / containerRect.height) * 10000),
    }
  }

  const relX = screenX - containerRect.left - contentRect.left
  const relY = screenY - containerRect.top - contentRect.top

  const clampedX = Math.max(0, Math.min(contentRect.width, relX))
  const clampedY = Math.max(0, Math.min(contentRect.height, relY))
  return {
    x: Math.round((clampedX / contentRect.width) * 10000),
    y: Math.round((clampedY / contentRect.height) * 10000),
  }
}

function onMouseDown(e: MouseEvent) {
  if (!connected.value) return

  const coords = screenToDeviceCoords(e.clientX, e.clientY)
  inputState.isDown = true
  inputState.startX = coords.x
  inputState.startY = coords.y
  inputState.startTime = Date.now()
  inputState.lastX = coords.x
  inputState.lastY = coords.y

  emit('touch', props.deviceId, { action: 'down', x: coords.x, y: coords.y })
  sendInputMessage('touch', {
    action: 'down',
    x: coords.x,
    y: coords.y,
  })
}

function onMouseMove(e: MouseEvent) {
  if (!inputState.isDown || !connected.value) return

  const coords = screenToDeviceCoords(e.clientX, e.clientY)
  inputState.lastX = coords.x
  inputState.lastY = coords.y

  emit('touch', props.deviceId, { action: 'move', x: coords.x, y: coords.y })
  sendInputMessage('touch', {
    action: 'move',
    x: coords.x,
    y: coords.y,
  })
}

function onMouseUp(e: MouseEvent) {
  if (!inputState.isDown || !connected.value) return

  const coords = screenToDeviceCoords(e.clientX, e.clientY)
  const duration = Date.now() - inputState.startTime
  const deltaX = coords.x - inputState.startX
  const deltaY = coords.y - inputState.startY
  const distance = Math.sqrt(deltaX * deltaX + deltaY * deltaY)

  emit('touch', props.deviceId, { action: 'up', x: coords.x, y: coords.y })
  sendInputMessage('touch', {
    action: 'up',
    x: coords.x,
    y: coords.y,
  })

  if (distance >= SWIPE_THRESHOLD && duration >= SWIPE_MIN_DURATION && duration <= SWIPE_MAX_DURATION) {
    emit('swipe', props.deviceId, {
      x1: inputState.startX,
      y1: inputState.startY,
      x2: coords.x,
      y2: coords.y,
      duration,
    })
    sendInputMessage('scroll', {
      start_x: inputState.startX,
      start_y: inputState.startY,
      end_x: coords.x,
      end_y: coords.y,
      duration,
    })
  }

  inputState.isDown = false
}

function onTouchStart(e: TouchEvent) {
  if (!connected.value || e.touches.length === 0) return

  const touch = e.touches[0]
  const coords = screenToDeviceCoords(touch.clientX, touch.clientY)

  inputState.isDown = true
  inputState.startX = coords.x
  inputState.startY = coords.y
  inputState.startTime = Date.now()
  inputState.lastX = coords.x
  inputState.lastY = coords.y

  emit('touch', props.deviceId, { action: 'down', x: coords.x, y: coords.y })
  sendInputMessage('touch', {
    action: 'down',
    x: coords.x,
    y: coords.y,
  })
}

function onTouchMove(e: TouchEvent) {
  if (!inputState.isDown || !connected.value || e.touches.length === 0) return

  const touch = e.touches[0]
  const coords = screenToDeviceCoords(touch.clientX, touch.clientY)

  inputState.lastX = coords.x
  inputState.lastY = coords.y

  emit('touch', props.deviceId, { action: 'move', x: coords.x, y: coords.y })
  sendInputMessage('touch', {
    action: 'move',
    x: coords.x,
    y: coords.y,
  })
}

function onTouchEnd(e: TouchEvent) {
  if (!inputState.isDown || !connected.value) return

  const duration = Date.now() - inputState.startTime
  const deltaX = inputState.lastX - inputState.startX
  const deltaY = inputState.lastY - inputState.startY
  const distance = Math.sqrt(deltaX * deltaX + deltaY * deltaY)

  emit('touch', props.deviceId, { action: 'up', x: inputState.lastX, y: inputState.lastY })
  sendInputMessage('touch', {
    action: 'up',
    x: inputState.lastX,
    y: inputState.lastY,
  })

  if (distance >= SWIPE_THRESHOLD && duration >= SWIPE_MIN_DURATION && duration <= SWIPE_MAX_DURATION) {
    emit('swipe', props.deviceId, {
      x1: inputState.startX,
      y1: inputState.startY,
      x2: inputState.lastX,
      y2: inputState.lastY,
      duration,
    })
    sendInputMessage('scroll', {
      start_x: inputState.startX,
      start_y: inputState.startY,
      end_x: inputState.lastX,
      end_y: inputState.lastY,
      duration,
    })
  }

  inputState.isDown = false
}

function onKeyDown(e: KeyboardEvent) {
  if (!connected.value) return

  if (['Backspace', 'Enter', 'Tab', 'Escape'].includes(e.key)) {
    e.preventDefault()
  }

  emit('key', props.deviceId, { keyCode: e.keyCode, key: e.key, action: 'down' })
  sendInputMessage('key', {
    keycode: e.keyCode,
    action: 'down',
  })
}

function onKeyUp(e: KeyboardEvent) {
  if (!connected.value) return

  emit('key', props.deviceId, { keyCode: e.keyCode, key: e.key, action: 'up' })
  sendInputMessage('key', {
    keycode: e.keyCode,
    action: 'up',
  })
}


onMounted(() => {
  if (canvasRef.value) {
    canvasRef.value.width = props.width
    canvasRef.value.height = props.height
  }

  if (props.autoConnect) {
    connect()
  }

  fpsTimer = setInterval(() => {
    fps.value = fpsCounter
    fpsCounter = 0
  }, 1000)
})

onUnmounted(() => {
  disconnect()
  if (fpsTimer) {
    clearInterval(fpsTimer)
    fpsTimer = null
  }
})

watch(() => props.session, (newSession, oldSession) => {
  if (newSession && newSession.user_token !== oldSession?.user_token) {
    disconnect()
    connect()
  }
})

defineExpose({
  connect,
  disconnect,
  getActiveProtocol: () => 'websocket' as const,
  isConnected: () => connected.value,
  sendTouchEvent: (event: any) => {
    if (connected.value) {
      sendInputMessage('touch', event)
    }
  },
  sendSwipeEvent: (event: any) => {
    if (connected.value) {
      sendInputMessage('scroll', { ...event, duration: event.duration || 300 })
    }
  },
  sendKeyEvent: (event: any) => {
    if (connected.value) {
      sendInputMessage('key', event)
    }
  },
})
</script>

<style scoped>
.preview-player {
  position: relative;
  width: 100%;
  height: 100%;
  background: #000;
  border-radius: 4px;
  overflow: hidden;
  cursor: pointer;
  transition: transform 0.2s ease;
}

.preview-player:hover {
  transform: scale(1.02);
}

.preview-video {
  width: 100%;
  height: 100%;
  object-fit: contain;
}

.preview-canvas {
  width: 100%;
  height: 100%;
  object-fit: contain;
}

.loading-overlay,
.disconnect-overlay {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  background: rgba(0, 0, 0, 0.7);
  color: #fff;
  gap: 8px;
}

.disconnect-overlay {
  background: rgba(0, 0, 0, 0.9);
}

.status-indicator {
  position: absolute;
  top: 4px;
  right: 4px;
  padding: 2px 6px;
  border-radius: 4px;
  font-size: 10px;
  font-weight: 500;
  text-transform: uppercase;
}

.status-indicator.connecting {
  background: rgba(64, 158, 255, 0.8);
  color: #fff;
}

.status-indicator.websocket {
  background: rgba(230, 162, 60, 0.8);
  color: #fff;
}

.status-indicator.disconnected {
  background: rgba(245, 108, 108, 0.8);
  color: #fff;
}

.stats-mini {
  position: absolute;
  bottom: 4px;
  left: 4px;
  display: flex;
  gap: 8px;
  font-size: 10px;
  color: rgba(255, 255, 255, 0.7);
  font-family: monospace;
}
</style>
