# CloudPhone 前端视频流延迟优化方案

> 目标：视频延迟 < 50ms
> 分析日期：2026-03-17

## 1. 当前架构分析

### 1.1 完整视频流链路

```
Android Device (scrcpy-server)
    ↓ H.264 编码帧
Agent (Python) - ScrcpyClient
    ↓ aiohttp WebSocket
Stream Server (Go) - Hub 中转
    ↓ WebSocket (Binary)
Frontend (Vue 3) - WebCodecs/Canvas 渲染
    ↓
用户浏览器显示
```

### 1.2 当前实现的延迟来源

#### 1.2.1 编码延迟 (Android 端)
- **位置**: `agent/stream/scrcpy.py:ScrcpyConfig`
- **当前配置**:
  - `max_fps = 30` (33.3ms/帧)
  - `bit_rate = 4_000_000` (4 Mbps)
  - `codec = H264`
  - `max_size = 1080`
- **问题**: 使用默认编码配置，未针对低延迟优化

#### 1.2.2 网络传输延迟 (Agent -> Stream Server)
- **位置**: `agent/stream/stream_client.py:StreamServerClient`
- **当前实现**:
  - 使用 `aiohttp.ClientWebSocketResponse`
  - `max_msg_size=10MB` (可能导致缓冲)
  - `heartbeat=30` (心跳间隔较长)
- **问题**:
  - 使用 `await conn.websocket.send_bytes(message)` 同步发送
  - 帧数据在发送前完全序列化
  - 没有帧丢弃策略（缓冲积压）

#### 1.2.3 中转延迟 (Stream Server)
- **位置**: `api-gateway/internal/stream/handler.go`
- **当前实现**:
  - WebSocket `ReadBufferSize` / `WriteBufferSize` = 1MB
  - 使用 channel 缓冲: `Send: make(chan []byte, 256)`
  - 每 30s 发送 PingMessage
- **问题**:
  - 大缓冲区可能导致数据积压
  - channel 缓冲过大，可能有多达 256 帧积压
  - 转发路径: `agentReadPump -> RouteToUser -> userWritePump`

#### 1.2.4 前端解码延迟 (Browser)
- **位置**: `frontend/src/utils/frameDecoder.ts:FrameDecoder`
- **当前实现**:
  - WebCodecs: `VideoDecoder` with `optimizeForLatency: true`
  - Canvas: `2D context` with `desynchronized: true`
- **问题**:
  - 降级方案使用 JPEG (性能差)
  - 解码后直接 `drawImage` (无帧同步)
  - 缺少关键帧请求机制

#### 1.2.5 渲染延迟 (Browser)
- **位置**: `frontend/src/components/DeviceStreamPlayer.vue`
- **当前实现**:
  - 使用 `requestAnimationFrame` 隐式同步
  - 帧缓冲: `FrameBuffer` 最大 3 帧
  - 延迟计算: `Date.now() - frame.timestamp`
- **问题**:
  - 没有主动丢帧策略
  - Canvas 渲染可能阻塞主线程

### 1.3 延迟链路估算

| 阶段 | 估算延迟 | 说明 |
|------|----------|------|
| 编码 (scrcpy) | 10-20ms | H.264 编码器延迟 |
| 传输 (Agent->Stream) | 5-15ms | 局域网/内网 |
| 中转 (Stream Server) | 1-5ms | 内存转发 |
| 传输 (Stream->Browser) | 10-30ms | 公网/CDN |
| 解码 (WebCodecs) | 5-15ms | 浏览器解码 |
| 渲染 (Canvas) | 0-16ms | 显示同步 |
| **总计** | **31-101ms** | 超出目标 |

---

## 2. 优化方案

### 2.1 编码层优化 (Android/Scrcpy)

#### 优化项 1.1: 调整编码参数

```python
# agent/stream/scrcpy.py - ScrcpyConfig
@dataclass
class ScrcpyConfig:
    max_size: int = 720  # 降低: 1080 -> 720 (减少数据量)
    bit_rate: int = 2_000_000  # 降低: 4Mbps -> 2Mbps
    max_fps: int = 60  # 提高: 30 -> 60 (更流畅)
    codec: ScrcpyCodec = ScrcpyCodec.H264
    crop: Optional[str] = None
    lock_video_orientation: Optional[int] = None
    control: bool = True

    # 新增低延迟参数
    profile: str = "baseline"  # 使用 baseline profile
    level: str = "3.1"  # 降低 level
    i_frame_interval: int = 15  # 降低: 60 -> 15 (更频繁的关键帧)
```

