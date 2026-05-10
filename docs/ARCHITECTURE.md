# 云手机系统技术方案文档

## 1. 系统概述

云手机系统是一套完整的 Android 云端运行解决方案，用户可以通过浏览器远程控制云端的 Android 设备，实现应用的远程运行、自动化操作、数据备份等功能。

### 1.1 核心功能

| 功能模块 | 描述 |
|---------|------|
| 用户管理 | 用户注册、登录、权限管理 |
| 设备管理 | 云手机的创建、启动、停止、销毁 |
| 实时控制 | 网页端实时查看和控制云手机 |
| 文字输入 | 支持英文、中文输入，键盘按键映射 |
| 剪贴板同步 | 电脑与云手机之间双向同步剪贴板 |
| 代理支持 | 支持 SOCKS5/HTTP 代理，可按设备配置 |
| 自动化操作 | 支持脚本自动化（刷视频、上传视频等） |
| 备份恢复 | 容器快照备份与恢复 |
| 多租户支持 | 支持多用户、多Agent扩展 |

### 1.2 技术栈总览

| 层级 | 技术选型 |
|-----|---------|
| 前端 | Vue 3 + TypeScript + Pinia + WebCodecs |
| 后端 | Golang + Gin + NATS + MongoDB Driver |
| Agent | Python 3.11+ + asyncio + docker-py + Airtest |
| 数据库 | MongoDB |
| 消息队列 | NATS JetStream |
| 对象存储 | MinIO / S3 兼容存储 |
| 容器运行时 | Docker + redroid (Android 12) |
| 推流 | scrcpy-server + WebSocket + WebCodecs |
| 控制 | scrcpy Control Protocol + WebSocket |

---

## 2. 系统架构

### 2.1 架构图

```
                                    ┌─────────────────────────────────────────┐
                                    │              用户浏览器                  │
                                    │  Vue 3 + WebCodecs + Canvas + WebSocket │
                                    └───────────────┬─────────────────────────┘
                                                    │
                                                    │ WebSocket (JWT session_key)
                                                    ▼
                                    ┌───────────────────────────────┐
                                    │        Stream Server          │
                                    │       (无状态中转服务)         │
                                    │         :8081                 │
                                    │                               │
                                    │  - User WebSocket 接入        │
                                    │  - Agent WebSocket 接入       │
                                    │  - JWT session_key 验证       │
                                    │  - 帧/控制消息中转            │
                                    └───────────────┬───────────────┘
                                                    │
                                                    │ WebSocket (JWT session_key)
                                                    │ Agent 出站连接
                    ┌───────────────────────────────┼───────────────────────────────┐
                    │                               │                               │
                    ▼                               ▼                               ▼
            ┌───────────────┐               ┌───────────────┐               ┌───────────────┐
            │    Agent-01   │               │    Agent-02   │               │    Agent-NN   │
            │    (Python)   │               │    (Python)   │               │    (Python)   │
            │               │               │               │               │               │
            │ NATS-only:    │               │ NATS-only:    │               │ NATS-only:    │
            │ - 命令订阅    │               │ - 命令订阅    │               │ - 命令订阅    │
            │ - 事件发布    │               │ - 事件发布    │               │ - 事件发布    │
            │ - 存储URL请求 │               │ - 存储URL请求 │               │ - 存储URL请求 │
            │               │               │               │               │               │
            │ WebSocket出站:│               │ WebSocket出站:│               │ WebSocket出站:│
            │ - 视频推流    │               │ - 视频推流    │               │ - 视频推流    │
            │ - 控制接收    │               │ - 控制接收    │               │ - 控制接收    │
            │               │               │               │               │               │
            │  ┌─────────┐  │               │  ┌─────────┐  │               │  ┌─────────┐  │
            │  │Android-1│  │               │  │Android-1│  │               │  │Android-1│  │
            │  │Android-2│  │               │  │Android-2│  │               │  │Android-2│  │
            │  │  ...    │  │               │  │  ...    │  │               │  │  ...    │  │
            │  └─────────┘  │               │  └─────────┘  │               │  └─────────┘  │
            └───────┬───────┘               └───────┬───────┘               └───────┬───────┘
                    │                               │                               │
                    │         NATS 消息队列         │                               │
                    │      (控制平面通信)           │                               │
                    └───────────────────────────────┼───────────────────────────────┘
                                                    │
                                                    ▼
                                    ┌───────────────────────────────┐
                                    │         API Gateway           │
                                    │    (Golang + Gin + NATS)      │
                                    │           :8080               │
                                    │                               │
                                    │  - REST API                   │
                                    │  - JWT 认证                   │
                                    │  - Redis 分布式锁             │
                                    │  - Presigned URL 生成         │
                                    └───────────────┬───────────────┘
                                                    │
                    ┌───────────────────────────────┼───────────────────────────────┐
                    │                               │                               │
                    ▼                               ▼                               ▼
            ┌───────────────┐               ┌───────────────┐               ┌───────────────┐
            │    MongoDB    │               │  MinIO / S3   │               │     NATS      │
            │   (数据存储)   │               │  (对象存储)    │               │  (消息队列)    │
            └───────────────┘               └───────────────┘               └───────────────┘
```

### 2.1.1 数据流详解

| 流向 | 路径 | 协议 |
|------|------|------|
| **控制命令** | Browser → API Gateway → NATS → Agent | REST + NATS |
| **视频流** | Android → scrcpy → Agent → WebSocket → Stream Server → WebSocket → Browser | WebSocket |
| **输入控制** | Browser → WebSocket → Stream Server → WebSocket → Agent → scrcpy control | WebSocket |
| **Agent 注册** | Agent → NATS → Event Processor → MongoDB | NATS JetStream |
| **存储操作** | Agent → NATS request → API Gateway → presigned URL → Agent → MinIO | NATS + HTTP |

### 2.2 低耦合设计原则

系统采用低耦合架构，核心设计原则：

1. **用户连接 Stream Server**: 用户通过 WebSocket 连接 Stream Server（不是直接连 Agent），Stream Server 作为无状态中转
2. **Agent 出站 WebSocket**: Agent 主动发起 WebSocket 连接到 Stream Server，无需开放入站端口，可部署在 NAT/防火墙后
3. **控制平面与数据平面分离**: NATS 用于控制信令和事件，WebSocket 用于实时视频/控制数据
4. **API 独立更新**: API Gateway 可以独立部署和更新，不影响正在使用云手机的用户
5. **Agent NATS-Only (控制平面)**: Agent 只通过 NATS 进行控制平面通信（命令订阅、事件发布、存储 URL 请求），不直接访问 MongoDB/Redis/MinIO
6. **Stream Server 无状态**: 使用 JWT session_key 验证连接，无需共享状态，可横向扩展

---

## 3. 核心模块实现

### 3.1 推流模块

#### 3.1.1 技术方案

```
┌──────────────┐    scrcpy-server     ┌──────────────┐    H.264 over     ┌──────────────┐    H.264 over     ┌──────────────┐
│   Android    │ ─────────────────▶  │    Agent     │ ─────────────▶   │Stream Server │ ─────────────▶   │    Browser   │
│  (redroid)   │    (H.264 流)        │   (Python)   │   WebSocket出站   │   (Go 中转)   │   WebSocket入站   │  (WebCodecs) │
└──────────────┘                      └──────────────┘                   └──────────────┘                   └──────────────┘
```

**关键点：**
- Agent 主动发起 WebSocket 出站连接到 Stream Server
- Stream Server 作为无状态中转，将帧转发给用户
- 用户和 Agent 都使用 JWT session_key 进行认证

#### 3.1.2 实现步骤

1. **Agent 端启动 scrcpy-server**
   ```python
   # 推送到容器
   adb push scrcpy-server /data/local/tmp/

   # 启动服务，输出 H.264 流到 socket
   adb shell CLASSPATH=/data/local/tmp/scrcpy-server \
       app_process / com.genymobile.scrcpy.Server 2.4 \
       -t 0 -b 8M --no-audio --video-codec=h264 --video-encoder=2
   ```

2. **解析视频帧**
   ```python
   # scrcpy 帧格式: [PTS 8字节][PACKET_SIZE 4字节][H.264 数据]
   pts = struct.unpack('>Q', data[:8])[0]
   packet_size = struct.unpack('>I', data[8:12])[0]
   h264_data = data[12:12+packet_size]
   ```

3. **WebSocket 广播**
   ```python
   async def broadcast_frame(self, frame_data: bytes, pts: int):
       message = {
           'type': 'video',
           'pts': pts,
           'data': frame_data  # 二进制帧
       }
       await self.websocket.send_bytes(msgpack.packb(message))
   ```

4. **前端解码渲染**
   ```typescript
   // 使用 WebCodecs API
   const decoder = new VideoDecoder({
       output: (frame) => {
           ctx.drawImage(frame, 0, 0, canvas.width, canvas.height);
           frame.close();
       },
       error: (e) => console.error(e)
   });

   decoder.configure({ codec: 'avc1.42001E' });
   decoder.decode(new EncodedVideoChunk({
       type: 'key',  // 或 'delta'
       timestamp: pts,
       data: h264Data
   }));
   ```

#### 3.1.3 性能指标

| 指标 | 目标值 |
|-----|-------|
| 编码延迟 | < 10ms |
| 网络延迟 | < 30ms (同区域) |
| 解码延迟 | < 5ms (硬件加速) |
| 总延迟 | < 50ms |
| 帧率 | 60 FPS |
| 码率 | 4-8 Mbps (可调) |

### 3.2 控制模块

#### 3.2.1 技术方案

使用 **scrcpy 控制协议** 替代传统的 minitouch/ADB input，实现更低延迟和更多功能：

```
┌──────────────┐                      ┌──────────────┐    scrcpy control   ┌──────────────┐
│   Browser    │ ─────────────────▶  │    Agent     │ ─────────────────▶  │   Android    │
│              │   TouchEvent (WS)    │              │    socket           │              │
└──────────────┘                      └──────────────┘                     └──────────────┘
```

#### 3.2.2 scrcpy 控制协议

**优势:**
- 低延迟 (~5ms vs ADB input ~50ms)
- 支持多点触控 (pointer_id)
- 支持独立的 touch down/up 事件
- 原生滚动和捏合缩放支持
- 使用隐藏 API `InputManager.injectInputEvent()`

**消息类型:**

| 类型 | 说明 | 格式 |
|------|------|------|
| KEYCODE | 按键事件 | `[type:1][action:1][keycode:4][metastate:4]` |
| TEXT | 文本输入 | `[type:1][length:4][text:length]` |
| TOUCH | 触摸事件 | `[type:1][action:1][pointer_id:8][position:8][pressure:4]...` |
| SCROLL | 滚动事件 | `[type:1][position:8][delta:8]` |

**Python 实现 (agent/stream/scrcpy_control.py):**

```python
class ScrcpyControlProtocol:
    """scrcpy 控制协议实现"""

    async def send_touch(self, x: int, y: int, action: int, pointer_id: int = 0):
        """发送触摸事件"""
        message = TouchMessage(
            action=action,  # DOWN=0, UP=1, MOVE=2
            pointer_id=pointer_id,
            position=Position(x=x, y=y),
            pressure=1.0 if action != TouchAction.UP else 0.0
        )
        await self.send_message(message)

    async def send_tap(self, x: int, y: int):
        """发送点击事件"""
        await self.send_touch(x, y, TouchAction.DOWN)
        await asyncio.sleep(0.01)
        await self.send_touch(x, y, TouchAction.UP)

    async def send_swipe(self, x1: int, y1: int, x2: int, y2: int, duration: float = 0.3):
        """发送滑动事件"""
        await self.send_touch(x1, y1, TouchAction.DOWN)
        steps = int(duration * 60)
        for i in range(1, steps + 1):
            x = x1 + (x2 - x1) * i // steps
            y = y1 + (y2 - y1) * i // steps
            await self.send_touch(x, y, TouchAction.MOVE)
            await asyncio.sleep(duration / steps)
        await self.send_touch(x2, y2, TouchAction.UP)
```

#### 3.2.3 前端触摸事件处理

```typescript
canvas.addEventListener('touchstart', (e) => {
    const touch = e.touches[0];
    const rect = canvas.getBoundingClientRect();
    const x = (touch.clientX - rect.left) * (deviceWidth / rect.width);
    const y = (touch.clientY - rect.top) * (deviceHeight / rect.height);

    ws.send(JSON.stringify({
        type: 'touch',
        action: 'down',
        x: Math.round(x),
        y: Math.round(y),
        pointer_id: 0  // 支持多点触控
    }));
});
```

#### 3.2.4 性能指标

| 指标 | scrcpy Control | ADB Input (旧) |
|-----|----------------|----------------|
| 触摸注入延迟 | < 5ms | ~50ms |
| 网络传输延迟 | < 10ms | < 10ms |
| 端到端响应 | < 20ms | ~70ms |
| 多点触控 | ✅ 支持 | ❌ 不支持 |
| 捏合缩放 | ✅ 支持 | ❌ 不支持 |

### 3.3 文字输入模块

#### 3.3.1 功能说明

实现用户打字到云手机的映射，支持：
- **英文/数字输入**: 直接发送 Android KeyCode
- **中文输入**: 通过 ADBKeyboard + broadcast 方式
- **特殊按键**: 方向键、回车、退格等
- **组合键**: Ctrl+C/V/A 等快捷键

#### 3.3.2 技术方案

```
┌─────────────────────────────────────────────────────────────────────┐
│                        用户输入流程                                   │
├─────────────────────────────────────────────────────────────────────┤
│                                                                     │
│  英文字母/数字:                                                      │
│    keydown → keyevent (直接发送 Android 按键码)                      │
│                                                                     │
│  特殊按键 (Enter/Backspace/方向键等):                                │
│    keydown → keyevent (映射到 Android keycode)                      │
│                                                                     │
│  中文输入:                                                           │
│    拼音输入 → compositionend → input 消息 → ADBKeyboard broadcast   │
│                                                                     │
│  粘贴:                                                              │
│    Ctrl+V → 剪贴板同步 → 模拟粘贴操作                                │
│                                                                     │
└─────────────────────────────────────────────────────────────────────┘
```

#### 3.3.3 Agent 端实现

```python
# agent/control/input_handler.py
import asyncio
import urllib.parse

class InputHandler:
    """文字输入处理器"""

    def __init__(self, adb_port: int):
        self.adb_port = adb_port

    async def ensure_keyboard_installed(self):
        """确保 ADBKeyboard 已安装并设置为默认输入法"""
        # 检查是否已安装
        result = await self.adb_shell("pm list packages | grep adbkeyboard")
        if "adbkeyboard" not in result.lower():
            # 安装 APK
            await self.adb("install ADBKeyboard.apk")

        # 启用并设置为默认输入法
        await self.adb_shell("ime enable com.android.adbkeyboard/.AdbIME")
        await self.adb_shell("ime set com.android.adbkeyboard/.AdbIME")

    async def input_text(self, text: str):
        """
        输入文字到 Android
        支持中文、特殊字符等
        """
        if not text:
            return

        # 使用 ADBKeyboard 的 broadcast 方式发送文字
        # 这种方式支持中文和特殊字符
        cmd = f"am broadcast -a ADB_INPUT_TEXT --es msg '{text}'"
        await self.adb_shell(cmd)

    async def input_keyevent(self, keycode: int, shift: bool = False):
        """发送按键事件"""
        if shift:
            # 先按下 Shift
            await self.adb_shell("input keyevent --longpress 59")
        await self.adb_shell(f"input keyevent {keycode}")

    # 常用按键快捷方法
    async def press_back(self):
        await self.input_keyevent(4)

    async def press_home(self):
        await self.input_keyevent(3)

    async def press_enter(self):
        await self.input_keyevent(66)

    async def press_delete(self):
        await self.input_keyevent(67)

    async def press_tab(self):
        await self.input_keyevent(61)

    async def adb_shell(self, cmd: str) -> str:
        """执行 adb shell 命令"""
        full_cmd = f"adb -H 127.0.0.1 -P {self.adb_port} shell {cmd}"
        proc = await asyncio.create_subprocess_shell(
            full_cmd, stdout=asyncio.subprocess.PIPE
        )
        stdout, _ = await proc.communicate()
        return stdout.decode('utf-8', errors='ignore')

    async def adb(self, cmd: str) -> str:
        """执行 adb 命令"""
        full_cmd = f"adb -H 127.0.0.1 -P {self.adb_port} {cmd}"
        proc = await asyncio.create_subprocess_shell(
            full_cmd, stdout=asyncio.subprocess.PIPE
        )
        stdout, _ = await proc.communicate()
        return stdout.decode('utf-8', errors='ignore')
```

#### 3.3.4 前端键盘事件处理

```typescript
// frontend/src/services/keyboard.ts
export class KeyboardService {
    private ws: WebSocket;

    // 特殊按键映射
    private readonly SPECIAL_KEY_MAP: Record<string, number> = {
        'Enter': 66,
        'Backspace': 67,
        'Delete': 112,
        'Tab': 61,
        'Escape': 111,
        'ArrowUp': 19,
        'ArrowDown': 20,
        'ArrowLeft': 21,
        'ArrowRight': 22,
        'Home': 3,
        'End': 123,
        'PageUp': 92,
        'PageDown': 93,
    };

    // 字符到 KeyCode 映射
    private readonly CHAR_TO_KEYCODE: Record<string, number> = {
        '0': 7, '1': 8, '2': 9, '3': 10, '4': 11,
        '5': 12, '6': 13, '7': 14, '8': 15, '9': 16,
        'a': 29, 'b': 30, 'c': 31, 'd': 32, 'e': 33,
        'f': 34, 'g': 35, 'h': 36, 'i': 37, 'j': 38,
        'k': 39, 'l': 40, 'm': 41, 'n': 42, 'o': 43,
        'p': 44, 'q': 45, 'r': 46, 's': 47, 't': 48,
        'u': 49, 'v': 50, 'w': 51, 'x': 52, 'y': 53,
        'z': 54,
        ' ': 62, '.': 56, ',': 55, '-': 69, '=': 70,
    };

    constructor(ws: WebSocket) {
        this.ws = ws;
        this.setupKeyboardListener();
    }

    private setupKeyboardListener(): void {
        document.addEventListener('keydown', (e) => this.handleKeyDown(e));
    }

    private handleKeyDown(e: KeyboardEvent): void {
        // 跳过输入框内的输入
        const tag = document.activeElement?.tagName;
        if (tag === 'INPUT' || tag === 'TEXTAREA') return;

        e.preventDefault();

        // 特殊按键
        if (this.SPECIAL_KEY_MAP[e.key]) {
            this.sendKeyEvent(this.SPECIAL_KEY_MAP[e.key]);
            return;
        }

        // ASCII 字符
        if (e.key.length === 1 && this.CHAR_TO_KEYCODE[e.key.toLowerCase()]) {
            const keycode = this.CHAR_TO_KEYCODE[e.key.toLowerCase()];
            this.sendKeyEvent(keycode, e.shiftKey);
            return;
        }
    }

    private sendKeyEvent(keycode: number, shift: boolean = false): void {
        this.ws.send(JSON.stringify({
            type: 'key',
            action: 'down',
            keycode: keycode,
            shift: shift
        }));
        this.ws.send(JSON.stringify({
            type: 'key',
            action: 'up',
            keycode: keycode,
            shift: shift
        }));
    }

    public sendTextInput(text: string): void {
        this.ws.send(JSON.stringify({
            type: 'input',
            text: text
        }));
    }
}
```

#### 3.3.5 中文输入处理

使用隐藏输入框捕获输入法事件：

```vue
<!-- frontend/src/components/TextInput.vue -->
<template>
  <input
    ref="hiddenInput"
    type="text"
    class="hidden-input"
    @input="onInput"
    @compositionstart="onCompositionStart"
    @compositionend="onCompositionEnd"
  />
</template>

<script setup lang="ts">
import { ref } from 'vue';

const hiddenInput = ref<HTMLInputElement>();
const isComposing = ref(false);
let lastValue = '';

const onCompositionStart = () => {
    isComposing.value = true;
};

const onCompositionEnd = (e: CompositionEvent) => {
    isComposing.value = false;
    sendTextToAndroid(e.data);
};

const onInput = (e: Event) => {
    const input = e.target as HTMLInputElement;
    if (!isComposing.value) {
        const addedChars = input.value.slice(lastValue.length);
        if (addedChars) sendTextToAndroid(addedChars);
    }
    lastValue = input.value;
};

const sendTextToAndroid = (text: string) => {
    ws.send(JSON.stringify({ type: 'input', text }));
};
</script>
```

#### 3.3.6 Android KeyCode 参考

| KeyCode | 说明 | KeyCode | 说明 |
|---------|------|---------|------|
| 3 | HOME | 4 | BACK |
| 19-22 | 方向键 | 24-26 | 音量键 |
| 61 | TAB | 66 | ENTER |
| 67 | DEL (退格) | 112 | DELETE |
| 7-16 | 0-9 | 29-54 | A-Z |

#### 3.3.7 性能指标

| 指标 | 目标值 |
|-----|-------|
| 英文输入延迟 | < 20ms |
| 中文输入延迟 | < 50ms |
| 按键响应延迟 | < 10ms |

### 3.4 集群控制模块

#### 3.4.1 技术方案

集群控制模块允许用户同时控制多个设备，通过选择一个基准设备，将操作同步到其他所有选中的设备。

```
┌─────────────────────────────────────────────────────────────────────┐
│                           集群控制流程                                │
├─────────────────────────────────────────────────────────────────────┤
│                                                                     │
│  ┌──────────────┐    选择设备     ┌──────────────┐    设置基准    ┌──────────────┐
│  │   浏览器      │ ─────────────▶ │  多设备预览   │ ─────────────▶ │  基准设备     │
│  │ (Vue 3)       │                │ (grid 布局)   │                │ (操作源)      │
│  └──────────────┘                └──────────────┘                └──────────────┘
│          │                                                           │
│          │ 启用同步控制                                               │
│          ▼                                                           │
│  ┌──────────────┐    操作同步     ┌──────────────┐    批量控制    ┌──────────────┐
│  │   基准设备    │ ─────────────▶ │  API Gateway │ ─────────────▶ │  被控设备     │
│  │ (操作源)      │    WebSocket    │  (批量处理)   │     NATS      │ (多台设备)    │
│  └──────────────┘                 └──────────────┘                └──────────────┘
│                                                                     │
└─────────────────────────────────────────────────────────────────────┘
```

#### 3.4.2 核心功能

1. **多设备预览**：以网格布局（2x2、3x3、4x4）同时显示多个设备的视频流
2. **基准设备选择**：选择一个设备作为操作源，其他设备同步执行相同操作
3. **同步控制**：启用同步后，基准设备的所有操作自动同步到其他选中设备
4. **批量操作**：支持对多个设备执行批量操作（启动、停止、重启、截图、安装应用）

#### 3.4.3 实现步骤

1. **前端多设备预览**
   - 实现网格布局的多设备预览界面
   - 支持设备的添加、移除、选择
   - 实现基准设备的标记和切换
   - 支持同步控制的启用/禁用

2. **批量控制API**
   - 实现 `/devices/batch/control` 接口
   - 支持触摸、滑动、按键、文本输入等操作类型
   - 并行处理多个设备的控制请求
   - 返回每个设备的操作结果

