<template>
  <div
    class="preview-player"
    :style="previewStyle"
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
    <div class="canvas-wrapper">
      <canvas
        ref="canvasRef"
        class="preview-canvas"
        :class="{ 'video-fade-in': firstFrameRendered }"
        data-object-fit="contain"
        v-show="connected"
      />
    </div>

    <transition name="preview-loading-fade">
    <div v-if="loading || !firstFrameRendered" class="loading-overlay">
      <div class="mini-phone">
        <div class="mini-phone-frame">
          <div class="mini-phone-screen">
            <div class="mini-screen-glow"></div>
          </div>
        </div>
      </div>
    </div>
    </transition>

    <div v-if="!loading && !connected && !firstFrameRendered" class="disconnect-overlay">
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
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'
import { VideoPause } from '@element-plus/icons-vue'
import { VideoStreamPlayer } from '@/modules/video-stream'
import type { StreamSession, StreamStats } from '@/modules/video-stream'
import { screenToDeviceWithObjectFit } from '@/utils/coords'
import { codeToAndroid } from '@/utils/keyCodeMap'
import { deviceApi } from '@/api/device'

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
  (e: 'text', deviceId: string, event: any): void
}>()

const containerRef = ref<HTMLDivElement>()
const canvasRef = ref<HTMLCanvasElement>()
const loading = ref(true)
const connected = ref(false)
const firstFrameRendered = ref(false)

const fps = ref(0)
const latency = ref(0)
const playerVideoWidth = ref(0)
const playerVideoHeight = ref(0)

const previewStyle = computed(() => {
  if (playerVideoWidth.value > 0 && playerVideoHeight.value > 0) {
    return { aspectRatio: `${playerVideoWidth.value} / ${playerVideoHeight.value}` }
  }
  return {}
})

let player: VideoStreamPlayer | null = null
let isUnmounted = false
let currentSessionId: string = ''
let lockRefreshTimer: ReturnType<typeof setInterval> | null = null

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

function connect() {
  if (player) return
  if (!canvasRef.value) return

  loading.value = true
  connected.value = false
  firstFrameRendered.value = false
  currentSessionId = props.session.session_id

  player = new VideoStreamPlayer(props.deviceId, canvasRef.value, 'websocket', true)

  player.on('connect', (protocol) => {
    loading.value = false
    connected.value = true
    emit('connect', props.deviceId, protocol)

    // 启动 session 刷新定时器（每 10 秒）
    if (currentSessionId) {
      lockRefreshTimer = setInterval(() => {
        if (currentSessionId && props.deviceId) {
          deviceApi.refreshSession(props.deviceId, currentSessionId).catch((err: any) => {
            const msg = err?.response?.data?.message || err?.message || ''
            if (msg.includes('session expired') || msg.includes('reconnect')) {
              disconnect()
              connect()
            }
          })
        }
      }, 10000)
    }
  })

  player.on('disconnect', () => {
    connected.value = false
    emit('disconnect', props.deviceId)

    if (!isUnmounted) {
      attemptReconnect()
    }
  })

  player.on('error', (error) => {
    loading.value = false
    emit('error', props.deviceId, error)
  })

  player.on('firstFrame', () => {
    firstFrameRendered.value = true
  })

  player.on('stats', (stats: StreamStats) => {
    fps.value = stats.fps
    latency.value = Math.round(stats.latency)
    if (stats.videoWidth && stats.videoHeight) {
      playerVideoWidth.value = stats.videoWidth
      playerVideoHeight.value = stats.videoHeight
    }
  })

  player.connect({
    session_id: props.session.session_id,
    user_ws_url: props.session.user_ws_url,
    user_token: props.session.user_token,
  }).catch((error) => {
    loading.value = false
    emit('error', props.deviceId, error)
  })
}

let reconnectAttempts = 0
const MAX_RECONNECT_ATTEMPTS = 3
let reconnectTimer: ReturnType<typeof setTimeout> | null = null

