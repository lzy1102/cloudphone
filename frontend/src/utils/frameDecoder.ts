/**
 * 帧解码器 - 解码视频帧并渲染到 Canvas
 * 优化版本：智能丢帧、低延迟渲染、性能监控
 */

import { VideoFrame } from './websocket'
import { appConfig } from '@/config'

/**
 * 延迟统计
 */
export interface LatencyStats {
  min: number
  max: number
  avg: number
  p50: number
  p95: number
  p99: number
}

/**
 * 帧统计
 */
export interface FrameStats {
  totalReceived: number
  totalDecoded: number
  totalDropped: number
  totalLate: number
  fps: number
  latency: LatencyStats | null
}

/**
 * 帧解码器配置
 */
export interface FrameDecoderConfig {
  targetLatency: number      // 目标延迟 (ms)
  maxLatency: number         // 最大可接受延迟 (ms)
  enableDropping: boolean    // 是否启用智能丢帧
  monitorStats: boolean      // 是否启用性能监控
  maxBufferSize: number      // 最大帧缓冲数量
  usePerformanceNow: boolean // 使用 performance.now() 获得更精确时间戳
  enableFrameBuffer: boolean // 启用智能帧缓冲
}

/**
 * 默认配置
 */
const DEFAULT_CONFIG: FrameDecoderConfig = {
  targetLatency: appConfig.decoder.targetLatency,
  maxLatency: appConfig.decoder.maxLatency,
  enableDropping: true,
  monitorStats: true,
  maxBufferSize: appConfig.decoder.maxBufferSize,
  usePerformanceNow: true,
  enableFrameBuffer: false,  // 暂时禁用，等待进一步测试
}

/**
 * 编解码器信息
 */
interface CodecInfo {
  codec: string
  description?: Uint8Array  // SPS/PPS for H.264
}

export class FrameDecoder {
  private canvas: HTMLCanvasElement
  private ctx: CanvasRenderingContext2D | OffscreenCanvasRenderingContext2D
  private decoder: VideoDecoder | null = null
  private useNativeDecoder: boolean = false
  private config: FrameDecoderConfig
  private codecInfo: CodecInfo | null = null
  public onFirstRender: (() => void) | null = null
  private _hasRenderedFirstFrame = false

  // 性能监控
  private latencySamples: number[] = []
  private maxSamples = 300
  private stats: FrameStats = {
    totalReceived: 0,
    totalDecoded: 0,
    totalDropped: 0,
    totalLate: 0,
    fps: 0,
    latency: null,
  }
  private frameTimestamps: number[] = []
  private lastStatsUpdate = 0

  // 渲染优化
  private rafId: number | null = null
  private pendingFrame: globalThis.VideoFrame | null = null

  // 时间戳计数器 (用于 WebCodecs，单调递增)
  private _timestamp = 0

  // 解码队列管理
  private decodeQueueSize = 0
  private readonly maxDecodeQueueSize = 10

  // 帧缓冲集成
  private frameBuffer: SmartFrameBuffer | null = null

  private _firstFrameLocalTime: number = 0
  private _firstFrameServerTime: number = 0

  private _decoderInitFailed: boolean = false
  private _decoderInitFailReason: string = ''

  constructor(canvas: HTMLCanvasElement, config?: Partial<FrameDecoderConfig>) {
    this.canvas = canvas
    this.config = { ...DEFAULT_CONFIG, ...config }

    // 尝试获取优化的 Canvas context
    const ctx = canvas.getContext('2d', {
      alpha: false,
      desynchronized: true,
    })
    if (!ctx) {
      throw new Error('Failed to get 2D context')
    }
    this.ctx = ctx

    // 创建智能帧缓冲（如果启用）
    if (this.config.enableFrameBuffer) {
      this.frameBuffer = new SmartFrameBuffer(
        this.config.targetLatency,
        this.config.maxLatency,
        this.config.maxBufferSize
      )
    }

    // 不在构造函数中初始化解码器，等待检测到实际的编解码器
    console.log('[FrameDecoder] Initialized, waiting for codec detection from first keyframe')
  }

