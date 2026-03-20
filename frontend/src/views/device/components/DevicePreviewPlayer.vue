<template>
  <div class="preview-player" ref="containerRef">
    <!-- WebRTC 视频元素 -->
    <video
      ref="videoRef"
      class="preview-video"
      v-show="activeProtocol === 'webrtc'"
      autoplay
      playsinline
      muted
    />

    <!-- WebSocket 视频画布 -->
    <canvas
      v-show="activeProtocol === 'websocket'"
      ref="canvasRef"
      class="preview-canvas"
      :style="canvasStyle"
    />

    <!-- 加载状态 -->
    <div v-if="loading" class="loading-overlay">
      <el-icon class="is-loading" :size="32">
        <Loading />
      </el-icon>
    </div>

    <!-- 断开连接提示 -->
    <div v-if="!loading && !connected" class="disconnect-overlay">
      <el-icon :size="32" color="#f56c6c">
        <VideoPause />
      </el-icon>
    </div>

    <!-- 连接状态指示器 -->
    <div class="status-indicator" :class="statusClass">
      {{ statusText }}
    </div>

    <!-- 统计信息 -->
    <div v-if="showStats && connected" class="stats-mini">
      <span>{{ fps }} FPS</span>
      <span>{{ latency }}ms</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { Loading, VideoPause } from '@element-plus/icons-vue'
import {
  UnifiedDeviceClient,
  createUnifiedDeviceClient,
  ConnectionState,
} from '@/utils/deviceConnection'
import { FrameDecoder, SmartFrameBuffer, type FrameDecoderConfig } from '@/utils/frameDecoder'
import { VideoFrame } from '@/utils/websocket'
import { StreamSession } from '@/api/device'

// Props
interface Props {
  deviceId: string
  deviceName?: string
  session: StreamSession
  width?: number
  height?: number
  showStats?: boolean
  autoConnect?: boolean
  protocol?: 'auto' | 'webrtc' | 'websocket'
  webrtcTimeout?: number
}

const props = withDefaults(defineProps<Props>(), {
  width: 240,
  height: 426,
  showStats: false,
  autoConnect: true,
  protocol: 'auto',
  webrtcTimeout: 5000,
})

// Emits
const emit = defineEmits<{
  (e: 'connect', deviceId: string, protocol: 'webrtc' | 'websocket'): void
  (e: 'disconnect', deviceId: string): void
  (e: 'error', deviceId: string, error: Error): void
  (e: 'click', deviceId: string): void
}>()

// Refs
const containerRef = ref<HTMLDivElement>()
const canvasRef = ref<HTMLCanvasElement>()
const videoRef = ref<HTMLVideoElement>()
const loading = ref(true)
const connected = ref(false)
const activeProtocol = ref<'webrtc' | 'websocket' | null>(null)
const connectionState = ref<ConnectionState>('disconnected')

// Stats
const fps = ref(0)
const latency = ref(0)
const frameCount = ref(0)
const droppedFrames = ref(0)

// Client and decoder
let client: UnifiedDeviceClient | null = null
let frameDecoder: FrameDecoder | null = null
let frameBuffer: SmartFrameBuffer | null = null

// FPS counter
let fpsCounter = 0
let fpsTimer: ReturnType<typeof setInterval> | null = null

// Decoder config
const decoderConfig: FrameDecoderConfig = {
  targetLatency: 30,
  maxLatency: 50,
  enableDropping: true,
  monitorStats: false,
}

// Canvas style
const canvasStyle = computed(() => ({
  width: `${props.width}px`,
  height: `${props.height}px`,
  aspectRatio: `${props.width} / ${props.height}`,
}))

// Status class
const statusClass = computed(() => {
  if (loading.value) return 'connecting'
  if (!connected.value) return 'disconnected'
  if (activeProtocol.value === 'webrtc') return 'webrtc'
  return 'websocket'
})

// Status text
const statusText = computed(() => {
  if (loading.value) return '连接中'
  if (!connected.value) return '断开'
  if (activeProtocol.value === 'webrtc') return 'P2P'
  return 'WS'
})

