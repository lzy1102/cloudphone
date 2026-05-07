import { ref, onUnmounted } from 'vue'
import Cookie from 'js-cookie'
import { appConfig } from '@/config'
import { useDeviceStore } from '@/stores/device'
import type { DeviceStatus } from '@/api'

interface NotifyMessage {
  type: string
  data: Record<string, any>
}

let ws: WebSocket | null = null
let reconnectTimer: ReturnType<typeof setTimeout> | null = null
let reconnectAttempts = 0
const maxReconnectAttempts = 10
const baseReconnectInterval = 3000
let isIntentionallyClosed = false
const connected = ref(false)

function getToken(): string | null {
  return Cookie.get(appConfig.cookie.tokenName) || null
}

function getWsUrl(): string {
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  const host = window.location.host
  return `${protocol}//${host}/ws/notify`
}

function connect() {
  if (ws?.readyState === WebSocket.OPEN || ws?.readyState === WebSocket.CONNECTING) {
    return
  }

  const token = getToken()
  if (!token) {
    return
  }

  isIntentionallyClosed = false

  try {
    const url = `${getWsUrl()}?token=${token}`
    ws = new WebSocket(url)

    ws.onopen = () => {
      reconnectAttempts = 0
      connected.value = true
      console.log('[NotifyWS] Connected')
    }

    ws.onmessage = (event) => {
      try {
        const msg: NotifyMessage = JSON.parse(event.data)
        handleMessage(msg)
      } catch (e) {
        console.error('[NotifyWS] Failed to parse message:', e)
      }
    }

    ws.onclose = () => {
      connected.value = false
      if (!isIntentionallyClosed) {
        attemptReconnect()
      }
    }

    ws.onerror = () => {
      connected.value = false
    }
  } catch (e) {
    console.error('[NotifyWS] Connection error:', e)
  }
}

function handleMessage(msg: NotifyMessage) {
  if (msg.type === 'device_status') {
    const deviceStore = useDeviceStore()
    const { device_id, status } = msg.data
    if (device_id && status) {
      deviceStore.updateDeviceStatus(device_id, status as DeviceStatus)
    }
  }
}

function attemptReconnect() {
  if (reconnectAttempts >= maxReconnectAttempts) {
    return
  }

  reconnectAttempts++
  const delay = Math.min(baseReconnectInterval * Math.pow(2, reconnectAttempts - 1), 30000)

  if (reconnectTimer) {
    clearTimeout(reconnectTimer)
  }

  reconnectTimer = setTimeout(() => {
    connect()
  }, delay)
}

function disconnect() {
  isIntentionallyClosed = true
  if (reconnectTimer) {
    clearTimeout(reconnectTimer)
    reconnectTimer = null
  }
  if (ws) {
    ws.close(1000, 'User disconnect')
    ws = null
  }
  connected.value = false
}

export function useNotifyWebSocket() {
  function start() {
    const token = getToken()
    if (!token) {
      return
    }
    connect()
  }

  function stop() {
    disconnect()
  }

  onUnmounted(() => {
  })

  return {
    connected,
    start,
    stop,
  }
}