  /**
   * 获取高精度时间戳
   */
  private now(): number {
    return this.config.usePerformanceNow ? performance.now() : Date.now()
  }

  /**
   * 初始化原生 WebCodecs 解码器（延迟配置，动态检测编解码器）
   */
  private async initNativeDecoder(codecInfo: CodecInfo): Promise<boolean> {
    this.debugInfo.decoderInitAttempted = true

    if (!('VideoDecoder' in window)) {
      console.log('[FrameDecoder] WebCodecs not available, using fallback')
      this.debugInfo.webCodecsAvailable = false
      this.debugInfo.lastError = 'WebCodecs not available'
      return false
    }
    this.debugInfo.webCodecsAvailable = true

    // 如果解码器已配置且编解码器匹配，无需重新初始化
    if (this.decoder && this.codecInfo && this.codecInfo.codec === codecInfo.codec) {
      return true
    }

    // 关闭旧解码器
    if (this.decoder) {
      try {
        this.decoder.close()
      } catch (e) {
        // 忽略关闭错误
      }
      this.decoder = null
    }

    try {
      this.decoder = new VideoDecoder({
        output: (frame) => {
          this.debugInfo.framesDecoded++
          this.scheduleRender(frame)
        },
        error: (e) => {
          console.error('[FrameDecoder] Decoder error:', e)
          this.debugInfo.lastError = `Decoder error: ${e}`
          // 重置解码器状态，下次将重新初始化
          this.useNativeDecoder = false
          this.codecInfo = null
          this.debugInfo.decoderInitSuccess = false
        },
      })

      const decoderConfig: VideoDecoderConfig = {
        codec: codecInfo.codec,
        optimizeForLatency: true,
      }

      // 不提供 AVCC description — 直接喂 Annex B 数据，让解码器自动从流中检测 SPS/PPS
      // 参考 ws-scrcpy 的做法

      // 检查浏览器是否支持此编解码器配置
      const support = await VideoDecoder.isConfigSupported(decoderConfig)
      if (!support.supported) {
        console.warn('[FrameDecoder] Codec not supported:', codecInfo.codec, support)
        this.debugInfo.lastError = `Codec not supported: ${codecInfo.codec}`
        return false
      }

      this.decoder.configure(decoderConfig)
      this.codecInfo = codecInfo
      this.useNativeDecoder = true
      this._timestamp = 0
      this.debugInfo.decoderInitSuccess = true
      console.log('[FrameDecoder] Native decoder initialized with codec:', codecInfo.codec)
      return true
    } catch (e) {
      console.warn('[FrameDecoder] Failed to init native decoder:', e)
      this.debugInfo.lastError = String(e)
      return false
    }
  }

  // 调试状态 (供外部查询)
  debugInfo = {
    webCodecsAvailable: false,
    decoderInitAttempted: false,
    decoderInitSuccess: false,
    codecString: '',
    spsFound: false,
    ppsFound: false,
    lastError: '',
    framesDecoded: 0,
  }

