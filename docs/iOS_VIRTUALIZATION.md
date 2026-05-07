# iOS 虚拟化技术方案

> **⚠️ 开发中状态**
>
> iOS 虚拟化功能目前正在开发中，不建议在生产环境使用。
> 当前 CloudPhone 主要支持 Android 云手机，iOS 支持将在后续版本中完善。
>
> 主要限制：
> - Swift VM Manager HTTP 服务器未实现
> - iOS 虚拟化使用占位符实现
> - 屏幕采集返回测试图案
> - 输入注入未实现
>
> 如需使用云手机功能，请使用 Android 设备。

## 1. 概述

CloudPhone iOS 虚拟化模块允许在 Apple Silicon Mac 上运行 iOS 虚拟机，通过统一的 CloudPhone 架构提供 iOS 设备的远程控制能力。

### 1.1 系统要求

| 项目 | 要求 |
|------|------|
| 硬件 | Apple Silicon Mac (M1/M2/M3/M4) |
| 操作系统 | macOS 14.0+ (Sonoma) |
| 开发工具 | Xcode 15.0+, Swift 5.9+ |
| Python | 3.11+ |
| iOS 固件 | IPSW 文件 (iOS 26 版本，基于 vphone-cli 技术实现) |

### 1.2 技术栈

| 组件 | 技术 |
|------|------|
| 虚拟化框架 | Apple Virtualization.framework |
| VM 管理 | Swift 服务 (ios-vm-manager) |
| Agent | Python + NATS |
| 屏幕采集 | CoreGraphics + CGImage |
| 输入控制 | VirtIO 输入设备 |

---

## 2. 架构设计

### 2.1 整体架构

```
┌─────────────────────────────────────────────────────────────────────┐
│                         Apple Silicon Mac                           │
│                                                                     │
│  ┌─────────────────────────────┐    ┌─────────────────────────────┐│
│  │    iOS VM Manager (Swift)   │    │    iOS Agent (Python)       ││
│  │    :8090                    │    │    NATS-only                ││
│  │                             │    │                             ││
│  │    ┌─────────────────────┐  │    │    ┌─────────────────────┐  ││
│  │    │ HTTPServer          │◄─┼────┼────│ VMClient            │  ││
│  │    │ - /vms CRUD         │  │    │    │ - create_vm()       │  ││
│  │    │ - /vms/:id/screen   │  │    │    │ - capture_screen()  │  ││
│  │    │ - /vms/:id/input    │  │    │    │ - send_input()      │  ││
│  │    └─────────────────────┘  │    │    └─────────────────────┘  ││
│  │             │               │    │             │               ││
│  │             ▼               │    │             ▼               ││
│  │    ┌─────────────────────┐  │    │    ┌─────────────────────┐  ││
│  │    │ VMManager           │  │    │    │ NATSHandler         │  ││
│  │    │ - create_vm()       │  │    │    │ - device commands   │  ││
│  │    │ - capture_screen()  │  │    │    │ - input commands    │  ││
│  │    │ - send_input()      │  │    │    │ - stream commands   │  ││
│  │    └─────────────────────┘  │    │    └─────────────────────┘  ││
│  │             │               │    │             │               ││
│  │             ▼               │    │             │               ││
│  │    ┌─────────────────────┐  │    │             │               ││
│  │    │ iOSVirtualMachine   │  │    │             │               ││
│  │    │ - VZVirtualMachine  │  │    │             │               ││
│  │    │ - Graphics Device   │  │    │             │               ││
│  │    │ - Input Devices     │  │    │             │               ││
│  │    └─────────────────────┘  │    │             │               ││
│  │             │               │    │             │               ││
│  └─────────────┼───────────────┘    └─────────────┼───────────────┘│
│                │                                  │                │
│                ▼                                  ▼                │
│  ┌─────────────────────────────────────────────────────────────┐  │
│  │                    iOS Virtual Machine                       │  │
│  │                                                              │  │
│  │    ┌────────────────────────────────────────────────────┐   │  │
│  │    │                  iOS (XNU Kernel)                   │   │  │
│  │    │                                                     │   │  │
│  │    │   ┌─────────────┐  ┌─────────────┐  ┌───────────┐  │   │  │
│  │    │   │   UIKit     │  │  SpringBoard │  │   Apps    │  │   │  │
│  │    │   └─────────────┘  └─────────────┘  └───────────┘  │   │  │
│  │    │                                                     │   │  │
│  │    └────────────────────────────────────────────────────┘   │  │
│  │                                                              │  │
│  └─────────────────────────────────────────────────────────────┘  │
│                                                                    │
└────────────────────────────────────────────────────────────────────┘
                                    │
                                    │ NATS
                                    ▼
                    ┌───────────────────────────────┐
                    │      CloudPhone Cluster       │
                    │                               │
                    │   ┌─────────┐  ┌─────────┐   │
                    │   │  NATS   │  │  API    │   │
                    │   │  :4222  │  │  :8080  │   │
                    │   └─────────┘  └─────────┘   │
                    │                               │
                    │   ┌─────────┐  ┌─────────┐   │
                    │   │ MongoDB │  │  Redis  │   │
                    │   └─────────┘  └─────────┘   │
                    │                               │
                    └───────────────────────────────┘
```

