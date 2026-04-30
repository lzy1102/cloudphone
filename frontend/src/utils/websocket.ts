/**
 * WebSocket 客户端 - 用于设备流传输
 */

import { appConfig } from '@/config'

export enum MessageType {
  CONNECT = 'connect',
  DISCONNECT = 'disconnect',
  PING = 'ping',
  PONG = 'pong',

  VIDEO_FRAME = 'video_frame',
  STREAM_START = 'stream_start',
  STREAM_STOP = 'stream_stop',
  REQUEST_KEY_FRAME = 'request_key_frame',

  TOUCH = 'touch',
  KEY = 'key',
  TEXT = 'text',
  SCROLL = 'scroll',
}

export interface TouchEvent {
  action: 'down' | 'up' | 'move' | 'tap' | 'double_tap' | 'long_press'
  x: number
  y: number
  pointer?: number
}

export interface KeyEvent {
  keycode: number
  action: 'down' | 'up' | 'press'
}

export interface TextEvent {
  text: string
}

export interface ScrollEvent {
  start_x: number
  start_y: number
  end_x: number
  end_y: number
  duration?: number
}

export interface VideoFrame {
  frame_type: 'keyframe' | 'delta'
  timestamp: number
  data: ArrayBuffer
  width?: number
  height?: number
  codec?: string
}

export type MessageHandler = (type: string, data: any) => void
export type FrameHandler = (frame: VideoFrame) => void
export type ErrorHandler = (error: Event) => void

export interface WebSocketClientOptions {
  url: string
  token: string
  deviceId: string
  onMessage?: MessageHandler
  onFrame?: FrameHandler
  onError?: ErrorHandler
  onConnect?: () => void
  onDisconnect?: () => void
  reconnectInterval?: number
  maxReconnectAttempts?: number
  enableExponentialBackoff?: boolean // 启用指数退避
  fastReconnect?: boolean // 快速重连（首次断线立即重连）
}

export class DeviceWebSocketClient {
  private ws: WebSocket | null = null
  private options: WebSocketClientOptions
  private reconnectAttempts = 0
  private isConnecting = false
  private isIntentionallyClosed = false
  private pingInterval: ReturnType<typeof setInterval> | null = null
  private visibilityHandler: (() => void) | null = null
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null
  private lastPingTime = 0
  private wasHidden = false
  private stats = {
    framesReceived: 0,
    bytesReceived: 0,
    latency: 0,
  }

  constructor(options: WebSocketClientOptions) {
    this.options = {
      reconnectInterval: appConfig.websocket.reconnectInterval,
      maxReconnectAttempts: appConfig.websocket.maxReconnectAttempts,
      enableExponentialBackoff: true,
      fastReconnect: true,
      ...options,
    }
    this.bindVisibilityChange()
  }

  /**
   * 连接到设备流
   */
  connect(): void {
    if (this.ws?.readyState === WebSocket.OPEN || this.isConnecting) {
      return
    }

    this.isConnecting = true
    this.isIntentionallyClosed = false

    // 如果 URL 已经包含 session_key 参数，直接使用；否则添加 token 参数
    let url = this.options.url
    if (url.includes('session_key=')) {
      // URL 已包含认证参数，直接使用
      console.log('[WebSocket] Using URL with session_key')
    } else if (url.includes('?')) {
      url = `${url}&token=${this.options.token}`
    } else {
      url = `${url}?token=${this.options.token}`
    }

    try {
      this.ws = new WebSocket(url)
      this.ws.binaryType = 'arraybuffer'

      this.ws.onopen = () => {
        this.isConnecting = false
        this.resetReconnectAttempts()
        console.log('[WS] Connected to device:', this.options.deviceId, 'binaryType:', this.ws!.binaryType)

        // 发送连接消息
        this.send(MessageType.CONNECT, {
          device_id: this.options.deviceId,
        })

        // 启动心跳
        this.startPing()

        this.options.onConnect?.()
      }

      this.ws.onmessage = (event) => {
        // 所有消息都打印，确认是否有二进制帧
        if (this.stats.framesReceived < 10 || this.stats.framesReceived % 500 === 0) {
          const type = event.data instanceof ArrayBuffer ? `Binary(${event.data.byteLength}B)` : `Text(${typeof event.data})`
          console.log(`[WS] onMessage #${this.stats.framesReceived}: ${type}`)
        }

        if (event.data instanceof ArrayBuffer) {
          this.handleBinaryMessage(event.data)
        } else {
          this.handleTextMessage(event.data)
        }
      }

      this.ws.onerror = (error) => {
        console.error('[WebSocket] Error:', error)
        this.isConnecting = false
        this.options.onError?.(error)
      }

      this.ws.onclose = (event) => {
        this.isConnecting = false
        this.stopPing()

        console.log('[WebSocket] Disconnected:', event.code, event.reason)

        if (!this.isIntentionallyClosed) {
          this.options.onDisconnect?.()
          this.attemptReconnect()
        }
      }

    } catch (error) {
      console.error('[WebSocket] Connection error:', error)
      this.isConnecting = false
    }
  }

