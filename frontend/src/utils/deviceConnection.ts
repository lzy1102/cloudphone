/**
 * 统一设备连接管理器
 * 自动选择最佳协议：优先 WebRTC P2P，失败后回退 WebSocket
 */

import { DeviceWebSocketClient, createDeviceClient, VideoFrame, TouchEvent, KeyEvent, TextEvent, ScrollEvent } from './websocket'
import { WebRTCDeviceClient, createWebRTCClient, isWebRTCSupported, ConnectionStats as WebRTCStats } from './webrtc'
import { appConfig } from '@/config'

// 协议类型
export type Protocol = 'webrtc' | 'websocket' | 'auto'

// 连接状态
export type ConnectionState = 'disconnected' | 'connecting' | 'connected' | 'fallback'

// 统一统计信息
export interface UnifiedStats {
  protocol: 'webrtc' | 'websocket'
  bytesReceived: number
  bytesSent: number
  latency?: number
  fps?: number
  // WebRTC 特有
  jitter?: number
  roundTripTime?: number
  packetsLost?: number
  // WebSocket 特有
  framesReceived?: number
}

// 连接选项
export interface DeviceConnectionOptions {
  deviceId: string
  token: string
  protocol?: Protocol
  webrtcTimeout?: number  // WebRTC 连接超时（毫秒）
  websocketUrl?: string   // WebSocket URL（可选，默认自动构建）
  preferWebRTC?: boolean  // 是否优先尝试 WebRTC
  onConnect?: (protocol: 'webrtc' | 'websocket') => void
  onDisconnect?: () => void
  onError?: (error: Error) => void
  onFrame?: (frame: VideoFrame) => void
  onTrack?: (track: MediaStreamTrack, stream: MediaStream) => void  // WebRTC 视频轨道
  onStats?: (stats: UnifiedStats) => void
  onFallback?: (reason: string) => void
  onStateChange?: (state: ConnectionState) => void
}

/**
 * 统一设备连接客户端
 */
export class UnifiedDeviceClient {
  private options: DeviceConnectionOptions
  private wsClient: DeviceWebSocketClient | null = null
  private webrtcClient: WebRTCDeviceClient | null = null
  private activeProtocol: 'webrtc' | 'websocket' | null = null
  private state: ConnectionState = 'disconnected'
  private stats: UnifiedStats = {
    protocol: 'websocket',
    bytesReceived: 0,
    bytesSent: 0,
  }

  constructor(options: DeviceConnectionOptions) {
    this.options = {
      protocol: 'auto',
      webrtcTimeout: appConfig.device.webrtcTimeout,
      preferWebRTC: true,
      ...options,
    }
  }

  /**
   * 连接到设备
   */
  async connect(): Promise<void> {
    if (this.state !== 'disconnected') {
      console.warn('[UnifiedClient] Already connecting or connected')
      return
    }

    this.setState('connecting')

    const protocol = this.options.protocol || 'auto'

    if (protocol === 'auto' || protocol === 'webrtc') {
      // 尝试 WebRTC
      if (this.options.preferWebRTC && isWebRTCSupported()) {
        try {
          await this.connectWebRTC()
          return
        } catch (error) {
          console.warn('[UnifiedClient] WebRTC failed, falling back to WebSocket:', error)
          this.options.onFallback?.(String(error))

          if (protocol === 'webrtc') {
            // 用户明确要求 WebRTC，不回退
            this.setState('disconnected')
            throw error
          }
        }
      }
    }

    // 回退到 WebSocket
    if (protocol === 'auto' || protocol === 'websocket') {
      await this.connectWebSocket()
    } else {
      this.setState('disconnected')
      throw new Error('Failed to connect')
    }
  }

  /**
   * 使用 WebRTC 连接
   */
  private async connectWebRTC(): Promise<void> {
    return new Promise((resolve, reject) => {
      let timeoutId: ReturnType<typeof setTimeout> | null = null
      let settled = false

      const cleanup = () => {
        if (timeoutId) {
          clearTimeout(timeoutId)
          timeoutId = null
        }
      }

      const onConnect = () => {
        if (settled) return
        settled = true
        cleanup()
        this.activeProtocol = 'webrtc'
        this.setState('connected')
        this.options.onConnect?.('webrtc')
        resolve()
      }

      const onError = (error: Error) => {
        if (settled) return
        settled = true
        cleanup()
        this.webrtcClient?.disconnect()
        this.webrtcClient = null
        reject(error)
      }

      this.webrtcClient = createWebRTCClient({
        deviceId: this.options.deviceId,
        token: this.options.token,
        connectionTimeout: this.options.webrtcTimeout,
        onConnect,
        onError,
        onDisconnect: () => {
          if (this.activeProtocol === 'webrtc') {
            this.activeProtocol = null
            this.setState('disconnected')
            this.options.onDisconnect?.()
          }
        },
        onTrack: (track, stream) => {
          this.options.onTrack?.(track, stream)
        },
        onStats: (stats) => {
          this.stats = {
            protocol: 'webrtc',
            bytesReceived: stats.bytesReceived,
            bytesSent: stats.bytesSent,
            latency: stats.roundTripTime,
            jitter: stats.jitter,
            roundTripTime: stats.roundTripTime,
            packetsLost: stats.packetsLost,
            fps: stats.framesPerSecond,
          }
          this.options.onStats?.(this.stats)
        },
      })

      this.webrtcClient.connect().catch(onError)

      // 额外的超时保护
      timeoutId = setTimeout(() => {
        if (!settled) {
          onError(new Error('WebRTC connection timeout'))
        }
      }, (this.options.webrtcTimeout || 8000) + 2000)
    })
  }

