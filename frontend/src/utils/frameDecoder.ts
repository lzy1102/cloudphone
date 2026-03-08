/**
 * 帧解码器 - 解码视频帧并渲染到 Canvas
 */

import { VideoFrame } from './websocket'

export class FrameDecoder {
  private canvas: HTMLCanvasElement
  private ctx: CanvasRenderingContext2D
  private decoder: VideoDecoder | null = null
  private useNativeDecoder: boolean = false

  constructor(canvas: HTMLCanvasElement) {
    this.canvas = canvas
    const ctx = canvas.getContext('2d')
    if (!ctx) {
      throw new Error('Failed to get 2D context')
    }
    this.ctx = ctx

    // 尝试使用原生解码器
    this.initNativeDecoder()
  }

  /**
   * 初始化原生 WebCodecs 解码器
   */
  private async initNativeDecoder(): Promise<void> {
    if (!('VideoDecoder' in window)) {
      console.log('[FrameDecoder] WebCodecs not available, using fallback')
      return
    }

    try {
      this.decoder = new VideoDecoder({
        output: (frame) => {
          this.renderFrame(frame)
          frame.close()
        },
        error: (e) => {
          console.error('[FrameDecoder] Decoder error:', e)
        },
      })

      // 配置解码器
      this.decoder.configure({
        codec: 'avc1.42E01E', // H.264 Baseline
        optimizeForLatency: true,
      })

      this.useNativeDecoder = true
      console.log('[FrameDecoder] Native decoder initialized')
    } catch (e) {
      console.warn('[FrameDecoder] Failed to init native decoder:', e)
    }
  }

  /**
   * 解码帧
   */
  async decode(frame: VideoFrame): Promise<void> {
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

    const chunk = new EncodedVideoChunk({
      type: frame.frame_type === 'keyframe' ? 'key' : 'delta',
      timestamp: frame.timestamp * 1000, // 转换为微秒
      data: new Uint8Array(frame.data),
    })

    this.decoder.decode(chunk)
  }

  /**
   * 渲染解码后的帧
   */
  private renderFrame(frame: globalThis.VideoFrame): void {
    const ctx = this.ctx

    // 绘制到 canvas
    ctx.drawImage(
      frame as any,
      0,
      0,
      this.canvas.width,
      this.canvas.height
    )
  }

  /**
   * 作为 JPEG 解码（降级方案）
   */
  private decodeAsJPEG(frame: VideoFrame): void {
    const blob = new Blob([frame.data], { type: 'image/jpeg' })
    const url = URL.createObjectURL(blob)

    const img = new Image()

    img.onload = () => {
      this.ctx.drawImage(img, 0, 0, this.canvas.width, this.canvas.height)
      URL.revokeObjectURL(url)
    }

    img.onerror = () => {
      console.error('[FrameDecoder] Failed to decode JPEG frame')
      URL.revokeObjectURL(url)
    }

    img.src = url
  }

  /**
   * 获取当前帧数据
   */
  getCurrentFrame(): ImageData | null {
    return this.ctx.getImageData(0, 0, this.canvas.width, this.canvas.height)
  }

  /**
   * 销毁解码器
   */
  destroy(): void {
    if (this.decoder) {
      this.decoder.close()
      this.decoder = null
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