  /**
   * 从 H.264 帧中检测编解码器信息
   * 提取 codec string 用于 WebCodecs 解码器配置
   * 不构建 AVCC description — 直接喂 Annex B 数据，让解码器自动检测 SPS/PPS
   */
  private detectCodecInfo(frame: VideoFrame): CodecInfo | null {
    const data = new Uint8Array(frame.data)

    if (frame.frame_type !== 'keyframe') {
      return null
    }

    console.log(`[FrameDecoder] Analyzing keyframe, data length: ${data.length}`)
    // 打印前 50 字节的十六进制数据，用于调试
    const hexPrefix = Array.from(data.slice(0, 50)).map(b => b.toString(16).padStart(2, '0')).join(' ')
    console.log(`[FrameDecoder] Keyframe prefix: ${hexPrefix}`)

    // 查找所有 NAL 单元边界 (Annex B: 00 00 00 01 或 00 00 01 start code)
    let spsFound = false
    let ppsFound = false
    let profileIdc = 0
    let constraintIdc = 0
    let levelIdc = 0

    let i = 0
    let nalUnitsFound = 0
    while (i < data.length - 3) {
      let nalStartPos = -1
      let startCodeLength = 0
      
      // 检查 4 字节 start code: 00 00 00 01
      if (i + 3 < data.length && data[i] === 0x00 && data[i + 1] === 0x00 && data[i + 2] === 0x00 && data[i + 3] === 0x01) {
        nalStartPos = i + 4
        startCodeLength = 4
      }
      // 检查 3 字节 start code: 00 00 01
      else if (data[i] === 0x00 && data[i + 1] === 0x00 && data[i + 2] === 0x01) {
        nalStartPos = i + 3
        startCodeLength = 3
      }
      
      if (nalStartPos !== -1) {
        nalUnitsFound++
        const nalType = data[nalStartPos] & 0x1F
        console.log(`[FrameDecoder] Found NAL unit #${nalUnitsFound} at position ${nalStartPos}, type: ${nalType} (${this.getNalTypeName(nalType)})`)

        if (nalType === 7 && !spsFound) {
          // SPS: [nal_header:1][profile_idc:1][constraint_set_flags:1][level_idc:1]
          if (nalStartPos + 7 < data.length) {
            spsFound = true
            profileIdc = data[nalStartPos + 1]
            constraintIdc = data[nalStartPos + 2]
            levelIdc = data[nalStartPos + 3]
            console.log(`[FrameDecoder] Found SPS: profileIdc=0x${profileIdc.toString(16)}, constraint=0x${constraintIdc.toString(16)}, levelIdc=0x${levelIdc.toString(16)}`)
          } else {
            console.warn(`[FrameDecoder] SPS found but not enough data: ${data.length} bytes, need at least ${nalStartPos + 8} bytes`)
          }
        } else if (nalType === 8) {
          ppsFound = true
          console.log(`[FrameDecoder] Found PPS`)
        }

        // SPS/PPS 都找到就可以提前退出
        if (spsFound && ppsFound) {
          console.log(`[FrameDecoder] Found both SPS and PPS, exiting early`)
          break
        }

        i = nalStartPos + 1
      } else {
        i++
      }
    }

    this.debugInfo.spsFound = spsFound
    this.debugInfo.ppsFound = ppsFound

    console.log(`[FrameDecoder] SPS found: ${spsFound}, PPS found: ${ppsFound}, NAL units found: ${nalUnitsFound}`)

    if (!spsFound || !ppsFound) {
      console.warn('[FrameDecoder] SPS/PPS not found in keyframe')
      // 打印更多数据用于调试
      if (data.length > 100) {
        const hexData = Array.from(data.slice(0, 100)).map(b => b.toString(16).padStart(2, '0')).join(' ')
        console.log(`[FrameDecoder] Full keyframe data (first 100 bytes): ${hexData}`)
      }
      return null
    }

    // Build codec string: avc1.PPCCLL (WebCodecs requires 6 hex digits)
    // PP = profile_idc, CC = constraint_set_flags, LL = level_idc
    const profileHex = profileIdc.toString(16).padStart(2, '0').toUpperCase()
    const constraintHex = constraintIdc.toString(16).padStart(2, '0').toUpperCase()
    const levelHex = levelIdc.toString(16).padStart(2, '0').toUpperCase()
    const codec = `avc1.${profileHex}${constraintHex}${levelHex}`

    this.debugInfo.codecString = codec
    console.log(`[FrameDecoder] Codec: ${codec} (profile=0x${profileHex}, level=0x${levelHex})`)
    return { codec }
  }

