/**
 * 延迟跟踪器 - 监控视频流各阶段延迟
 * 用于性能分析和优化验证
 */

/**
 * 延迟标记
 */
export interface LatencyMark {
  name: string
  timestamp: number
  frameId?: string
}

/**
 * 延迟阶段
 */
export interface LatencyStage {
  name: string
  duration: number  // ms
  percentage: number
}

/**
 * 延迟分解
 */
export interface LatencyBreakdown {
  total: number
  stages: LatencyStage[]
  encoding?: number      // 采集到编码完成
  transmission?: number  // 编码完成到接收
  decoding?: number      // 接收到解码完成
  rendering?: number     // 解码完成到渲染完成
}

/**
 * 统计数据
 */
export interface LatencyStats {
  min: number
  max: number
  avg: number
  median: number
  p90: number
  p95: number
  p99: number
  samples: number
}

/**
 * 帧时间戳
 */
export interface FrameTimestamps {
  frameId: string
  captured: number     // 采集时间
  encoded?: number     // 编码完成时间
  sent?: number        // 发送时间
  received?: number    // 接收时间
  decoded?: number     // 解码完成时间
  rendered?: number    // 渲染完成时间
}

/**
 * 延迟跟踪器配置
 */
export interface LatencyTrackerConfig {
  maxSamples: number
  enableLogging: boolean
  logInterval: number
}

const DEFAULT_CONFIG: LatencyTrackerConfig = {
  maxSamples: 1000,
  enableLogging: true,
  logInterval: 5000, // 5秒
}

/**
 * 延迟跟踪器
 */
export class LatencyTracker {
  private config: LatencyTrackerConfig
  private frames: Map<string, FrameTimestamps> = new Map()
  private completedSamples: number[] = []
  private stageSamples: Map<string, number[]> = new Map()
  private logTimer: ReturnType<typeof setInterval> | null = null

  // 实时统计
  private currentFrameId: string | null = null
  private frameCounter = 0

  constructor(config?: Partial<LatencyTrackerConfig>) {
    this.config = { ...DEFAULT_CONFIG, ...config }

    if (this.config.enableLogging) {
      this.startLogging()
    }
  }

  /**
   * 生成唯一帧ID
   */
  private generateFrameId(): string {
    return `frame_${Date.now()}_${this.frameCounter++}`
  }

  /**
   * 开始跟踪新帧
   */
  startFrame(): string {
    const frameId = this.generateFrameId()
    this.currentFrameId = frameId

    const timestamps: FrameTimestamps = {
      frameId,
      captured: performance.now(),
    }

    this.frames.set(frameId, timestamps)

    return frameId
  }

  /**
   * 标记编码完成
   */
  markEncoded(frameId?: string): void {
    const id = frameId || this.currentFrameId
    if (!id) return

    const frame = this.frames.get(id)
    if (frame) {
      frame.encoded = performance.now()
    }
  }

  /**
   * 标记发送
   */
  markSent(frameId?: string): void {
    const id = frameId || this.currentFrameId
    if (!id) return

    const frame = this.frames.get(id)
    if (frame) {
      frame.sent = performance.now()
    }
  }

  /**
   * 标记接收
   */
  markReceived(frameId: string): void {
    const frame = this.frames.get(frameId)
    if (frame) {
      frame.received = performance.now()
    }
  }

  /**
   * 标记解码完成
   */
  markDecoded(frameId?: string): void {
    const id = frameId || this.currentFrameId
    if (!id) return

    const frame = this.frames.get(id)
    if (frame) {
      frame.decoded = performance.now()
    }
  }