### 2.2 数据流

| 流向 | 路径 | 协议 |
|------|------|------|
| 控制命令 | User → API Gateway → NATS → iOS Agent → VM Manager HTTP | REST + NATS + HTTP |
| 视频流 | iOS VM → Screen Capture → VM Manager HTTP → iOS Agent → Stream Server | HTTP + WebSocket |
| 输入控制 | User → Stream Server → iOS Agent → VM Manager HTTP → iOS VM | WebSocket + HTTP |

### 2.3 与 Android Agent 的对比

| 特性 | Android Agent | iOS Agent |
|------|---------------|-----------|
| 运行平台 | x86_64 Linux | Apple Silicon Mac |
| 容器技术 | Docker + redroid | VZVirtualMachine |
| 视频采集 | scrcpy + H.264 | Screen Capture + JPEG |
| 输入控制 | scrcpy control | VirtIO input |
| NATS 通信 | ✅ 相同 | ✅ 相同 |
| 流协议 | WebSocket | WebSocket |

---

## 3. 组件详解

### 3.1 iOS VM Manager (Swift)

Swift 服务，提供 iOS 虚拟机管理的 HTTP API。

**位置**: `ios-vm-manager/`

**目录结构**:
```
ios-vm-manager/
├── Package.swift              # Swift 包配置
├── Sources/
│   └── iOSVMManager/
│       ├── main.swift         # 程序入口
│       ├── VMManager.swift    # VM 生命周期管理
│       ├── iOSVirtualMachine.swift  # iOS VM 封装
│       ├── HTTPServer.swift   # HTTP API 服务器
│       ├── ScreenCapture.swift  # 屏幕采集
│       └── InputHandler.swift # 输入事件处理
├── Resources/
│   └── default.ipsw           # 默认 iOS 固件
└── README.md
```

**HTTP API**:

| 端点 | 方法 | 说明 |
|------|------|------|
| `/health` | GET | 健康检查 |
| `/vms` | POST | 创建虚拟机 |
| `/vms` | GET | 列出所有虚拟机 |
| `/vms/:id` | GET | 获取虚拟机信息 |
| `/vms/:id` | DELETE | 删除虚拟机 |
| `/vms/:id/restart` | POST | 重启虚拟机 |
| `/vms/:id/screen` | GET | 获取屏幕截图 |
| `/vms/:id/input` | POST | 发送输入事件 |
| `/vms/:id/stream` | GET | WebSocket 屏幕流 |

### 3.2 iOS Agent (Python)

Python Agent，处理 NATS 命令，与 Swift VM Manager 通信。

**位置**: `agent/ios/`