3. **后端服务实现**
   - 批量控制服务，并行处理多个设备的控制请求
   - 通过 NATS 向多个 Agent 发送控制命令
   - 收集并汇总操作结果

4. **Agent 控制处理**
   - 接收批量控制命令
   - 使用 scrcpy 控制协议执行操作
   - 返回操作结果

#### 3.4.4 数据流

| 流向 | 路径 | 协议 |
|------|------|------|
| **批量控制命令** | Browser → API Gateway → NATS → 多个 Agent | WebSocket + NATS |
| **操作结果** | 多个 Agent → NATS → API Gateway → Browser | NATS + WebSocket |

#### 3.4.5 性能指标

| 指标 | 目标值 |
|-----|-------|
| 批量操作延迟 | < 100ms (10台设备) |
| 同步操作延迟 | < 50ms (同区域) |
| 支持设备数 | 最多 9 台设备 |
| 操作成功率 | > 99% |

### 3.5 自动化模块

#### 3.5.1 技术方案

使用 **Airtest + Python 脚本引擎** 实现自动化操作。

```
┌──────────────────────────────────────────────────────────────┐
│                     Agent 自动化引擎                          │
│                                                              │
│  ┌─────────────┐    ┌─────────────┐    ┌─────────────┐      │
│  │  任务队列    │ -> │  脚本执行器  │ -> │  设备连接池  │      │
│  └─────────────┘    └─────────────┘    └─────────────┘      │
│                              │                               │
│                              ▼                               │
│                     ┌─────────────┐                         │
│                     │   Airtest   │                         │
│                     │  + OpenCV   │                         │
│                     └─────────────┘                         │
└──────────────────────────────────────────────────────────────┘
```

#### 3.4.2 脚本 API 设计

为用户提供简洁的自动化 API：

```python
# 用户脚本示例：自动刷视频
async def main(api):
    while api.running:
        # 上滑刷下一个视频
        await api.swipe_up(distance=800, duration=0.3)

        # 随机观看 5-15 秒
        await api.sleep(random.randint(5, 15))

        # 如果发现点赞按钮，点击
        if await api.find_image("like_button.png"):
            await api.tap_image("like_button.png")
```

#### 3.4.3 核心 API 列表

| API | 功能 | 示例 |
|-----|------|-----|
| `tap(x, y)` | 点击坐标 | `api.tap(540, 1170)` |
| `tap_image(img)` | 点击图像 | `api.tap_image("button.png")` |
| `swipe(x1, y1, x2, y2)` | 滑动 | `api.swipe(540, 1500, 540, 500)` |
| `swipe_up/down/left/right()` | 方向滑动 | `api.swipe_up(800)` |
| `find_image(img)` | 查找图像 | `pos = api.find_image("target.png")` |
| `wait_image(img, timeout)` | 等待图像出现 | `api.wait_image("ready.png", 10)` |
| `input_text(text)` | 输入文字 | `api.input_text("Hello")` |
| `screenshot()` | 截图 | `img = api.screenshot()` |
| `sleep(sec)` | 等待 | `api.sleep(5)` |
| `back/home/recent()` | 系统按键 | `api.back()` |

#### 3.4.4 安全沙箱

```python
class ScriptSandbox:
    """脚本执行沙箱，限制危险操作"""

    ALLOWED_BUILTINS = {
        'print', 'len', 'range', 'int', 'float', 'str',
        'list', 'dict', 'tuple', 'set', 'bool', 'None',
        'True', 'False', 'random', 'time'
    }

    BLOCKED_MODULES = {
        'os', 'sys', 'subprocess', 'socket', 'requests',
        'urllib', 'ftplib', 'telnetlib', 'smtplib'
    }
```

#### 3.4.5 自动化任务队列

自动化任务队列用于管理和调度用户的自动化任务，支持：
- **任务排队**: 超过并发限制的任务自动排队等待
- **环境管理**: 从备份恢复环境，执行后可保存新环境
- **并发控制**: 同时运行的任务数不超过用户配额
- **临时设备**: 可临时创建设备执行任务

**任务执行流程:**

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                          自动化任务执行流程                                   │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  1. 用户创建任务                                                             │
│     ┌────────────────────────────────────────────┐                         │
│     │ 选择脚本 + 选择环境(备份) + 设备配置        │                         │
│     └────────────────────────────────────────────┘                         │
│                          │                                                  │
│                          ▼                                                  │
│  2. 检查并发限制                                                             │
│     ┌────────────────────────────────────────────┐                         │
│     │ 当前运行数 < 用户设备配额？                 │                         │
│     │ 例: 2 < 3 (基础版最多3个)                   │                         │
│     └────────────────────────────────────────────┘                         │
│              │                       │                                      │
│              │ 是                     │ 否                                  │
│              ▼                       ▼                                      │
│  3a. 创建临时设备         3b. 加入等待队列                                    │
│      从备份恢复环境            等待其他任务完成                                │
│              │                       │                                      │
│              ▼                       │                                      │
│  4. 执行自动化脚本             ←────────────┘                                │
│     运行用户脚本                                                              │
│              │                                                              │
│              ▼                                                              │
│  5. 任务完成                                                                  │
│     ┌────────────────────────────────────────────┐                         │
│     │ 是否保存环境？                              │                         │
│     │ - 保存: 创建新备份 → 可供下次使用           │                         │
│     │ - 不保存: 销毁临时设备                      │                         │
│     └────────────────────────────────────────────┘                         │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

**任务类型:**

| 类型 | 说明 | 设备处理 |
|-----|------|---------|
| `immediate` | 立即执行 | 使用现有设备 |
| `scheduled` | 定时执行 | 可临时创建设备 |
| `batch` | 批量执行 | 可临时创建多个设备 |
| `continuous` | 持续执行 | 长期占用设备 |

**任务状态流转:**

```
pending → queued → preparing → running → completing → completed
           │           │          │           │
           │           │          │           └─> failed (保存失败)
           │           │          └─> failed (脚本错误)
           │           └─> failed (环境恢复失败)
           └─> cancelled (用户取消)
```

**并发控制:**

```python
class TaskScheduler:
    """任务调度器"""

    async def submit_task(self, user_id: str, task: AutomationTask):
        # 检查并发限制
        user = await self.get_user(user_id)
        running_count = await self.get_running_task_count(user_id)

        if running_count >= user.quota.max_running_devices:
            # 加入等待队列
            await self.enqueue_task(task)
            return {"status": "queued", "position": queue_position}
        else:
            # 立即执行
            await self.start_task(task)
            return {"status": "running"}

    async def on_task_completed(self, task_id: str):
        """任务完成，检查队列"""
        task = await self.get_task(task_id)

        # 通知下一个等待的任务
        next_task = await self.dequeue_task(task.user_id)
        if next_task:
            await self.start_task(next_task)
```

#### 3.4.6 环境管理

环境是指保存了应用数据、配置的设备备份，用于自动化任务的快速恢复。

**环境类型:**

| 类型 | 说明 | 保留策略 |
|-----|------|---------|
| `user_backup` | 用户手动备份 | 永久保留 |
| `task_snapshot` | 任务完成后保存 | 可设置保留天数 |
| `template` | 系统模板 | 管理员管理 |

**环境使用场景:**

```
场景1: 重复执行相同任务
─────────────────────────
1. 用户准备一个已登录账号的环境 → 创建备份
2. 创建自动化任务 → 选择该环境
3. 任务执行 → 从备份恢复 → 运行脚本
4. 任务完成 → 保存环境（覆盖或新建）

场景2: 批量操作多账号
─────────────────────────
1. 用户上传多个账号环境的备份
2. 创建批量任务 → 每个账号一个子任务
3. 系统依次/并行恢复环境 → 执行 → 保存

场景3: 临时任务
─────────────────────────
1. 创建任务 → 不选择环境（使用干净系统）
2. 执行脚本（如自动注册账号）
3. 完成后保存环境（保存新账号状态）
```

**环境存储:**

环境即备份，存储在 MinIO 中，与普通备份共享存储结构：

```
cloudphone-backups/
├── backups/                    # 用户备份
│   └── user-xxx/
│       └── backup-xxx.tar.zst
├── task-snapshots/             # 任务快照
│   └── user-xxx/
│       └── task-snapshot-xxx.tar.zst
└── templates/                  # 系统模板
    └── template-xxx.tar.zst
```

#### 3.4.7 数据模型

**automation_tasks 集合:**

```javascript
{
    "_id": ObjectId("..."),
    "task_id": "task-xxx",
    "user_id": "user-xxx",

    "name": "每日签到任务",
    "description": "自动完成每日签到",

    // 任务配置
    "config": {
        "script_id": "script-xxx",           // 脚本ID
        "environment_id": "backup-xxx",      // 环境ID（备份ID）
        "device_config": {                   // 设备配置（临时设备用）
            "android_version": "12",
            "width": 1080,
            "height": 2340,
            "fps": 60
        },
        "schedule": {                        // 调度配置（可选）
            "type": "cron",
            "expression": "0 9 * * *",       // 每天9点
            "timezone": "Asia/Shanghai"
        },
        "retry": {
            "max_retries": 3,
            "retry_delay": 60
        }
    },

    // 任务选项
    "options": {
        "save_environment": true,            // 完成后是否保存环境
        "environment_name": "签到后环境",     // 保存的环境名称
        "cleanup_on_failure": true,          // 失败时清理临时设备
        "notification": {
            "on_start": true,
            "on_complete": true,
            "on_failure": true
        }
    },

    // 执行状态
    "status": "running",                     // pending, queued, preparing, running, completing, completed, failed, cancelled
    "progress": {
        "current_step": "执行脚本",
        "percentage": 65,
        "message": "正在完成第3个任务..."
    },

    // 设备信息
    "device": {
        "device_id": "dev-temp-xxx",         // 临时设备ID
        "is_temporary": true,                // 是否临时设备
        "created_at": ISODate("...")
    },

    // 环境信息
    "environment": {
        "source_id": "backup-xxx",           // 源环境ID
        "restored_at": ISODate("..."),       // 恢复时间
        "saved_id": null                     // 保存后的新环境ID
    },

    // 执行结果
    "result": {
        "started_at": ISODate("..."),
        "completed_at": null,
        "duration_seconds": null,
        "output": [],                        // 脚本输出日志
        "screenshots": [],                   // 执行截图
        "error": null
    },

    // 统计
    "stats": {
        "actions_count": 0,                  // 操作次数
        "screenshots_count": 0               // 截图次数
    },

    "created_at": ISODate("2024-01-01T00:00:00Z"),
    "updated_at": ISODate("2024-01-01T00:00:00Z")
}
```

**索引:**
```javascript
db.automation_tasks.createIndex({ "task_id": 1 }, { unique: true })
db.automation_tasks.createIndex({ "user_id": 1, "status": 1 })
db.automation_tasks.createIndex({ "user_id": 1, "created_at": -1 })
db.automation_tasks.createIndex({ "status": 1, "config.schedule.expression": 1 })
```

#### 3.4.8 定时批量任务

定时批量任务允许用户：
1. **上传表格**：Excel/CSV 格式，包含多个环境的执行参数
2. **选择脚本**：指定要执行的自动化脚本/插件
3. **设置时间**：设定任务开始执行的时间
4. **自动执行**：到时间后按表格顺序依次执行

**功能架构:**

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                          定时批量任务系统                                    │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│   ┌─────────────────────────────────────────────────────────────────────┐   │
│   │                         用户操作                                      │   │
│   │  1. 上传表格 (Excel/CSV)                                              │   │
│   │  2. 选择自动化脚本/插件                                               │   │
│   │  3. 设置执行时间 (立即/定时/周期)                                      │   │
│   │  4. 配置并发数和重试策略                                               │   │
│   └─────────────────────────────────────────────────────────────────────┘   │
│                                    │                                        │
│                                    ▼                                        │
│   ┌─────────────────────────────────────────────────────────────────────┐   │
│   │                      任务调度器 (Scheduler)                           │   │
│   │                                                                       │   │
│   │  ┌─────────────┐   ┌─────────────┐   ┌─────────────┐                │   │
│   │  │  时间队列   │   │  任务分配   │   │  状态追踪   │                │   │
│   │  │  (Redis)   │   │  (NATS)    │   │  (MongoDB) │                │   │
│   │  └─────────────┘   └─────────────┘   └─────────────┘                │   │
│   └─────────────────────────────────────────────────────────────────────┘   │
│                                    │                                        │
│                                    ▼                                        │
│   ┌─────────────────────────────────────────────────────────────────────┐   │
│   │                      任务执行流程                                     │   │
│   │                                                                       │   │
│   │  时间到达                                                             │   │
│   │      │                                                                │   │
│   │      ▼                                                                │   │
│   │  ┌────────────────────────────────────────────────────────────────┐  │   │
│   │  │  读取表格 → 逐行解析 → 创建子任务                              │  │   │
│   │  │                                                                │  │   │
│   │  │  Row 1: 环境=backup-001, 参数={account: "user1"}              │  │   │
│   │  │  Row 2: 环境=backup-002, 参数={account: "user2"}              │  │   │
│   │  │  Row 3: 环境=backup-003, 参数={account: "user3"}              │  │   │
│   │  │  ...                                                           │  │   │
│   │  └────────────────────────────────────────────────────────────────┘  │   │
│   │      │                                                                │   │
│   │      ▼                                                                │   │
│   │  ┌────────────────────────────────────────────────────────────────┐  │   │
│   │  │  并发控制 → 执行子任务 → 收集结果                              │  │   │
│   │  │                                                                │  │   │
│   │  │  ┌─────────┐ ┌─────────┐ ┌─────────┐                          │  │   │
│   │  │  │ 子任务1 │ │ 子任务2 │ │ 子任务3 │  ... (并发数=3)          │  │   │
│   │  │  │ running │ │ running │ │ running │                          │  │   │
│   │  │  └─────────┘ └─────────┘ └─────────┘                          │  │   │
│   │  │       │           │           │                                │  │   │
│   │  │       ▼           ▼           ▼                                │  │   │
│   │  │  ┌─────────┐ ┌─────────┐ ┌─────────┐                          │  │   │
│   │  │  │ 子任务4 │ │ 子任务5 │ │ 子任务6 │  ... (队列等待)          │  │   │
│   │  │  │ pending │ │ pending │ │ pending │                          │  │   │
│   │  │  └─────────┘ └─────────┘ └─────────┘                          │  │   │
│   │  └────────────────────────────────────────────────────────────────┘  │   │
│   │      │                                                                │   │
│   │      ▼                                                                │   │
│   │  生成报告 → 通知用户                                                   │   │
│   └─────────────────────────────────────────────────────────────────────┘   │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

**表格格式规范:**

Excel (.xlsx) 或 CSV 格式，支持以下列：

| 列名 | 必填 | 说明 | 示例 |
|-----|------|------|------|
| environment_id | 是 | 环境ID（备份ID） | backup-001 |
| environment_name | 否 | 环境名称（用于查找） | 微信账号1 |
| account | 否 | 账号参数 | user@example.com |
| password | 否 | 密码参数 | pass123 |
| custom_param_* | 否 | 自定义参数 | 任意值 |

**示例表格:**

| environment_id | environment_name | account | target_user | message |
|---------------|------------------|---------|-------------|---------|
| backup-001 | 微信小号1 | user1@qq.com | friend001 | 你好 |
| backup-002 | 微信小号2 | user2@qq.com | friend002 | 在吗 |
| backup-003 | 微信小号3 | user3@qq.com | friend003 | 早安 |

**调度类型:**

| 类型 | 说明 | 配置示例 |
|-----|------|---------|
| `immediate` | 立即执行 | - |
| `once` | 定时执行一次 | `{"time": "2024-01-01T09:00:00Z"}` |
| `cron` | 周期执行 | `{"expression": "0 9 * * *"}` |
| `interval` | 间隔执行 | `{"interval": 3600, "unit": "seconds"}` |

**任务计划数据模型:**

```javascript
// task_schedules 集合
{
    "_id": ObjectId("..."),
    "schedule_id": "schedule-xxx",
    "user_id": "user-xxx",

    "name": "每日批量签到",
    "description": "每天早上9点执行签到任务",

    // 脚本配置
    "script": {
        "script_id": "script-xxx",
        "name": "签到脚本",
        "version": "1.0"
    },

    // 表格数据
    "spreadsheet": {
        "file_id": "file-xxx",              // 上传的文件ID
        "filename": "账号列表.xlsx",
        "rows_count": 50,                    // 总行数
        "columns": ["environment_id", "account", "target_user"],
        "preview": [                         // 预览（前5行）
            {"environment_id": "backup-001", "account": "user1", ...},
            ...
        ],
        "uploaded_at": ISODate("...")
    },

    // 调度配置
    "schedule": {
        "type": "cron",
        "expression": "0 9 * * *",
        "timezone": "Asia/Shanghai",
        "next_run": ISODate("2024-01-02T01:00:00Z"),
        "last_run": ISODate("2024-01-01T01:00:00Z")
    },

    // 执行配置
    "execution": {
        "concurrency": 3,                    // 并发数
        "retry_count": 2,                    // 失败重试次数
        "retry_delay": 60,                   // 重试间隔（秒）
        "timeout": 600,                      // 单任务超时（秒）
        "stop_on_error": false,              // 遇错停止
        "save_environment": true,            // 保存环境
        "environment_suffix": "-signed"      // 环境名称后缀
    },

    // 通知配置
    "notification": {
        "on_start": true,
        "on_complete": true,
        "on_error": true,
        "channels": ["email", "webhook"],
        "webhook_url": "https://..."
    },

    // 统计
    "stats": {
        "total_runs": 10,
        "success_runs": 9,
        "failed_runs": 1,
        "last_run_at": ISODate("..."),
        "last_run_status": "completed"
    },

    "status": "active",                      // active, paused, deleted
    "created_at": ISODate("2024-01-01T00:00:00Z"),
    "updated_at": ISODate("2024-01-01T00:00:00Z")
}
```

**任务执行记录:**

```javascript
// task_executions 集合
{
    "_id": ObjectId("..."),
    "execution_id": "exec-xxx",
    "schedule_id": "schedule-xxx",
    "user_id": "user-xxx",

    "started_at": ISODate("2024-01-01T09:00:00Z"),
    "completed_at": ISODate("2024-01-01T09:30:00Z"),
    "duration_seconds": 1800,

    "status": "completed",                   // running, completed, failed, partial

    // 执行汇总
    "summary": {
        "total": 50,                         // 总任务数
        "completed": 48,                     // 成功数
        "failed": 2,                         // 失败数
        "skipped": 0                         // 跳过数
    },

    // 子任务列表
    "subtasks": [
        {
            "subtask_id": "sub-001",
            "row_index": 0,
            "environment_id": "backup-001",
            "params": {"account": "user1", "target": "friend1"},
            "status": "completed",
            "started_at": ISODate("..."),
            "completed_at": ISODate("..."),
            "duration_seconds": 35,
            "result": {"message": "签到成功"},
            "error": null,
            "screenshots": ["https://..."]
        },
        {
            "subtask_id": "sub-002",
            "row_index": 1,
            "environment_id": "backup-002",
            "params": {"account": "user2", "target": "friend2"},
            "status": "failed",
            "error": "环境恢复失败",
            "retry_count": 2
        }
    ],

    // 报告
    "report": {
        "file_url": "https://cdn.example.com/reports/exec-xxx.xlsx",
        "generated_at": ISODate("...")
    },

    "created_at": ISODate("2024-01-01T00:00:00Z")
}
```

**执行报告示例:**

系统自动生成执行报告，包含：
- 执行汇总（成功/失败/跳过）
- 每个子任务的详细结果
- 截图和日志链接
- 失败原因分析

```
执行报告 - 每日批量签到
执行时间: 2024-01-01 09:00:00 - 09:30:00
总耗时: 30分钟

汇总:
┌─────────┬───────┐
│ 总任务数 │  50   │
│ 成功     │  48   │
│ 失败     │   2   │
│ 成功率   │  96%  │
└─────────┴───────┘

失败任务:
1. Row 15 (backup-015): 环境恢复失败 - 备份文件损坏
2. Row 32 (backup-032): 脚本执行超时 - 网络连接异常

详细结果: [下载 Excel]
截图打包: [下载 ZIP]
```

#### 3.4.9 并发限制规则

| 用户角色 | 最大并发任务 | 队列长度 | 优先级 |
|---------|------------|---------|-------|
| trial | 1 | 3 | 低 |
| user | 3 | 10 | 中 |
| enterprise | 10 | 50 | 高 |
| reseller | 5 | 20 | 中 |

**优先级调度:**

```python
async def get_next_task(user_id: str) -> Optional[Task]:
    """获取下一个待执行任务"""

    # 1. 优先执行高优先级用户的任务
    # 2. 同优先级按创建时间排序
    # 3. 考虑资源可用性

    tasks = await db.automation_tasks.find({
        "user_id": user_id,
        "status": "queued"
    }).sort("created_at", 1).to_list(None)

    return tasks[0] if tasks else None
```

**资源检查:**

```python
async def check_resources(user_id: str) -> bool:
    """检查是否有足够资源执行任务"""

    user = await get_user(user_id)
    running = await count_running_tasks(user_id)

    # 检查并发限制
    if running >= user.quota.max_running_devices:
        return False

    # 检查 Agent 容量
    agent = await find_available_agent()
    if not agent or agent.capacity.current_devices >= agent.capacity.max_devices:
        return False

    return True
```

### 3.5 备份恢复模块

#### 3.5.1 设计原则

备份方案需要满足以下要求：
- **简单**: 单文件，实现简洁
- **可靠**: 暂停容器后备份，数据一致性保证
- **跨Agent**: 可在任意 Agent 上恢复
- **脱机可用**: 备份文件包含一切，无需网络
- **云存储**: 自动上传到 MinIO，元数据存入 MongoDB

#### 3.5.2 存储架构

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                              备份存储架构                                    │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│   ┌─────────────┐                    ┌─────────────┐                        │
│   │   Agent     │                    │  API Gateway │                        │
│   │             │                    │              │                        │
│   │ backup_cli  │                    │   备份管理    │                        │
│   └──────┬──────┘                    └──────┬───────┘                        │
│          │                                  │                                │
│          │ 备份文件 + 元数据                 │ 查询/管理                      │
│          ▼                                  ▼                                │
│   ┌──────────────────────────────────────────────────────────────────┐      │
│   │                                                                  │      │
│   │  ┌────────────────┐              ┌────────────────┐             │      │
│   │  │     MinIO      │              │    MongoDB     │             │      │
│   │  │                │              │                │             │      │
│   │  │ backup-xxx.tar │◄────────────►│  backups 集合  │             │      │
│   │  │     .zst       │   一一对应    │  元数据记录     │             │      │
│   │  │                │              │                │             │      │
│   │  └────────────────┘              └────────────────┘             │      │
│   │                                                                  │      │
│   │  cloudphone-backups bucket                                       │      │
│   │                                                                  │      │
│   └──────────────────────────────────────────────────────────────────┘      │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

#### 3.5.3 数据模型

**MongoDB backups 集合:**