function attemptReconnect() {
  if (isUnmounted) return
  if (reconnectAttempts >= MAX_RECONNECT_ATTEMPTS) return

  reconnectAttempts++
  const delay = Math.min(1000 * Math.pow(2, reconnectAttempts - 1), 10000)

  clearReconnectTimer()
  reconnectTimer = setTimeout(() => {
    if (isUnmounted) return
    disconnect()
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
  clearReconnectTimer()
  if (lockRefreshTimer) {
    clearInterval(lockRefreshTimer)
    lockRefreshTimer = null
  }
  if (player) {
    player.disconnect()
    player = null
  }
  connected.value = false
  firstFrameRendered.value = false
  currentSessionId = ''
}

function getCoords(screenX: number, screenY: number): { x: number; y: number } {
  const targetEl = canvasRef.value
  if (!targetEl) return { x: 0, y: 0 }
  const videoW = player?.videoWidth || props.deviceWidth
  const videoH = player?.videoHeight || props.deviceHeight
  return screenToDeviceWithObjectFit(screenX, screenY, targetEl, videoW, videoH, 'contain')
}

function onMouseDown(e: MouseEvent) {
  if (!connected.value || !player) return

  const coords = getCoords(e.clientX, e.clientY)
  inputState.isDown = true
  inputState.startX = coords.x
  inputState.startY = coords.y
  inputState.startTime = Date.now()
  inputState.lastX = coords.x
  inputState.lastY = coords.y

  emit('touch', props.deviceId, { action: 'down', x: coords.x, y: coords.y })
  player.sendTouch({ action: 'down', x: coords.x, y: coords.y })
}

function onMouseMove(e: MouseEvent) {
  if (!inputState.isDown || !connected.value || !player) return

  const coords = getCoords(e.clientX, e.clientY)
  inputState.lastX = coords.x
  inputState.lastY = coords.y

  emit('touch', props.deviceId, { action: 'move', x: coords.x, y: coords.y })
  player.sendTouch({ action: 'move', x: coords.x, y: coords.y })
}

function onMouseUp(e: MouseEvent) {
  if (!inputState.isDown || !connected.value || !player) return

  const coords = getCoords(e.clientX, e.clientY)
  const duration = Date.now() - inputState.startTime
  const deltaX = coords.x - inputState.startX
  const deltaY = coords.y - inputState.startY
  const distance = Math.sqrt(deltaX * deltaX + deltaY * deltaY)

  emit('touch', props.deviceId, { action: 'up', x: coords.x, y: coords.y })
  player.sendTouch({ action: 'up', x: coords.x, y: coords.y })

  if (distance >= SWIPE_THRESHOLD && duration >= SWIPE_MIN_DURATION && duration <= SWIPE_MAX_DURATION) {
    emit('swipe', props.deviceId, {
      x1: inputState.startX, y1: inputState.startY,
      x2: coords.x, y2: coords.y, duration,
    })
    player.sendScroll({
      start_x: inputState.startX, start_y: inputState.startY,
      end_x: coords.x, end_y: coords.y, duration,
    })
  }

  inputState.isDown = false
}

function onTouchStart(e: TouchEvent) {
  if (!connected.value || !player || e.touches.length === 0) return

  const touch = e.touches[0]
  const coords = getCoords(touch.clientX, touch.clientY)

  inputState.isDown = true
  inputState.startX = coords.x
  inputState.startY = coords.y
  inputState.startTime = Date.now()
  inputState.lastX = coords.x
  inputState.lastY = coords.y

  emit('touch', props.deviceId, { action: 'down', x: coords.x, y: coords.y })
  player.sendTouch({ action: 'down', x: coords.x, y: coords.y })
}

function onTouchMove(e: TouchEvent) {
  if (!inputState.isDown || !connected.value || !player || e.touches.length === 0) return

  const touch = e.touches[0]
  const coords = getCoords(touch.clientX, touch.clientY)

  inputState.lastX = coords.x
  inputState.lastY = coords.y

  emit('touch', props.deviceId, { action: 'move', x: coords.x, y: coords.y })
  player.sendTouch({ action: 'move', x: coords.x, y: coords.y })
}

function onTouchEnd(e: TouchEvent) {
  if (!inputState.isDown || !connected.value || !player) return

  const duration = Date.now() - inputState.startTime
  const deltaX = inputState.lastX - inputState.startX
  const deltaY = inputState.lastY - inputState.startY
  const distance = Math.sqrt(deltaX * deltaX + deltaY * deltaY)

  emit('touch', props.deviceId, { action: 'up', x: inputState.lastX, y: inputState.lastY })
  player.sendTouch({ action: 'up', x: inputState.lastX, y: inputState.lastY })

  if (distance >= SWIPE_THRESHOLD && duration >= SWIPE_MIN_DURATION && duration <= SWIPE_MAX_DURATION) {
    emit('swipe', props.deviceId, {
      x1: inputState.startX, y1: inputState.startY,
      x2: inputState.lastX, y2: inputState.lastY, duration,
    })
    player.sendScroll({
      start_x: inputState.startX, start_y: inputState.startY,
      end_x: inputState.lastX, end_y: inputState.lastY, duration,
    })
  }

  inputState.isDown = false
}

function onKeyDown(e: KeyboardEvent) {
  if (!connected.value || !player) return

  // 可打印字符走文本通道（与主播放器一致），同步时按 text 转发
  if (e.key.length === 1 && !e.altKey && !e.ctrlKey && !e.metaKey) {
    e.preventDefault()
    if (!e.repeat) {
      emit('text', props.deviceId, { text: e.key })
      player.sendText({ text: e.key })
    }
    return
  }

  if (['Backspace', 'Enter', 'Tab', 'Escape'].includes(e.key)) {
    e.preventDefault()
  }

  const keycode = codeToAndroid(e.code)
  if (keycode === null) return
  emit('key', props.deviceId, { keycode, key: e.key, action: 'down' })
  player.sendKey({ keycode, action: 'down' })
}

function onKeyUp(e: KeyboardEvent) {
  if (!connected.value || !player) return
  if (e.key.length === 1) return

  const keycode = codeToAndroid(e.code)
  if (keycode === null) return
  emit('key', props.deviceId, { keycode, key: e.key, action: 'up' })
  player.sendKey({ keycode, action: 'up' })
}

onMounted(() => {
  if (props.autoConnect) {
    connect()
  }
})

onUnmounted(() => {
  isUnmounted = true
  disconnect()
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
    if (connected.value && player) player.sendTouch(event)
  },
  sendSwipeEvent: (event: any) => {
    if (connected.value && player) player.sendScroll({ ...event, duration: event.duration || 300 })
  },
  sendKeyEvent: (event: any) => {
    if (connected.value && player) player.sendKey(event)
  },
  sendTextEvent: (event: any) => {
    if (connected.value && player) player.sendText(event)
  },
})
</script>

<style scoped>
.preview-player {
  position: relative;
  width: 100%;
  aspect-ratio: 9 / 16;
  background: #f0f2f5;
  border-radius: 4px;
  overflow: hidden;
  cursor: pointer;
  transition: transform 0.2s ease;
}

.preview-player:hover {
  transform: scale(1.02);
}

.canvas-wrapper {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
}

.preview-canvas {
  width: 100%;
  height: 100%;
  opacity: 0;
  transition: opacity 0.4s ease;
}
.preview-canvas.video-fade-in {
  opacity: 1;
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
  gap: 8px;
  z-index: 5;
}
.preview-loading-fade-leave-active {
  transition: opacity 0.5s ease;
}
.preview-loading-fade-leave-to {
  opacity: 0;
}
.mini-phone {
  display: flex;
  justify-content: center;
  align-items: center;
}
.mini-phone-frame {
  position: relative;
  width: 36px;
  height: 60px;
  border: 1.5px solid rgba(64, 158, 255, 0.5);
  border-radius: 6px;
  background: rgba(0, 0, 0, 0.6);
  overflow: hidden;
}
.mini-phone-screen {
  position: absolute;
  top: 4px;
  left: 3px;
  right: 3px;
  bottom: 4px;
  border-radius: 3px;
  background: rgba(64, 158, 255, 0.05);
  overflow: hidden;
}
.mini-screen-glow {
  position: absolute;
  inset: 0;
  background: linear-gradient(135deg, rgba(64, 158, 255, 0.2), rgba(103, 194, 58, 0.12), rgba(64, 158, 255, 0.2));
  background-size: 200% 200%;
  animation: mini-glow 2s ease-in-out infinite;
  border-radius: 3px;
}
@keyframes mini-glow {
  0%, 100% { background-position: 0% 50%; }
  50% { background-position: 100% 50%; }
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