**目录结构**:
```
agent/ios/
├── __init__.py
├── vm_client.py       # VM Manager HTTP 客户端
├── device_manager.py  # iOS 设备管理器
├── stream.py          # 屏幕流管理
├── nats_handler.py    # NATS 命令处理器
└── agent_main.py      # Agent 主程序
```

**支持的 NATS 命令**:

| 命令 | 主题 | 参数 |
|------|------|------|
| 创建设备 | `command.{agent_id}.device.create` | `device_id`, `resolution`, `ipsw_path` |
| 启动设备 | `command.{agent_id}.device.start` | `device_id` |
| 停止设备 | `command.{agent_id}.device.stop` | `device_id` |
| 删除设备 | `command.{agent_id}.device.delete` | `device_id` |
| 重启设备 | `command.{agent_id}.device.restart` | `device_id` |
| 点击 | `command.{agent_id}.input.tap` | `device_id`, `x`, `y` |
| 滑动 | `command.{agent_id}.input.swipe` | `device_id`, `start_x`, `start_y`, `end_x`, `end_y`, `duration` |
| 按键 | `command.{agent_id}.input.key` | `device_id`, `key_code` |
| 文本 | `command.{agent_id}.input.text` | `device_id`, `text` |
| 截图 | `command.{agent_id}.device.screenshot` | `device_id` |
| 开始推流 | `command.{agent_id}.stream.start` | `device_id`, `stream_url`, `session_key` |
| 停止推流 | `command.{agent_id}.stream.stop` | `device_id` |

---

## 4. 部署指南

### 4.1 环境准备

1. **安装 Xcode**:
   ```bash
   xcode-select --install
   ```

2. **安装 Python 3.11+**:
   ```bash
   brew install python@3.11
   ```

3. **下载 iOS IPSW**:
   - 访问 https://ipsw.me
   - 选择设备型号和 iOS 版本
   - 下载 IPSW 文件

### 4.2 构建 Swift VM Manager

```bash
cd ios-vm-manager

# 安装依赖
swift package resolve

# 构建
swift build -c release

# 输出位置
# .build/release/ios-vm-manager
```

### 4.3 运行服务

**1. 启动 VM Manager**:
```bash
.build/release/ios-vm-manager \
  --port 8090 \
  --ipsw /path/to/iOS.ipsw \
  --data-dir /var/lib/ios-vm-manager
```

**2. 启动 iOS Agent**:
```bash
python -m agent.ios.agent_main \
  --agent-id ios-agent-001 \
  --nats-url nats://admin:cloudphone123@111.231.192.204:4222 \
  --vm-manager-url http://localhost:8090
```

### 4.4 使用 launchd 管理 (macOS)

创建 `~/Library/LaunchAgents/com.cloudphone.ios-agent.plist`:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>com.cloudphone.ios-agent</string>
    <key>ProgramArguments</key>
    <array>
        <string>/usr/local/bin/ios-vm-manager</string>
        <string>--port</string>
        <string>8090</string>
        <string>--ipsw</string>
        <string>/path/to/iOS.ipsw</string>
    </array>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <true/>
    <key>EnvironmentVariables</key>
    <dict>
        <key>AGENT_ID</key>
        <string>ios-agent-001</string>
        <key>NATS_URL</key>
        <string>nats://admin:password@111.231.192.204:4222</string>
    </dict>
    <key>StandardOutPath</key>
    <string>/var/log/ios-vm-manager/stdout.log</string>
    <key>StandardErrorPath</key>
    <string>/var/log/ios-vm-manager/stderr.log</string>