  /**
   * 获取 NAL 单元类型的名称
   */
  private getNalTypeName(nalType: number): string {
    const nalTypes: { [key: number]: string } = {
      0: 'Unspecified',
      1: 'Coded slice of a non-IDR picture',
      2: 'Coded slice data partition A',
      3: 'Coded slice data partition B',
      4: 'Coded slice data partition C',
      5: 'Coded slice of an IDR picture',
      6: 'Supplemental enhancement information (SEI)',
      7: 'Sequence parameter set (SPS)',
      8: 'Picture parameter set (PPS)',
      9: 'Access unit delimiter',
      10: 'End of sequence',
      11: 'End of stream',
      12: 'Filler data',
      13: 'Sequence parameter set extension',
      14: 'Prefix NAL unit',
      15: 'Subset sequence parameter set',
      16: 'Depth parameter set',
      17: 'Coded slice of an auxiliary coded picture without partitioning',
      18: 'Coded slice extension',
      19: 'Coded slice extension for depth view components',
    }
    return nalTypes[nalType] || `Unknown (${nalType})`
  }

  /**
   * 检查帧是否应该被丢弃
   */
  private shouldDropFrame(frame: VideoFrame): boolean {
    if (!this.config.enableDropping) return false

    const frameAge = this.getFrameAge(frame)
    if (frameAge === null) return false

    if (frameAge > this.config.maxLatency) {
      this.stats.totalLate++
      return true
    }

    if (this.decodeQueueSize > this.maxDecodeQueueSize && frame.frame_type !== 'keyframe') {
      this.stats.totalDropped++
      return true
    }

    return false
  }

  private getFrameAge(frame: VideoFrame): number | null {
    if (!frame.timestamp) return null

    if (this._firstFrameServerTime === 0) {
      this._firstFrameServerTime = frame.timestamp
      this._firstFrameLocalTime = this.now()
    }

    const serverElapsed = frame.timestamp - this._firstFrameServerTime
    const localElapsed = this.now() - this._firstFrameLocalTime
    return localElapsed - serverElapsed * 1000
  }

  /**
   * 解码帧
   */
  async decode(frame: VideoFrame): Promise<void> {
    this.stats.totalReceived++

    // 检查是否应该丢弃
    if (this.shouldDropFrame(frame)) {
      return
    }

    // 如果是关键帧且解码器未初始化，尝试检测并初始化
    if (frame.frame_type === 'keyframe' && !this.useNativeDecoder) {
      const codecInfo = this.detectCodecInfo(frame)
      if (codecInfo) {
        const success = await this.initNativeDecoder(codecInfo)
        if (!success && !this._decoderInitFailed) {
          this._decoderInitFailed = true
          this._decoderInitFailReason = this.debugInfo.lastError || 'unknown'
          console.error(
            `[FrameDecoder] FATAL: VideoDecoder init failed! codec=${codecInfo.codec}, ` +
            `reason=${this._decoderInitFailReason}, ` +
            `debugInfo=${JSON.stringify(this.debugInfo)}`
          )
        }
      } else if (!this._decoderInitFailed && frame.frame_type === 'keyframe') {
        console.warn(
          `[FrameDecoder] Keyframe received but codec detection failed (SPS/PPS not found), ` +
          `data=${frame.data.byteLength} bytes, debugInfo=${JSON.stringify(this.debugInfo)}`
        )
      }
    }

    if (this.useNativeDecoder && this.decoder) {
      await this.decodeWithWebCodecs(frame)
    } else {
      if (this._decoderInitFailed) {
        if (this.stats.totalReceived <= 3 || this.stats.totalReceived % 300 === 0) {
          console.error(
            `[FrameDecoder] Dropping frame: decoder init failed (${this._decoderInitFailReason}), ` +
            `cannot decode H.264 as JPEG. Fix decoder init first!`
          )
        }
        return
      }
      this.decodeAsJPEG(frame)
    }
  }

