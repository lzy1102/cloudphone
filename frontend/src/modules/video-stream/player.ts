import type { Protocol, ConnectionState, StreamSession, StreamStats, TouchInput, KeyInput, TextInput, ScrollInput, DebugInfo } from './types'
import { FrameDecoder } from '@/utils/frameDecoder'
import { UnifiedDeviceClient, createUnifiedDeviceClient } from '@/utils/deviceConnection'
import { buildSecureWsUrl } from '@/utils/wsSecurity'
import type { VideoFrame } from '@/utils/websocket'
import { appConfig } from '@/config'

type EventCallback = (...args: any[]) => void

export class VideoStreamPlayer {
  private _deviceId: string
  private _canvas: HTMLCanvasElement
  private _protocol: Protocol
  private _preview: boolean
  private _state: ConnectionState = 'disconnected'
  private _client: UnifiedDeviceClient | null = null
  private _decoder: FrameDecoder | null = null
  private _session: StreamSession | null = null
  private _firstFrameRendered = false
  private _statsInterval: ReturnType<typeof setInterval> | null = null
  private _visibilityHandler: (() => void) | null = null
  private _fpsCounter = 0
  private _lastFpsTime = 0
  private _currentFps = 0
  private _bytesReceived = 0
  private _framesDecoded = 0
  private _videoWidth = 0
  private _videoHeight = 0
  private _listeners: Map<string, Set<EventCallback>> = new Map()
  private _lastFrameTime = 0
  private _previewFrameInterval = 0

  constructor(deviceId: string, canvas: HTMLCanvasElement, protocol: Protocol = 'auto', preview = false) {
    this._deviceId = deviceId
    this._canvas = canvas
    this._protocol = protocol
    this._preview = preview
    if (preview) {
      this._previewFrameInterval = Math.round(1000 / 15)
    }
  }

  get deviceId(): string { return this._deviceId }
  get state(): ConnectionState { return this._state }
  get isConnected(): boolean { return this._client?.isConnected() ?? false }
  get activeProtocol(): 'webrtc' | 'websocket' | null { return this._client?.getActiveProtocol() ?? null }
  get videoWidth(): number { return this._videoWidth }
  get videoHeight(): number { return this._videoHeight }
  get firstFrameRendered(): boolean { return this._firstFrameRendered }

  get debugInfo(): DebugInfo {
    if (!this._decoder) {
      return {
        webCodecsAvailable: false,
        decoderInitAttempted: false,
        decoderInitSuccess: false,
        codecString: '',
        spsFound: false,
        ppsFound: false,
        lastError: 'Decoder not initialized',
        framesDecoded: 0,
      }
    }
    const d = this._decoder.debugInfo
    return {
      webCodecsAvailable: d.webCodecsAvailable,
      decoderInitAttempted: d.decoderInitAttempted,
      decoderInitSuccess: d.decoderInitSuccess,
      codecString: d.codecString,
      spsFound: d.spsFound,
      ppsFound: d.ppsFound,
      lastError: d.lastError,
      framesDecoded: d.framesDecoded,
    }
  }

  on(event: string, callback: EventCallback): void {
    if (!this._listeners.has(event)) {
      this._listeners.set(event, new Set())
    }
    this._listeners.get(event)!.add(callback)
  }

  off(event: string, callback: EventCallback): void {
    this._listeners.get(event)?.delete(callback)
  }

  private emit(event: string, ...args: any[]): void {
    this._listeners.get(event)?.forEach(cb => {
      try { cb(...args) } catch (e) { console.error(`[VideoStreamPlayer] Event handler error:`, e) }
    })
  }

  async connect(session: StreamSession): Promise<void> {
    if (this._state !== 'disconnected') {
      console.warn('[VideoStreamPlayer] Already connecting or connected')
      return
    }

    this._session = session
    this._setState('connecting')
    this._firstFrameRendered = false
    this._bytesReceived = 0
    this._framesDecoded = 0

    this._initDecoder()

    let wsUrl = `${session.user_ws_url}?session_key=${session.user_token}`
    wsUrl = buildSecureWsUrl(wsUrl)

    this._client = createUnifiedDeviceClient({
      deviceId: this._deviceId,
      token: session.user_token,
      protocol: this._protocol,
      websocketUrl: wsUrl,
      onConnect: (protocol) => {
        this._setState('connected')
        this.emit('connect', protocol)
      },
      onDisconnect: () => {
        this._setState('disconnected')
        this.emit('disconnect')
      },
      onError: (error) => {
        this.emit('error', error instanceof Error ? error : new Error(String(error)))
      },
      onFrame: (frame) => this._handleFrame(frame),
      onTrack: (track, stream) => {
        this._handleWebRTCTrack(track, stream)
      },
      onFallback: (reason) => {
        this._setState('fallback')
        console.warn('[VideoStreamPlayer] Protocol fallback:', reason)
      },
      onStateChange: (state) => {
        this._setState(state)
      },
    })

    try {
      await this._client.connect()
      this._startStatsLoop()
      this._bindVisibilityChange()
    } catch (e) {
      this._setState('disconnected')
      this.emit('error', e instanceof Error ? e : new Error(String(e)))
      throw e
    }
  }

  disconnect(): void {
    this._stopStatsLoop()
    this._unbindVisibilityChange()

    if (this._client) {
      this._client.disconnect()
      this._client = null
    }

    if (this._decoder) {
      this._decoder.destroy()
      this._decoder = null
    }

    this._session = null
    this._setState('disconnected')
  }

  sendTouch(input: TouchInput): void {
    if (!this._client) return
    this._client.sendTouchEvent({
      action: input.action,
      x: input.x,
      y: input.y,
      pointer: input.pointer,
      duration: input.duration,
    })
  }