// Initialize canvas
onMounted(() => {
  if (canvasRef.value) {
    canvasRef.value.width = props.width
    canvasRef.value.height = props.height
  }

  if (props.autoConnect) {
    connect()
  }

  // FPS timer
  fpsTimer = setInterval(() => {
    fps.value = fpsCounter
    fpsCounter = 0

    if (frameDecoder) {
      const stats = frameDecoder.getStats()
      droppedFrames.value = stats.totalDropped
      if (stats.latency) {
        latency.value = Math.round(stats.latency.p95)
      }
    }
  }, 1000)
})

// Cleanup on unmount
onUnmounted(() => {
  disconnect()
  if (fpsTimer) {
    clearInterval(fpsTimer)
  }
})

// Connect to device
async function connect() {
  loading.value = true
  connected.value = false
  connectionState.value = 'connecting'

  try {
    client = createUnifiedDeviceClient({
      deviceId: props.deviceId,
      token: props.session.user_token,
      websocketUrl: `${props.session.user_ws_url}?session_key=${props.session.user_token}`,
      protocol: props.protocol,
      webrtcTimeout: props.webrtcTimeout,
      preferWebRTC: props.protocol === 'auto' || props.protocol === 'webrtc',
      onConnect: (protocol) => {
        loading.value = false
        connected.value = true
        activeProtocol.value = protocol
        connectionState.value = 'connected'

        // Initialize decoder for WebSocket mode
        if (protocol === 'websocket' && canvasRef.value) {
          frameDecoder = new FrameDecoder(canvasRef.value, decoderConfig)
          frameBuffer = new SmartFrameBuffer(
            decoderConfig.targetLatency,
            decoderConfig.maxLatency,
            2
          )
        }

        emit('connect', props.deviceId, protocol)
      },
      onDisconnect: () => {
        connected.value = false
        activeProtocol.value = null
        connectionState.value = 'disconnected'
        emit('disconnect', props.deviceId)
      },
      onError: (error) => {
        loading.value = false
        emit('error', props.deviceId, error)
      },
      onFrame: (frame: VideoFrame) => {
        if (activeProtocol.value !== 'websocket') return

        if (frameDecoder) {
          frameDecoder.decode(frame)
        }

        fpsCounter++
        frameCount.value++
        latency.value = Math.round(Date.now() - frame.timestamp)
      },
      onTrack: (track, stream) => {
        if (track.kind === 'video' && videoRef.value) {
          videoRef.value.srcObject = stream
        }
      },
      onStats: (stats) => {
        if (stats.latency !== undefined) {
          latency.value = Math.round(stats.latency)
        }
        if (stats.fps !== undefined) {
          fps.value = Math.round(stats.fps)
        }
      },
      onStateChange: (state) => {
        connectionState.value = state
      },
    })

    await client.connect()
  } catch (error) {
    loading.value = false
    emit('error', props.deviceId, error as Error)
  }
}

// Disconnect
function disconnect() {
  if (client) {
    client.disconnect()
    client = null
  }
  connected.value = false
  activeProtocol.value = null
  connectionState.value = 'disconnected'

  if (frameDecoder) {
    frameDecoder.destroy()
    frameDecoder = null
  }
  if (frameBuffer) {
    frameBuffer.clear()
    frameBuffer = null
  }
}

// Reconnect
function reconnect() {
  disconnect()
  setTimeout(() => {
    connect()
  }, 500)
}

// Handle click
function handleClick() {
  emit('click', props.deviceId)
}

// Expose methods
defineExpose({
  connect,
  disconnect,
  reconnect,
  getActiveProtocol: () => activeProtocol.value,
  isConnected: () => connected.value,
  sendTouchEvent: (event: any) => {
    if (client && connected.value) {
      client.sendTouchEvent(event)
    }
  },
  sendKeyEvent: (event: any) => {
    if (client && connected.value) {
      client.sendKeyEvent(event)
    }
  },
})
</script>

<style scoped>
.preview-player {
  position: relative;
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

.status-indicator.webrtc {
  background: rgba(103, 194, 58, 0.8);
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