  /**
   * 使用 WebCodecs 解码
   */
  private async decodeWithWebCodecs(frame: VideoFrame): Promise<void> {
    if (!this.decoder) return

    // 检查解码队列是否已满
    if (this.decoder.decodeQueueSize > this.maxDecodeQueueSize) {
      // 队列满时，丢弃非关键帧
      if (frame.frame_type !== 'keyframe') {
        this.stats.totalDropped++
        return
      }
    }

    try {
      const chunk = new EncodedVideoChunk({
        type: frame.frame_type === 'keyframe' ? 'key' : 'delta',
        timestamp: this._timestamp++,
        data: new Uint8Array(frame.data),
      })

      this.decoder.decode(chunk)
      this.stats.totalDecoded++
      this.decodeQueueSize = this.decoder.decodeQueueSize

      if (this.config.monitorStats) {
        const frameAge = this.getFrameAge(frame)
        if (frameAge !== null) {
          this.addLatencySample(frameAge)
        }
      }
    } catch (e) {
      console.warn('[FrameDecoder] Decode error:', e)
      // 解码错误可能表示配置问题，标记为需要重新初始化
      if (frame.frame_type === 'keyframe') {
        this.codecInfo = null
        this.useNativeDecoder = false
      }
    }
  }

  /**
   * 调度渲染（使用 RAF 同步）
   */
  private scheduleRender(frame: globalThis.VideoFrame): void {
    if (this.pendingFrame) {
      this.pendingFrame.close()
    }

    this.pendingFrame = frame

    if (this.rafId === null) {
      if (document.hidden) {
        this.rafId = window.setTimeout(() => {
          this.rafId = null
          this.renderPending()
        }, 33) as unknown as number
      } else {
        this.rafId = requestAnimationFrame(() => {
          this.rafId = null
          this.renderPending()
        })
      }
    }
  }

  /**
   * 渲染待渲染的帧
   */
  private renderPending(): void {
    this.rafId = null

    if (!this.pendingFrame) return

    const frame = this.pendingFrame
    this.pendingFrame = null

    this.renderFrame(frame)
    frame.close()
  }

  /**
   * 渲染解码后的帧
   */
  private renderFrame(frame: globalThis.VideoFrame): void {
    try {
      const canvas = this.canvas
      const ctx = this.ctx
      const frameW = frame.displayWidth || frame.width || canvas.width
      const frameH = frame.displayHeight || frame.height || canvas.height

      const objectFit = canvas.dataset.objectFit
      if (objectFit === 'contain' && frameW > 0 && frameH > 0) {
        const canvasW = canvas.width
        const canvasH = canvas.height
        const canvasRatio = canvasW / canvasH
        const frameRatio = frameW / frameH

        let drawW: number, drawH: number, drawX: number, drawY: number
        if (frameRatio > canvasRatio) {
          drawW = canvasW
          drawH = canvasW / frameRatio
          drawX = 0
          drawY = (canvasH - drawH) / 2
        } else {
          drawH = canvasH
          drawW = canvasH * frameRatio
          drawX = (canvasW - drawW) / 2
          drawY = 0
        }

        ctx.fillStyle = '#000'
        ctx.fillRect(0, 0, canvasW, canvasH)
        ctx.drawImage(frame as any, drawX, drawY, drawW, drawH)
      } else if (objectFit === 'cover' && frameW > 0 && frameH > 0) {
        const canvasW = canvas.width
        const canvasH = canvas.height
        const canvasRatio = canvasW / canvasH
        const frameRatio = frameW / frameH

        let drawW: number, drawH: number, drawX: number, drawY: number
        if (frameRatio > canvasRatio) {
          drawH = canvasH
          drawW = canvasH * frameRatio
          drawX = (canvasW - drawW) / 2
          drawY = 0
        } else {
          drawW = canvasW
          drawH = canvasW / frameRatio
          drawX = 0
          drawY = (canvasH - drawH) / 2
        }

        ctx.drawImage(frame as any, drawX, drawY, drawW, drawH)
      } else {
        ctx.drawImage(
          frame as any,
          0,
          0,
          canvas.width,
          canvas.height
        )
      }

      if (!this._hasRenderedFirstFrame) {
        this._hasRenderedFirstFrame = true
        if (this.onFirstRender) {
          this.onFirstRender()
        }
      }
    } catch (e) {
      console.error('[FrameDecoder] Render error:', e)
    }
  }

