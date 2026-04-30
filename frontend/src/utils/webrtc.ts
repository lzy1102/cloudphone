/**
 * WebRTC 客户端 - 用于 P2P 视频流和控制消息
 * 支持自动 ICE 候选收集和 DataChannel 通信
 */

import { TouchEvent, KeyEvent, TextEvent, ScrollEvent } from './websocket'

// 消息类型
export enum WebRTCMessageType {
  // 控制消息
  PING = 'ping',
  PONG = 'pong',

  // 输入事件
  TOUCH = 'touch',
  KEY = 'key',
  TEXT = 'text',
  SCROLL = 'scroll',
  PINCH = 'pinch',
  CONTROL = 'control',
}

// WebRTC 配置
export interface WebRTCConfig {
  iceServers?: RTCIceServer[]
  iceTransportPolicy?: 'all' | 'relay'
  bundlePolicy?: 'balanced' | 'max-compat' | 'max-bundle'
}

// 默认 ICE 服务器配置（优先使用中国服务器）
const DEFAULT_ICE_SERVERS: RTCIceServer[] = [
  // === 中国 STUN 服务器 ===
  { urls: 'stun:stun.miwifi.com:3478' },           // 小米/阿里云
  { urls: 'stun:stun.messenger.mia.com:3478' },    // 网易
  { urls: 'stun:stun.callwithus.com:3478' },       // 中国电信
  // === 全球 STUN 服务器 (回退) ===
  { urls: 'stun:stun.l.google.com:19302' },
  { urls: 'stun:stun1.l.google.com:19302' },
  { urls: 'stun:stun2.l.google.com:19302' },
  { urls: 'stun:stun3.l.google.com:19302' },
  { urls: 'stun:stun4.l.google.com:19302' },
  { urls: 'stun:stun.cloudflare.com:3478' },
  { urls: 'stun:global.stun.twilio.com:3478' },
]

// 客户端选项
export interface WebRTCClientOptions {
  deviceId: string
  token: string
  apiUrl?: string
  iceServers?: RTCIceServer[]
  onConnect?: () => void
  onDisconnect?: () => void
  onError?: (error: Error) => void
  onTrack?: (track: MediaStreamTrack, stream: MediaStream) => void
  onStats?: (stats: ConnectionStats) => void
  connectionTimeout?: number
}

// 连接统计
export interface ConnectionStats {
  protocol: 'webrtc'
  bytesReceived: number
  bytesSent: number
  packetsReceived: number
  packetsLost: number
  jitter: number
  roundTripTime: number
  frameWidth: number
  frameHeight: number
  framesPerSecond: number
  dataChannelState: RTCDataChannelState
  iceConnectionState: RTCIceConnectionState
  connectionState: RTCPeerConnectionState
}

// 信令消息类型
interface SignalingMessage {
  type: 'offer' | 'answer' | 'ice-candidate'
  payload: any
  peerId?: string
}

/**
 * WebRTC 设备客户端
 */
export class WebRTCDeviceClient {
  private pc: RTCPeerConnection | null = null
  private dataChannel: RTCDataChannel | null = null
  private mediaStream: MediaStream | null = null
  private options: WebRTCClientOptions
  private peerId: string | null = null
  private statsInterval: ReturnType<typeof setInterval> | null = null
  private connectionTimeout: ReturnType<typeof setTimeout> | null = null
  private isIntentionallyClosed = false
  private stats = {
    bytesReceived: 0,
    bytesSent: 0,
    packetsReceived: 0,
    packetsLost: 0,
    framesDecoded: 0,
  }

  constructor(options: WebRTCClientOptions) {
    this.options = {
      apiUrl: '/api/webrtc',
      connectionTimeout: 10000,
      iceServers: DEFAULT_ICE_SERVERS,
      ...options,
    }
  }