**预期收益**: 编码延迟减少 5-10ms

#### 优化项 1.2: 添加实时编码配置

```python
# 新增配置选项
@dataclass
class LowLatencyConfig:
    """低延迟配置"""
    enable: bool = True
    target_latency_ms: int = 30
    adaptive_bitrate: bool = True  # 根据网络状况动态调整
    min_bitrate: int = 1_000_000
    max_bitrate: int = 8_000_000
```

### 2.2 传输层优化 (Agent)

#### 优化项 2.1: 实现帧发送策略

```python
# agent/stream/stream_client.py
class FrameSendStrategy(Enum):
    """帧发送策略"""
    ALL = "all"  # 发送所有帧
    DROP_LATE = "drop_late"  # 丢弃延迟帧
    KEYFRAME_ONLY = "keyframe_only"  # 仅关键帧
    ADAPTIVE = "adaptive"  # 自适应

@dataclass
class StreamConnection:
    # ... 现有字段 ...
    send_strategy: FrameSendStrategy = FrameSendStrategy.ADAPTIVE
    max_latency_ms: int = 50  # 超过此延迟的帧将被丢弃
    last_send_time: float = 0
```

#### 优化项 2.2: 优化 WebSocket 发送

```python
# 使用二进制分块发送，减少内存占用
async def send_frame_chunked(
    websocket: aiohttp.ClientWebSocketResponse,
    frame_data: bytes,
    chunk_size: int = 64 * 1024  # 64KB chunks
):
    """分块发送帧数据"""
    for i in range(0, len(frame_data), chunk_size):
        chunk = frame_data[i:i + chunk_size]
        await websocket.send_bytes(chunk)
```

**预期收益**: 传输延迟减少 5-10ms

### 2.3 中转层优化 (Stream Server)

#### 优化项 3.1: 减少缓冲区大小

```go
// api-gateway/internal/stream/handler.go
var upgrader = websocket.Upgrader{
    ReadBufferSize:  64 * 1024,  // 降低: 1MB -> 64KB
    WriteBufferSize: 64 * 1024,  // 降低: 1MB -> 64KB
    CheckOrigin: func(r *http.Request) bool {
        return true
    },
}
```

#### 优化项 3.2: 减少通道缓冲

```go
// api-gateway/internal/stream/handler.go
// 创建用户连接
userConn := &UserConnection{
    ID:         generateConnID("user"),
    UserID:     claims.UserID,
    Conn:       &wsConnWrapper{conn: conn},
    Send:       make(chan []byte, 3),  // 降低: 256 -> 3
    LastActive: time.Now(),
}

// 创建 Agent 连接
agentConn := &AgentConnection{
    ID:         generateConnID("agent"),
    AgentID:    claims.AgentID,
    Conn:       &wsConnWrapper{conn: conn},
    Send:       make(chan []byte, 3),  // 降低: 1024 -> 3
    LastActive: time.Now(),
}
```

#### 优化项 3.3: 实现零拷贝转发

```go
// 新增: 零拷贝消息转发
func (h *Handler) agentReadPumpZeroCopy(session *Session, agentConn *AgentConnection) {
    defer func() {
        h.hub.DisconnectAgent(session.ID)
        agentConn.Conn.Close()
    }()

    conn := agentConn.Conn.(*wsConnWrapper).conn

    for {
        // 直接读取并写入，无需中间缓冲
        messageType, data, err := conn.ReadMessage()
        if err != nil {
            break
        }

        agentConn.LastActive = time.Now()
        h.hub.RecordBytesReceived(len(data))

        // 直接转发，零拷贝
        if session.UserConn != nil {
            userConn := session.UserConn.Conn.(*wsConnWrapper).conn
            if err := userConn.WriteMessage(messageType, data); err != nil {
                // 处理错误
            }
        }
    }
}
```

**预期收益**: 中转延迟减少 2-5ms

### 2.4 解码层优化 (Frontend)

#### 优化项 4.1: 优化 WebCodecs 配置

```typescript
// frontend/src/utils/frameDecoder.ts
private async initNativeDecoder(): Promise<void> {
    if (!('VideoDecoder' in window)) {
        return
    }

    try {
        this.decoder = new VideoDecoder({
            output: (frame) => {
                this.renderFrameImmediate(frame)
                frame.close()
            },
            error: (e) => {
                console.error('[FrameDecoder] Decoder error:', e)
            },
        })

        // 优化配置
        this.decoder.configure({
            codec: 'avc1.42E01E', // H.264 Baseline
            optimizeForLatency: true,  // 已有
            // 新增优化参数
            hardwareAcceleration: 'prefer-hardware',
        })

        this.useNativeDecoder = true
    } catch (e) {
        console.warn('[FrameDecoder] Failed to init native decoder:', e)
    }
}
```