</dict>
</plist>
```

加载服务:
```bash
launchctl load ~/Library/LaunchAgents/com.cloudphone.ios-agent.plist
```

---

## 5. 使用示例

### 5.1 创建 iOS 设备

通过 NATS 命令创建:
```bash
nats pub 'command.ios-agent-001.device.create' '{
  "device_id": "ios-001",
  "resolution": {"width": 1170, "height": 2532},
  "ipsw_path": "/path/to/iOS.ipsw"
}'
```

通过 HTTP API 创建:
```bash
curl -X POST http://localhost:8090/vms \
  -H "Content-Type: application/json" \
  -d '{
    "id": "ios-001",
    "resolution": {"width": 1170, "height": 2532}
  }'
```

### 5.2 发送触控事件

```bash
nats pub 'command.ios-agent-001.input.tap' '{
  "device_id": "ios-001",
  "x": 100,
  "y": 200
}'
```

### 5.3 发送滑动事件

```bash
nats pub 'command.ios-agent-001.input.swipe' '{
  "device_id": "ios-001",
  "start_x": 100,
  "start_y": 500,
  "end_x": 100,
  "end_y": 100,
  "duration": 300
}'
```

### 5.4 获取截图

```bash
nats request 'command.ios-agent-001.device.screenshot' '{"device_id":"ios-001"}'
```

---

## 6. 技术限制

### 6.1 当前限制

1. **硬件限制**: 必须在 Apple Silicon Mac 上运行
2. **iOS 固件**: 需要自备 IPSW 文件
3. **App Store**: 无法使用 App Store 下载应用
4. **iMessage/FaceTime**: 不支持
5. **推送通知**: 不支持 APNs

### 6.2 法律风险

iOS 虚拟化可能涉及 Apple 许可协议问题:
- 使用私有 API 可能违反开发者协议
- 运行 iOS 可能需要授权
- 商业使用需咨询法律顾问

### 6.3 技术挑战

1. **私有 API**: Virtualization.framework 的 iOS 虚拟化功能是私有 API
2. **签名验证**: iOS 需要绕过签名验证
3. **图形驱动**: VirtIO 图形驱动功能有限
4. **性能**: 虚拟化性能不如原生

---

## 7. 故障排除

### 7.1 VM Manager 无法启动

**问题**: 运行 `ios-vm-manager` 报错

**检查**:
```bash
# 检查是否为 Apple Silicon
uname -m  # 应该显示 arm64

# 检查 macOS 版本
sw_vers  # macOS 14.0+

# 检查 Xcode
xcode-select -p
```

### 7.2 Agent 无法连接 NATS

**问题**: iOS Agent 无法连接到 NATS 服务器

**检查**:
```bash
# 测试 NATS 连接
nc -zv 111.231.192.204 4222

# 检查 NATS URL 格式
# 正确格式: nats://user:password@host:port
```

### 7.3 虚拟机创建失败

**问题**: 创建虚拟机时失败

**检查**:
```bash
# 检查 IPSW 文件
ls -la /path/to/iOS.ipsw

# 检查磁盘空间
df -h /var/lib/ios-vm-manager

# 查看日志
tail -f /var/log/ios-vm-manager/stderr.log
```

### 7.4 屏幕采集黑屏

**问题**: 截图返回黑色图像

**原因**: iOS 虚拟机可能未完全启动，或图形设备未初始化

**解决**:
1. 等待虚拟机完全启动
2. 检查图形设备配置
3. 确认 iOS 版本兼容性

---

## 8. 未来计划

### 8.1 短期目标

- [ ] 完善 WebSocket 屏幕流
- [ ] 添加音频支持
- [ ] 优化输入延迟
- [ ] 支持更多 iOS 版本

### 8.2 长期目标

- [ ] 支持多点触控
- [ ] 支持传感器模拟 (GPS、陀螺仪)
- [ ] 支持 iCloud 同步
- [ ] 性能优化

---

## 9. 参考资料

- [Apple Virtualization.framework](https://developer.apple.com/documentation/virtualization)
- [vPhone 技术分析](https://bbs.kanxue.com/thread-290127.htm)
- [Corellium](https://www.corellium.com/)
- [Aleph Security: iOS on QEMU](https://alephsecurity.com/2020/07/19/xnu-qemu-kvm/)