  /**
   * 连接到设备
   */
  async connect(): Promise<void> {
    this.isIntentionallyClosed = false

    try {
      // 1. 创建 RTCPeerConnection
      await this.createPeerConnection()

      // 2. 从服务器获取 offer
      const offer = await this.requestOffer()

      // 3. 设置远程描述
      await this.pc!.setRemoteDescription(new RTCSessionDescription({
        type: offer.type as RTCSdpType,
        sdp: offer.sdp,
      }))

      this.peerId = offer.peer_id

      // 4. 创建 answer
      const answer = await this.pc!.createAnswer()
      await this.pc!.setLocalDescription(answer)

      // 5. 发送 answer 到服务器
      await this.sendAnswer(answer)

      // 6. 等待 ICE 候选收集完成
      await this.waitForIceGathering()

      // 7. 设置连接超时
      this.setConnectionTimeout()

      console.log('[WebRTC] Connecting... peer_id:', this.peerId)
    } catch (error) {
      console.error('[WebRTC] Connection error:', error)
      this.cleanup()
      throw error
    }
  }

  /**
   * 断开连接
   */
  disconnect(): void {
    this.isIntentionallyClosed = true
    this.cleanup()
    this.options.onDisconnect?.()
  }

  /**
   * 创建 RTCPeerConnection
   */
  private async createPeerConnection(): Promise<void> {
    const config: RTCConfiguration = {
      iceServers: this.options.iceServers || DEFAULT_ICE_SERVERS,
      iceTransportPolicy: 'all',
      bundlePolicy: 'max-bundle',
    }

    this.pc = new RTCPeerConnection(config)

    // 监听 ICE 候选
    this.pc.onicecandidate = (event) => {
      if (event.candidate) {
        this.sendIceCandidate(event.candidate)
      }
    }

    // 监听连接状态变化
    this.pc.onconnectionstatechange = () => {
      console.log('[WebRTC] Connection state:', this.pc?.connectionState)

      if (this.pc?.connectionState === 'connected') {
        this.clearConnectionTimeout()
        this.startStatsCollection()
        this.options.onConnect?.()
      } else if (this.pc?.connectionState === 'failed' || this.pc?.connectionState === 'disconnected') {
        if (!this.isIntentionallyClosed) {
          this.options.onError?.(new Error(`Connection ${this.pc?.connectionState}`))
        }
      }
    }

    // 监听 ICE 连接状态
    this.pc.oniceconnectionstatechange = () => {
      console.log('[WebRTC] ICE state:', this.pc?.iceConnectionState)
    }

    // 监听远程轨道（视频流）
    this.pc.ontrack = (event) => {
      console.log('[WebRTC] Received track:', event.track.kind)
      this.mediaStream = event.streams[0]
      this.options.onTrack?.(event.track, event.streams[0])
    }

    // 监听 DataChannel
    this.pc.ondatachannel = (event) => {
      console.log('[WebRTC] Received DataChannel:', event.channel.label)
      this.setupDataChannel(event.channel)
    }
  }

  /**
   * 设置 DataChannel
   */
  private setupDataChannel(channel: RTCDataChannel): void {
    this.dataChannel = channel

    channel.onopen = () => {
      console.log('[WebRTC] DataChannel opened')
      // 启动心跳
      this.startPing()
    }

    channel.onclose = () => {
      console.log('[WebRTC] DataChannel closed')
    }

    channel.onerror = (error) => {
      console.error('[WebRTC] DataChannel error:', error)
    }

    channel.onmessage = (event) => {
      this.handleDataChannelMessage(event.data)
    }
  }

  /**
   * 处理 DataChannel 消息
   */
  private handleDataChannelMessage(data: string | ArrayBuffer): void {
    try {
      if (data instanceof ArrayBuffer) {
        // 二进制数据（可能是视频帧，但通常视频通过 MediaTrack 传输）
        return
      }

      const message = JSON.parse(data)
      const { type } = message

      switch (type) {
        case WebRTCMessageType.PONG:
          // 心跳响应
          break
        case WebRTCMessageType.CONTROL:
          // 控制消息
          console.log('[WebRTC] Control message:', message)
          break
        default:
          console.log('[WebRTC] Unknown message type:', type)
      }
    } catch (error) {
      console.error('[WebRTC] Failed to parse message:', error)
    }
  }