  /**
   * 使用 WebSocket 连接
   */
  private async connectWebSocket(): Promise<void> {
    return new Promise((resolve, reject) => {
      let settled = false

      const onConnect = () => {
        if (settled) return
        settled = true
        this.activeProtocol = 'websocket'
        this.setState('connected')
        this.options.onConnect?.('websocket')
        resolve()
      }

      const onError = (error: Event) => {
        if (settled) return
        settled = true
        this.wsClient?.disconnect()
        this.wsClient = null
        reject(new Error('WebSocket connection failed'))
      }

      // 构建 WebSocket URL
      let wsUrl = this.options.websocketUrl
      if (!wsUrl) {
        const wsProtocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
        const wsHost = window.location.host
        wsUrl = `${wsProtocol}//${wsHost}${appConfig.api.wsBasePath}${this.options.deviceId}`
      }

      this.wsClient = createDeviceClient({
        url: wsUrl,
        token: this.options.token,
        deviceId: this.options.deviceId,
        onConnect,
        onError,
        onDisconnect: () => {
          if (this.activeProtocol === 'websocket') {
            this.activeProtocol = null
            this.setState('disconnected')
            this.options.onDisconnect?.()
          }
        },
        onFrame: (frame) => {
          this.stats.bytesReceived += frame.data.byteLength
          this.stats.framesReceived = (this.stats.framesReceived || 0) + 1
          // 前 3 帧日志
          if (this.stats.framesReceived <= 3) {
            console.log('[UnifiedClient] onFrame #', this.stats.framesReceived,
              'type:', frame.frame_type, 'size:', frame.data.byteLength)
          }
          this.options.onFrame?.(frame)
        },
      })

      console.log('[UnifiedClient] Connecting to WebSocket:', wsUrl.split('?')[0])

      this.wsClient.connect()
    })
  }

  /**
   * 断开连接
   */
  disconnect(): void {
    if (this.webrtcClient) {
      this.webrtcClient.disconnect()
      this.webrtcClient = null
    }

    if (this.wsClient) {
      this.wsClient.disconnect()
      this.wsClient = null
    }

    this.activeProtocol = null
    this.setState('disconnected')
  }

  /**
   * 发送触摸事件
   */
  sendTouchEvent(event: TouchEvent): void {
    if (this.activeProtocol === 'webrtc' && this.webrtcClient) {
      this.webrtcClient.sendTouchEvent(event)
    } else if (this.activeProtocol === 'websocket' && this.wsClient) {
      this.wsClient.sendTouchEvent(event)
    }
    this.stats.bytesSent += 100 // 估算
  }

  /**
   * 发送按键事件
   */
  sendKeyEvent(event: KeyEvent): void {
    if (this.activeProtocol === 'webrtc' && this.webrtcClient) {
      this.webrtcClient.sendKeyEvent(event)
    } else if (this.activeProtocol === 'websocket' && this.wsClient) {
      this.wsClient.sendKeyEvent(event)
    }
  }

  /**
   * 发送文本输入
   */
  sendText(event: TextEvent): void {
    if (this.activeProtocol === 'webrtc' && this.webrtcClient) {
      this.webrtcClient.sendText(event)
    } else if (this.activeProtocol === 'websocket' && this.wsClient) {
      this.wsClient.sendText(event)
    }
  }

  /**
   * 发送滚动事件
   */
  sendScrollEvent(event: ScrollEvent): void {
    if (this.activeProtocol === 'webrtc' && this.webrtcClient) {
      this.webrtcClient.sendScrollEvent(event)
    } else if (this.activeProtocol === 'websocket' && this.wsClient) {
      this.wsClient.sendScrollEvent(event)
    }
  }

  /**
   * 检查是否已连接
   */
  isConnected(): boolean {
    if (this.activeProtocol === 'webrtc') {
      return this.webrtcClient?.isConnected() ?? false
    } else if (this.activeProtocol === 'websocket') {
      return this.wsClient?.isConnected() ?? false
    }
    return false
  }

  requestKeyFrame(): void {
    if (this.activeProtocol === 'websocket' && this.wsClient) {
      this.wsClient.requestKeyFrame()
    }
  }

  /**
   * 获取当前协议
   */
  getActiveProtocol(): 'webrtc' | 'websocket' | null {
    return this.activeProtocol
  }

  /**
   * 获取连接状态
   */
  getState(): ConnectionState {
    return this.state
  }

  /**
   * 获取媒体流（仅 WebRTC）
   */
  getMediaStream(): MediaStream | null {
    if (this.activeProtocol === 'webrtc') {
      return this.webrtcClient?.getMediaStream() ?? null
    }
    return null
  }

  /**
   * 获取统计信息
   */
  getStats(): UnifiedStats {
    return { ...this.stats }
  }

  /**
   * 设置状态
   */
  private setState(state: ConnectionState): void {
    this.state = state
    this.options.onStateChange?.(state)
  }
}

/**
 * 创建统一设备客户端
 */
export function createUnifiedDeviceClient(options: DeviceConnectionOptions): UnifiedDeviceClient {
  return new UnifiedDeviceClient(options)
}

/**
 * 检查 WebRTC 是否可用
 */
export { isWebRTCSupported }