  /**
   * 标记渲染完成并计算延迟
   */
  markRendered(frameId?: string): LatencyBreakdown | null {
    const id = frameId || this.currentFrameId
    if (!id) return null

    const frame = this.frames.get(id)
    if (!frame) return null

    frame.rendered = performance.now()

    // 计算延迟分解
    const breakdown = this.calculateBreakdown(frame)

    // 记录样本
    if (breakdown.total > 0) {
      this.completedSamples.push(breakdown.total)
      if (this.completedSamples.length > this.config.maxSamples) {
        this.completedSamples.shift()
      }

      // 记录各阶段延迟
      if (breakdown.encoding !== undefined) {
        this.addStageSample('encoding', breakdown.encoding)
      }
      if (breakdown.transmission !== undefined) {
        this.addStageSample('transmission', breakdown.transmission)
      }
      if (breakdown.decoding !== undefined) {
        this.addStageSample('decoding', breakdown.decoding)
      }
      if (breakdown.rendering !== undefined) {
        this.addStageSample('rendering', breakdown.rendering)
      }
    }

    // 清理旧帧数据
    if (this.frames.size > 100) {
      const keys = Array.from(this.frames.keys()).slice(0, 50)
      keys.forEach(key => this.frames.delete(key))
    }

    return breakdown
  }

  /**
   * 计算延迟分解
   */
  private calculateBreakdown(frame: FrameTimestamps): LatencyBreakdown {
    const stages: LatencyStage[] = []
    let total = 0

    // 编码延迟
    let encoding: number | undefined
    if (frame.encoded !== undefined) {
      encoding = frame.encoded - frame.captured
      stages.push({
        name: 'encoding',
        duration: encoding,
        percentage: 0,
      })
      total += encoding
    }

    // 传输延迟
    let transmission: number | undefined
    if (frame.sent !== undefined && frame.received !== undefined) {
      transmission = frame.received - frame.sent
      stages.push({
        name: 'transmission',
        duration: transmission,
        percentage: 0,
      })
      total += transmission
    } else if (frame.received !== undefined && frame.encoded !== undefined) {
      // 如果没有发送时间，使用编码到接收的时间
      transmission = frame.received - frame.encoded
      stages.push({
        name: 'transmission',
        duration: transmission,
        percentage: 0,
      })
      total += transmission
    }

    // 解码延迟
    let decoding: number | undefined
    if (frame.decoded !== undefined && frame.received !== undefined) {
      decoding = frame.decoded - frame.received
      stages.push({
        name: 'decoding',
        duration: decoding,
        percentage: 0,
      })
      total += decoding
    }

    // 渲染延迟
    let rendering: number | undefined
    if (frame.rendered !== undefined && frame.decoded !== undefined) {
      rendering = frame.rendered - frame.decoded
      stages.push({
        name: 'rendering',
        duration: rendering,
        percentage: 0,
      })
      total += rendering
    }

    // 计算百分比
    stages.forEach(stage => {
      stage.percentage = total > 0 ? (stage.duration / total) * 100 : 0
    })

    // 计算端到端延迟
    let e2e = 0
    if (frame.rendered !== undefined) {
      e2e = frame.rendered - frame.captured
    }

    return {
      total: e2e,
      stages,
      encoding,
      transmission,
      decoding,
      rendering,
    }
  }

  /**
   * 添加阶段样本
   */
  private addStageSample(stage: string, duration: number): void {
    if (!this.stageSamples.has(stage)) {
      this.stageSamples.set(stage, [])
    }

    const samples = this.stageSamples.get(stage)!
    samples.push(duration)

    // 限制样本数量
    if (samples.length > this.config.maxSamples) {
      samples.shift()
    }
  }

  /**
   * 计算统计数据
   */
  calculateStats(samples: number[]): LatencyStats {
    if (samples.length === 0) {
      return {
        min: 0,
        max: 0,
        avg: 0,
        median: 0,
        p90: 0,
        p95: 0,
        p99: 0,
        samples: 0,
      }
    }

    const sorted = [...samples].sort((a, b) => a - b)
    const sum = sorted.reduce((a, b) => a + b, 0)

    return {
      min: sorted[0],
      max: sorted[sorted.length - 1],
      avg: sum / sorted.length,
      median: sorted[Math.floor(sorted.length / 2)],
      p90: sorted[Math.floor(sorted.length * 0.9)],
      p95: sorted[Math.floor(sorted.length * 0.95)],
      p99: sorted[Math.floor(sorted.length * 0.99)],
      samples: sorted.length,
    }
  }