#### 优化项 4.2: 实现智能丢帧策略

```typescript
// frontend/src/utils/frameDecoder.ts
class SmartFrameBuffer {
    private buffer: VideoFrame[] = []
    private targetLatency: number = 30  // 目标延迟 30ms
    private maxLatency: number = 50     // 最大延迟 50ms

    push(frame: VideoFrame): boolean {
        const now = Date.now()
        const frameLatency = now - frame.timestamp

        // 丢弃过时的帧
        if (frameLatency > this.maxLatency) {
            return false  // 丢弃
        }

        this.buffer.push(frame)

        // 丢弃多余帧，保持目标延迟
        while (this.buffer.length > 2) {
            const oldest = this.buffer[0]
            const oldestLatency = now - oldest.timestamp
            if (oldestLatency > this.targetLatency) {
                this.buffer.shift()  // 丢弃旧帧
            } else {
                break
            }
        }

        return true
    }
}
```

#### 优化项 4.3: 使用 OffscreenCanvas

```typescript
// frontend/src/utils/frameDecoder.ts
export class OffscreenFrameDecoder {
    private canvas: HTMLCanvasElement
    private offscreen: OffscreenCanvas | null = null
    private ctx: OffscreenCanvasRenderingContext2D | null = null
    private worker: Worker | null = null

    constructor(canvas: HTMLCanvasElement) {
        this.canvas = canvas

        // 尝试使用 OffscreenCanvas
        if ('OffscreenCanvas' in window) {
            this.offscreen = this.canvas.transferControlToOffscreen()
            this.ctx = this.offscreen.getContext('2d', {
                alpha: false,
                desynchronized: true,
            })

            // 使用 Web Worker 进行渲染
            this.worker = new Worker(new URL('./frameWorker.ts', import.meta.url))
            this.worker.postMessage({
                type: 'init',
                canvas: this.offscreen
            }, [this.offscreen])
        }
    }
}
```

**预期收益**: 解码延迟减少 5-10ms

### 2.5 渲染层优化 (Frontend)

#### 优化项 5.1: 优化 Canvas 渲染

```typescript
// frontend/src/utils/frameDecoder.ts
private renderFrameImmediate(frame: globalThis.VideoFrame): void {
    if (!this.ctx) return

    // 使用 requestAnimationFrame 同步到显示刷新
    requestAnimationFrame(() => {
        this.ctx!.drawImage(
            frame as any,
            0, 0,
            this.canvas.width,
            this.canvas.height
        )
    })
}
```

#### 优化项 5.2: 添加延迟监控

```typescript
// frontend/src/components/DeviceStreamPlayer.vue
class LatencyMonitor {
    private samples: number[] = []
    private maxSamples = 60

    add(latency: number) {
        this.samples.push(latency)
        if (this.samples.length > this.maxSamples) {
            this.samples.shift()
        }
    }

    getStats() {
        if (this.samples.length === 0) return null

        const sorted = [...this.samples].sort((a, b) => a - b)
        return {
            min: sorted[0],
            max: sorted[sorted.length - 1],
            avg: sorted.reduce((a, b) => a + b, 0) / sorted.length,
            p50: sorted[Math.floor(sorted.length / 2)],
            p95: sorted[Math.floor(sorted.length * 0.95)],
            p99: sorted[Math.floor(sorted.length * 0.99)],
        }
    }
}
```

**预期收益**: 渲染延迟减少 3-5ms

### 2.6 协议层优化

#### 优化项 6.1: 优先使用 WebRTC

当前架构支持 WebRTC，但需要确保优先使用：

```typescript
// frontend/src/utils/deviceConnection.ts
export interface DeviceConnectionOptions {
    deviceId: string
    token: string
    protocol?: Protocol
    webrtcTimeout?: number
    websocketUrl?: string
    preferWebRTC: boolean  // 确保 = true (默认)
    // ...
}
```

WebRTC 优势:
- P2P 直连，绕过服务器中转
- UDP 传输，低延迟
- 自适应码率

#### 优化项 6.2: 优化 SDP 协商