  /**
   * 请求 WebRTC offer
   */
  private async requestOffer(): Promise<any> {
    const response = await fetch(`${this.options.apiUrl}/offer`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'Authorization': `Bearer ${this.options.token}`,
        'X-Request-ID': crypto.randomUUID?.() || Date.now().toString(),
      },
      body: JSON.stringify({
        device_id: this.options.deviceId,
      }),
    })

    if (response.status === 401) {
      window.location.href = '/login'
      throw new Error('Unauthorized')
    }

    if (!response.ok) {
      throw new Error(`Failed to get offer: ${response.status}`)
    }

    return response.json()
  }

  private async sendAnswer(answer: RTCSessionDescriptionInit): Promise<void> {
    const response = await fetch(`${this.options.apiUrl}/answer`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'Authorization': `Bearer ${this.options.token}`,
        'X-Request-ID': crypto.randomUUID?.() || Date.now().toString(),
      },
      body: JSON.stringify({
        peer_id: this.peerId,
        sdp: answer.sdp,
        type: answer.type,
      }),
    })

    if (response.status === 401) {
      window.location.href = '/login'
      throw new Error('Unauthorized')
    }

    if (!response.ok) {
      throw new Error(`Failed to send answer: ${response.status}`)
    }
  }

  private async sendIceCandidate(candidate: RTCIceCandidateInit): Promise<void> {
    if (!this.peerId) return

    try {
      await fetch(`${this.options.apiUrl}/ice`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'Authorization': `Bearer ${this.options.token}`,
          'X-Request-ID': crypto.randomUUID?.() || Date.now().toString(),
        },
        body: JSON.stringify({
          peer_id: this.peerId,
          candidate: candidate.candidate,
          sdp_mid: candidate.sdpMid,
          sdp_mline_index: candidate.sdpMLineIndex,
        }),
      })
    } catch (error) {
      console.error('[WebRTC] Failed to send ICE candidate:', error)
    }
  }

  /**
   * 等待 ICE 收集完成
   */
  private waitForIceGathering(): Promise<void> {
    return new Promise((resolve) => {
      if (!this.pc) {
        resolve()
        return
      }

      if (this.pc.iceGatheringState === 'complete') {
        resolve()
        return
      }

      const checkState = () => {
        if (this.pc?.iceGatheringState === 'complete') {
          this.pc.removeEventListener('icegatheringstatechange', checkState)
          resolve()
        }
      }

      this.pc.addEventListener('icegatheringstatechange', checkState)

      // 超时保护
      setTimeout(() => {
        this.pc?.removeEventListener('icegatheringstatechange', checkState)
        resolve()
      }, 5000)
    })
  }

  /**
   * 设置连接超时
   */
  private setConnectionTimeout(): void {
    this.connectionTimeout = setTimeout(() => {
      if (this.pc?.connectionState !== 'connected') {
        console.log('[WebRTC] Connection timeout')
        this.cleanup()
        this.options.onError?.(new Error('Connection timeout'))
      }
    }, this.options.connectionTimeout)
  }

  /**
   * 清除连接超时
   */
  private clearConnectionTimeout(): void {
    if (this.connectionTimeout) {
      clearTimeout(this.connectionTimeout)
      this.connectionTimeout = null
    }
  }

  /**
   * 启动心跳
   */
  private startPing(): void {
    if (!this.dataChannel) return

    const sendPing = () => {
      if (this.dataChannel?.readyState === 'open') {
        this.send({ type: WebRTCMessageType.PING, timestamp: Date.now() })
      }
    }

    // 每 30 秒发送心跳
    this.statsInterval = setInterval(sendPing, 30000)
  }

  /**
   * 启动统计收集
   */
  private startStatsCollection(): void {
    if (this.statsInterval) {
      clearInterval(this.statsInterval)
    }

    this.statsInterval = setInterval(async () => {
      if (!this.pc) return

      try {
        const stats = await this.pc.getStats()
        let videoStats: any = {}
        let candidatePairStats: any = {}

        stats.forEach((report) => {
          if (report.type === 'inbound-rtp' && report.kind === 'video') {
            videoStats = report
          }
          if (report.type === 'candidate-pair' && report.state === 'succeeded') {
            candidatePairStats = report
          }
        })

        const connectionStats: ConnectionStats = {
          protocol: 'webrtc',
          bytesReceived: candidatePairStats.bytesReceived || 0,
          bytesSent: candidatePairStats.bytesSent || 0,
          packetsReceived: videoStats.packetsReceived || 0,
          packetsLost: videoStats.packetsLost || 0,
          jitter: videoStats.jitter || 0,
          roundTripTime: candidatePairStats.currentRoundTripTime * 1000 || 0,
          frameWidth: videoStats.frameWidth || 0,
          frameHeight: videoStats.frameHeight || 0,
          framesPerSecond: videoStats.framesPerSecond || 0,
          dataChannelState: this.dataChannel?.readyState || 'closed',
          iceConnectionState: this.pc?.iceConnectionState || 'closed',
          connectionState: this.pc?.connectionState || 'closed',
        }

        this.options.onStats?.(connectionStats)
      } catch (error) {
        console.error('[WebRTC] Failed to get stats:', error)
      }
    }, 1000)
  }

  /**
   * 发送消息（通过 DataChannel）
   */
  send(message: Record<string, any>): void {
    if (this.dataChannel?.readyState === 'open') {
      const data = JSON.stringify({
        ...message,
        timestamp: Date.now(),
      })
      this.dataChannel.send(data)
      this.stats.bytesSent += data.length
    }
  }

  /**
   * 发送触摸事件
   */
  sendTouchEvent(event: TouchEvent): void {
    this.send({
      type: WebRTCMessageType.TOUCH,
      ...event,
    })
  }

  /**
   * 发送按键事件
   */
  sendKeyEvent(event: KeyEvent): void {
    this.send({
      type: WebRTCMessageType.KEY,
      ...event,
    })
  }

  /**
   * 发送文本输入
   */
  sendText(event: TextEvent): void {
    this.send({
      type: WebRTCMessageType.TEXT,
      ...event,
    })
  }

  /**
   * 发送滚动事件
   */
  sendScrollEvent(event: ScrollEvent): void {
    this.send({
      type: WebRTCMessageType.SCROLL,
      ...event,
    })
  }

  /**
   * 获取媒体流
   */
  getMediaStream(): MediaStream | null {
    return this.mediaStream
  }

  /**
   * 检查是否已连接
   */
  isConnected(): boolean {
    return this.pc?.connectionState === 'connected' && this.dataChannel?.readyState === 'open'
  }

  /**
   * 获取统计信息
   */
  getStats(): typeof this.stats {
    return { ...this.stats }
  }

  /**
   * 清理资源
   */
  private cleanup(): void {
    this.clearConnectionTimeout()

    if (this.statsInterval) {
      clearInterval(this.statsInterval)
      this.statsInterval = null
    }

    if (this.dataChannel) {
      this.dataChannel.close()
      this.dataChannel = null
    }

    if (this.mediaStream) {
      this.mediaStream.getTracks().forEach(track => track.stop())
      this.mediaStream = null
    }

    if (this.pc) {
      this.pc.close()
      this.pc = null
    }

    this.peerId = null
  }
}

/**
 * 检查浏览器是否支持 WebRTC
 */
export function isWebRTCSupported(): boolean {
  const supported = !!(
    window.RTCPeerConnection &&
    window.RTCSessionDescription &&
    window.RTCIceCandidate
  )

  if (!supported) {
    return false
  }

  if (!window.isSecureContext) {
    console.log('[WebRTC] Insecure context detected, skip WebRTC auto-connect and use WebSocket directly')
    return false
  }

  return true
}

/**
 * 创建 WebRTC 客户端
 */
export function createWebRTCClient(options: WebRTCClientOptions): WebRTCDeviceClient {
  return new WebRTCDeviceClient(options)
}