  /**
   * 获取总体延迟统计
   */
  getOverallStats(): LatencyStats {
    return this.calculateStats(this.completedSamples)
  }

  /**
   * 获取各阶段统计
   */
  getStageStats(): Map<string, LatencyStats> {
    const result = new Map<string, LatencyStats>()

    this.stageSamples.forEach((samples, stage) => {
      result.set(stage, this.calculateStats(samples))
    })

    return result
  }

  /**
   * 获取最新延迟分解
   */
  getLatestBreakdown(): LatencyBreakdown | null {
    // 找最近完成的帧
    let latest: FrameTimestamps | null = null
    let latestTime = 0

    this.frames.forEach(frame => {
      if (frame.rendered !== undefined && frame.rendered > latestTime) {
        latest = frame
        latestTime = frame.rendered
      }
    })

    return latest ? this.calculateBreakdown(latest) : null
  }

  /**
   * 获取摘要
   */
  getSummary(): {
    overall: LatencyStats
    stages: Map<string, LatencyStats>
    latest: LatencyBreakdown | null
    targetMet: boolean
    targetMetRate: number
  } {
    const overall = this.getOverallStats()
    const stages = this.getStageStats()
    const latest = this.getLatestBreakdown()

    // 计算目标达成率 (假设目标是 50ms)
    const targetMetCount = this.completedSamples.filter(s => s < 50).length
    const targetMetRate = this.completedSamples.length > 0
      ? (targetMetCount / this.completedSamples.length) * 100
      : 0

    return {
      overall,
      stages,
      latest,
      targetMet: overall.median < 50,
      targetMetRate,
    }
  }

  /**
   * 启动日志输出
   */
  private startLogging(): void {
    this.logTimer = setInterval(() => {
      const summary = this.getSummary()

      console.group('[LatencyTracker] 性能摘要')
      console.log(`端到端延迟 (ms):`, {
        min: summary.overall.min.toFixed(2),
        avg: summary.overall.avg.toFixed(2),
        median: summary.overall.median.toFixed(2),
        p95: summary.overall.p95.toFixed(2),
        p99: summary.overall.p99.toFixed(2),
      })

      console.log('各阶段延迟 (ms):')
      summary.stages.forEach((stats, stage) => {
        console.log(`  ${stage}:`, {
          avg: stats.avg.toFixed(2),
          p95: stats.p95.toFixed(2),
        })
      })

      console.log(`目标达成率 (<50ms): ${summary.targetMetRate.toFixed(1)}%`)

      if (summary.latest) {
        console.log('最新帧延迟分解:')
        summary.latest.stages.forEach(stage => {
          console.log(`  ${stage.name}: ${stage.duration.toFixed(2)}ms (${stage.percentage.toFixed(1)}%)`)
        })
        console.log(`  总计: ${summary.latest.total.toFixed(2)}ms`)
      }

      console.groupEnd()
    }, this.config.logInterval)
  }

  /**
   * 停止日志输出
   */
  stopLogging(): void {
    if (this.logTimer) {
      clearInterval(this.logTimer)
      this.logTimer = null
    }
  }

  /**
   * 重置所有统计数据
   */
  reset(): void {
    this.frames.clear()
    this.completedSamples = []
    this.stageSamples.clear()
    this.frameCounter = 0
    this.currentFrameId = null
  }

  /**
   * 导出数据（用于分析）
   */
  exportData(): {
    samples: number[]
    stages: Record<string, number[]>
    summary: any
  } {
    const stages: Record<string, number[]> = {}
    this.stageSamples.forEach((samples, stage) => {
      stages[stage] = [...samples]
    })

    return {
      samples: [...this.completedSamples],
      stages,
      summary: this.getSummary(),
    }
  }
}

/**
 * 单例延迟跟踪器
 */
let globalTracker: LatencyTracker | null = null

export function getLatencyTracker(config?: Partial<LatencyTrackerConfig>): LatencyTracker {
  if (!globalTracker) {
    globalTracker = new LatencyTracker(config)
  }
  return globalTracker
}

export function resetLatencyTracker(): void {
  if (globalTracker) {
    globalTracker.reset()
  }
}