```javascript
{
    "_id": ObjectId("..."),
    "backup_id": "backup-20240101120000",    // 唯一标识
    "device_id": "dev-001",                   // 源设备ID
    "name": "每日备份",                        // 备份名称
    "user_id": "user-xxx",                    // 所属用户

    // 设备配置（用于恢复）
    "android_version": "12",
    "width": 1080,
    "height": 2340,
    "dpi": 443,
    "fps": 60,

    // 文件信息
    "size_mb": 1024.5,                        // 文件大小
    "original_size_mb": 2850.0,               // 原始大小

    // MinIO 存储信息
    "minio_bucket": "cloudphone-backups",
    "minio_key": "backups/backup-20240101120000.tar.zst",
    "minio_etag": "abc123...",                // MD5，用于校验

    // 状态
    "status": "completed",                    // creating|uploading|completed|failed|deleted

    // 时间戳
    "created_at": "2024-01-01T12:00:00",
    "created_at_dt": ISODate("2024-01-01T12:00:00Z"),
    "deleted_at": null                        // 软删除时间
}
```

**索引设计:**

```javascript
// 唯一索引
db.backups.createIndex({ "backup_id": 1 }, { unique: true })

// 按设备查询
db.backups.createIndex({ "device_id": 1, "created_at_dt": -1 })

// 按用户查询
db.backups.createIndex({ "user_id": 1, "created_at_dt": -1 })

// 按状态查询
db.backups.createIndex({ "status": 1 })
```

#### 3.5.4 备份文件结构

```
backup-20240101120000.tar.zst    # 单文件 (~1GB)
└── backup.tar
    ├── image.tar               # Docker 镜像（容器层）
    ├── data/                   # 数据卷（/data 目录）
    │   └── data/
    │       ├── system/         # 系统数据
    │       └── app/            # 应用数据
    └── meta.json               # 元数据（嵌入式备份）
```

#### 3.5.5 备份流程

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                              备份流程（含云存储）                             │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  1. 创建数据库记录         状态: creating                                   │
│         │                                                                   │
│         ▼                                                                   │
│  2. docker pause          暂停容器（保证数据一致性）                         │
│         │                                                                   │
│         ▼                                                                   │
│  3. docker commit         创建镜像（包含容器层变化）                         │
│         │                                                                   │
│         ▼                                                                   │
│  4. docker save           导出镜像到 image.tar                              │
│         │                                                                   │
│         ▼                                                                   │
│  5. cp -r ./data/*       复制数据卷（宿主机目录）                            │
│         │                                                                   │
│         ▼                                                                   │
│  6. tar + zstd            打包压缩成 backup.tar.zst                         │
│         │                                                                   │
│         ▼                                                                   │
│  7. docker unpause        恢复容器运行                                      │
│         │                                                                   │
│         ▼                                                                   │
│  8. 上传到 MinIO          状态: uploading → completed                       │
│         │                                                                   │
│         ▼                                                                   │
│  9. 更新数据库记录        记录 minio_key, etag, size                        │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

#### 3.5.6 恢复流程

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                              恢复流程（从MinIO）                              │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  方式1: 通过 backup_id 从 MinIO 下载                                        │
│  ─────────────────────────────────                                         │
│  1. 查询数据库           获取 minio_key 和元数据                             │
│         │                                                                   │
│         ▼                                                                   │
│  2. MinIO 下载           下载到本地缓存                                      │
│         │                                                                   │
│         ▼                                                                   │
│  方式2: 使用本地文件                                                        │
│  ──────────────────────                                                     │
│  1. 验证文件             检查文件是否存在                                    │
│         │                                                                   │
│         ▼                                                                   │
│  通用恢复流程:                                                              │
│  ─────────────                                                              │
│  3. zstd -d              解压 backup.tar.zst                                │
│         │                                                                   │
│         ▼                                                                   │
│  4. tar xf               解包得到 image.tar 和 data/                        │
│         │                                                                   │
│         ▼                                                                   │
│  5. docker load          加载镜像                                           │
│         │                                                                   │
│         ▼                                                                   │
│  6. docker create        创建容器（使用元数据中的配置）                       │
│         │                                                                   │
│         ▼                                                                   │
│  7. cp data/* ./data/    恢复数据卷到宿主机目录                              │
│         │                                                                   │
│         ▼                                                                   │
│  8. docker start         启动容器                                           │
│                                                                             │
│  可在任意 Agent 上执行！                                                     │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

#### 3.5.7 MinIO 存储结构

```
cloudphone-backups/                    # Bucket 名称
├── backups/                           # 备份目录
│   ├── backup-20240101120000.tar.zst  # 备份文件
│   ├── backup-20240102120000.tar.zst
│   └── backup-20240103120000.tar.zst
└── exports/                           # 导出目录（可选）
    └── batch-20240101/
        ├── backup-001.tar.zst
        └── backup-002.tar.zst
```

#### 3.5.8 一致性保证

**写入一致性:**
1. 先在 MongoDB 创建记录（status: creating）
2. 备份完成后上传到 MinIO
3. 更新 MongoDB 记录（status: completed, minio_etag）
4. 如果任一步骤失败，记录错误状态

**删除一致性:**
1. 先软删除 MongoDB 记录（status: deleted）
2. 删除 MinIO 文件
3. 可选：物理删除 MongoDB 记录

**校验机制:**
```python
async def verify_backup(backup_id: str) -> bool:
    """校验备份一致性"""
    # 1. 查询数据库
    meta = mongo_client.find_by_id(backup_id)
    if not meta:
        return False

    # 2. 检查 MinIO 文件
    try:
        stat = minio_client.stat(meta["minio_key"])
        # 校验 etag
        if stat["etag"].strip('"') != meta["minio_etag"].strip('"'):
            return False
    except:
        return False

    return True
```

#### 3.5.9 CLI 命令

```bash
# 创建备份（自动上传到 MinIO，记录到 MongoDB）
python backup_cli.py create -d dev-001 -n "每日备份"

# 仅本地备份（不上传）
python backup_cli.py create -d dev-001 -n "测试备份" --skip-upload

# 列出备份（从数据库查询）
python backup_cli.py list
python backup_cli.py list --device dev-001

# 恢复备份（通过 backup_id 从 MinIO 下载）
python backup_cli.py restore --id backup-xxx -d dev-002

# 恢复备份（使用本地文件）
python backup_cli.py restore -f ./backups/backup-xxx.tar.zst -d dev-002

# 删除备份（同时删除 MinIO 文件和数据库记录）
python backup_cli.py delete --id backup-xxx

# 手动上传/下载
python backup_cli.py upload -f ./backups/backup-xxx.tar.zst
python backup_cli.py download --id backup-xxx

# 校验备份一致性
python backup_cli.py verify --id backup-xxx
```

#### 3.5.10 性能指标

| 指标 | 数值 |
|-----|------|
| 备份大小 | ~1 GB（压缩后） |
| 备份耗时 | 2-3 分钟 |
| 恢复耗时 | 2-3 分钟 |
| 上传速度 | 取决于网络 |
| 压缩率 | ~65% |
| 压缩算法 | zstd -3 |

#### 3.5.11 错误处理

**备份失败处理:**

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                              错误处理流程                                    │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  备份阶段失败:                                                               │
│  ─────────────                                                              │
│  1. docker pause 失败    → 更新状态为 failed，记录错误                       │
│  2. docker commit 失败   → 恢复容器，更新状态为 failed                        │
│  3. 打包压缩失败         → 恢复容器，清理临时文件，更新状态为 failed           │
│  4. 上传 MinIO 失败      → 标记为 upload_failed，保留本地文件可重试           │
│                                                                             │
│  恢复阶段失败:                                                               │
│  ─────────────                                                              │
│  1. 下载失败             → 返回错误，可重试                                  │
│  2. 解压失败             → 返回错误，文件可能损坏                             │
│  3. docker load 失败     → 返回错误，镜像可能不兼容                          │
│  4. 创建容器失败         → 返回错误，检查配置                                 │
│                                                                             │
│  重试策略:                                                                   │
│  ─────────                                                                  │
│  - 备份上传失败: 保留本地文件，支持手动重试上传                               │
│  - 下载失败: 支持断点续传（MinIO 支持）                                       │
│  - 最多重试次数: 3 次                                                        │
│  - 重试间隔: 指数退避 (1s, 2s, 4s)                                           │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

**错误代码映射:**

| 错误场景 | 数据库状态 | 错误码 |
|---------|----------|-------|
| 容器不存在 | failed | 2001 |
| docker pause 失败 | failed | 4002 |
| 磁盘空间不足 | failed | 4002 |
| MinIO 连接失败 | upload_failed | 4007 |
| etag 校验失败 | - | 4004 |

#### 3.5.12 清理策略

**自动清理规则:**

```yaml
# 备份清理配置
backup_cleanup:
  # 按时间保留
  retention:
    daily: 7        # 保留最近 7 天的每日备份
    weekly: 4       # 保留最近 4 周的每周备份
    monthly: 12     # 保留最近 12 个月的每月备份

  # 按数量限制
  limits:
    max_per_device: 20    # 每个设备最多 20 个备份
    max_per_user: 100     # 每个用户最多 100 个备份

  # 清理时间
  schedule: "0 3 * * *"   # 每天凌晨 3 点执行清理
```

**清理流程:**

```python
async def cleanup_old_backups():
    """清理旧备份"""

    # 1. 查找需要清理的备份
    #    - 超过保留时间的
    #    - 超过数量限制的

    # 2. 软删除数据库记录
    mongo_client.collection.update_many(
        {"backup_id": {"$in": to_delete}},
        {"$set": {"status": "deleted", "deleted_at": datetime.now()}}
    )

    # 3. 删除 MinIO 文件
    for backup_id in to_delete:
        minio_client.delete(f"backups/{backup_id}.tar.zst")

    # 4. 记录清理日志
    log.info(f"Cleaned up {len(to_delete)} backups")
```

**手动清理命令:**

```bash
# 清理指定设备的所有备份
python backup_cli.py cleanup --device dev-001

# 清理超过 30 天的备份
python backup_cli.py cleanup --older-than 30

# 清理上传失败的备份（仅数据库记录）
python backup_cli.py cleanup --status upload_failed

# 预览将要清理的备份（不实际删除）
python backup_cli.py cleanup --dry-run
```

#### 3.5.13 并发控制

**并发备份限制:**

```python
# Agent 端并发控制
class BackupManager:
    def __init__(self):
        self.active_backups = {}  # device_id -> backup_id
        self.max_concurrent = 3   # 最多同时 3 个备份
        self.semaphore = asyncio.Semaphore(self.max_concurrent)

    async def create_backup(self, device_id: str, name: str):
        # 检查是否已有备份在进行
        if device_id in self.active_backups:
            raise BackupError(4011, "设备正在备份中")

        async with self.semaphore:
            self.active_backups[device_id] = backup_id
            try:
                return await self._do_backup(device_id, name)
            finally:
                del self.active_backups[device_id]
```

**并发控制策略:**

| 资源 | 限制 | 说明 |
|-----|------|------|
| 单 Agent 并发备份 | 3 | 避免磁盘 I/O 过载 |
| 单设备同时备份 | 1 | 同一设备不能同时多个备份 |
| 单用户并发备份 | 5 | 限制用户并发请求数 |
| 备份队列长度 | 20 | 超过后拒绝新请求 |

**队列处理:**

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                              备份队列                                        │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│   用户请求                                                                   │
│      │                                                                      │
│      ▼                                                                      │
│   ┌──────────┐    队列已满     ┌──────────┐                                │
│   │ 检查队列  │ ─────────────▶ │ 返回错误  │ (4013 队列已满)                │
│   └────┬─────┘                └──────────┘                                │
│        │ 队列未满                                                            │
│        ▼                                                                    │
│   ┌──────────┐                                                              │
│   │ 加入队列  │                                                              │
│   └────┬─────┘                                                              │
│        │                                                                    │
│        ▼                                                                    │
│   ┌──────────────────────────────────────────┐                             │
│   │            备份任务队列                    │                             │
│   │  ┌─────┐ ┌─────┐ ┌─────┐ ┌─────┐        │                             │
│   │  │  1  │ │  2  │ │  3  │ │ ... │        │                             │
│   │  └─────┘ └─────┘ └─────┘ └─────┘        │                             │
│   └──────────────────┬───────────────────────┘                             │
│                      │                                                      │
│                      ▼                                                      │
│   ┌──────────────────────────────────────────┐                             │
│   │           并发执行器 (max=3)              │                             │
│   │   ┌─────────┐ ┌─────────┐ ┌─────────┐   │                             │
│   │   │ Worker1 │ │ Worker2 │ │ Worker3 │   │                             │
│   │   └─────────┘ └─────────┘ └─────────┘   │                             │
│   └──────────────────────────────────────────┘                             │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

#### 3.5.14 配额与限制

**用户配额:**

```javascript
// MongoDB: users 集合
{
    "user_id": "user-xxx",
    "quota": {
        "max_devices": 10,           // 最多 10 个设备
        "max_backups": 100,          // 最多 100 个备份
        "max_storage_gb": 500,       // 最多 500 GB 存储空间
        "max_daily_backups": 20      // 每天最多 20 次备份
    },
    "usage": {
        "devices": 3,
        "backups": 25,
        "storage_gb": 35.5,
        "daily_backups": 5
    }
}
```

**配额检查:**

```python
async def check_quota(user_id: str) -> bool:
    """检查用户配额"""
    user = db.users.find_one({"user_id": user_id})
    quota = user["quota"]
    usage = user["usage"]

    # 检查备份数量
    if usage["backups"] >= quota["max_backups"]:
        raise BackupError(4008, "备份数量超限")

    # 检查存储空间
    if usage["storage_gb"] >= quota["max_storage_gb"]:
        raise BackupError(4009, "备份空间不足")

    # 检查每日限制
    if usage["daily_backups"] >= quota["max_daily_backups"]:
        raise BackupError(4008, "今日备份次数已达上限")

    return True
```

#### 3.5.15 监控与告警

**监控指标:**

| 指标 | 说明 | 告警阈值 |
|-----|------|---------|
| backup_total | 总备份数 | - |
| backup_size_bytes | 备份总大小 | > 80% 容量 |
| backup_duration_seconds | 备份耗时 | > 5 分钟 |
| backup_success_rate | 成功率 | < 95% |
| backup_queue_length | 队列长度 | > 15 |
| minio_storage_used | MinIO 使用量 | > 85% |

**告警规则:**

```yaml
# Prometheus 告警规则
groups:
  - name: backup_alerts
    rules:
      - alert: BackupSuccessRateLow
        expr: rate(backup_success_total[1h]) / rate(backup_total[1h]) < 0.95
        for: 10m
        labels:
          severity: warning
        annotations:
          summary: "备份成功率低于 95%"

      - alert: BackupQueueTooLong
        expr: backup_queue_length > 15
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "备份队列过长"

      - alert: MinIOStorageNearlyFull
        expr: minio_storage_used / minio_storage_total > 0.85
        for: 5m
        labels:
          severity: critical
        annotations:
          summary: "MinIO 存储空间即将用尽"
```

### 3.6 剪贴板同步模块

#### 3.6.1 功能说明

实现电脑与云手机之间的剪贴板双向同步：
- **电脑 → 手机**: 用户在电脑上复制文字，可粘贴到云手机应用中
- **手机 → 电脑**: 用户在云手机中复制文字，可粘贴到电脑应用中

#### 3.6.2 技术方案

```
┌──────────────┐                      ┌──────────────┐
│   Browser    │                      │    Agent     │
│              │   1. Ctrl+C 复制      │              │
│  监听剪贴板   │ ──────────────────▶  │  ADB 写入     │
│              │   WebSocket          │  剪贴板       │
│              │                      │      │       │
│              │   4. 写入剪贴板       │      ▼       │
│              │ ◀──────────────────  │   Android    │
│              │   WebSocket          │  剪贴板变化   │
└──────────────┘                      └──────────────┘
```

#### 3.6.3 Agent 端实现

```python
# agent/clipboard/clipboard_handler.py
import asyncio
import subprocess
from typing import Optional

class ClipboardHandler:
    """剪贴板同步处理器"""

    def __init__(self, adb_port: int):
        self.adb_port = adb_port
        self.adb_prefix = f"adb -H 127.0.0.1 -P {self.adb_port}"

    async def get_clipboard(self) -> Optional[str]:
        """从 Android 读取剪贴板"""
        try:
            # 使用 am broadcast 读取
            cmd = f"{self.adb_prefix} shell am broadcast -a clipper.get"
            result = await asyncio.create_subprocess_shell(
                cmd, stdout=asyncio.subprocess.PIPE
            )
            stdout, _ = await result.communicate()
            output = stdout.decode('utf-8', errors='ignore')

            # 解析结果
            import re
            match = re.search(r'data="([^"]*)"', output)
            return match.group(1) if match else None

        except Exception as e:
            print(f"获取剪贴板失败: {e}")
            return None

    async def set_clipboard(self, text: str) -> bool:
        """写入剪贴板到 Android"""
        try:
            escaped_text = text.replace("'", "'\\''")
            cmd = f"{self.adb_prefix} shell am broadcast -a clipper.set --es text '{escaped_text}'"
            result = await asyncio.create_subprocess_shell(cmd)
            await result.wait()
            return True
        except Exception as e:
            print(f"设置剪贴板失败: {e}")
            return False
```

#### 3.6.4 剪贴板变化监听

```python
class DeviceConnection:
    """设备连接管理"""

    async def start_clipboard_sync(self):
        """启动剪贴板同步"""
        self._clipboard_task = asyncio.create_task(
            self._clipboard_poll_loop()
        )

    async def _clipboard_poll_loop(self):
        """轮询 Android 剪贴板变化"""
        last_text = ""

        while True:
            try:
                current_text = await self.clipboard_handler.get_clipboard()

                # 检测变化并广播到前端
                if current_text and current_text != last_text:
                    last_text = current_text
                    await self.broadcast_clipboard(current_text)

                await asyncio.sleep(0.5)  # 500ms 轮询间隔

            except Exception as e:
                await asyncio.sleep(1)

    async def broadcast_clipboard(self, text: str):
        """广播剪贴板变化到前端"""
        message = {
            'type': 'clipboard',
            'source': 'android',
            'text': text
        }
        for ws in self.websocket_clients:
            await ws.send_json(message)
```

#### 3.6.5 前端实现

```typescript
// frontend/src/services/clipboard.ts
export class ClipboardService {
    private ws: WebSocket;
    private lastText: string = '';

    constructor(ws: WebSocket) {
        this.ws = ws;
        this.setupClipboardListener();
    }

    /**
     * 监听浏览器剪贴板变化
     */
    private setupClipboardListener(): void {
        // 监听复制事件
        document.addEventListener('copy', async () => {
            const text = await navigator.clipboard.readText();
            if (text !== this.lastText) {
                this.lastText = text;
                this.sendToAndroid(text);
            }
        });
    }

    /**
     * 发送剪贴板内容到 Android
     */
    private sendToAndroid(text: string): void {
        if (this.ws.readyState === WebSocket.OPEN) {
            this.ws.send(JSON.stringify({
                type: 'clipboard',
                source: 'browser',
                text: text
            }));
        }
    }

    /**
     * 接收 Android 剪贴板并写入浏览器
     */
    public async receiveFromAndroid(text: string): Promise<void> {
        if (text !== this.lastText) {
            this.lastText = text;
            try {
                await navigator.clipboard.writeText(text);
            } catch (e) {
                // 权限被拒绝，使用备用方案
                this.fallbackCopy(text);
            }
        }
    }

    private fallbackCopy(text: string): void {
        const textarea = document.createElement('textarea');
        textarea.value = text;
        textarea.style.position = 'fixed';
        textarea.style.opacity = '0';
        document.body.appendChild(textarea);
        textarea.select();
        document.execCommand('copy');
        document.body.removeChild(textarea);
    }
}
```

#### 3.6.6 性能指标

| 指标 | 目标值 |
|-----|-------|
| 剪贴板同步延迟 | < 500ms |
| 轮询间隔 | 500ms |
| 文本长度限制 | 64KB |

#### 3.6.7 使用流程

```
电脑 → 手机:
1. 用户在电脑上 Ctrl+C 复制文字
2. 前端监听到复制事件，通过 WebSocket 发送到 Agent
3. Agent 调用 ADB 写入 Android 剪贴板
4. 用户在云手机应用中长按粘贴

手机 → 电脑:
1. 用户在云手机中复制文字
2. Agent 轮询检测到剪贴板变化
3. 通过 WebSocket 发送到前端
4. 前端写入浏览器剪贴板
5. 用户在电脑上 Ctrl+V 粘贴
```

### 3.7 代理模块

#### 3.7.1 功能说明

为云手机提供网络代理支持：
- **SOCKS5 代理**: 支持 TCP/UDP 流量转发
- **HTTP 代理**: 支持 HTTP/HTTPS 流量
- **按设备配置**: 每个设备可使用不同的代理
- **启动时指定**: 容器启动时即可启用代理

#### 3.7.2 技术方案

使用 **Sidecar 模式**，代理网关容器与 Android 容器共享网络命名空间：

```
┌─────────────────────────────────────────────────────────────┐
│                     Docker 容器组                            │
│                                                             │
│  ┌───────────────────────────────────────────────────────┐ │
│  │              proxy-gateway (tun2socks)                 │ │
│  │                                                        │ │
│  │   ┌─────────────┐      ┌─────────────┐               │ │
│  │   │   TUN 设备   │ ───▶ │  SOCKS5    │ ───▶ 外网     │ │
│  │   │   (tun0)    │      │   代理服务器 │               │ │
│  │   └─────────────┘      └─────────────┘               │ │
│  │          ▲                                            │ │
│  │          │ 共享网络命名空间                             │ │
│  │          ▼                                            │ │
│  │   ┌─────────────┐                                     │ │
│  │   │  Android    │                                     │ │
│  │   │  (redroid)  │                                     │ │
│  │   └─────────────┘                                     │ │
│  └───────────────────────────────────────────────────────┘ │
│                                                             │
└─────────────────────────────────────────────────────────────┘
```

#### 3.7.3 Docker Compose 配置

```yaml
version: "3"

services:
  # 代理网关容器
  proxy-01:
    image: ghcr.io/xjasonlyu/tun2socks:latest
    container_name: proxy-pixel4a-01
    restart: unless-stopped
    cap_add:
      - NET_ADMIN
    devices:
      - /dev/net/tun:/dev/net/tun
    environment:
      - PROXY=socks5://user:pass@proxy.example.com:1080
      - DNS=8.8.8.8
    ports:
      - "4555:5555"

  # Android 容器
  pixel4a-01:
    image: redroid/redroid:12.0.0_64only-latest
    container_name: pixel4a-01
    # 关键：共享代理容器的网络
    network_mode: "service:proxy-01"
    privileged: true
    volumes:
      - ./data/pixel4a-01:/data
    command:
      - androidboot.redroid_width=1080
      - androidboot.redroid_height=2340
    depends_on:
      - proxy-01
```

#### 3.7.4 Agent 端实现

```python
# agent/proxy/proxy_manager.py
from dataclasses import dataclass
from typing import Optional
import docker

@dataclass
class ProxyConfig:
    """代理配置"""
    type: str = "none"      # none, socks5, http
    host: str = ""
    port: int = 1080
    username: Optional[str] = None
    password: Optional[str] = None

    def to_url(self) -> str:
        """转换为代理 URL"""
        if self.type == "none":
            return ""

        auth = ""
        if self.username and self.password:
            auth = f"{self.username}:{self.password}@"

        return f"{self.type}://{auth}{self.host}:{self.port}"