```typescript
// frontend/src/utils/webrtc.ts
private async createPeerConnection(): Promise<void> {
    const config: RTCConfiguration = {
        iceServers: this.options.iceServers || DEFAULT_ICE_SERVERS,
        iceTransportPolicy: 'all',
        bundlePolicy: 'max-bundle',  // 已有
        // 新增优化
        rtcpMuxPolicy: 'require',
    }

    this.pc = new RTCPeerConnection(config)
    // ...
}

// 优化 Answer SDP
private async optimizeAnswer(answer: RTCSessionDescriptionInit): Promise<void> {
    let sdp = answer.sdp!

    // 强制使用低延迟编解码器
    sdp = sdp.replace(/a=fmtp:\d+ (.*)/g, (match, params) => {
        // 添加低延迟参数
        return match + ';x-google-min-bitrate=3000;x-google-max-bitrate=3000'
    })

    // 限制分辨率
    sdp = sdp.replace(/a=imageattr:[\d]+ send/,(.*)/g, (match, attrs) => {
        return `a=imageattr:${this.pc!.localDescription!.sdp!.match(/mid:([\d]+)/)?.[1]} send [x=720,y=1280]`
    })

    answer.sdp = sdp
}
```

**预期收益**: WebRTC 场景下延迟减少 10-20ms

---

## 3. 实施优先级

| 优先级 | 优化项 | 预期收益 | 实施难度 | 位置 |
|--------|--------|----------|----------|------|
| P0 | 减少通道缓冲 (3.2) | 5-10ms | 低 | Stream Server |
| P0 | 实现智能丢帧 (4.2) | 5-15ms | 中 | Frontend |
| P0 | 调整编码参数 (1.1) | 5-10ms | 低 | Agent |
| P1 | 减少缓冲区大小 (3.1) | 2-5ms | 低 | Stream Server |
| P1 | 帧发送策略 (2.1) | 5-10ms | 中 | Agent |
| P1 | OffscreenCanvas (4.3) | 3-8ms | 高 | Frontend |
| P2 | 零拷贝转发 (3.3) | 2-5ms | 中 | Stream Server |
| P2 | WebRTC 优化 (6.1, 6.2) | 10-20ms | 中 | Frontend |
| P3 | 自适应码率 (1.2, 2.2) | 5-10ms | 高 | Agent/Frontend |

**总预期收益**: P0+P1 优化后，延迟可降低至 **20-40ms**

---

## 4. 监控指标

需要添加以下监控指标来验证优化效果:

1. **端到端延迟**: 从帧采集到显示的时间
2. **各阶段延迟分解**: 编码、传输、解码、渲染
3. **帧率稳定性**: 实际 FPS vs 目标 FPS
4. **丢帧率**: 主动丢弃 vs 网络丢失
5. **码率动态**: 自适应码率调整
6. **缓冲区使用**: Channel 深度使用情况

```typescript
// frontend/src/utils/latencyTracker.ts
export class LatencyTracker {
    private metrics = {
        capture: 0,      // 采集时间戳
        encoded: 0,      // 编码完成时间戳
        sent: 0,         // 发送时间戳
        received: 0,     // 接收时间戳
        decoded: 0,      // 解码完成时间戳
        rendered: 0,     // 渲染完成时间戳
    }

    getLatencyBreakdown() {
        return {
            encoding: this.metrics.encoded - this.metrics.capture,
            transmission: this.metrics.received - this.metrics.sent,
            decoding: this.metrics.decoded - this.metrics.received,
            rendering: this.metrics.rendered - this.metrics.decoded,
            total: this.metrics.rendered - this.metrics.capture,
        }
    }
}
```

---

## 5. 测试方案

1. **基准测试**: 优化前后延迟对比
2. **网络条件测试**: 不同 RTT/丢包率下的表现
3. **压力测试**: 多用户并发场景
4. **长时间稳定性**: 24 小时连续运行

```bash
# 测试脚本示例
# deploy/tests/latency_test.sh
LATENCY_TARGET_MS=50
TEST_DURATION_MINUTES=30

echo "Starting latency test..."
echo "Target: <${LATENCY_TARGET_MS}ms"

# 记录延迟数据
for i in $(seq 1 $((TEST_DURATION_MINUTES * 60))); do
    curl -s http://localhost:8080/api/metrics/stream >> latency.log
    sleep 1
done

# 分析结果
echo "P50: $(percentile 50 latency.log)"
echo "P95: $(percentile 95 latency.log)"
echo "P99: $(percentile 99 latency.log)"
```

---

## 6. 总结

通过以上优化方案，预期可将视频延迟从当前的 **31-101ms** 降低到 **20-40ms**，达到 <50ms 的目标。

关键优化点:
1. 减少各环节缓冲区
2. 实现智能丢帧策略
3. 优先使用 WebRTC P2P
4. 使用 OffscreenCanvas 等新技术