  /**
   * 作为 JPEG 解码（降级方案）
   */
  private decodeAsJPEG(frame: VideoFrame): void {
    // 使用 ImageBitmap 替代 img 元素，更高效
    createImageBitmap(new Blob([frame.data], { type: 'image/jpeg' }))
      .then(bitmap => {
        this.ctx.drawImage(bitmap, 0, 0, this.canvas.width, this.canvas.height)
        bitmap.close()
      })
      .catch(e => {
        console.error('[FrameDecoder] Failed to decode JPEG frame:', e)
      })
  }

  /**
   * 添加延迟样本
   */
  private addLatencySample(latency: number): void {
    this.latencySamples.push(latency)
    if (this.latencySamples.length > this.maxSamples) {
      this.latencySamples.shift()
    }

    // 更新 FPS
    const now = performance.now()
    this.frameTimestamps.push(now)
    if (this.frameTimestamps.length > 60) {
      this.frameTimestamps.shift()
    }
  }

  /**
   * 计算延迟统计
   */
  private calculateLatencyStats(): LatencyStats | null {
    if (this.latencySamples.length === 0) return null

    const sorted = [...this.latencySamples].sort((a, b) => a - b)
    const sum = sorted.reduce((a, b) => a + b, 0)

    return {
      min: sorted[0],
      max: sorted[sorted.length - 1],
      avg: sum / sorted.length,
      p50: sorted[Math.floor(sorted.length / 2)],
      p95: sorted[Math.floor(sorted.length * 0.95)],
      p99: sorted[Math.floor(sorted.length * 0.99)],
    }
  }

  /**
   * 计算 FPS
   */
  private calculateFPS(): number {
    if (this.frameTimestamps.length < 2) return 0

    const first = this.frameTimestamps[0]
    const last = this.frameTimestamps[this.frameTimestamps.length - 1]
    const duration = (last - first) / 1000 // 转换为秒

    if (duration <= 0) return 0

    return (this.frameTimestamps.length - 1) / duration
  }

  /**
   * 获取统计信息
   */
  getStats(): FrameStats {
    // 更新 FPS 和延迟统计
    this.stats.fps = this.calculateFPS()
    this.stats.latency = this.calculateLatencyStats()

    return { ...this.stats }
  }

  /**
   * 重置统计信息
   */
  resetStats(): void {
    this.stats = {
      totalReceived: 0,
      totalDecoded: 0,
      totalDropped: 0,
      totalLate: 0,
      fps: 0,
      latency: null,
    }
    this.latencySamples = []
    this.frameTimestamps = []
  }

  /**
   * 获取当前帧数据
   */
  getCurrentFrame(): ImageData | null {
    return this.ctx.getImageData(0, 0, this.canvas.width, this.canvas.height)
  }

  /**
   * 更新配置
   */
  updateConfig(config: Partial<FrameDecoderConfig>): void {
    this.config = { ...this.config, ...config }
  }

  /**
   * 刷新待渲染帧（页面从后台恢复时调用）
   * requestAnimationFrame 在后台停止，页面恢复后需要强制渲染
   */
  flushPendingFrame(): void {
    if (this.pendingFrame) {
      // 取消任何待处理的渲染调度
      if (this.rafId !== null) {
        cancelAnimationFrame(this.rafId)
        clearTimeout(this.rafId)
        this.rafId = null
      }
      this.renderPending()
    }
  }

  requestKeyFrame(): void {
    // Do NOT send empty EncodedVideoChunk to decoder — it causes decode errors.
    // Key frame requests are handled at the WebSocket level (send request_key_frame message to Agent)
  }