class ProxyManager:
    """代理管理器 - Sidecar 模式"""

    def __init__(self):
        self.client = docker.from_env()

    def create_device_with_proxy(
        self,
        device_id: str,
        proxy: ProxyConfig,
        android_config: dict
    ) -> dict:
        """创建带代理的设备"""

        proxy_url = proxy.to_url()
        gateway_name = f"proxy-{device_id}"
        android_name = f"android-{device_id}"

        # 1. 创建代理网关容器
        gateway = self.client.containers.create(
            image="ghcr.io/xjasonlyu/tun2socks:latest",
            name=gateway_name,
            detach=True,
            restart_policy={"Name": "unless-stopped"},
            capabilities=["NET_ADMIN"],
            devices=["/dev/net/tun:/dev/net/tun"],
            environment={
                "PROXY": proxy_url,
                "DNS": "8.8.8.8",
            },
            ports={"5555/tcp": None},
            labels={
                "cloudphone.device_id": device_id,
                "cloudphone.role": "proxy-gateway",
            }
        )
        gateway.start()

        # 2. 创建 Android 容器，共享网络
        android = self.client.containers.create(
            image="redroid/redroid:12.0.0_64only-latest",
            name=android_name,
            detach=True,
            network_mode=f"container:{gateway.id}",
            privileged=True,
            stdin_open=True,
            tty=True,
            volumes={f"./data/{device_id}": {"bind": "/data"}},
            command=[
                f"androidboot.redroid_width={android_config.get('width', 1080)}",
                f"androidboot.redroid_height={android_config.get('height', 2340)}",
                f"androidboot.redroid_dpi={android_config.get('dpi', 443)}",
                f"androidboot.redroid_fps={android_config.get('fps', 60)}",
            ],
            labels={
                "cloudphone.device_id": device_id,
                "cloudphone.role": "android",
            }
        )
        android.start()

        # 获取端口
        gateway.reload()
        port_mapping = gateway.attrs["NetworkSettings"]["Ports"]["5555/tcp"]
        adb_port = int(port_mapping[0]["HostPort"]) if port_mapping else 5555

        return {
            "device_id": device_id,
            "container_id": android.id,
            "gateway_id": gateway.id,
            "adb_port": adb_port,
            "proxy_enabled": True,
            "proxy_type": proxy.type,
        }
```

#### 3.7.5 API 接口

```bash
# 创建设备时指定代理
POST /api/v1/devices
{
    "name": "My Device",
    "config": {"width": 1080, "height": 2340},
    "proxy": {
        "type": "socks5",
        "host": "proxy.example.com",
        "port": 1080,
        "username": "user",      // 可选
        "password": "pass"       // 可选
    }
}

# 更新代理配置（需重启容器）
PUT /api/v1/devices/:id/proxy
{
    "type": "socks5",
    "host": "new-proxy.example.com",
    "port": 1080
}

# 禁用代理
DELETE /api/v1/devices/:id/proxy

# 查询代理状态
GET /api/v1/devices/:id/proxy
```

#### 3.7.6 配置文件说明

**环境变量 (.env)**:
```bash
# SOCKS5 代理配置
PROXY_URL=socks5://user:password@proxy.example.com:1080

# DNS 服务器
DNS_SERVER=8.8.8.8
```

**启动方式**:
```bash
# 不使用代理
docker-compose -f android-vm.yaml up -d

# 使用代理
docker-compose -f android-vm-with-proxy.yaml up -d
```

#### 3.7.7 代理池管理

用户可以批量上传代理，在创建设备时选择使用。

**MongoDB 数据模型 (proxies 集合)**:
```javascript
{
    "_id": ObjectId("..."),
    "proxy_id": "proxy-xxx",
    "user_id": "user-xxx",

    // 代理配置
    "type": "socks5",           // socks5, http, https
    "host": "192.168.1.100",
    "port": 1080,
    "username": "user",          // 可选
    "password": "pass",          // 可选

    // 元信息
    "name": "美国代理 01",
    "region": "us",              // us, jp, kr, sg, hk, tw, other
    "tags": ["美国", "高速", "稳定"],

    // 状态
    "status": "active",          // active, inactive, error
    "last_check": ISODate("2024-01-01T00:00:00Z"),
    "latency_ms": 120,           // 延迟（毫秒）

    // 使用统计
    "usage": {
        "device_count": 2,       // 使用此代理的设备数
        "total_devices": 15,     // 历史使用总数
        "devices": ["dev-001", "dev-002"]  // 当前使用的设备
    },

    "created_at": ISODate("2024-01-01T00:00:00Z"),
    "updated_at": ISODate("2024-01-01T00:00:00Z")
}
```

**API 接口**:
```bash
# 批量导入代理
POST /api/v1/proxies/import
Content-Type: text/plain

# 支持格式：
socks5://user:pass@192.168.1.100:1080 # 美国-01
socks5://user:pass@192.168.1.101:1080 # 美国-02
http://192.168.1.102:8080              # 日本-01
192.168.1.103:1080:user:pass           # 自定义格式

# 获取代理列表
GET /api/v1/proxies
?status=active           # 筛选状态
&region=us               # 筛选地区
&in_use=false            # 筛选未使用的
&page=1&page_size=20

# 创建单个代理
POST /api/v1/proxies
{
    "name": "美国代理 01",
    "type": "socks5",
    "host": "192.168.1.100",
    "port": 1080,
    "username": "user",
    "password": "pass",
    "region": "us",
    "tags": ["美国", "高速"]
}

# 更新代理
PUT /api/v1/proxies/:id

# 删除代理（检查是否在使用中）
DELETE /api/v1/proxies/:id

# 测试代理连通性
POST /api/v1/proxies/:id/test

# 批量测试
POST /api/v1/proxies/batch-test
{
    "proxy_ids": ["proxy-001", "proxy-002"]
}

# 获取代理使用情况
GET /api/v1/proxies/:id/usage
```

**代理列表响应**:
```json
{
    "code": 0,
    "data": {
        "total": 50,
        "items": [
            {
                "proxy_id": "proxy-001",
                "name": "美国代理 01",
                "type": "socks5",
                "host": "192.168.1.100",
                "port": 1080,
                "region": "us",
                "status": "active",
                "latency_ms": 120,
                "in_use": true,
                "device_count": 2,
                "devices": [
                    {"device_id": "dev-001", "name": "设备A"},
                    {"device_id": "dev-002", "name": "设备B"}
                ]
            },
            {
                "proxy_id": "proxy-002",
                "name": "日本代理 01",
                "type": "socks5",
                "host": "192.168.1.101",
                "port": 1080,
                "region": "jp",
                "status": "active",
                "latency_ms": 85,
                "in_use": false,
                "device_count": 0,
                "devices": []
            }
        ]
    }
}
```

**创建设备时选择代理**:
```bash
POST /api/v1/devices
{
    "name": "My Device",
    "android_version": "12",
    "config": {"width": 1080, "height": 2340},
    "proxy_id": "proxy-001"    // 选择已有代理
}
```

**Agent 端代理池管理**:
```python
# agent/proxy/proxy_pool.py
from dataclasses import dataclass
from typing import Optional, List
import asyncio
import aiohttp

@dataclass
class ProxyInfo:
    proxy_id: str
    type: str
    host: str
    port: int
    username: Optional[str] = None
    password: Optional[str] = None

    def to_url(self) -> str:
        auth = ""
        if self.username and self.password:
            auth = f"{self.username}:{self.password}@"
        return f"{self.type}://{auth}{self.host}:{self.port}"


class ProxyPool:
    """代理池管理"""

    def __init__(self, api_client):
        self.api_client = api_client
        self._cache: dict[str, ProxyInfo] = {}

    async def get_proxy(self, proxy_id: str) -> Optional[ProxyInfo]:
        """获取代理信息"""
        if proxy_id in self._cache:
            return self._cache[proxy_id]

        # 从 API 获取
        resp = await self.api_client.get(f"/proxies/{proxy_id}")
        if resp["code"] == 0:
            data = resp["data"]
            proxy = ProxyInfo(
                proxy_id=data["proxy_id"],
                type=data["type"],
                host=data["host"],
                port=data["port"],
                username=data.get("username"),
                password=data.get("password"),
            )
            self._cache[proxy_id] = proxy
            return proxy
        return None

    async def test_proxy(self, proxy: ProxyInfo) -> dict:
        """测试代理连通性"""
        try:
            connector = aiohttp.TCPConnector()
            proxy_url = proxy.to_url()

            async with aiohttp.ClientSession(connector=connector) as session:
                start = asyncio.get_event_loop().time()
                async with session.get(
                    "http://www.google.com/generate_204",
                    proxy=proxy_url,
                    timeout=aiohttp.ClientTimeout(total=10)
                ) as resp:
                    latency = int((asyncio.get_event_loop().time() - start) * 1000)
                    return {
                        "success": resp.status == 204,
                        "latency_ms": latency,
                        "error": None
                    }
        except Exception as e:
            return {
                "success": False,
                "latency_ms": 0,
                "error": str(e)
            }

    async def report_usage(self, proxy_id: str, device_id: str, action: str):
        """上报代理使用情况"""
        await self.api_client.post(f"/proxies/{proxy_id}/usage", {
            "device_id": device_id,
            "action": action  # bind, unbind
        })