  /**
   * 断开连接
   */
  disconnect(): void {
    this.isIntentionallyClosed = true
    this.stopPing()
    this.unbindVisibilityChange()
    this.clearReconnectTimer()

    if (this.ws) {
      this.send(MessageType.DISCONNECT, {})
      this.ws.close(1000, 'User disconnect')
      this.ws = null
    }
  }

  /**
   * 清除重连定时器
   */
  private clearReconnectTimer(): void {
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer)
      this.reconnectTimer = null
    }
  }

  /**
   * 发送消息
   */
  send(type: string, data: Record<string, any>): void {
    if (this.ws?.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify({
        type,
        ...data,
        timestamp: Date.now(),
      }))
    }
  }

  /**
   * 发送触摸事件
   */
  sendTouchEvent(event: TouchEvent): void {
    this.send(MessageType.TOUCH, event)
  }

  /**
   * 发送按键事件
   */
  sendKeyEvent(event: KeyEvent): void {
    this.send(MessageType.KEY, event)
  }

  /**
   * 发送文本输入
   */
  sendText(event: TextEvent): void {
    this.send(MessageType.TEXT, event)
  }

  /**
   * 发送滚动事件
   */
  sendScrollEvent(event: ScrollEvent): void {
    this.send(MessageType.SCROLL, {
      ...event,
      duration: event.duration || 300,
    })
  }

  requestKeyFrame(): void {
    if (this.ws?.readyState === WebSocket.OPEN) {
      this.send(MessageType.REQUEST_KEY_FRAME, {})
    }
  }

  /**
   * 获取连接状态
   */
  isConnected(): boolean {
    return this.ws?.readyState === WebSocket.OPEN
  }

  /**
   * 获取统计信息
   */
  getStats() {
    return { ...this.stats }
  }

  /**
   * 处理文本消息
   */
  private handleTextMessage(data: string): void {
    try {
      const message = JSON.parse(data)
      this.options.onMessage?.(message.type, message)
    } catch (error) {
      console.error('[WebSocket] Failed to parse message:', error)
    }
  }

  /**
   * 处理二进制消息（视频帧）
   */
  private handleBinaryMessage(data: ArrayBuffer): void {
    try {
      // 解析帧头
      const view = new DataView(data)
      const headerLen = view.getUint32(0, false) // big-endian

      // 前 5 帧打印原始二进制 hex
      if (this.stats.framesReceived < 5) {
        const rawHex = Array.from(new Uint8Array(data, 0, Math.min(data.byteLength, 80)))
          .map(b => b.toString(16).padStart(2, '0')).join(' ')
        console.log(`[WS] RAW binary #${this.stats.framesReceived}: totalLen=${data.byteLength} headerLen=${headerLen} hex=${rawHex}`)
      }

      const headerBytes = new Uint8Array(data, 4, headerLen)
      const header = JSON.parse(new TextDecoder().decode(headerBytes))

      const frameData = new Uint8Array(data, 4 + headerLen)

      // 前 5 帧打印帧数据 hex
      if (this.stats.framesReceived < 5) {
        const hex = Array.from(frameData.slice(0, 32)).map(b => b.toString(16).padStart(2, '0')).join(' ')
        console.log(`[WS] Frame #${this.stats.framesReceived}: type=${header.frame_type} codec=${header.codec} ${header.width}x${header.height} frameLen=${frameData.length} hex=${hex}`)
      }

      const payload = frameData.slice()

      const frame: VideoFrame = {
        frame_type: header.frame_type,
        timestamp: header.timestamp,
        data: payload.buffer,
        width: header.width,
        height: header.height,
        codec: header.codec,
      }

      this.stats.framesReceived++
      this.stats.bytesReceived += data.byteLength

      // 通知帧处理器
      this.options.onFrame?.(frame)

    } catch (error) {
      console.error('[WebSocket] Failed to parse binary message:', error)
    }
  }

  /**
   * 启动心跳
   */
  private startPing(): void {
    this.stopPing()
    this.lastPingTime = Date.now()
    this.pingInterval = setInterval(() => {
      if (this.ws?.readyState === WebSocket.OPEN) {
        this.send(MessageType.PING, {})
        this.lastPingTime = Date.now()
      }
    }, appConfig.websocket.heartbeatInterval)
  }

  /**
   * 绑定页面可见性变化事件
   */
  private bindVisibilityChange(): void {
    if (typeof document === 'undefined') return
    this.visibilityHandler = () => this.handleVisibilityChange()
    document.addEventListener('visibilitychange', this.visibilityHandler)
  }

  /**
   * 解绑页面可见性变化事件
   */
  private unbindVisibilityChange(): void {
    if (this.visibilityHandler && typeof document !== 'undefined') {
      document.removeEventListener('visibilitychange', this.visibilityHandler)
      this.visibilityHandler = null
    }
  }

  /**
   * 处理页面可见性变化
   */
  private handleVisibilityChange(): void {
    if (document.hidden) {
      this.wasHidden = true
      console.log('[WebSocket] Page hidden, connection may be throttled')
    } else {
      console.log('[WebSocket] Page visible again, checking connection...')
      const timeSinceLastPing = Date.now() - this.lastPingTime
      if (this.wasHidden && timeSinceLastPing > appConfig.websocket.pageHiddenTimeout) {
        console.log(`[WebSocket] Was hidden for ${timeSinceLastPing}ms, checking connection`)
        if (this.ws?.readyState === WebSocket.OPEN) {
          this.send(MessageType.PING, {})
          this.lastPingTime = Date.now()
          console.log('[WebSocket] Connection still open, sending ping')
        } else if (!this.isIntentionallyClosed) {
          console.log('[WebSocket] Connection lost while hidden, reconnecting...')
          this.attemptReconnect()
        }
      } else if (this.wasHidden) {
        if (this.ws?.readyState === WebSocket.OPEN) {
          this.send(MessageType.PING, {})
          this.lastPingTime = Date.now()
        } else if (!this.isIntentionallyClosed && this.ws?.readyState !== WebSocket.CONNECTING) {
          console.log('[WebSocket] Connection lost during short hide, reconnecting...')
          this.attemptReconnect()
        }
      }
      this.wasHidden = false
    }
  }

  /**
   * 停止心跳
   */
  private stopPing(): void {
    if (this.pingInterval) {
      clearInterval(this.pingInterval)
      this.pingInterval = null
    }
  }

  /**
   * 尝试重连
   */
  private attemptReconnect(): void {
    const maxAttempts = this.options.maxReconnectAttempts || 5

    if (this.reconnectAttempts >= maxAttempts) {
      console.error('[WebSocket] Max reconnect attempts reached')
      this.options.onError?.(new Event('MaxReconnectAttemptsReached'))
      return
    }

    this.reconnectAttempts++
    this.clearReconnectTimer()

    // 计算重连延迟
    let delay = this.options.reconnectInterval || appConfig.websocket.reconnectInterval

    if (this.options.enableExponentialBackoff) {
      delay = Math.min(delay * Math.pow(2, this.reconnectAttempts - 1), appConfig.websocket.maxBackoffDelay)
    }

    // 快速重连：首次断线立即重连
    if (this.options.fastReconnect && this.reconnectAttempts === 1) {
      delay = 0
    }

    console.log(`[WebSocket] Reconnecting in ${delay}ms (attempt ${this.reconnectAttempts}/${maxAttempts})`)

    this.reconnectTimer = setTimeout(() => {
      this.connect()
    }, delay)
  }

  /**
   * 重置重连计数器（连接成功后调用）
   */
  private resetReconnectAttempts(): void {
    this.reconnectAttempts = 0
  }
}

// 导出单例创建函数
export function createDeviceClient(options: WebSocketClientOptions): DeviceWebSocketClient {
  return new DeviceWebSocketClient(options)
}