  /**
   * 销毁解码器
   */
  destroy(): void {
    // 取消待处理的渲染
    if (this.rafId !== null) {
      cancelAnimationFrame(this.rafId)
      clearTimeout(this.rafId)
      this.rafId = null
    }

    // 关闭待渲染的帧
    if (this.pendingFrame) {
      this.pendingFrame.close()
      this.pendingFrame = null
    }

    // 关闭解码器
    if (this.decoder) {
      this.decoder.close()
      this.decoder = null
    }
  }
}

/**
 * 智能帧缓冲 - 基于延迟的动态缓冲
 */
export class SmartFrameBuffer {
  private buffer: VideoFrame[] = []
  private readonly targetLatency: number
  private readonly maxLatency: number
  private readonly maxBufferSize: number

  // 统计
  private stats = {
    totalPushed: 0,
    totalDropped: 0,
    totalReturned: 0,
  }

  constructor(targetLatency: number = 30, maxLatency: number = 50, maxBufferSize: number = 4) {
    this.targetLatency = targetLatency
    this.maxLatency = maxLatency
    this.maxBufferSize = maxBufferSize
  }

  /**
   * 添加帧到缓冲
   * 返回 true 表示帧被接受，false 表示帧被丢弃
   */
  push(frame: VideoFrame): boolean {
    this.stats.totalPushed++

    const now = Date.now()
    const frameLatency = now - frame.timestamp

    // 丢弃超过最大延迟的帧
    if (frameLatency > this.maxLatency) {
      this.stats.totalDropped++
      return false
    }

    // 添加到缓冲
    this.buffer.push(frame)

    // 智能清理：保持缓冲区在目标延迟范围内
    this.pruneBuffer(now)

    // 限制缓冲区大小
    if (this.buffer.length > this.maxBufferSize) {
      // 移除最旧的帧
      this.buffer.shift()
    }

    return true
  }

  /**
   * 智能清理缓冲区
   */
  private pruneBuffer(now: number): void {
    // 从最旧的帧开始检查
    while (this.buffer.length > 1) {
      const oldest = this.buffer[0]
      const age = now - oldest.timestamp

      // 如果最旧的帧在目标延迟内，停止清理
      if (age <= this.targetLatency) {
        break
      }

      // 如果有多帧且最旧的帧超过目标延迟，丢弃它
      if (this.buffer.length > 1) {
        this.buffer.shift()
        this.stats.totalDropped++
      } else {
        // 只剩一帧时保留
        break
      }
    }
  }

  /**
   * 获取最新帧（不移除）
   */
  peek(): VideoFrame | undefined {
    return this.buffer[this.buffer.length - 1]
  }

  /**
   * 获取并移除最新帧
   */
  pop(): VideoFrame | undefined {
    const frame = this.buffer.pop()
    if (frame) {
      this.stats.totalReturned++
    }
    return frame
  }

  /**
   * 获取最适合渲染的帧
   * 策略：返回最新的、但不超过目标延迟太多的帧
   */
  getBestFrame(): VideoFrame | undefined {
    if (this.buffer.length === 0) return undefined

    const now = Date.now()

    // 检查最新帧
    const latest = this.buffer[this.buffer.length - 1]
    const latestAge = now - latest.timestamp

    // 如果最新帧在目标延迟内，直接返回
    if (latestAge <= this.targetLatency) {
      return this.buffer.pop()
    }

    // 如果最新帧超过目标延迟，但只有一帧，也返回
    if (this.buffer.length === 1) {
      return this.buffer.pop()
    }

    // 有多帧且最新帧较旧，跳过一些中间帧返回最新的
    // 保留最旧的一帧作为后备
    while (this.buffer.length > 1) {
      this.buffer.shift()
      this.stats.totalDropped++
    }

    return this.buffer.pop()
  }

  /**
   * 清空缓冲
   */
  clear(): void {
    this.buffer = []
  }

  /**
   * 获取缓冲大小
   */
  size(): number {
    return this.buffer.length
  }

  /**
   * 获取延迟（最新帧与当前时间的差）
   */
  getLatency(): number {
    const latest = this.peek()
    if (!latest) return 0
    return Date.now() - latest.timestamp
  }