```

**前端代理管理页面**:
```vue
<!-- frontend/src/views/ProxyManagement.vue -->
<template>
  <div class="proxy-management">
    <div class="header">
      <h2>代理管理</h2>
      <div class="actions">
        <el-button type="primary" @click="showImportDialog">
          批量导入
        </el-button>
        <el-button @click="showAddDialog">
          添加代理
        </el-button>
        <el-button @click="batchTest" :loading="testing">
          批量测试
        </el-button>
      </div>
    </div>

    <!-- 统计卡片 -->
    <el-row :gutter="20" class="stats">
      <el-col :span="6">
        <el-card>
          <div class="stat-item">
            <div class="stat-value">{{ stats.total }}</div>
            <div class="stat-label">总代理数</div>
          </div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card>
          <div class="stat-item active">
            <div class="stat-value">{{ stats.active }}</div>
            <div class="stat-label">可用</div>
          </div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card>
          <div class="stat-item in-use">
            <div class="stat-value">{{ stats.inUse }}</div>
            <div class="stat-label">使用中</div>
          </div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card>
          <div class="stat-item error">
            <div class="stat-value">{{ stats.error }}</div>
            <div class="stat-label">异常</div>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <!-- 筛选栏 -->
    <el-form :inline="true" class="filters">
      <el-form-item label="状态">
        <el-select v-model="filters.status" clearable>
          <el-option label="全部" value="" />
          <el-option label="可用" value="active" />
          <el-option label="异常" value="error" />
        </el-select>
      </el-form-item>
      <el-form-item label="地区">
        <el-select v-model="filters.region" clearable>
          <el-option label="全部" value="" />
          <el-option label="美国" value="us" />
          <el-option label="日本" value="jp" />
          <el-option label="韩国" value="kr" />
          <el-option label="香港" value="hk" />
        </el-select>
      </el-form-item>
      <el-form-item label="使用状态">
        <el-select v-model="filters.inUse" clearable>
          <el-option label="全部" value="" />
          <el-option label="使用中" value="true" />
          <el-option label="空闲" value="false" />
        </el-select>
      </el-form-item>
      <el-form-item>
        <el-button @click="fetchProxies">搜索</el-button>
      </el-form-item>
    </el-form>

    <!-- 代理列表 -->
    <el-table :data="proxies" @selection-change="handleSelectionChange">
      <el-table-column type="selection" width="50" />
      <el-table-column prop="name" label="名称" width="150" />
      <el-table-column prop="type" label="类型" width="80">
        <template #default="{ row }">
          <el-tag size="small">{{ row.type.toUpperCase() }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="host" label="地址" width="200">
        <template #default="{ row }">
          {{ row.host }}:{{ row.port }}
        </template>
      </el-table-column>
      <el-table-column prop="region" label="地区" width="80">
        <template #default="{ row }">
          {{ regionMap[row.region] || row.region }}
        </template>
      </el-table-column>
      <el-table-column prop="status" label="状态" width="100">
        <template #default="{ row }">
          <el-tag :type="row.status === 'active' ? 'success' : 'danger'">
            {{ row.status === 'active' ? '可用' : '异常' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="latency_ms" label="延迟" width="80">
        <template #default="{ row }">
          <span :class="getLatencyClass(row.latency_ms)">
            {{ row.latency_ms }}ms
          </span>
        </template>
      </el-table-column>
      <el-table-column prop="in_use" label="使用状态" width="120">
        <template #default="{ row }">
          <el-tag v-if="row.in_use" type="warning">
            使用中 ({{ row.device_count }})
          </el-tag>
          <el-tag v-else type="info">空闲</el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="devices" label="关联设备" min-width="200">
        <template #default="{ row }">
          <div v-for="device in row.devices" :key="device.device_id">
            <router-link :to="`/devices/${device.device_id}`">
              {{ device.name }}
            </router-link>
          </div>
          <span v-if="!row.devices?.length">-</span>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="180" fixed="right">
        <template #default="{ row }">
          <el-button size="small" @click="testProxy(row)">测试</el-button>
          <el-button size="small" @click="editProxy(row)">编辑</el-button>
          <el-button size="small" type="danger" @click="deleteProxy(row)"
                     :disabled="row.in_use">
            删除
          </el-button>
        </template>
      </el-table-column>
    </el-table>

    <!-- 批量导入对话框 -->
    <el-dialog v-model="importDialogVisible" title="批量导入代理" width="600px">
      <el-input
        v-model="importText"
        type="textarea"
        :rows="10"
        placeholder="每行一个代理，支持格式：
socks5://user:pass@host:port # 备注
http://host:port # 备注
host:port:user:pass # 备注"
      />
      <template #footer>
        <el-button @click="importDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="importProxies" :loading="importing">
          导入
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>
```

#### 3.7.8 性能指标

| 指标 | 目标值 |
|-----|-------|
| 代理连接延迟 | < 100ms |
| 吞吐量 | > 100 Mbps |
| UDP 支持 | 支持 (需 SOCKS5 代理支持) |

### 3.8 多版本支持

#### 3.8.1 支持的 Android 版本

| 版本 | 镜像 | API Level | 状态 | 推荐 |
|-----|------|-----------|------|------|
| Android 10 | `redroid/redroid:10.0.0_64only-latest` | 29 | 稳定 | 兼容老旧应用 |
| Android 11 | `redroid/redroid:11.0.0_64only-latest` | 30 | 稳定 | ✅ 推荐 |
| Android 12 | `redroid/redroid:12.0.0_64only-latest` | 31 | 稳定 | ✅ 推荐 |
| Android 13 | `redroid/redroid:13.0.0_64only-latest` | 33 | 稳定 | 新特性 |
| Android 14 | `redroid/redroid:14.0.0_64only-latest` | 34 | 最新 | 测试用 |

#### 3.8.2 镜像选择说明

```bash
# 完整版（包含 32 位支持）
redroid/redroid:12.0.0-latest

# 仅 64 位（性能更好，推荐）
redroid/redroid:12.0.0_64only-latest
```

**64only vs 完整版：**
- `64only`: 性能更好，内存占用低，不支持 32 位应用
- 完整版: 兼容 32 位应用，资源占用稍高

#### 3.8.3 设备规格配置

```yaml
# device-profiles.yaml
profiles:
  basic:
    name: "入门型"
    specs: { cpu: 2, memory: "2GB" }
    display: { width: 720, height: 1280, fps: 30 }

  standard:
    name: "标准型"
    specs: { cpu: 4, memory: "4GB" }
    display: { width: 1080, height: 2340, fps: 60 }

  premium:
    name: "旗舰型"
    specs: { cpu: 8, memory: "8GB" }
    display: { width: 1440, height: 3200, fps: 90 }
```

#### 3.8.4 端口规划

| 端口范围 | 用途 |
|---------|------|
| 4550-4559 | Android 10 设备 |
| 4560-4569 | Android 11 设备 |
| 4570-4579 | Android 12 设备 |
| 4580-4589 | Android 13 设备 |
| 4590-4599 | Android 14 设备 |

#### 3.8.5 KVM 硬件加速要求 (生产环境必需)

**⚠️ 生产环境必须支持 KVM (Kernel-based Virtual Machine)**

##### 为什么需要 KVM

redroid 容器依赖 KVM 进行硬件加速虚拟化。没有 KVM 支持时：

1. **网络崩溃**: Android 的 `netd` 服务在 QEMU 软件模拟模式下反复崩溃
   - 症状: `init: Service 'netd' (pid XXXXX) received signal 6`
   - 导致容器内网络完全不可用

2. **性能极差**: QEMU 软件模拟性能无法满足实时交互需求 (>100ms 延迟)

3. **稳定性问题**: 多个 Android 系统服务在模拟模式下不稳定

##### KVM 检测

```bash
# 检查 KVM 支持
ls -la /dev/kvm

# 检查 CPU 虚拟化支持
grep -E 'vmx|svm' /proc/cpuinfo

# 检查 KVM 内核模块
lsmod | grep kvm
```

##### Agent 自动处理

Agent 启动时自动检测 KVM：

```python
# KVM 可用时
INFO - KVM supported: /dev/kvm is accessible
# 使用内部网络模式，容器间直接通信

# KVM 不可用时
WARNING - KVM not supported: /dev/kvm does not exist
INFO - Using host network mode for device xxx (no KVM)
# 自动切换到 host 网络模式 (仅用于开发测试)
```

##### 云服务器选择

| 云服务商 | 支持 KVM 的实例类型 |
|----------|---------------------|
| AWS | 所有 EC2 实例 |
| 阿里云 | 通用型 g7, 计算型 c7 |
| 腾讯云 | 标准型 S5/S6, 计算型 C5/C6 |
| 华为云 | 通用计算增强型 C6 |

> **注意**: 某些 VPS 或容器化 PaaS 可能不支持嵌套虚拟化，无法运行 redroid。

---

## 4. 通信协议

### 4.1 NATS 消息格式

Agent 通过 NATS 与控制平面通信，所有消息使用 JSON 格式。

#### 4.1.1 NATS Subject 设计

```
# Agent 管理
agent.register          # Agent 注册
agent.unregister        # Agent 注销
agent.heartbeat         # Agent 心跳

# 设备命令
command.{agent_id}.device.create/start/stop/delete/restart

# 输入控制
command.{agent_id}.input.tap/swipe/key/text

# 流控制
command.{agent_id}.stream.start/stop/config

# 截图录像
command.{agent_id}.screenshot.capture     # 截图 (通过预签名 URL 上传)
command.{agent_id}.recording.start/stop   # 录像

# 备份恢复
command.{agent_id}.backup.create/restore

# 事件
event.device.*          # 设备事件
event.agent.*           # Agent 事件
event.stream.*          # 流事件
```

#### 4.1.1.1 API Gateway 订阅的 NATS Subject

API Gateway 启动时订阅以下 NATS Subject（顺序订阅，非并发 goroutine）：

| Subject | 处理函数 | 说明 |
|---------|---------|------|
| `agent.heartbeat` | `handleAgentHeartbeat` | 接收 Agent 心跳，更新 MongoDB 中 `last_heartbeat` |
| `agent.register` | `handleAgentRegister` | Agent 上线注册，写入 agents 集合 |
| `agent.unregister` | `handleAgentUnregister` | Agent 下线注销 |
| `stream.session.request.*` | `handleSessionRequest` | 流会话请求 |
| `device.*.status` | `handleDeviceStatusNATS` | 设备状态变更事件 |

> **重要**: NATS 订阅必须使用顺序方式（sequential subscription），不能使用 `go func()` 并发 goroutine 订阅。
> 并发 goroutine 订阅会导致部分 `Subscribe()` 调用静默失败（不返回 error 但实际未注册到 NATS Server），
> 从而导致 API Gateway 收不到 Agent 心跳，最终使调度器因心跳超时（>60s）过滤掉所有 Agent，
> 用户创建设备时报 "Agent 不可用" 错误。详见 `api-gateway/cmd/server/main.go` 中 `initNATSSubscription()` 的实现。

#### 4.1.1.2 Agent 发布的 NATS Subject

| Subject | 触发时机 | 说明 |
|---------|---------|------|
| `agent.heartbeat` | 每 10 秒 | Agent 心跳（包含资源使用信息） |
| `agent.register` | Agent 启动时 | 注册 Agent 到控制平面 |
| `agent.unregister` | Agent 优雅关闭时 | 注销 Agent |
| `device.{device_id}.status` | 设备状态变更 | 设备创建/启动/停止完成通知 |

#### 4.1.2 命令消息格式

```json
// 设备创建命令
{
    "command_id": "cmd-xxx",
    "device_id": "D12345678",
    "action": "create",
    "params": {
        "width": 1080,
        "height": 2340,
        "dpi": 443,
        "fps": 60,
        "android_version": "12",
        "memory": 2048
    },
    "backup_id": "backup-xxx"  // 可选，从备份恢复
}

// 流启动命令 (包含预签名 URL)
{
    "command_id": "cmd-xxx",
    "device_id": "D12345678",
    "action": "start",
    "stream_url": "ws://192.168.1.200:8081/ws/agent",
    "session_key": "eyJhbGciOiJIUzI1NiIs..."  // JWT token
}

// 备份创建命令 (包含预签名 URL)
{
    "command_id": "cmd-xxx",
    "device_id": "D12345678",
    "action": "create",
    "upload_url": "https://minio:9000/cloudphone/backups/xxx.tar.zst?X-Amz-Signature=...",
    "backup_type": "latest"
}
```

#### 4.1.3 事件消息格式

```json
// Agent 注册事件
{
    "event_id": "evt-xxx",
    "event_type": "agent.register",
    "timestamp": "2024-01-01T00:00:00Z",
    "data": {
        "agent_id": "agent-001",
        "name": "Agent Node 1",
        "host": "192.168.1.100",
        "max_devices": 50,
        "labels": {"region": "beijing"}
    }
}

// 设备状态事件
{
    "event_id": "evt-xxx",
    "event_type": "device.status",
    "timestamp": "2024-01-01T00:00:00Z",
    "data": {
        "device_id": "D12345678",
        "agent_id": "agent-001",
        "status": "running",  // creating, running, stopping, stopped, error
        "message": ""
    }
}
```

### 4.2 WebSocket 协议（用户 <-> Agent）

#### 4.2.1 消息格式

使用 MessagePack 进行二进制序列化：

```typescript
interface WebSocketMessage {
    type: 'video' | 'touch' | 'key' | 'command' | 'status';
    // 根据类型不同有不同的 payload
}

// 视频帧
interface VideoFrame {
    type: 'video';
    pts: number;      // 时间戳
    data: Uint8Array; // H.264 数据
}

// 触摸事件
interface TouchEvent {
    type: 'touch';
    action: 'down' | 'move' | 'up';
    x: number;
    y: number;
    pointerId: number;
}

// 按键事件
interface KeyEvent {
    type: 'key';
    action: 'down' | 'up';
    keyCode: number;
}

// 命令
interface Command {
    type: 'command';
    action: 'start_automation' | 'stop_automation' | 'screenshot';
    script?: string;
}
```

---

## 5. 用户角色与配额系统

### 5.1 用户角色

#### 5.1.1 角色定义

**系统管理类:**

| 角色 | 代码 | 说明 | 典型场景 |
|-----|------|------|---------|
| 超级管理员 | `super_admin` | 系统最高权限，管理所有资源和配置 | 系统 owner、CTO |
| 系统管理员 | `admin` | 日常运维，管理用户和资源 | 运维团队 |

**业务运营类:**

| 角色 | 代码 | 说明 | 典型场景 |
|-----|------|------|---------|
| 运营人员 | `operator` | 查看运营数据、处理用户问题 | 运营团队 |
| 财务人员 | `finance` | 查看订单、收入、处理退款 | 财务部门 |
| 客服人员 | `support` | 处理工单、用户反馈 | 客服团队 |
| 销售人员 | `sales` | 跟进客户、查看销售数据 | 销售团队 |

**销售渠道类:**

| 角色 | 代码 | 说明 | 典型场景 |
|-----|------|------|---------|
| 代理商 | `reseller` | 发展下级用户，独立管理后台，可自定义定价 | 渠道代理商 |

**用户类:**

| 角色 | 代码 | 说明 | 典型场景 |
|-----|------|------|---------|
| 企业用户 | `enterprise` | 高级付费用户，支持团队管理 | 企业客户 |
| 普通用户 | `user` | 标准付费用户 | 个人用户 |
| 试用用户 | `trial` | 免费试用，功能受限 | 新用户注册 |

**审计类:**

| 角色 | 代码 | 说明 | 典型场景 |
|-----|------|------|---------|
| 审计员 | `auditor` | 只读权限，查看日志、审计操作记录 | 合规、安全审计 |

#### 5.1.2 权限矩阵

| 权限模块 | super_admin | admin | operator | finance | support | sales | reseller | enterprise | user | trial | auditor |
|---------|:-----------:|:-----:|:--------:|:-------:|:-------:|:-----:|:--------:|:----------:|:----:|:-----:|:-------:|
| **系统管理** |
| 系统配置 | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | 👁️ |
| Agent 管理 | ✅ | ✅ | 👁️ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | 👁️ |
| 套餐管理 | ✅ | ✅ | ❌ | 👁️ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | 👁️ |
| **用户管理** |
| 查看所有用户 | ✅ | ✅ | ✅ | 👁️ | 👁️ | 👁️ | 👁️(下级) | ❌ | ❌ | ❌ | 👁️ |
| 创建/修改用户 | ✅ | ✅ | ✅ | ❌ | ❌ | ✅ | ✅(下级) | ❌ | ❌ | ❌ | ❌ |
| 暂停/删除用户 | ✅ | ✅ | ❌ | ❌ | ❌ | ❌ | ✅(下级) | ❌ | ❌ | ❌ | ❌ |
| 修改用户角色 | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ |
| 修改用户配额 | ✅ | ✅ | ❌ | ❌ | ❌ | ❌ | ✅(下级) | ❌ | ❌ | ❌ | ❌ |
| **设备管理** |
| 创建设备 | ✅ | ✅ | ❌ | ❌ | ❌ | ❌ | ✅ | ✅ | ✅ | ✅(1个) | ❌ |
| 查看设备 | 所有 | 所有 | 所有 | ❌ | 👁️(协助) | ❌ | 下级 | 自己 | 自己 | 自己 | 👁️ |
| 操作设备 | 所有 | 所有 | 协助 | ❌ | 协助 | ❌ | 下级 | 自己 | 自己 | 自己 | ❌ |
| **备份管理** |
| 创建备份 | ✅ | ✅ | ❌ | ❌ | ❌ | ❌ | ✅ | ✅ | ✅ | ✅(限) | ❌ |
| 查看备份 | 所有 | 所有 | ❌ | ❌ | 👁️(协助) | ❌ | 下级 | 自己 | 自己 | 自己 | 👁️ |
| **财务/订单** |
| 查看订单 | ✅ | ✅ | 👁️ | ✅ | ❌ | 👁️ | 下级 | 自己 | 自己 | ❌ | 👁️ |
| 处理退款 | ✅ | ❌ | ❌ | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | 👁️ |
| 查看收入报表 | ✅ | ✅ | 👁️ | ✅ | ❌ | 👁️ | 下级 | ❌ | ❌ | ❌ | 👁️ |
| **客服支持** |
| 查看工单 | ✅ | ✅ | ✅ | ❌ | ✅ | 👁️ | 下级 | 自己 | 自己 | 自己 | 👁️ |
| 处理工单 | ✅ | ✅ | ✅ | ❌ | ✅ | ❌ | 下级 | ❌ | ❌ | ❌ | ❌ |
| **代理功能** |
| 发展下级用户 | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ✅ | ❌ | ❌ | ❌ | ❌ |
| 自定义定价 | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ✅ | ❌ | ❌ | ❌ | ❌ |
| **团队管理** |
| 管理团队成员 | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ✅ | ❌ | ❌ | ❌ |
| 团队设备共享 | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ✅ | ❌ | ❌ | ❌ |
| **审计日志** |
| 查看操作日志 | ✅ | ✅ | 👁️ | 👁️ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ✅ |
| 查看登录日志 | ✅ | ✅ | 👁️ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ | ✅ |

> ✅ = 完全权限 | 👁️ = 只读权限 | ❌ = 无权限 | 协助 = 需用户授权的协助模式

#### 5.1.3 角色继承与授权

```
super_admin
    │
    ├── admin (可授予)
    │       │
    │       ├── operator
    │       ├── support
    │       └── sales
    │
    ├── finance (独立，仅 super_admin 可授予)
    │
    └── auditor (独立，仅 super_admin 可授予)

reseller (独立渠道体系)
    │
    ├── 可发展下级 reseller
    └── 可发展 enterprise / user

enterprise (企业体系)
    │
    └── 可添加团队成员 (team_admin, team_member)
```

#### 5.1.4 协助模式

客服人员 (`support`) 和运营人员 (`operator`) 可以通过"协助模式"临时操作用户设备：

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                              协助模式流程                                    │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  1. 客服发起协助请求                                                         │
│     POST /support/assist/request                                            │
│     { "user_id": "user-xxx", "device_id": "dev-xxx", "reason": "问题排查" }  │
│                                                                             │
│  2. 用户收到通知，确认授权                                                   │
│     POST /support/assist/confirm                                            │
│     { "request_id": "req-xxx", "accept": true }                             │
│                                                                             │
│  3. 授权有效期: 30 分钟                                                      │
│     - 可随时取消授权                                                         │
│     - 所有操作记录日志                                                       │
│     - 用户可实时查看操作画面                                                 │
│                                                                             │
│  4. 协助结束                                                                 │
│     - 超时自动结束                                                           │
│     - 客服主动结束                                                           │
│     - 用户主动取消                                                           │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

#### 5.1.5 权限检查实现

```go
// api-gateway/middleware/rbac.go

type Permission string

const (
    // 系统管理
    PermSystemConfig   Permission = "system:config"
    PermAgentManage    Permission = "agent:manage"
    PermPlanManage     Permission = "plan:manage"

    // 用户管理
    PermUserRead       Permission = "user:read"
    PermUserWrite      Permission = "user:write"
    PermUserRole       Permission = "user:role"
    PermUserQuota      Permission = "user:quota"

    // 设备管理
    PermDeviceRead     Permission = "device:read"
    PermDeviceWrite    Permission = "device:write"
    PermDeviceAssist   Permission = "device:assist"

    // 备份管理
    PermBackupRead     Permission = "backup:read"
    PermBackupWrite    Permission = "backup:write"

    // 财务
    PermFinanceRead    Permission = "finance:read"
    PermFinanceWrite   Permission = "finance:write"

    // 客服
    PermTicketRead     Permission = "ticket:read"
    PermTicketWrite    Permission = "ticket:write"

    // 代理
    PermResellerManage Permission = "reseller:manage"

    // 团队
    PermTeamManage     Permission = "team:manage"

    // 审计
    PermAuditRead      Permission = "audit:read"
)

var rolePermissions = map[string][]Permission{
    "super_admin": {
        PermSystemConfig, PermAgentManage, PermPlanManage,
        PermUserRead, PermUserWrite, PermUserRole, PermUserQuota,
        PermDeviceRead, PermDeviceWrite, PermDeviceAssist,
        PermBackupRead, PermBackupWrite,
        PermFinanceRead, PermFinanceWrite,
        PermTicketRead, PermTicketWrite,
        PermResellerManage,
        PermTeamManage,
        PermAuditRead,
    },
    "admin": {
        PermAgentManage,
        PermUserRead, PermUserWrite, PermUserQuota,
        PermDeviceRead, PermDeviceWrite, PermDeviceAssist,
        PermBackupRead, PermBackupWrite,
        PermFinanceRead,
        PermTicketRead, PermTicketWrite,
        PermAuditRead,
    },
    "operator": {
        PermUserRead, PermUserWrite,
        PermDeviceRead, PermDeviceAssist,
        PermTicketRead, PermTicketWrite,
        PermAuditRead,
    },
    "finance": {
        PermUserRead,
        PermFinanceRead, PermFinanceWrite,
        PermAuditRead,
    },
    "support": {
        PermUserRead,
        PermDeviceRead, PermDeviceAssist,
        PermTicketRead, PermTicketWrite,
    },
    "sales": {
        PermUserRead, PermUserWrite,
        PermFinanceRead,
        PermTicketRead,
    },
    "reseller": {
        PermUserRead, PermUserWrite, PermUserQuota,
        PermDeviceRead, PermDeviceWrite,
        PermBackupRead, PermBackupWrite,
        PermFinanceRead,
        PermTicketRead, PermTicketWrite,
        PermResellerManage,
    },
    "enterprise": {
        PermDeviceRead, PermDeviceWrite,
        PermBackupRead, PermBackupWrite,
        PermTicketRead, PermTicketWrite,
        PermTeamManage,
    },
    "user": {
        PermDeviceRead, PermDeviceWrite,
        PermBackupRead, PermBackupWrite,
        PermTicketRead, PermTicketWrite,
    },
    "trial": {
        PermDeviceRead, PermDeviceWrite,
        PermBackupRead, PermBackupWrite,
        PermTicketRead, PermTicketWrite,
    },
    "auditor": {
        PermUserRead,
        PermDeviceRead,
        PermBackupRead,
        PermFinanceRead,
        PermAuditRead,
    },
}

func CheckPermission(role string, perm Permission) bool {
    perms, ok := rolePermissions[role]
    if !ok {
        return false
    }
    for _, p := range perms {
        if p == perm {
            return true
        }
    }
    return false
}

// 资源所有权检查
func CheckResourceOwnership(userID, resourceUserID string) bool {
    return userID == resourceUserID
}

// 代理商下级检查
func CheckResellerSubordinate(resellerID, targetUserID string) bool {
    // 查询目标用户是否是代理商的下级
    var user struct {
        ResellerID string `bson:"reseller_id"`
    }
    err := db.Collection("users").FindOne(ctx,
        bson.M{"user_id": targetUserID},
        options.Projection().SetProjection(bson.M{"reseller_id": 1}),
    ).Decode(&user)
    if err != nil {
        return false
    }
    return user.ResellerID == resellerID
}
```

### 5.2 配额系统

#### 5.2.1 配额项定义

| 配额项 | 代码 | 说明 |
|-------|------|------|
| 最大设备数 | `max_devices` | 同时存在的设备数量上限 |
| 运行设备数 | `max_running_devices` | 同时运行的设备数量上限 |
| 备份数量 | `max_backups` | 保存的备份数量上限 |
| 备份存储空间 | `max_backup_storage_gb` | 备份占用的存储空间上限 |
| 每日备份次数 | `max_daily_backups` | 每天创建备份的次数上限 |
| 代理数量 | `max_proxies` | 可分配的代理数量上限 |
| 自动化脚本数 | `max_scripts` | 保存的自动化脚本数量上限 |

#### 5.2.2 默认配额方案

**用户类角色配额:**

| 配额项 | trial | user | enterprise | reseller |
|-------|-------|------|------------|----------|
| 最大设备数 | 1 | 5 | 50 | 100 |
| 运行设备数 | 1 | 3 | 20 | 30 |
| 备份数量 | 2 | 20 | 200 | 100 |
| 备份存储空间 | 2 GB | 50 GB | 500 GB | 200 GB |
| 每日备份次数 | 2 | 10 | 100 | 50 |
| 代理数量 | 0 | 5 | 50 | 100 |
| 自动化脚本数 | 1 | 10 | 100 | 50 |
| 团队成员数 | 0 | 0 | 20 | 0 |

**管理类角色配额:**

| 配额项 | admin | operator | support | sales | finance | auditor |
|-------|-------|----------|---------|-------|---------|---------|
| 最大设备数 | - | - | - | - | - | - |
| 运行设备数 | - | - | - | - | - | - |
| 备份数量 | - | - | - | - | - | - |
| 其他限制 | 无限制 | 无限制 | 无限制 | 无限制 | 无限制 | 无限制 |

> 管理类角色不受配额限制，因为他们的操作是工作需要，不是个人使用。
> `-` 表示该角色不创建设备，使用协助模式操作用户设备。

#### 5.2.3 配额数据模型

```javascript
// MongoDB: plans 集合 (套餐定义)
{
    "_id": ObjectId("..."),
    "plan_id": "plan-basic",
    "name": "基础版",
    "description": "适合个人用户",
    "price": {
        "monthly": 99,      // 月费（元）
        "yearly": 999       // 年费（元）
    },
    "quota": {
        "max_devices": 5,
        "max_running_devices": 3,
        "max_backups": 20,
        "max_backup_storage_gb": 50,
        "max_daily_backups": 10,
        "max_proxies": 5,
        "max_scripts": 10
    },
    "features": [
        "1080p 视频流",
        "60 FPS",
        "SOCKS5 代理支持"
    ],
    "is_active": true,
    "created_at": ISODate("2024-01-01T00:00:00Z")
}

// 预设套餐
// plan-trial: 试用版（免费）
// plan-basic: 基础版
// plan-pro: 专业版
// plan-enterprise: 企业版
```

```javascript
// MongoDB: users 集合 (用户配额)
{
    "_id": ObjectId("..."),
    "user_id": "user-xxx",
    "username": "user001",
    "email": "user@example.com",
    "password_hash": "$2b$12$...",

    "role": "user",                 // super_admin, admin, user, trial

    // 套餐信息
    "plan": {
        "plan_id": "plan-basic",
        "name": "基础版",
        "started_at": ISODate("2024-01-01T00:00:00Z"),
        "expires_at": ISODate("2025-01-01T00:00:00Z"),
        "is_trial": false
    },

    // 配额限制（可覆盖套餐默认值）
    "quota": {
        "max_devices": 5,
        "max_running_devices": 3,
        "max_backups": 20,
        "max_backup_storage_gb": 50,
        "max_daily_backups": 10,
        "max_proxies": 5,
        "max_scripts": 10
    },

    // 当前使用量
    "usage": {
        "devices": 2,               // 已创建设备数
        "running_devices": 1,       // 正在运行的设备数
        "backups": 5,               // 备份数量
        "backup_storage_gb": 12.5,  // 备份占用空间
        "daily_backups": 3,         // 今日备份次数
        "daily_backups_reset": ISODate("2024-01-02T00:00:00Z"),  // 每日重置时间
        "proxies": 2,               // 已分配代理数
        "scripts": 3                // 脚本数量
    },

    "status": "active",             // active, suspended, deleted
    "created_at": ISODate("2024-01-01T00:00:00Z"),
    "updated_at": ISODate("2024-01-01T00:00:00Z")
}
```

#### 5.2.4 配额检查服务

```go
// api-gateway/service/quota.go

type QuotaService struct {
    db *mongo.Database
}

type QuotaCheckResult struct {
    Allowed bool   `json:"allowed"`
    Reason  string `json:"reason,omitempty"`
    Current int    `json:"current,omitempty"`
    Limit   int    `json:"limit,omitempty"`
}

func (s *QuotaService) CheckQuota(userID string, quotaType string) (*QuotaCheckResult, error) {
    ctx := context.Background()

    // 获取用户信息
    var user struct {
        Quota map[string]int `bson:"quota"`
        Usage map[string]any `bson:"usage"`
    }
    err := s.db.Collection("users").FindOne(ctx, bson.M{"user_id": userID}).Decode(&user)
    if err != nil {
        return nil, err
    }

    // 检查配额
    switch quotaType {
    case "device":
        return s.checkLimit(user.Usage["devices"].(int32), user.Quota["max_devices"], "设备数量")
    case "running_device":
        return s.checkLimit(user.Usage["running_devices"].(int32), user.Quota["max_running_devices"], "运行设备数")
    case "backup":
        return s.checkLimit(user.Usage["backups"].(int32), user.Quota["max_backups"], "备份数量")
    case "backup_storage":
        current := user.Usage["backup_storage_gb"].(float64)
        limit := float64(user.Quota["max_backup_storage_gb"])
        if current >= limit {
            return &QuotaCheckResult{
                Allowed: false,
                Reason:  "备份存储空间不足",
                Current: int(current),
                Limit:   int(limit),
            }, nil
        }
    case "daily_backup":
        // 检查是否需要重置每日计数
        s.resetDailyBackupIfNeeded(userID, user.Usage)
        return s.checkLimit(user.Usage["daily_backups"].(int32), user.Quota["max_daily_backups"], "今日备份次数")
    case "proxy":
        return s.checkLimit(user.Usage["proxies"].(int32), user.Quota["max_proxies"], "代理数量")
    case "script":
        return s.checkLimit(user.Usage["scripts"].(int32), user.Quota["max_scripts"], "脚本数量")
    }

    return &QuotaCheckResult{Allowed: true}, nil
}

func (s *QuotaService) checkLimit(current, limit int, name string) (*QuotaCheckResult, error) {
    if limit == -1 {  // -1 表示无限制
        return &QuotaCheckResult{Allowed: true}, nil
    }
    if current >= limit {
        return &QuotaCheckResult{
            Allowed: false,
            Reason:  fmt.Sprintf("%s已达上限", name),
            Current: current,
            Limit:   limit,
        }, nil
    }
    return &QuotaCheckResult{Allowed: true}, nil
}

// 更新使用量
func (s *QuotaService) IncrementUsage(userID string, field string, delta int) error {
    ctx := context.Background()
    return s.db.Collection("users").UpdateOne(
        ctx,
        bson.M{"user_id": userID},
        bson.M{"$inc": bson.M{"usage." + field: delta}},
    ).Err()
}
```

### 5.3 使用量统计

#### 5.3.1 使用量更新时机

| 操作 | 更新字段 | 增量 |
|-----|---------|------|
| 创建设备 | usage.devices | +1 |
| 删除设备 | usage.devices | -1 |
| 启动设备 | usage.running_devices | +1 |
| 停止设备 | usage.running_devices | -1 |
| 创建备份 | usage.backups, usage.backup_storage_gb, usage.daily_backups | +1, +size, +1 |
| 删除备份 | usage.backups, usage.backup_storage_gb | -1, -size |
| 分配代理 | usage.proxies | +1 |
| 释放代理 | usage.proxies | -1 |
| 创建脚本 | usage.scripts | +1 |
| 删除脚本 | usage.scripts | -1 |

#### 5.3.2 使用量校准

```go
// 定期校准使用量（防止数据不一致）
func (s *QuotaService) RecalculateUsage(userID string) error {
    ctx := context.Background()

    // 统计设备数
    deviceCount, _ := s.db.Collection("devices").CountDocuments(ctx, bson.M{"user_id": userID})
    runningCount, _ := s.db.Collection("devices").CountDocuments(ctx, bson.M{
        "user_id": userID,
        "status": "running",
    })

    // 统计备份数和存储空间
    backupPipeline := []bson.M{
        {"$match": bson.M{"user_id": userID, "status": bson.M{"$ne": "deleted"}}},
        {"$group": bson.M{
            "_id": nil,
            "count": bson.M{"$sum": 1},
            "size": bson.M{"$sum": "$size_mb"},
        }},
    }
    cursor, _ := s.db.Collection("backups").Aggregate(ctx, backupPipeline)
    var backupStats struct {
        Count int32   `bson:"count"`
        Size  float64 `bson:"size"`
    }
    cursor.Next(ctx)
    cursor.Decode(&backupStats)

    // 更新使用量
    return s.db.Collection("users").UpdateOne(ctx,
        bson.M{"user_id": userID},
        bson.M{"$set": bson.M{
            "usage.devices":           deviceCount,
            "usage.running_devices":   runningCount,
            "usage.backups":           backupStats.Count,
            "usage.backup_storage_gb": backupStats.Size / 1024,  // MB to GB
            "usage.updated_at":        time.Now(),
        }},
    ).Err()
}
```

### 5.4 套餐管理 API

#### 5.4.1 套餐列表

**GET** `/plans`

**响应:**
```json
{
    "code": 0,
    "data": {
        "items": [
            {
                "plan_id": "plan-trial",
                "name": "试用版",
                "description": "免费试用，功能受限",
                "price": {
                    "monthly": 0,
                    "yearly": 0
                },
                "quota": {
                    "max_devices": 1,
                    "max_running_devices": 1,
                    "max_backups": 2,
                    "max_backup_storage_gb": 2
                },
                "features": ["720p 视频流", "30 FPS"]
            },
            {
                "plan_id": "plan-basic",
                "name": "基础版",
                "price": {"monthly": 99, "yearly": 999},
                "quota": {...}
            }
        ]
    }
}
```

#### 5.4.2 订阅套餐

**POST** `/users/me/subscription`

**请求体:**
```json
{
    "plan_id": "plan-basic",
    "billing_cycle": "monthly"  // monthly, yearly
}
```

#### 5.4.3 查看使用量

**GET** `/users/me/usage`

**响应:**
```json
{
    "code": 0,
    "data": {
        "quota": {
            "max_devices": 5,
            "max_running_devices": 3,
            "max_backups": 20,
            "max_backup_storage_gb": 50
        },
        "usage": {
            "devices": 2,
            "running_devices": 1,
            "backups": 5,
            "backup_storage_gb": 12.5,
            "daily_backups": 3,
            "daily_backups_limit": 10
        },
        "plan": {
            "plan_id": "plan-basic",
            "name": "基础版",
            "expires_at": "2025-01-01T00:00:00Z"
        }
    }
}
```

### 5.5 管理员功能

#### 5.5.1 用户管理 API

```
GET    /admin/users              # 用户列表
GET    /admin/users/:id          # 用户详情
PUT    /admin/users/:id          # 修改用户信息
PUT    /admin/users/:id/role     # 修改用户角色
PUT    /admin/users/:id/quota    # 修改用户配额
POST   /admin/users/:id/suspend  # 暂停用户
POST   /admin/users/:id/activate # 激活用户
DELETE /admin/users/:id          # 删除用户
```

#### 5.5.2 系统概览 API

**GET** `/admin/overview`

**响应:**
```json
{
    "code": 0,
    "data": {
        "users": {
            "total": 150,
            "active": 120,
            "trial": 30,
            "suspended": 5
        },
        "devices": {
            "total": 350,
            "running": 180,
            "stopped": 170
        },
        "backups": {
            "total": 1200,
            "storage_gb": 1250.5
        },
        "agents": {
            "total": 5,
            "online": 4,
            "offline": 1
        }
    }
}
```

### 5.6 时长计费系统

系统采用**基于使用时长的计费模式**，用户购买时长余额，设备运行时按实际使用时间扣费。

#### 5.6.1 计费原理

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                          时长计费系统                                        │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│   用户余额: 100 分钟                                                         │
│                                                                             │
│   ┌─────────────────┐     ┌─────────────────┐                              │
│   │    设备 A       │     │    设备 B       │                              │
│   │   运行 10 分钟   │     │   运行 10 分钟   │                              │
│   └────────┬────────┘     └────────┬────────┘                              │
│            │                       │                                       │
│            └───────────┬───────────┘                                       │
│                        │                                                   │
│                        ▼                                                   │
│              总计消耗: 10 + 10 = 20 分钟                                    │
│              余额: 100 - 20 = 80 分钟                                       │
│                                                                             │
│   ⚠️ 余额不足时，自动停止所有运行中的设备                                      │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

**计费规则:**

| 场景 | 计费方式 | 说明 |
|-----|---------|------|
| 单设备运行 | 运行时长 × 1 | 1台设备运行10分钟 = 扣10分钟 |
| 多设备并行 | 各设备时长累加 | 2台设备各10分钟 = 扣20分钟 |
| 设备闲置 | 照常计费 | 只要设备在运行状态就计费 |
| 自动化任务 | 照常计费 | 自动化期间设备运行时间计入 |
| 余额不足 | 自动停止 | 余额为0时停止所有设备 |

#### 5.6.2 时长余额管理

**用户余额数据模型:**

```javascript
// MongoDB: users 集合
{
    "_id": ObjectId("..."),
    "user_id": "user-xxx",

    // 时长余额 (分钟)
    "balance": {
        "minutes": 500,                    // 当前余额 (分钟)
        "total_purchased": 1000,           // 累计购买 (分钟)
        "total_used": 500,                 // 累计使用 (分钟)
        "total_gifted": 200,               // 累计获赠 (分钟)
        "last_deduct_time": ISODate("...") // 上次扣费时间
    },

    // 计费状态
    "billing": {
        "low_balance_threshold": 30,       // 低余额警告阈值 (分钟)
        "auto_stop_on_empty": true,        // 余额为0时自动停止设备
        "notify_on_low_balance": true      // 低余额时发送通知
    }
}
```

**余额变更记录:**

```javascript
// MongoDB: balance_transactions 集合
{
    "_id": ObjectId("..."),
    "transaction_id": "txn-xxx",
    "user_id": "user-xxx",

    "type": "deduct",          // deduct=扣费, recharge=充值, gift=赠送, refund=退还
    "amount": 15,              // 变更数量 (分钟), 正数增加, 负数减少

    "balance_before": 500,     // 变更前余额
    "balance_after": 485,      // 变更后余额

    // 关联信息
    "reference": {
        "type": "device_usage",           // device_usage, recharge, gift, refund
        "device_id": "dev-001",           // 设备ID (设备使用时)
        "session_id": "session-xxx",      // 会话ID
        "order_id": "order-xxx",          // 订单ID (充值时)
        "from_user_id": "user-admin"      // 赠送来源用户 (赠送时)
    },

    "description": "设备 dev-001 使用 15 分钟",

    "created_at": ISODate("2024-01-01T10:15:00Z")
}
```

#### 5.6.3 扣费流程

**实时扣费机制:**

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                          扣费流程                                            │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  1. 设备启动                                                                 │
│     │                                                                       │
│     ▼                                                                       │
│  2. 检查余额 > 0 ?                                                           │
│     │                                                                       │
│     ├── 否 ──► 拒绝启动，提示"余额不足"                                       │
│     │                                                                        │
│     └── 是 ──► 启动设备，记录启动时间                                         │
│                 │                                                           │
│                 ▼                                                           │
│  3. 定时任务 (每1分钟执行)                                                    │
│     │                                                                       │
│     ├── 统计用户所有运行中设备的数量                                           │
│     │                                                                       │
│     ├── 计算扣费: 扣费分钟数 = 设备数量 × 间隔分钟                              │
│     │                                                                       │
│     ├── 检查余额是否足够                                                      │
│     │   │                                                                   │
│     │   ├── 足够 ──► 扣除余额，记录交易                                       │
│     │   │                                                                   │
│     │   └── 不足 ──► 4. 余额不足处理                                         │
│     │                   │                                                   │
│     │                   ├── 停止用户所有运行中的设备                            │
│     │                   ├── 发送余额不足通知                                  │
│     │                   └── 记录强制停止日志                                  │
│     │                                                                       │
│     └── 循环执行                                                             │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

**扣费服务实现:**

```go
// api-gateway/service/billing.go

type BillingService struct {
    db         *mongo.Database
    deviceSvc  *DeviceService
    notifySvc  *NotificationService
}

// 定时扣费任务 (每分钟执行)
func (s *BillingService) ProcessBillingCycle() error {
    ctx := context.Background()

    // 获取所有有运行设备的用户
    pipeline := []bson.M{
        {"$match": bson.M{"usage.running_devices": bson.M{"$gt": 0}}},
    }
    cursor, _ := s.db.Collection("users").Aggregate(ctx, pipeline)

    for cursor.Next(ctx) {
        var user struct {
            UserID string `bson:"user_id"`
            Balance struct {
                Minutes int `bson:"minutes"`
            } `bson:"balance"`
            Usage struct {
                RunningDevices int `bson:"running_devices"`
            } `bson:"usage"`
            Billing struct {
                AutoStopOnEmpty bool `bson:"auto_stop_on_empty"`
            } `bson:"billing"`
        }
        cursor.Decode(&user)

        // 计算本次扣费 (每台设备每分钟扣1分钟)
        deductAmount := user.Usage.RunningDevices

        if user.Balance.Minutes < deductAmount {
            // 余额不足
            if user.Billing.AutoStopOnEmpty {
                s.handleInsufficientBalance(user.UserID)
            }
            continue
        }

        // 扣费
        s.deductBalance(user.UserID, deductAmount, "device_usage")
    }

    return nil
}

// 扣除余额
func (s *BillingService) deductBalance(userID string, amount int, reason string) error {
    ctx := context.Background()

    // 创建交易记录
    txn := bson.M{
        "transaction_id": generateID(),
        "user_id":        userID,
        "type":           "deduct",
        "amount":         -amount,
        "reference": bson.M{
            "type": reason,
        },
        "created_at": time.Now(),
    }

    // 原子操作: 扣费 + 记录交易
    session, _ := s.db.Client().StartSession()
    defer session.EndSession(ctx)

    return mongo.WithSession(ctx, session, func(sc mongo.SessionContext) error {
        // 更新用户余额
        result, _ := s.db.Collection("users").UpdateOne(sc,
            bson.M{
                "user_id":         userID,
                "balance.minutes": bson.M{"$gte": amount},
            },
            bson.M{
                "$inc": bson.M{
                    "balance.minutes":     -amount,
                    "balance.total_used":  amount,
                },
                "$set": bson.M{
                    "balance.last_deduct_time": time.Now(),
                },
            },
        )

        if result.MatchedCount == 0 {
            return errors.New("余额不足")
        }

        // 记录交易
        s.db.Collection("balance_transactions").InsertOne(sc, txn)

        return nil
    })
}

// 处理余额不足
func (s *BillingService) handleInsufficientBalance(userID string) {
    ctx := context.Background()

    // 获取用户所有运行中的设备
    cursor, _ := s.db.Collection("devices").Find(ctx, bson.M{
        "user_id": userID,
        "status":  "running",
    })

    var devices []Device
    cursor.All(ctx, &devices)

    // 停止所有设备
    for _, device := range devices {
        s.deviceSvc.StopDevice(device.DeviceID, "余额不足，自动停止")
    }

    // 发送通知
    s.notifySvc.Send(userID, Notification{
        Type:    "balance_exhausted",
        Title:   "余额不足",
        Message: fmt.Sprintf("您的时长余额已用完，%d 台设备已自动停止", len(devices)),
    })

    // 记录日志
    s.db.Collection("system_logs").InsertOne(ctx, bson.M{
        "type":        "auto_stop_balance",
        "user_id":     userID,
        "device_count": len(devices),
        "created_at":  time.Now(),
    })
}
```

#### 5.6.4 时长充值与赠送

**充值渠道:**

| 渠道 | 说明 | 状态 |
|-----|------|------|
| 上级赠送 | 代理商/管理员给下级用户 | ✅ 开发中 |
| 管理员充值 | 后台手动增加 | ✅ 开发中 |
| USDT 充值 | 加密货币支付 | 🔲 预留 |
| 支付宝/微信 | 传统支付 | 🔲 预留 |

> **开发阶段**: 先实现上级赠送和管理员充值，充值功能预留接口。

**赠送流程 (上级给下级):**

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                          时长赠送流程                                        │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│   代理商 (余额: 1000 分钟)                                                   │
│        │                                                                    │
│        │  赠送 100 分钟                                                      │
│        ▼                                                                    │
│   ┌─────────────────────────────────────────────────────────────┐           │
│   │ 1. 检查代理商余额 >= 100 ?                                    │           │
│   │    │                                                        │           │
│   │    ├── 否 ──► 拒绝，提示"余额不足"                            │           │
│   │    │                                                        │           │
│   │    └── 是 ──► 继续                                          │           │
│   │                                                              │           │
│   │ 2. 检查目标用户是否是自己的下级?                               │           │
│   │    │                                                        │           │
│   │    ├── 否 ──► 拒绝，提示"只能给下级用户赠送"                   │           │
│   │    │                                                        │           │
│   │    └── 是 ──► 继续                                          │           │
│   │                                                              │           │
│   │ 3. 原子操作:                                                 │           │
│   │    ├── 代理商余额 -100                                      │           │
│   │    ├── 下级用户余额 +100                                     │           │
│   │    ├── 记录代理商转出交易                                     │           │
│   │    └── 记录下级用户转入交易                                   │           │
│   │                                                              │           │
│   │ 4. 发送通知给下级用户                                        │           │
│   └─────────────────────────────────────────────────────────────┘           │
│                                                                             │
│   结果: 代理商 900 分钟, 下级用户 +100 分钟                                   │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

**赠送实现:**

```go
// 上级给下级赠送时长
func (s *BillingService) GiftBalance(fromUserID, toUserID string, minutes int, message string) error {
    ctx := context.Background()

    // 验证关系
    var toUser struct {
        ReferrerID string `bson:"referrer_id"`
    }
    s.db.Collection("users").FindOne(ctx, bson.M{"user_id": toUserID}).Decode(&toUser)

    if toUser.ReferrerID != fromUserID {
        return errors.New("只能给下级用户赠送时长")
    }

    // 检查赠送方余额
    var fromUser struct {
        Balance struct {
            Minutes int `bson:"minutes"`
        } `bson:"balance"`
    }
    s.db.Collection("users").FindOne(ctx, bson.M{"user_id": fromUserID}).Decode(&fromUser)

    if fromUser.Balance.Minutes < minutes {
        return errors.New("余额不足")
    }

    // 原子操作
    session, _ := s.db.Client().StartSession()
    defer session.EndSession(ctx)

    return mongo.WithSession(ctx, session, func(sc mongo.SessionContext) error {
        now := time.Now()
        txnID := generateID()

        // 1. 扣除赠送方余额
        s.db.Collection("users").UpdateOne(sc,
            bson.M{"user_id": fromUserID},
            bson.M{
                "$inc": bson.M{"balance.minutes": -minutes},
                "$set": bson.M{"updated_at": now},
            },
        )

        // 2. 增加接收方余额
        s.db.Collection("users").UpdateOne(sc,
            bson.M{"user_id": toUserID},
            bson.M{
                "$inc": bson.M{
                    "balance.minutes":     minutes,
                    "balance.total_gifted": minutes,
                },
                "$set": bson.M{"updated_at": now},
            },
        )

        // 3. 记录赠送方交易
        s.db.Collection("balance_transactions").InsertOne(sc, bson.M{
            "transaction_id": txnID + "-out",
            "user_id":        fromUserID,
            "type":           "gift",
            "amount":         -minutes,
            "reference": bson.M{
                "type":        "gift_out",
                "to_user_id":  toUserID,
            },
            "description": fmt.Sprintf("赠送时长给用户 %s", toUserID),
            "created_at":  now,
        })

        // 4. 记录接收方交易
        s.db.Collection("balance_transactions").InsertOne(sc, bson.M{
            "transaction_id": txnID + "-in",
            "user_id":        toUserID,
            "type":           "gift",
            "amount":         minutes,
            "reference": bson.M{
                "type":          "gift_in",
                "from_user_id":  fromUserID,
            },
            "description": fmt.Sprintf("获赠时长: %s", message),
            "created_at":  now,
        })

        // 5. 发送通知
        s.notifySvc.Send(toUserID, Notification{
            Type:    "balance_gift",
            Title:   "收到时长赠送",
            Message: fmt.Sprintf("您收到 %d 分钟时长赠送", minutes),
        })

        return nil
    })
}
```

#### 5.6.5 设备使用记录

**会话记录:**

```javascript
// MongoDB: device_sessions 集合
{
    "_id": ObjectId("..."),
    "session_id": "session-xxx",
    "device_id": "dev-001",
    "user_id": "user-xxx",

    // 会话时间
    "started_at": ISODate("2024-01-01T10:00:00Z"),
    "ended_at": ISODate("2024-01-01T10:30:00Z"),
    "duration_minutes": 30,              // 实际使用时长 (分钟)

    // 计费信息
    "billing": {
        "minutes_charged": 30,           // 扣费分钟数
        "rate_per_minute": 1,            // 每分钟费率
        "transactions": [                // 关联的交易记录
            "txn-001", "txn-002", "..."
        ]
    },

    // 结束原因
    "end_reason": "user_stop",           // user_stop, auto_stop, error, balance_empty

    "created_at": ISODate("2024-01-01T10:00:00Z")
}
```

**使用统计:**

```javascript
// MongoDB: usage_stats 集合 (按天聚合)
{
    "_id": ObjectId("..."),
    "user_id": "user-xxx",
    "date": "2024-01-01",                // 日期

    "devices": {
        "total_sessions": 5,             // 总会话数
        "total_minutes": 150,            // 总使用分钟
        "max_concurrent": 3,             // 最大并发数
        "unique_devices": 2              // 使用的不同设备数
    },

    "billing": {
        "minutes_charged": 150,          // 扣费分钟
        "transactions_count": 150        // 交易次数
    },

    "updated_at": ISODate("2024-01-01T23:59:59Z")
}
```

#### 5.6.6 计费相关 API

```
# 用户端
GET    /billing/balance              # 查询余额
GET    /billing/packages             # 充值套餐列表
POST   /billing/recharge             # 发起充值 (返回支付链接)
POST   /billing/recharge/callback    # 支付回调
GET    /billing/transactions         # 交易记录
GET    /billing/usage                # 使用统计
GET    /billing/sessions             # 设备使用记录

# 代理商端
POST   /reseller/users/:id/gift      # 赠送时长给下级
GET    /reseller/balance             # 查询自己的余额

# 管理员端
POST   /admin/users/:id/balance      # 增加/扣减用户余额
GET    /admin/billing/overview       # 计费概览
GET    /admin/billing/recharges      # 充值记录
```

---

## 6. 数据模型

### 6.1 MongoDB 集合设计

#### users 集合

```javascript
{
    "_id": ObjectId("..."),
    "user_id": "user-xxx",
    "username": "user001",
    "email": "user@example.com",
    "password_hash": "$2b$12$...",
    "phone": "+8613800138000",         // 可选，用于二次验证

    // 角色: super_admin, admin, operator, finance, support, sales,
    //       reseller, enterprise, user, trial, auditor
    "role": "user",

    // 套餐信息
    "plan": {
        "plan_id": "plan-basic",
        "name": "基础版",
        "started_at": ISODate("2024-01-01T00:00:00Z"),
        "expires_at": ISODate("2025-01-01T00:00:00Z"),
        "is_trial": false,
        "billing_cycle": "monthly"
    },

    // 配额限制
    "quota": {
        "max_devices": 5,
        "max_running_devices": 3,
        "max_backups": 20,
        "max_backup_storage_gb": 50,
        "max_daily_backups": 10,
        "max_proxies": 5,
        "max_scripts": 10,
        "max_team_members": 0           // 企业用户专用
    },

    // 当前使用量
    "usage": {
        "devices": 2,
        "running_devices": 1,
        "backups": 5,
        "backup_storage_gb": 12.5,
        "daily_backups": 3,
        "daily_backups_reset": ISODate("2024-01-02T00:00:00Z"),
        "proxies": 2,
        "scripts": 3,
        "team_members": 0
    },

    // 时长余额 (计费系统)
    "balance": {
        "minutes": 500,                    // 当前余额 (分钟)
        "total_purchased": 1000,           // 累计购买 (分钟)
        "total_used": 500,                 // 累计使用 (分钟)
        "total_gifted": 200,               // 累计获赠 (分钟)
        "total_gifted_out": 100,           // 累计赠送出去 (分钟)
        "last_deduct_time": ISODate("...") // 上次扣费时间
    },

    // 计费设置
    "billing": {
        "low_balance_threshold": 30,       // 低余额警告阈值 (分钟)
        "auto_stop_on_empty": true,        // 余额为0时自动停止设备
        "notify_on_low_balance": true      // 低余额时发送通知
    },

    // 代理商相关 (仅 reseller 和被 reseller 发展的用户)
    "reseller": {
        "reseller_id": null,            // 上级代理商ID
        "level": 0,                     // 代理层级: 0=直接用户, 1=一级代理发展的...
        "custom_pricing": null,         // 代理商自定义定价
        "commission_rate": 0.1          // 佣金比例
    },

    // 企业团队相关 (仅 enterprise)
    "team": {
        "owner_id": "user-xxx",         // 企业所有者ID
        "members": [                    // 团队成员
            {
                "user_id": "user-yyy",
                "role": "team_admin",   // team_admin, team_member
                "permissions": ["device:read", "device:write"],
                "joined_at": ISODate("2024-01-01T00:00:00Z")
            }
        ],
        "shared_devices": ["dev-001", "dev-002"]
    },

    // 个人设置
    "settings": {
        "language": "zh-CN",
        "timezone": "Asia/Shanghai",
        "notifications": {
            "email": true,
            "sms": false,
            "backup_complete": true,
            "device_offline": true
        }
    },

    "status": "active",                 // active, suspended, deleted
    "last_login_at": ISODate("2024-01-01T00:00:00Z"),
    "created_at": ISODate("2024-01-01T00:00:00Z"),
    "updated_at": ISODate("2024-01-01T00:00:00Z")
}
```

**索引:**
```javascript
db.users.createIndex({ "user_id": 1 }, { unique: true })
db.users.createIndex({ "email": 1 }, { unique: true })
db.users.createIndex({ "username": 1 }, { unique: true })
db.users.createIndex({ "phone": 1 }, { unique: true, sparse: true })
db.users.createIndex({ "status": 1 })
db.users.createIndex({ "role": 1 })
db.users.createIndex({ "reseller.reseller_id": 1 })      // 代理商查询下级
db.users.createIndex({ "team.owner_id": 1 })             // 企业团队查询
db.users.createIndex({ "created_at": -1 })
```

#### plans 集合 (套餐)

```javascript
{
    "_id": ObjectId("..."),
    "plan_id": "plan-basic",
    "name": "基础版",
    "description": "适合个人用户",
    "type": "user",                    // user, enterprise, reseller

    "price": {
        "monthly": 99,
        "yearly": 999,
        "currency": "CNY"              // CNY, USD
    },

    "quota": {
        "max_devices": 5,
        "max_running_devices": 3,
        "max_backups": 20,
        "max_backup_storage_gb": 50,
        "max_daily_backups": 10,
        "max_proxies": 5,
        "max_scripts": 10,
        "max_team_members": 0          // 企业版专用
    },

    "features": [
        "1080p 视频流",
        "60 FPS",
        "SOCKS5 代理支持"
    ],

    // 企业版专用
    "enterprise_features": {
        "team_management": false,
        "api_access": false,
        "priority_support": false,
        "dedicated_agent": false
    },

    // 代理商版专用
    "reseller_features": {
        "can_create_sub_reseller": false,
        "custom_pricing": false,
        "white_label": false,
        "commission_rate": 0
    },

    "is_active": true,
    "is_public": true,                 // 是否公开展示
    "sort_order": 2,
    "created_at": ISODate("2024-01-01T00:00:00Z"),
    "updated_at": ISODate("2024-01-01T00:00:00Z")
}
```

**预设套餐:**

| plan_id | name | type | 月费 | 年费 |
|---------|------|------|------|------|
| plan-trial | 试用版 | user | 0 | 0 |
| plan-basic | 基础版 | user | 99 | 999 |
| plan-pro | 专业版 | user | 199 | 1999 |
| plan-enterprise | 企业版 | enterprise | 499 | 4999 |
| plan-reseller-basic | 代理入门 | reseller | 299 | 2999 |
| plan-reseller-pro | 代理专业 | reseller | 999 | 9999 |

#### device_groups 集合 (设备分组)

```javascript
{
    "_id": ObjectId("..."),
    "group_id": "group-xxx",
    "user_id": "user-xxx",             // 分组所有者

    "name": "游戏账号",                 // 分组名称
    "description": "用于游戏的多开账号", // 分组描述

    "parent_id": null,                 // 父分组ID，支持嵌套分组

    "icon": "game",                    // 图标: game, social, work, test, other
    "color": "#4CAF50",                // 颜色标识

    // 分组设置
    "settings": {
        "auto_start": false,           // 分组内设备自动启动
        "auto_start_delay": 5,         // 启动间隔(秒)
        "shared_with_team": false      // 企业版: 是否共享给团队
    },

    // 统计信息 (由触发器/定时任务更新)
    "stats": {
        "total_devices": 5,
        "running_devices": 3,
        "stopped_devices": 2,
        "error_devices": 0
    },

    "sort_order": 1,                   // 排序
    "created_at": ISODate("2024-01-01T00:00:00Z"),
    "updated_at": ISODate("2024-01-01T00:00:00Z")
}
```

**预设图标:**

| icon | 名称 | 适用场景 |
|------|------|---------|
| game | 游戏 | 游戏多开、游戏挂机 |
| social | 社交 | 社交媒体、聊天应用 |
| work | 工作 | 办公应用、测试环境 |
| shop | 电商 | 购物、电商运营 |
| finance | 金融 | 银行、支付应用 |
| media | 媒体 | 视频播放、直播 |
| dev | 开发 | 开发测试、调试 |
| other | 其他 | 其他用途 |

**分组层级限制:**

| 角色 | 最大分组数 | 最大层级 |
|-----|----------|---------|
| trial | 3 | 1 |
| user | 20 | 2 |
| enterprise | 100 | 3 |
| reseller | 50 | 2 |

**索引:**
```javascript
db.device_groups.createIndex({ "group_id": 1 }, { unique: true })
db.device_groups.createIndex({ "user_id": 1, "parent_id": 1 })
db.device_groups.createIndex({ "user_id": 1, "sort_order": 1 })
```

#### devices 集合

```javascript
{
    "_id": ObjectId("..."),
    "device_id": "dev-xxx-xxx",
    "user_id": "user-xxx",
    "agent_id": "agent-001",

    // 设备命名
    "name": "游戏账号1-微信小号",       // 用户自定义名称
    "tags": ["游戏", "微信", "小号"],   // 标签

    // 分组归属
    "group_id": "group-xxx",           // 所属分组ID
    "group_path": ["group-parent", "group-xxx"],  // 分组路径（用于嵌套查询）

    "status": "running",               // creating, running, stopping, stopped, error

    "config": {
        "width": 1080,
        "height": 2340,
        "dpi": 443,
        "fps": 60,
        "android_version": "12"
    },

    "container": {
        "id": "abc123...",
        "name": "pixel4a-user001-01",
        "adb_port": 4555,
        "websocket_port": 8080
    },

    // 代理配置
    "proxy": {
        "enabled": false,
        "proxy_id": null,
        "type": null,
        "host": null,
        "port": null
    },

    // 自动化
    "automation": {
        "running": false,
        "script_id": null,
        "script_name": null,
        "started_at": null
    },

    // 设备备注
    "notes": "这是我的游戏小号",         // 用户备注

    // 最后活跃时间
    "last_active_at": ISODate("2024-01-01T12:00:00Z"),

    "created_at": ISODate("2024-01-01T00:00:00Z"),
    "updated_at": ISODate("2024-01-01T00:00:00Z")
}
```

**索引:**
```javascript
db.devices.createIndex({ "device_id": 1 }, { unique: true })
db.devices.createIndex({ "user_id": 1, "group_id": 1 })
db.devices.createIndex({ "user_id": 1, "status": 1 })
db.devices.createIndex({ "user_id": 1, "name": 1 })
db.devices.createIndex({ "tags": 1 })
db.devices.createIndex({ "agent_id": 1, "status": 1 })
```

#### agents 集合

```javascript
{
    "_id": ObjectId("..."),
    "agent_id": "agent-001",
    "name": "Agent Node 1",
    "host": "192.168.1.100",
    "port": 50051,
    "ip_address": "192.168.1.100",
    "status": "online",  // online, offline, maintenance
    "max_devices": 50,
    "device_count": 15,
    "running_count": 12,
    "version": "1.0.0",
    "resources": {
        "cpu_cores": 8,
        "memory_mb": 32768,
        "used_cpu": 45.2,
        "used_memory": 60.5,
        "cpu_percent": 45.2,
        "memory_percent": 60.5,
        "disk_percent": 30.0
    },
    "labels": {
        "platform": "linux/arm64",
        "kvm_supported": "true"
    },
    "last_heartbeat": ISODate("2024-01-01T00:00:00Z"),
    "created_at": ISODate("2024-01-01T00:00:00Z"),
    "updated_at": ISODate("2024-01-01T00:00:00Z")
}
```

#### Agent 调度策略

创建设备时，系统通过调度器选择最优 Agent 节点运行设备。支持以下调度策略：

| 策略 | 代码 | 说明 |
|-----|------|------|
| 资源感知 | `resource_aware` | **默认策略**，综合 CPU/内存/设备数评分，选择负载最低的节点 |
| 最少设备 | `least_devices` | 选择当前运行设备数最少的节点 |
| 轮询 | `round_robin` | 按顺序轮流分配到各节点 |
| 加权 | `weighted` | 根据节点权重比例分配 |

**调度流程**:

```
1. 过滤 (Filter)
   ├── 排除状态非 online 的节点
   ├── 排除心跳超时 (>60s) 的节点
   ├── 排除设备数已达上限的节点
   └── 根据 labels 匹配（如 platform=kvm_supported）

2. 评分 (Score)
   └── 根据调度策略计算每个候选节点的分数

3. 选择 (Select)
   └── 选择评分最高的节点
```

**指定 Agent 路由**:

创建设备时可通过 `agent_id` 参数指定运行节点，跳过自动调度：

```json
POST /api/v1/devices
{
    "name": "我的设备",
    "agent_id": "agent-arm-001",   // 指定节点
    "config": { ... }
}
```

指定 `agent_id` 时，系统会验证：
- Agent 是否存在
- Agent 是否在线
- 验证通过则直接使用指定节点，否则返回错误
```

#### backups 集合

```javascript
{
    "_id": ObjectId("..."),
    "backup_id": "backup-20240101120000",    // 唯一标识
    "user_id": "user-xxx",
    "device_id": "dev-xxx-001",              // 源设备ID
    "name": "每日备份",

    // 设备配置（用于恢复）
    "android_version": "12",
    "width": 1080,
    "height": 2340,
    "dpi": 443,
    "fps": 60,

    // 文件信息
    "size_mb": 1024.5,
    "original_size_mb": 2850.0,

    // MinIO 存储信息
    "minio_bucket": "cloudphone-backups",
    "minio_key": "backups/backup-20240101120000.tar.zst",
    "minio_etag": "abc123...",               // MD5，用于校验

    // 状态
    "status": "completed",                   // creating|uploading|completed|failed|deleted

    // 时间戳
    "created_at": "2024-01-01T12:00:00",
    "created_at_dt": ISODate("2024-01-01T12:00:00Z"),
    "deleted_at": null                       // 软删除时间
}
```

**索引:**
```javascript
db.backups.createIndex({ "backup_id": 1 }, { unique: true })
db.backups.createIndex({ "device_id": 1, "created_at_dt": -1 })
db.backups.createIndex({ "user_id": 1, "created_at_dt": -1 })
db.backups.createIndex({ "status": 1 })
```

#### automation_scripts 集合

```javascript
{
    "_id": ObjectId("..."),
    "script_id": "script-xxx",
    "user_id": "user-xxx",
    "name": "刷视频脚本",
    "description": "自动刷短视频",
    "script": "async def main(api):\n    while api.running:\n        await api.swipe_up()\n        await api.sleep(10)",
    "is_public": false,
    "created_at": ISODate("2024-01-01T00:00:00Z"),
    "updated_at": ISODate("2024-01-01T00:00:00Z")
}
```

#### app_store 集合 (应用市场)

```javascript
{
    "_id": ObjectId("..."),
    "app_id": "app-xxx",                // 应用唯一标识
    "name": "微信",
    "package_name": "com.tencent.mm",   // 包名
    "version": "8.0.47",
    "version_code": 2600,

    // 分类信息
    "category": "social",               // game, social, tool, media, finance, shop, work, other
    "subcategory": "即时通讯",

    // 应用信息
    "description": "微信，是一个生活方式",
    "developer": "腾讯科技",
    "size_mb": 280.5,

    // MinIO 存储信息
    "storage": {
        "bucket": "cloudphone-apps",            // 存储桶名称
        "apk_key": "apps/wechat/wechat-8.0.47.apk",  // APK 文件路径
        "icon_key": "apps/wechat/icon.png",     // 图标文件路径
        "screenshots": [                        // 截图文件路径
            "apps/wechat/screenshot-1.png",
            "apps/wechat/screenshot-2.png"
        ],
        "etag": "abc123...",                    // APK MD5 校验
        "sha256": "def456...",                  // SHA256 校验
        "uploaded_at": ISODate("2024-01-01T00:00:00Z")
    },

    // 统计信息
    "download_count": 15000,
    "install_count": 12000,

    // 系统要求
    "requirements": {
        "android_min": "5.0",
        "android_max": null,
        "arch": ["arm64-v8a", "armeabi-v7a"]
    },

    // 元数据
    "rating": 4.5,
    "review_count": 1200,
    "tags": ["社交", "聊天", "通讯"],

    // 来源
    "source": "official",               // official: 官方上架, user: 用户上传, third_party: 第三方
    "uploader_id": "admin-xxx",         // 上传者ID
    "is_verified": true,                // 是否已验证

    // 状态
    "status": "active",                 // active, pending, rejected, deprecated
    "is_featured": true,                // 是否推荐
    "is_free": true,                    // 是否免费

    "created_at": ISODate("2024-01-01T00:00:00Z"),
    "updated_at": ISODate("2024-01-01T00:00:00Z")
}
```

**MinIO 存储桶结构:**

```
cloudphone-apps/                       # 应用市场存储桶
├── apps/                              # 官方应用
│   ├── wechat/                        # 按包名组织
│   │   ├── wechat-8.0.47.apk         # APK 文件
│   │   ├── icon.png                   # 图标
│   │   └── screenshots/               # 截图
│   │       ├── screenshot-1.png
│   │       └── screenshot-2.png
│   ├── qq/
│   │   └── qq-8.9.58.apk
│   └── ...
├── user-apps/                         # 用户上传的应用
│   ├── user-xxx/                      # 按用户ID组织
│   │   ├── custom-app-1.0.0.apk
│   │   └── icon.png
│   └── user-yyy/
│       └── ...
└── temp/                              # 临时上传目录
    └── upload-xxx.apk                 # 上传中的文件
```

**应用分类:**

| category | 名称 | 说明 |
|----------|------|------|
| game | 游戏 | 各类游戏应用 |
| social | 社交 | 社交网络、即时通讯 |
| tool | 工具 | 系统工具、实用工具 |
| media | 媒体 | 视频、音乐、直播 |
| finance | 金融 | 银行、支付、理财 |
| shop | 购物 | 电商、购物应用 |
| work | 办公 | 办公、效率工具 |
| other | 其他 | 其他类型应用 |

**索引:**
```javascript
db.app_store.createIndex({ "app_id": 1 }, { unique: true })
db.app_store.createIndex({ "package_name": 1, "version_code": -1 })
db.app_store.createIndex({ "category": 1, "download_count": -1 })
db.app_store.createIndex({ "status": 1, "is_featured": 1 })
db.app_store.createIndex({ "name": "text", "description": "text", "tags": "text" })
db.app_store.createIndex({ "source": 1, "uploader_id": 1 })
```

#### app_installations 集合 (应用安装记录)

```javascript
{
    "_id": ObjectId("..."),
    "installation_id": "install-xxx",
    "user_id": "user-xxx",
    "device_id": "dev-xxx",
    "app_id": "app-xxx",
    "package_name": "com.tencent.mm",

    "status": "installed",              // installing, installed, failed, uninstalled
    "version": "8.0.47",

    // 安装来源
    "source": "app_store",              // app_store, user_upload, manual

    "installed_at": ISODate("2024-01-01T00:00:00Z"),
    "uninstalled_at": null
}
```

**索引:**
```javascript
db.app_installations.createIndex({ "installation_id": 1 }, { unique: true })
db.app_installations.createIndex({ "user_id": 1, "device_id": 1 })
db.app_installations.createIndex({ "device_id": 1, "package_name": 1 })
db.app_installations.createIndex({ "app_id": 1 })
```

#### user_apps 集合 (用户上传的应用)

```javascript
{
    "_id": ObjectId("..."),
    "user_app_id": "uapp-xxx",
    "user_id": "user-xxx",

    "name": "我的自定义应用",
    "package_name": "com.example.custom",
    "version": "1.0.0",
    "version_code": 100,
    "size_mb": 15.5,

    // MinIO 存储信息
    "storage": {
        "bucket": "cloudphone-apps",
        "apk_key": "user-apps/user-xxx/custom-app-1.0.0.apk",
        "icon_key": "user-apps/user-xxx/custom-app-icon.png",
        "etag": "xyz789...",
        "sha256": "abc123..."
    },

    "is_shared": false,                 // 是否分享到应用市场
    "share_status": null,               // pending, approved, rejected
    "share_app_id": null,               // 分享后在 app_store 的 ID

    "install_count": 5,                 // 安装次数
    "created_at": ISODate("2024-01-01T00:00:00Z"),
    "updated_at": ISODate("2024-01-01T00:00:00Z")
}
```

**索引:**
```javascript
db.user_apps.createIndex({ "user_app_id": 1 }, { unique: true })
db.user_apps.createIndex({ "user_id": 1, "created_at": -1 })
db.user_apps.createIndex({ "package_name": 1 })
db.user_apps.createIndex({ "is_shared": 1, "share_status": 1 })
```

---

## 6. API 接口设计

### 6.1 RESTful API

#### 用户认证

```
POST   /api/v1/auth/register    # 用户注册
POST   /api/v1/auth/login       # 用户登录
POST   /api/v1/auth/logout      # 用户登出
GET    /api/v1/auth/me          # 获取当前用户信息
```

#### 设备管理

```
GET    /api/v1/devices          # 获取设备列表
POST   /api/v1/devices          # 创建设备
GET    /api/v1/devices/:id      # 获取设备详情
DELETE /api/v1/devices/:id      # 删除设备
POST   /api/v1/devices/:id/start   # 启动设备
POST   /api/v1/devices/:id/stop    # 停止设备
```

#### 自动化

```
GET    /api/v1/scripts          # 获取脚本列表
POST   /api/v1/scripts          # 创建脚本
PUT    /api/v1/scripts/:id      # 更新脚本
DELETE /api/v1/scripts/:id      # 删除脚本
POST   /api/v1/devices/:id/automation/start  # 启动自动化
POST   /api/v1/devices/:id/automation/stop   # 停止自动化
```

#### 备份管理

```
GET    /api/v1/backups          # 获取备份列表
POST   /api/v1/backups          # 创建备份
GET    /api/v1/backups/:id      # 获取备份详情
DELETE /api/v1/backups/:id      # 删除备份
POST   /api/v1/devices/:id/restore  # 从备份恢复
```

### 6.2 WebSocket 端点

```
WS     /ws/device/:device_id    # 设备实时连接（视频流 + 控制）
```

---

## 7. 部署架构

### 7.1 单机部署（开发环境）

```yaml
# docker-compose.yml
version: "3.8"

services:
  mongodb:
    image: mongo:7
    ports:
      - "27017:27017"
    volumes:
      - mongodb_data:/data/db

  minio:
    image: minio/minio
    command: server /data --console-address ":9001"
    ports:
      - "9000:9000"
      - "9001:9001"
    volumes:
      - minio_data:/data

  nats:
    image: nats:2
    ports:
      - "4222:4222"

  api-gateway:
    build: ./api-gateway
    ports:
      - "8080:8080"
    depends_on:
      - mongodb
      - nats

  agent:
    build: ./agent
    privileged: true
    ports:
      - "50051:50051"
      - "4555-4560:4555-4560"
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
    depends_on:
      - api-gateway

  frontend:
    build: ./frontend
    ports:
      - "3000:80"
    depends_on:
      - api-gateway

volumes:
  mongodb_data:
  minio_data:
```

### 7.2 生产环境部署

```
                        ┌─────────────────────────────────────┐
                        │            负载均衡器 (Nginx/ALB)    │
                        └───────────────┬─────────────────────┘
                                        │
                    ┌───────────────────┼───────────────────┐
                    │                   │                   │
                    ▼                   ▼                   ▼
            ┌──────────────┐    ┌──────────────┐    ┌──────────────┐
            │ API Gateway  │    │ API Gateway  │    │ API Gateway  │
            │    (Pod)     │    │    (Pod)     │    │    (Pod)     │
            └──────┬───────┘    └──────┬───────┘    └──────┬───────┘
                   │                   │                   │
                   └───────────────────┼───────────────────┘
                                       │
                        ┌──────────────┼──────────────┐
                        │              │              │
                        ▼              ▼              ▼
                  ┌──────────┐  ┌──────────┐  ┌──────────┐
                  │ MongoDB  │  │  MinIO   │  │   NATS   │
                  │ (副本集)  │  │ (集群)   │  │ (集群)   │
                  └──────────┘  └──────────┘  └──────────┘

     ┌─────────────────────────────────────────────────────────────┐
     │                      Agent 集群 (按区域)                      │
     │                                                             │
     │  ┌─────────────┐   ┌─────────────┐   ┌─────────────┐       │
     │  │  Agent-CN-1 │   │  Agent-CN-2 │   │  Agent-US-1 │       │
     │  │  (20 devices)│   │  (20 devices)│   │  (20 devices)│       │
     │  └─────────────┘   └─────────────┘   └─────────────┘       │
     └─────────────────────────────────────────────────────────────┘
```

---

## 8. 关键性能指标

| 模块 | 指标 | 目标值 |
|-----|------|-------|
| 推流 | 端到端延迟 | < 50ms |
| 推流 | 帧率 | 60 FPS |
| 控制 | 触摸响应延迟 | < 20ms |
| 自动化 | 脚本执行延迟 | < 100ms |
| API | 请求响应时间 | < 100ms (P99) |
| Agent | 并发设备数 | 20+ / Agent |
| 备份 | 备份速度 | 1GB / 2min |
| 恢复 | 恢复速度 | 1GB / 2min |

---

## 9. 项目结构

```
cloudphone/
├── frontend/                    # Vue 3 前端
│   ├── src/
│   │   ├── components/
│   │   │   ├── DevicePlayer.vue     # 视频播放器组件
│   │   │   ├── TouchHandler.vue     # 触摸控制组件
│   │   │   └── ScriptEditor.vue     # 脚本编辑器
│   │   ├── stores/
│   │   │   ├── auth.ts              # 认证状态
│   │   │   └── device.ts            # 设备状态
│   │   ├── services/
│   │   │   ├── websocket.ts         # WebSocket 服务
│   │   │   └── api.ts               # API 服务
│   │   └── utils/
│   │       └── webcodecs.ts         # WebCodecs 解码器
│   └── package.json
│
├── api-gateway/                 # Golang 后端
│   ├── cmd/
│   │   └── server/
│   │       └── main.go
│   ├── internal/
│   │   ├── handler/
│   │   │   ├── auth.go
│   │   │   ├── device.go
│   │   │   └── backup.go
│   │   ├── service/
│   │   │   ├── device_service.go
│   │   │   └── agent_service.go
│   │   ├── repository/
│   │   │   ├── user_repo.go
│   │   │   ├── device_repo.go
│   │   │   └── backup_repo.go
│   │   └── model/
│   │       ├── user.go
│   │       ├── device.go
│   │       └── agent.go
│   └── go.mod
│
├── agent/                       # Python Agent (NATS-Only 架构)
│   ├── main.py                  # asyncio 后台服务入口 (无 HTTP)
│   ├── core/
│   │   ├── nats_client.py       # NATS 客户端 (唯一外部通信)
│   │   ├── command_handler.py   # NATS 命令处理
│   │   ├── device_manager.py    # 设备管理
│   │   └── config.py            # 配置管理
│   ├── container/
│   │   ├── docker_manager.py    # Docker 容器管理
│   │   └── port_manager.py      # 端口分配
│   ├── stream/
│   │   ├── scrcpy.py            # scrcpy 推流 + 控制通道
│   │   ├── scrcpy_control.py    # scrcpy 控制协议
│   │   └── unified_stream.py    # 统一推流管理
│   ├── control/
│   │   └── input.py             # 输入控制 (优先 scrcpy, 回退 ADB)
│   ├── clipboard/
│   │   └── clipboard_handler.py # 剪贴板同步
│   ├── proxy/
│   │   └── proxy_manager.py     # 代理管理 (Sidecar)
│   ├── automation/
│   │   ├── engine.py            # 自动化引擎
│   │   ├── script.py            # 脚本执行器
│   │   └── task_queue.py        # 任务队列
│   ├── backup/
│   │   └── backup_manager.py    # 备份管理 (通过预签名 URL)
│   └── pyproject.toml
│
├── docs/                        # 文档
│   ├── ARCHITECTURE.md          # 架构文档
│   ├── API.md                   # API 文档
│   └── DEPLOYMENT.md            # 部署文档
│
├── scripts/                     # 部署脚本
│   ├── deploy.sh
│   └── backup.sh
│
├── docker-compose.yml           # 开发环境编排
├── android-vm.yaml              # redroid 容器配置 (无代理)
├── android-vm-with-proxy.yaml   # redroid 容器配置 (带代理)
├── .env.example                 # 环境变量示例
└── README.md
```

---

## 10. 开发路线图

### Phase 1: 基础架构 (已完成 ✅)
- [x] 项目初始化（前后端、Agent 目录结构）
- [x] MongoDB 数据模型实现
- [x] NATS 消息队列集成
- [x] Agent 注册与心跳机制

### Phase 2: 核心功能 (已完成 ✅)
- [x] Docker 容器管理（创建、启动、停止）
- [x] scrcpy 推流实现
- [x] scrcpy 控制协议实现（替代 minitouch）
- [x] 前端视频播放与触摸控制

### Phase 3: 自动化 (已完成 ✅)
- [x] Airtest 集成
- [x] 脚本执行器实现
- [x] 脚本 API 封装
- [x] 前端脚本编辑器

### Phase 4: 备份恢复 (已完成 ✅)
- [x] 容器快照备份
- [x] MinIO 上传下载（预签名 URL）
- [x] 备份恢复功能
- [x] 备份管理 API

### Phase 5: 分布式架构 (已完成 ✅)
- [x] Agent NATS-Only 架构
- [x] Stream Server 无状态设计（JWT session_key）
- [x] Redis 分布式设备锁
- [x] 分布式部署支持

### Phase 5: 优化与部署 (Week 9-10)
- [ ] 性能优化
- [ ] 多 Agent 负载均衡
- [ ] 生产环境部署
- [ ] 监控与告警

---

## 11. 安全功能

### 11.1 密码重置与邮箱验证

**密码重置流程:**

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                          密码重置流程                                        │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│   1. 用户请求重置密码                                                         │
│      POST /auth/forgot-password { email }                                   │
│                          │                                                  │
│                          ▼                                                  │
│   2. 系统生成重置 Token (有效期 1 小时)                                        │
│                          │                                                  │
│                          ▼                                                  │
│   3. 发送重置邮件 (包含重置链接)                                               │
│                          │                                                  │
│                          ▼                                                  │
│   4. 用户点击链接，输入新密码                                                  │
│      POST /auth/reset-password { token, new_password }                      │
│                          │                                                  │
│                          ▼                                                  │
│   5. 验证 Token，更新密码，使所有会话失效                                       │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

**邮箱验证流程:**

```javascript
// MongoDB: email_verification_tokens 集合
{
    "_id": ObjectId("..."),
    "token_id": "verify-xxx",
    "user_id": "user-xxx",
    "email": "user@example.com",
    "token": "random-token-32chars",
    "expires_at": ISODate("..."),    // 24小时有效
    "created_at": ISODate("...")
}
```

### 11.2 两步验证 (2FA)

**支持的 2FA 方式:**

| 方式 | 说明 | 优先级 |
|-----|------|-------|
| TOTP | 基于时间的一次性密码 (Google Authenticator) | P1 |
| 备用码 | 8 位一次性备用码 | P1 |
| 短信验证 | SMS 验证码 | P2 |

**TOTP 实现:**

```go
// api-gateway/service/two_factor.go

type TwoFactorService struct {
    db *mongo.Database
}

// 生成 TOTP 密钥
func (s *TwoFactorService) GenerateTOTP(userID string) (*TOTPConfig, error) {
    // 生成随机密钥
    secret := make([]byte, 20)
    rand.Read(secret)

    // Base32 编码
    secretBase32 := base32.StdEncoding.EncodeToString(secret)

    // 生成备用码
    backupCodes := make([]string, 10)
    for i := range backupCodes {
        backupCodes[i] = generateBackupCode()
    }

    // 存储到数据库
    s.db.Collection("user_2fa").UpdateOne(
        context.Background(),
        bson.M{"user_id": userID},
        bson.M{
            "$set": bson.M{
                "secret":        secretBase32,
                "backup_codes":  backupCodes,
                "enabled":       false,  // 待验证后启用
                "created_at":    time.Now(),
            },
        },
        options.Update().SetUpsert(true),
    )

    return &TOTPConfig{
        Secret:     secretBase32,
        QRCodeURL:  fmt.Sprintf("otpauth://totp/CloudPhone:%s?secret=%s&issuer=CloudPhone", email, secretBase32),
        BackupCodes: backupCodes,
    }, nil
}

// 验证 TOTP 代码
func (s *TwoFactorService) VerifyTOTP(userID, code string) (bool, error) {
    var config struct {
        Secret string `bson:"secret"`
    }
    s.db.Collection("user_2fa").FindOne(
        context.Background(),
        bson.M{"user_id": userID},
    ).Decode(&config)

    // 使用 github.com/pquerna/otp/totp 验证
    valid := totp.Validate(code, config.Secret)
    return valid, nil
}
```

**2FA 数据模型:**

```javascript
// MongoDB: user_2fa 集合
{
    "_id": ObjectId("..."),
    "user_id": "user-xxx",
    "secret": "JBSWY3DPEHPK3PXP",
    "backup_codes": [
        "12345678",
        "87654321",
        // ... 共 10 个
    ],
    "enabled": true,
    "enabled_at": ISODate("..."),
    "last_used_at": ISODate("..."),
    "created_at": ISODate("...")
}
```

### 11.3 会话管理

**会话数据模型:**

```javascript
// MongoDB: user_sessions 集合
{
    "_id": ObjectId("..."),
    "session_id": "sess-xxx",
    "user_id": "user-xxx",

    "token_hash": "sha256...",        // JWT token 的 hash
    "refresh_token_hash": "sha256...",

    "device": {
        "user_agent": "Mozilla/5.0...",
        "browser": "Chrome",
        "os": "Windows",
        "device_type": "desktop"
    },
    "ip": "192.168.1.100",
    "location": {
        "country": "CN",
        "region": "上海",
        "city": "上海"
    },

    "is_current": false,              // 是否当前会话
    "last_active_at": ISODate("..."),
    "expires_at": ISODate("..."),
    "created_at": ISODate("...")
}
```

**会话管理服务:**

```go
// api-gateway/service/session.go

type SessionService struct {
    db *mongo.Database
}

// 获取用户所有会话
func (s *SessionService) GetUserSessions(userID, currentSessionID string) ([]Session, error) {
    ctx := context.Background()

    cursor, _ := s.db.Collection("user_sessions").Find(ctx, bson.M{
        "user_id": userID,
        "expires_at": bson.M{"$gt": time.Now()},
    })

    var sessions []Session
    cursor.All(ctx, &sessions)

    // 标记当前会话
    for i := range sessions {
        sessions[i].IsCurrent = sessions[i].SessionID == currentSessionID
    }

    return sessions, nil
}

// 登出指定会话
func (s *SessionService) RevokeSession(userID, sessionID string) error {
    ctx := context.Background()
    return s.db.Collection("user_sessions").DeleteOne(ctx, bson.M{
        "user_id":    userID,
        "session_id": sessionID,
    }).Err()
}

// 登出所有其他会话
func (s *SessionService) RevokeAllOtherSessions(userID, currentSessionID string) (int64, error) {
    ctx := context.Background()
    result, _ := s.db.Collection("user_sessions").DeleteMany(ctx, bson.M{
        "user_id":    userID,
        "session_id": bson.M{"$ne": currentSessionID},
    })
    return result.DeletedCount, nil
}
```

### 11.4 IP 白名单

```javascript
// MongoDB: user_security_settings 集合
{
    "_id": ObjectId("..."),
    "user_id": "user-xxx",

    "ip_whitelist": {
        "enabled": true,
        "items": [
            {
                "whitelist_id": "wl-xxx",
                "ip": "192.168.1.0/24",     // 支持 CIDR
                "description": "办公室网络",
                "created_at": ISODate("...")
            },
            {
                "whitelist_id": "wl-yyy",
                "ip": "10.0.0.1",
                "description": "家里 IP",
                "created_at": ISODate("...")
            }
        ]
    },

    "created_at": ISODate("..."),
    "updated_at": ISODate("...")
}
```

**IP 白名单验证中间件:**

```go
// api-gateway/middleware/ip_whitelist.go

func IPWhitelistMiddleware(db *mongo.Database) gin.HandlerFunc {
    return func(c *gin.Context) {
        userID := c.GetString("user_id")
        clientIP := c.ClientIP()

        var settings struct {
            IPWhitelist struct {
                Enabled bool `bson:"enabled"`
                Items   []struct {
                    IP string `bson:"ip"`
                } `bson:"items"`
            } `bson:"ip_whitelist"`
        }

        db.Collection("user_security_settings").FindOne(
            context.Background(),
            bson.M{"user_id": userID},
        ).Decode(&settings)

        if !settings.IPWhitelist.Enabled {
            c.Next()
            return
        }

        // 检查 IP 是否在白名单中
        allowed := false
        for _, item := range settings.IPWhitelist.Items {
            if isIPInCIDR(clientIP, item.IP) {
                allowed = true
                break
            }
        }

        if !allowed {
            c.JSON(403, gin.H{
                "code":    4031,
                "message": "IP 不在白名单中",
            })
            c.Abort()
            return
        }

        c.Next()
    }
}
```

### 11.5 登录安全监控

```javascript
// MongoDB: login_history 集合
{
    "_id": ObjectId("..."),
    "login_id": "login-xxx",
    "user_id": "user-xxx",

    "ip": "192.168.1.100",
    "location": {
        "country": "CN",
        "region": "上海",
        "city": "上海"
    },
    "device": {
        "user_agent": "Mozilla/5.0...",
        "browser": "Chrome 120",
        "os": "Windows 11"
    },

    "status": "success",              // success, failed
    "failure_reason": null,           // 密码错误、账号不存在等

    "risk_score": 0,                  // 风险评分 0-100
    "risk_factors": [],               // ["new_device", "new_location", "unusual_time"]

    "timestamp": ISODate("...")
}
```

**异常登录检测:**

```go
// 检测异常登录
func (s *SecurityService) DetectAnomalousLogin(userID, ip, device string) (int, []string) {
    ctx := context.Background()

    var riskScore int
    var riskFactors []string

    // 获取用户历史登录记录
    cursor, _ := s.db.Collection("login_history").Find(ctx, bson.M{
        "user_id": userID,
        "status":  "success",
    }, options.Find().SetSort(bson.D{{"timestamp", -1}}).SetLimit(10))

    var history []LoginHistory
    cursor.All(ctx, &history)

    if len(history) > 0 {
        // 检查是否是新设备
        knownDevices := make(map[string]bool)
        for _, h := range history {
            knownDevices[h.Device.UserAgent] = true
        }
        if !knownDevices[device] {
            riskScore += 30
            riskFactors = append(riskFactors, "new_device")
        }

        // 检查是否是新位置
        knownLocations := make(map[string]bool)
        for _, h := range history {
            knownLocations[h.Location.City] = true
        }
        // 当前位置...
        if !knownLocations[currentCity] {
            riskScore += 40
            riskFactors = append(riskFactors, "new_location")
        }
    }

    // 检查近期失败次数
    failedCount, _ := s.db.Collection("login_history").CountDocuments(ctx, bson.M{
        "user_id": userID,
        "status":  "failed",
        "timestamp": bson.M{"$gt": time.Now().Add(-15 * time.Minute)},
    })
    if failedCount >= 5 {
        riskScore += 50
        riskFactors = append(riskFactors, "multiple_failures")
    }

    return riskScore, riskFactors
}
```

---

## 12. 文件传输系统

### 12.1 文件传输架构

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                          文件传输架构 (NATS + 预签名 URL)                      │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│   用户浏览器                                                                 │
│       │                                                                     │
│       │ 1. POST /devices/:id/files/upload                                   │
│       │    (multipart/form-data)                                           │
│       ▼                                                                     │
│   API Gateway                                                               │
│       │                                                                     │
│       │ 2. 上传到 MinIO 临时存储                                             │
│       │    temp/uploads/{upload_id}                                        │
│       │ 3. 生成预签名下载 URL                                               │
│       ▼                                                                     │
│   MinIO                                                                     │
│       │                                                                     │
│       │ 4. NATS: command.{agent_id}.file.transfer                           │
│       │    { download_url, target_path }                                   │
│       ▼                                                                     │
│   Agent (Python)                                                            │
│       │                                                                     │
│       │ 5. 从预签名 URL 下载                                                │
│       │ 6. docker cp 到容器                                                 │
│       ▼                                                                     │
│   Android 容器                                                              │
│       │                                                                     │
│       └── /sdcard/Download/xxx.apk                                         │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

### 12.2 文件传输服务

```go
// api-gateway/service/file_transfer.go

type FileTransferService struct {
    db       *mongo.Database
    minio    *minio.Client
    agentMgr *AgentManager
}

// 上传文件
func (s *FileTransferService) UploadFile(userID, deviceID string, file *multipart.FileHeader, targetPath string) (*FileInfo, error) {
    ctx := context.Background()

    // 检查设备权限
    if !s.checkDeviceAccess(userID, deviceID) {
        return nil, errors.New("无权限访问此设备")
    }

    // 生成上传 ID
    uploadID := "upload-" + generateID()

    // 上传到 MinIO 临时存储
    src, _ := file.Open()
    defer src.Close()

    s.minio.PutObject(ctx, "temp-uploads", uploadID, src, file.Size, minio.PutObjectOptions{
        ContentType: file.Header.Get("Content-Type"),
    })

    // 调用 Agent 传输文件到设备
    agent := s.agentMgr.GetAgentForDevice(deviceID)
    err := agent.TransferFile(ctx, &pb.TransferFileRequest{
        DeviceId:   deviceID,
        UploadId:   uploadID,
        TargetPath: targetPath,
    })

    // 清理临时文件
    s.minio.RemoveObject(ctx, "temp-uploads", uploadID)

    return &FileInfo{
        FileID:   "file-" + generateID(),
        Path:     targetPath,
        Name:     file.Filename,
        Size:     file.Size,
    }, err
}
```

### 12.3 Agent 文件传输

```python
# agent/service/file_transfer.py

import asyncio
import aiohttp
import docker

class FileTransferService:
    def __init__(self):
        self.docker_client = docker.from_env()
        self.minio_client = MinioClient()

    async def transfer_file(self, device_id: str, upload_id: str, target_path: str):
        """从 MinIO 下载文件并传输到设备"""

        # 1. 从 MinIO 下载
        local_path = f"/tmp/{upload_id}"
        await self.minio_client.download(upload_id, local_path)

        # 2. 获取容器
        container = self.docker_client.containers.get(device_id)

        # 3. 复制到容器
        with open(local_path, 'rb') as f:
            container.put_archive(path=os.path.dirname(target_path), data=f)

        # 4. 清理临时文件
        os.remove(local_path)

        return {"path": target_path}

    async def download_file(self, device_id: str, file_path: str) -> str:
        """从设备下载文件"""

        container = self.docker_client.containers.get(device_id)

        # 从容器获取文件
        bits, stat = container.get_archive(file_path)

        # 保存到临时文件
        download_id = f"download-{uuid.uuid4().hex}"
        local_path = f"/tmp/{download_id}"

        with open(local_path, 'wb') as f:
            for chunk in bits:
                f.write(chunk)

        # 上传到 MinIO
        await self.minio_client.upload(download_id, local_path)

        # 清理
        os.remove(local_path)

        return download_id

    async def list_files(self, device_id: str, path: str) -> list:
        """列出设备目录内容"""

        container = self.docker_client.containers.get(device_id)

        # 执行 ls 命令
        exit_code, output = container.exec_run(
            f"ls -la {path}",
            workdir="/"
        )

        # 解析输出
        files = self.parse_ls_output(output.decode())

        return files
```

---

## 13. 通知系统

### 13.1 通知渠道

| 渠道 | 说明 | 实现方式 |
|-----|------|---------|
| 站内信 | 系统内通知 | 数据库存储 + WebSocket 推送 |
| 邮件 | SMTP 发送 | SendGrid / 自建 SMTP |
| 短信 | SMS 通知 | 阿里云 / 腾讯云 SMS |
| Webhook | 回调通知 | HTTP POST |

### 13.2 通知类型

```javascript
// MongoDB: notification_types 集合 (系统预设)
{
    "type": "billing.low_balance",
    "name": "余额不足",
    "description": "余额低于阈值时提醒",
    "channels": ["email", "in_app"],
    "template": {
        "title": "余额不足提醒",
        "body": "您的时长余额已低于 {{threshold}} 分钟，请及时充值。"
    }
}
```

### 13.3 通知服务

```go
// api-gateway/service/notification.go

type NotificationService struct {
    db     *mongo.Database
    email  *EmailSender
    sms    *SMSSender
    ws     *WebSocketHub
}

type Notification struct {
    UserID      string
    Type        string
    Title       string
    Message     string
    Data        map[string]any
    Channels    []string
}

// 发送通知
func (s *NotificationService) Send(userID string, notification Notification) error {
    ctx := context.Background()

    // 获取用户通知设置
    var settings UserNotificationSettings
    s.db.Collection("user_notification_settings").FindOne(
        ctx, bson.M{"user_id": userID},
    ).Decode(&settings)

    // 确定发送渠道
    channels := s.determineChannels(notification, settings)

    // 保存到数据库
    notificationID := "notif-" + generateID()
    s.db.Collection("notifications").InsertOne(ctx, bson.M{
        "notification_id": notificationID,
        "user_id":         userID,
        "type":            notification.Type,
        "title":           notification.Title,
        "message":         notification.Message,
        "data":            notification.Data,
        "read":            false,
        "created_at":      time.Now(),
    })

    // 发送到各渠道
    for _, channel := range channels {
        switch channel {
        case "in_app":
            s.ws.SendToUser(userID, map[string]any{
                "type": "notification",
                "data": notification,
            })
        case "email":
            s.email.Send(userID, notification.Title, notification.Message)
        case "sms":
            s.sms.Send(userID, notification.Message)
        }
    }

    return nil
}
```

### 13.4 通知数据模型

```javascript
// MongoDB: notifications 集合
{
    "_id": ObjectId("..."),
    "notification_id": "notif-xxx",
    "user_id": "user-xxx",

    "type": "billing.low_balance",
    "title": "余额不足提醒",
    "message": "您的时长余额已低于 30 分钟",
    "data": {
        "balance": 25,
        "threshold": 30
    },

    "read": false,
    "read_at": null,

    "channels_sent": ["in_app", "email"],
    "sent_at": ISODate("..."),
    "created_at": ISODate("...")
}

// MongoDB: user_notification_settings 集合
{
    "_id": ObjectId("..."),
    "user_id": "user-xxx",

    "channels": {
        "email": true,
        "sms": false,
        "in_app": true
    },

    "types": {
        "billing": {
            "low_balance": true,
            "balance_empty": true,
            "recharge_success": true
        },
        "device": {
            "auto_stop": true,
            "backup_complete": true,
            "offline": true
        },
        "security": {
            "new_login": true,
            "password_change": true,
            "suspicious_activity": true
        },
        "automation": {
            "task_complete": true,
            "task_failed": true
        }
    },

    "created_at": ISODate("..."),
    "updated_at": ISODate("...")
}
```

---

## 14. API Key 管理

### 14.1 API Key 设计

```
格式: cp_{env}_{random_32_chars}

示例:
- 生产环境: cp_live_abcdefghijklmnopqrstuvwxyz123456
- 测试环境: cp_test_abcdefghijklmnopqrstuvwxyz123456
```

### 14.2 API Key 数据模型

```javascript
// MongoDB: api_keys 集合
{
    "_id": ObjectId("..."),
    "key_id": "key-xxx",
    "user_id": "user-xxx",

    "name": "自动化脚本",
    "key_hash": "sha256...",           // 只存储 hash
    "prefix": "cp_live_abc...",        // 前 12 位用于显示

    "permissions": [
        "device:read",
        "device:write",
        "automation:read",
        "automation:write"
    ],

    "rate_limit": 1000,                // 每分钟请求限制
    "ip_whitelist": [],                // 可选 IP 限制

    "last_used_at": ISODate("..."),
    "expires_at": ISODate("..."),      // 可选过期时间

    "created_at": ISODate("..."),
    "updated_at": ISODate("...")
}
```

### 14.3 API Key 认证中间件

```go
// api-gateway/middleware/api_key.go

func APIKeyMiddleware(db *mongo.Database) gin.HandlerFunc {
    return func(c *gin.Context) {
        apiKey := c.GetHeader("X-API-Key")
        if apiKey == "" {
            c.Next()
            return
        }

        // 验证 API Key
        keyHash := sha256.Sum256([]byte(apiKey))

        var keyRecord struct {
            KeyID        string   `bson:"key_id"`
            UserID       string   `bson:"user_id"`
            Permissions  []string `bson:"permissions"`
            RateLimit    int      `bson:"rate_limit"`
        }

        err := db.Collection("api_keys").FindOne(
            context.Background(),
            bson.M{
                "key_hash":   hex.EncodeToString(keyHash[:]),
                "expires_at": bson.M{"$gt": time.Now()},
            },
        ).Decode(&keyRecord)

        if err != nil {
            c.JSON(401, gin.H{"code": 4011, "message": "无效的 API Key"})
            c.Abort()
            return
        }

        // 检查权限
        requiredPermission := getRequiredPermission(c)
        if !containsPermission(keyRecord.Permissions, requiredPermission) {
            c.JSON(403, gin.H{"code": 4031, "message": "API Key 权限不足"})
            c.Abort()
            return
        }

        // 设置上下文
        c.Set("user_id", keyRecord.UserID)
        c.Set("api_key_id", keyRecord.KeyID)
        c.Set("auth_type", "api_key")

        // 更新最后使用时间
        go db.Collection("api_keys").UpdateOne(
            context.Background(),
            bson.M{"key_id": keyRecord.KeyID},
            bson.M{"$set": bson.M{"last_used_at": time.Now()}},
        )

        c.Next()
    }
}
```

---

## 15. 设备模板与定时任务

### 15.1 设备模板

```javascript
// MongoDB: device_templates 集合
{
    "_id": ObjectId("..."),
    "template_id": "tpl-xxx",
    "user_id": "user-xxx",             // null 表示系统模板

    "name": "标准游戏设备",
    "description": "适合大多数游戏场景",

    "config": {
        "width": 1080,
        "height": 2340,
        "dpi": 443,
        "fps": 60,
        "android_version": "12"
    },

    "default_apps": [
        "com.tencent.mm",              // 预装应用
        "com.ss.android.ugc.aweme"
    ],

    "is_public": false,                // 是否公开模板
    "usage_count": 150,

    "created_at": ISODate("..."),
    "updated_at": ISODate("...")
}
```

### 15.2 设备定时任务

```javascript
// MongoDB: device_schedules 集合
{
    "_id": ObjectId("..."),
    "schedule_id": "sch-xxx",
    "user_id": "user-xxx",
    "device_id": "dev-001",

    "action": "start",                 // start, stop, restart, backup

    "schedule": {
        "type": "cron",                // cron, once, interval
        "expression": "0 9 * * *",     // cron 表达式
        "timezone": "Asia/Shanghai"
    },

    "enabled": true,
    "last_run": ISODate("..."),
    "next_run": ISODate("..."),

    "created_at": ISODate("...")
}
```

### 15.3 定时任务调度器

```go
// api-gateway/service/scheduler.go

type DeviceScheduler struct {
    db       *mongo.Database
    deviceSvc *DeviceService
    cron     *cron.Cron
}

func (s *DeviceScheduler) Start() {
    // 加载所有启用的定时任务
    cursor, _ := s.db.Collection("device_schedules").Find(
        context.Background(),
        bson.M{"enabled": true},
    )

    var schedules []DeviceSchedule
    cursor.All(context.Background(), &schedules)

    for _, schedule := range schedules {
        s.addCronJob(schedule)
    }
}

func (s *DeviceScheduler) addCronJob(schedule DeviceSchedule) {
    s.cron.AddFunc(schedule.Schedule.Expression, func() {
        switch schedule.Action {
        case "start":
            s.deviceSvc.StartDevice(schedule.DeviceID)
        case "stop":
            s.deviceSvc.StopDevice(schedule.DeviceID)
        case "backup":
            s.deviceSvc.CreateBackup(schedule.DeviceID, "定时备份")
        }

        // 更新执行记录
        s.db.Collection("device_schedules").UpdateOne(
            context.Background(),
            bson.M{"schedule_id": schedule.ScheduleID},
            bson.M{
                "$set": bson.M{
                    "last_run": time.Now(),
                    "next_run": calculateNextRun(schedule.Schedule),
                },
            },
        )
    })
}
```

---

## 16. 健康检查与监控

### 16.1 健康检查端点

```go
// api-gateway/handler/health.go

func HealthCheck(c *gin.Context) {
    ctx := context.Background()
    status := "healthy"
    services := make(map[string]string)

    // 检查数据库
    err := db.Ping(ctx, nil)
    if err != nil {
        status = "unhealthy"
        services["database"] = "unhealthy: " + err.Error()
    } else {
        services["database"] = "healthy"
    }

    // 检查 MinIO
    _, err = minioClient.ListBuckets(ctx)
    if err != nil {
        status = "degraded"
        services["storage"] = "degraded: " + err.Error()
    } else {
        services["storage"] = "healthy"
    }

    // 检查 NATS
    if natsConn.IsConnected() {
        services["message_queue"] = "healthy"
    } else {
        status = "degraded"
        services["message_queue"] = "degraded: not connected"
    }

    httpStatus := 200
    if status == "unhealthy" {
        httpStatus = 503
    }

    c.JSON(httpStatus, gin.H{
        "status":    status,
        "timestamp": time.Now().Format(time.RFC3339),
        "version":   "1.0.0",
        "services":  services,
    })
}

func ReadyCheck(c *gin.Context) {
    // 就绪检查 - 服务是否准备好接收流量
    ctx := context.Background()

    // 必须全部正常才能 ready
    if db.Ping(ctx, nil) != nil {
        c.Status(503)
        return
    }

    c.Status(200)
}

func LiveCheck(c *gin.Context) {
    // 存活检查 - 进程是否还在运行
    c.Status(200)
}
```

### 16.2 指标收集

```go
// api-gateway/middleware/metrics.go

func MetricsMiddleware() gin.HandlerFunc {
    return func(c *gin.Context) {
        start := time.Now()

        c.Next()

        duration := time.Since(start)

        // 记录指标
        metrics.RequestDuration.WithLabelValues(
            c.Request.Method,
            c.FullPath(),
            fmt.Sprintf("%d", c.Writer.Status()),
        ).Observe(duration.Seconds())

        metrics.RequestCount.WithLabelValues(
            c.Request.Method,
            c.FullPath(),
        ).Inc()
    }
}
```

---

## 17. 附录

### 11.1 依赖版本

| 组件 | 版本 |
|-----|------|
| Node.js | 20 LTS |
| Golang | 1.21+ |
| Python | 3.11+ |
| MongoDB | 7.0 |
| Docker | 24.0+ |
| redroid | 12.0.0_64only |

### 11.2 参考资源

- [redroid - Android in Docker](https://github.com/remote-android/redroid-doc)
- [scrcpy - Display and control Android](https://github.com/Genymobile/scrcpy)
- [minitouch - Touch event injector](https://github.com/openstf/minitouch)
- [Airtest - UI Automation Framework](https://airtest.doc.io.netease.com/)
- [WebCodecs API](https://developer.mozilla.org/en-US/docs/Web/API/WebCodecs_API)
