/**
 * WebSocket 客户端 - 用于设备流传输
 */

export enum MessageType {
  // 控制消息
  CONNECT = 'connect',
  DISCONNECT = 'disconnect',
  PING = 'ping',
  PONG = 'pong',

  // 视频流
  VIDEO_FRAME = 'video_frame',
  STREAM_START = 'stream_start',
  STREAM_STOP = 'stream_stop',

  // 输入事件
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
}

export class DeviceWebSocketClient {
  private ws: WebSocket | null = null
  private options: WebSocketClientOptions
  private reconnectAttempts = 0
  private isConnecting = false
  private isIntentionallyClosed = false
  private pingInterval: ReturnType<typeof setInterval> | null = null
  private stats = {
    framesReceived: 0,
    bytesReceived: 0,
    latency: 0,
  }

  constructor(options: WebSocketClientOptions) {
    this.options = {
      reconnectInterval: 3000,
      maxReconnectAttempts: 5,
      ...options,
    }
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
        this.reconnectAttempts = 0
        console.log('[WebSocket] Connected to device:', this.options.deviceId)

        // 发送连接消息
        this.send(MessageType.CONNECT, {
          device_id: this.options.deviceId,
        })

        // 启动心跳
        this.startPing()

        this.options.onConnect?.()
      }

      this.ws.onmessage = (event) => {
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

    if (this.ws) {
      this.send(MessageType.DISCONNECT, {})
      this.ws.close(1000, 'User disconnect')
      this.ws = null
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

      const headerBytes = new Uint8Array(data, 4, headerLen)
      const header = JSON.parse(new TextDecoder().decode(headerBytes))

      const frameData = new Uint8Array(data, 4 + headerLen)

      const frame: VideoFrame = {
        frame_type: header.frame_type,
        timestamp: header.timestamp,
        data: frameData.buffer,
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
    this.pingInterval = setInterval(() => {
      if (this.ws?.readyState === WebSocket.OPEN) {
        this.send(MessageType.PING, {})
      }
    }, 30000) // 30秒心跳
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
    if (this.reconnectAttempts >= (this.options.maxReconnectAttempts || 5)) {
      console.error('[WebSocket] Max reconnect attempts reached')
      return
    }

    this.reconnectAttempts++
    console.log(`[WebSocket] Reconnecting in ${this.options.reconnectInterval}ms (attempt ${this.reconnectAttempts})`)

    setTimeout(() => {
      this.connect()
    }, this.options.reconnectInterval)
  }
}

// 导出单例创建函数
export function createDeviceClient(options: WebSocketClientOptions): DeviceWebSocketClient {
  return new DeviceWebSocketClient(options)
}
