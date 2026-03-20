/**
 * 帧解码器 - 解码视频帧并渲染到 Canvas
 * 优化版本：智能丢帧、低延迟渲染、性能监控
 */

import { VideoFrame } from './websocket'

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
  targetLatency: 30,
  maxLatency: 50,
  enableDropping: true,
  monitorStats: true,
  maxBufferSize: 4,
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

  // 解码队列管理
  private decodeQueueSize = 0
  private readonly maxDecodeQueueSize = 10

  // 帧缓冲集成
  private frameBuffer: SmartFrameBuffer | null = null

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
    if (!('VideoDecoder' in window)) {
      console.log('[FrameDecoder] WebCodecs not available, using fallback')
      return false
    }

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
          this.scheduleRender(frame)
        },
        error: (e) => {
          console.error('[FrameDecoder] Decoder error:', e)
          // 重置解码器状态，下次将重新初始化
          this.useNativeDecoder = false
          this.codecInfo = null
        },
      })

      const decoderConfig: VideoDecoderConfig = {
        codec: codecInfo.codec,
        optimizeForLatency: true,
      }

      // 添加 SPS/PPS description（如果有）
      if (codecInfo.description) {
        ;(decoderConfig as any).description = codecInfo.description
      }

      // 检查浏览器是否支持此编解码器配置
      const support = VideoDecoder.isConfigSupported(decoderConfig)
      if (!support.supported) {
        console.warn('[FrameDecoder] Codec not supported:', codecInfo.codec, support)
        return false
      }

      this.decoder.configure(decoderConfig)
      this.codecInfo = codecInfo
      this.useNativeDecoder = true
      console.log('[FrameDecoder] Native decoder initialized with codec:', codecInfo.codec)
      return true
    } catch (e) {
      console.warn('[FrameDecoder] Failed to init native decoder:', e)
      return false
    }
  }

  /**
   * 从 H.264 帧中检测编解码器信息
   * 尝试提取 SPS/PPS 用于更精确的解码器配置
   */
  private detectCodecInfo(frame: VideoFrame): CodecInfo | null {
    const data = new Uint8Array(frame.data)

    // 默认 H.264 Baseline Profile Level 3.0 (兼容性最好)
    const codec = 'avc1.42E01E'

    // 尝试从关键帧中提取 SPS/PPS
    if (frame.frame_type === 'keyframe') {
      let sps: Uint8Array | null = null
      let pps: Uint8Array | null = null

      // 查找 NAL 单元 (以 0x00000001 开头)
      for (let i = 0; i < data.length - 4; i++) {
        if (data[i] === 0x00 && data[i + 1] === 0x00 && data[i + 2] === 0x00 && data[i + 3] === 0x01) {
          const nalType = data[i + 4] & 0x1F

          if (nalType === 7) {
            // SPS (Sequence Parameter Set)
            const start = i
            let end = start + 4
            while (end < data.length - 4) {
              if (data[end] === 0x00 && data[end + 1] === 0x00 && data[end + 2] === 0x00 && data[end + 3] === 0x01) {
                break
              }
              end++
            }
            sps = data.slice(start, end)
          } else if (nalType === 8) {
            // PPS (Picture Parameter Set)
            const start = i
            let end = start + 4
            while (end < data.length - 4) {
              if (data[end] === 0x00 && data[end + 1] === 0x00 && data[end + 2] === 0x00 && data[end + 3] === 0x01) {
                break
              }
              end++
            }
            pps = data.slice(start, end)
          }
        }

        if (sps && pps) break
      }

      if (sps && pps) {
        // 组合 SPS + PPS 作为 decoder description
        const description = new Uint8Array(sps.length + pps.length)
        description.set(sps, 0)
        description.set(pps, sps.length)

        console.log('[FrameDecoder] Extracted SPS/PPS from keyframe')
        return { codec, description }
      }
    }

    // 返回默认配置（无 description）
    return { codec }
  }

  /**
   * 检查帧是否应该被丢弃
   */
  private shouldDropFrame(frame: VideoFrame): boolean {
    if (!this.config.enableDropping) return false

    const now = this.now()
    const frameAge = now - frame.timestamp

    // 丢弃超过最大延迟的帧
    if (frameAge > this.config.maxLatency) {
      this.stats.totalLate++
      return true
    }

    // 解码队列管理：如果队列太满，丢弃非关键帧
    if (this.decodeQueueSize > this.maxDecodeQueueSize && frame.frame_type !== 'keyframe') {
      this.stats.totalDropped++
      return true
    }

    return false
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
        await this.initNativeDecoder(codecInfo)
      }
    }

    if (this.useNativeDecoder && this.decoder) {
      await this.decodeWithWebCodecs(frame)
    } else {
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
        timestamp: frame.timestamp * 1000, // 转换为微秒
        data: new Uint8Array(frame.data),
      })

      this.decoder.decode(chunk)
      this.stats.totalDecoded++
      this.decodeQueueSize = this.decoder.decodeQueueSize

      // 记录延迟样本（使用高精度时间戳）
      if (this.config.monitorStats) {
        const latency = this.now() - frame.timestamp
        this.addLatencySample(latency)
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
    // 如果有待渲染的帧，先关闭它
    if (this.pendingFrame) {
      this.pendingFrame.close()
    }

    this.pendingFrame = frame

    // 如果没有调度渲染，请求动画帧
    if (this.rafId === null) {
      this.rafId = requestAnimationFrame(() => {
        this.renderPending()
      })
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
      // 直接绘制到 canvas
      this.ctx.drawImage(
        frame as any,
        0,
        0,
        this.canvas.width,
        this.canvas.height
      )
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
   * 销毁解码器
   */
  destroy(): void {
    // 取消待处理的渲染
    if (this.rafId !== null) {
      cancelAnimationFrame(this.rafId)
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