  /**
   * 获取统计信息
   */
  getStats() {
    return {
      ...this.stats,
      bufferSize: this.buffer.length,
      latency: this.getLatency(),
      dropRate: this.stats.totalPushed > 0
        ? this.stats.totalDropped / this.stats.totalPushed
        : 0,
    }
  }

  /**
   * 重置统计
   */
  resetStats(): void {
    this.stats = {
      totalPushed: 0,
      totalDropped: 0,
      totalReturned: 0,
    }
  }
}

/**
 * Canvas 渲染器 - 直接渲染图像数据
 */
export class CanvasRenderer {
  private canvas: HTMLCanvasElement
  private ctx: CanvasRenderingContext2D

  constructor(canvas: HTMLCanvasElement) {
    this.canvas = canvas
    const ctx = canvas.getContext('2d', {
      alpha: false,
      desynchronized: true, // 提高性能
    })
    if (!ctx) {
      throw new Error('Failed to get 2D context')
    }
    this.ctx = ctx
  }

  /**
   * 渲染 JPEG 图像
   */
  async renderJPEG(data: ArrayBuffer): Promise<void> {
    const blob = new Blob([data], { type: 'image/jpeg' })
    const bitmap = await createImageBitmap(blob)

    this.ctx.drawImage(
      bitmap,
      0,
      0,
      this.canvas.width,
      this.canvas.height
    )

    bitmap.close()
  }

  /**
   * 渲染原始 RGBA 数据
   */
  renderRGBA(data: Uint8ClampedArray, width: number, height: number): void {
    const imageData = new ImageData(data, width, height)

    // 如果尺寸不匹配，需要缩放
    if (width !== this.canvas.width || height !== this.canvas.height) {
      // 创建临时 canvas
      const tempCanvas = document.createElement('canvas')
      tempCanvas.width = width
      tempCanvas.height = height
      const tempCtx = tempCanvas.getContext('2d')
      if (tempCtx) {
        tempCtx.putImageData(imageData, 0, 0)
        this.ctx.drawImage(tempCanvas, 0, 0, this.canvas.width, this.canvas.height)
      }
    } else {
      this.ctx.putImageData(imageData, 0, 0)
    }
  }

  /**
   * 清空画布
   */
  clear(): void {
    this.ctx.fillStyle = '#000'
    this.ctx.fillRect(0, 0, this.canvas.width, this.canvas.height)
  }

  /**
   * 获取当前帧
   */
  getCurrentFrame(): ImageData {
    return this.ctx.getImageData(0, 0, this.canvas.width, this.canvas.height)
  }

  /**
   * 转换为 Data URL
   */
  toDataURL(format: string = 'image/png', quality: number = 0.92): string {
    return this.canvas.toDataURL(format, quality)
  }
}

/**
 * 帧缓冲管理器 - 处理帧缓冲和同步
 */
export class FrameBuffer {
  private buffer: VideoFrame[] = []
  private maxSize: number

  constructor(maxSize: number = 3) {
    this.maxSize = maxSize
  }

  /**
   * 添加帧到缓冲
   */
  push(frame: VideoFrame): void {
    this.buffer.push(frame)

    // 超出最大数量，移除最旧的帧
    if (this.buffer.length > this.maxSize) {
      this.buffer.shift()
    }
  }

  /**
   * 获取最新帧
   */
  pop(): VideoFrame | undefined {
    return this.buffer.pop()
  }

  /**
   * 获取最新帧（不移除）
   */
  peek(): VideoFrame | undefined {
    return this.buffer[this.buffer.length - 1]
  }

  /**
   * 清空缓冲
   */
  clear(): void {
    this.buffer = []
  }

  /**
   * 获取缓冲大小
   */
  size(): number {
    return this.buffer.length
  }

  /**
   * 获取延迟（最新帧与当前时间的差）
   */
  getLatency(): number {
    const latest = this.peek()
    if (!latest) return 0
    return Date.now() - latest.timestamp
  }
}