  sendKey(input: KeyInput): void {
    if (!this._client) return
    this._client.sendKeyEvent({
      keycode: input.keycode,
      action: input.action,
    })
  }

  sendText(input: TextInput): void {
    if (!this._client) return
    this._client.sendText({ text: input.text })
  }

  sendScroll(input: ScrollInput): void {
    if (!this._client) return
    this._client.sendScrollEvent({
      start_x: input.start_x,
      start_y: input.start_y,
      end_x: input.end_x,
      end_y: input.end_y,
      duration: input.duration || 300,
    })
  }

  requestKeyFrame(): void {
    if (this._client) {
      try {
        this._client.requestKeyFrame()
      } catch (e) {
        console.warn('[VideoStreamPlayer] requestKeyFrame failed:', e)
      }
    }
  }

  getMediaStream(): MediaStream | null {
    return this._client?.getMediaStream() ?? null
  }

  screenToDeviceCoords(screenX: number, screenY: number, element: HTMLElement): { x: number; y: number } | null {
    const rect = element.getBoundingClientRect()
    if (rect.width === 0 || rect.height === 0) return null

    const relX = (screenX - rect.left) / rect.width
    const relY = (screenY - rect.top) / rect.height

    if (relX < 0 || relX > 1 || relY < 0 || relY > 1) return null

    return {
      x: Math.round(relX * 10000),
      y: Math.round(relY * 10000),
    }
  }

  private _initDecoder(): void {
    const webCodecsAvailable = 'VideoDecoder' in window
    const isSecure = window.isSecureContext

    if (!webCodecsAvailable) {
      if (!isSecure) {
        this.emit('error', new Error('WebCodecs 需要 HTTPS 安全连接才能使用。请通过 https:// 访问，或使用 localhost 访问'))
      } else {
        this.emit('error', new Error('浏览器不支持 WebCodecs，请使用 Chrome 94+ 或 Edge 94+'))
      }
      return
    }

    if (!this._canvas) {
      this.emit('error', new Error('视频画布未就绪'))
      return
    }

    this._decoder = new FrameDecoder(this._canvas, {
      targetLatency: appConfig.decoder.targetLatency,
      maxLatency: appConfig.decoder.maxLatency,
      enableDropping: true,
      monitorStats: true,
    })

    this._decoder.onFirstRender = () => {
      if (!this._firstFrameRendered) {
        this._firstFrameRendered = true
        this.emit('firstFrame')
      }
    }
  }

  private _handleFrame(frame: VideoFrame): void {
    this._fpsCounter++
    this._bytesReceived += frame.data.byteLength

    if (this._preview) {
      const now = performance.now()
      if (now - this._lastFrameTime < this._previewFrameInterval) return
      this._lastFrameTime = now
    }

    if (frame.width && frame.height && !this._videoWidth) {
      this._videoWidth = frame.width
      this._videoHeight = frame.height
      if (this._canvas) {
        if (this._preview) {
          const maxW = 360
          const scale = maxW / frame.width
          this._canvas.width = maxW
          this._canvas.height = Math.round(frame.height * scale)
        } else {
          this._canvas.width = frame.width
          this._canvas.height = frame.height
        }
      }
    }

    if (this._decoder) {
      this._decoder.decode(frame)
      this._framesDecoded = this._decoder.debugInfo.framesDecoded
    }
  }

  private _handleWebRTCTrack(track: MediaStreamTrack, stream: MediaStream): void {
    const videoEl = document.createElement('video')
    videoEl.srcObject = stream
    videoEl.autoplay = true
    videoEl.playsInline = true
    videoEl.muted = true
    videoEl.onloadedmetadata = () => {
      this._videoWidth = videoEl.videoWidth
      this._videoHeight = videoEl.videoHeight
      this._firstFrameRendered = true
      this.emit('firstFrame')
    }
    videoEl.play().catch(() => {})
  }

  private _startStatsLoop(): void {
    this._lastFpsTime = performance.now()
    this._fpsCounter = 0

    this._statsInterval = setInterval(() => {
      const now = performance.now()
      const elapsed = (now - this._lastFpsTime) / 1000
      this._currentFps = elapsed > 0 ? Math.round(this._fpsCounter / elapsed) : 0
      this._fpsCounter = 0
      this._lastFpsTime = now

      const stats: StreamStats = {
        protocol: this.activeProtocol ?? 'websocket',
        fps: this._currentFps,
        latency: this._decoder?.getStats().latency?.avg ?? 0,
        bytesReceived: this._bytesReceived,
        framesDecoded: this._framesDecoded,
        framesDropped: this._decoder?.getStats().totalDropped ?? 0,
        videoWidth: this._videoWidth,
        videoHeight: this._videoHeight,
      }
      this.emit('stats', stats)
    }, appConfig.webrtc.statsInterval)
  }

  private _stopStatsLoop(): void {
    if (this._statsInterval) {
      clearInterval(this._statsInterval)
      this._statsInterval = null
    }
  }

  private _bindVisibilityChange(): void {
    this._visibilityHandler = () => {
      if (!document.hidden) {
        // 页面从后台切回前台，强制刷新渲染并请求关键帧
        if (this._decoder) {
          this._decoder.flushPendingFrame()
        }
        // 延迟请求关键帧，确保解码器已恢复
        setTimeout(() => {
          this.requestKeyFrame()
        }, 100)
      }
    }
    document.addEventListener('visibilitychange', this._visibilityHandler)
  }

  private _unbindVisibilityChange(): void {
    if (this._visibilityHandler) {
      document.removeEventListener('visibilitychange', this._visibilityHandler)
      this._visibilityHandler = null
    }
  }

  private _setState(state: ConnectionState): void {
    this._state = state
  }
}
