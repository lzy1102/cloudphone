# iOS Agent Module

> **⚠️ 开发中 - 此功能正在开发中，暂不可用**

iOS 虚拟化 Agent 模块，在 Apple Silicon Mac 上运行 iOS 虚拟机。

## 架构

```
┌────────────────────────────────────────────────────────┐
│                   Apple Silicon Mac                    │
│                                                        │
│  ┌─────────────────────┐    ┌─────────────────────┐   │
│  │  iOS VM Manager     │    │  iOS Agent (Python) │   │
│  │  (Swift 服务)       │◄──►│  NATS 命令处理      │   │
│  │                     │    │                     │   │
│  │  - 创建/销毁 VM     │    │  - 设备管理         │   │
│  │  - 屏幕采集         │    │  - 输入控制         │   │
│  │  - 输入注入         │    │  - 流媒体推送       │   │
│  └─────────┬───────────┘    └──────────┬──────────┘   │
│            │ HTTP                      │              │
│            ▼                           │              │
│  ┌─────────────────────┐               │              │
│  │  iOS Virtual Machine│               │              │
│  │  (VZVirtualMachine) │               │              │
│  └─────────────────────┘               │              │
└────────────────────────────────────────┼──────────────┘
                                         │
                                         │ NATS
                                         ▼
                             ┌─────────────────────┐
                             │   CloudPhone 集群    │
                             └─────────────────────┘
```

## 组件

### 1. iOS VM Manager (Swift)

Swift 服务，提供 iOS 虚拟机管理 API。

**位置**: `ios-vm-manager/`

**构建**:
```bash
cd ios-vm-manager
swift build -c release
```

**运行**:
```bash
.build/release/ios-vm-manager \
  --port 8090 \
  --ipsw /path/to/iOS.ipsw \
  --data-dir /var/lib/ios-vm-manager
```

**API**:
| 端点 | 方法 | 说明 |
|------|------|------|
| `/health` | GET | 健康检查 |
| `/vms` | POST | 创建虚拟机 |
| `/vms` | GET | 列出虚拟机 |
| `/vms/:id` | GET | 获取虚拟机信息 |
| `/vms/:id` | DELETE | 删除虚拟机 |
| `/vms/:id/restart` | POST | 重启虚拟机 |
| `/vms/:id/screen` | GET | 获取屏幕截图 |
| `/vms/:id/input` | POST | 发送输入事件 |
| `/vms/:id/stream` | GET | WebSocket 屏幕流 |

### 2. iOS Agent (Python)

Python Agent，处理 NATS 命令，与 Swift VM Manager 通信。

**位置**: `agent/ios/`

**运行**:
```bash
python -m agent.ios.agent_main \
  --agent-id ios-agent-001 \
  --nats-url nats://admin:password@111.231.192.204:4222 \
  --vm-manager-url http://localhost:8090
```

**环境变量**:
| 变量 | 说明 | 默认值 |
|------|------|--------|
| `AGENT_ID` | Agent ID | ios-agent-001 |
| `NATS_URL` | NATS 服务器地址 | nats://admin:cloudphone123@localhost:4222 |
| `VM_MANAGER_URL` | VM Manager URL | http://localhost:8090 |
| `DEFAULT_IPSW` | 默认 IPSW 路径 | - |
| `LOG_LEVEL` | 日志级别 | INFO |

## 支持的 NATS 命令

| 命令 | 主题 | 说明 |
|------|------|------|
| 创建设备 | `command.{agent_id}.device.create` | 创建 iOS 虚拟机 |
| 启动设备 | `command.{agent_id}.device.start` | 启动设备 |
| 停止设备 | `command.{agent_id}.device.stop` | 停止设备 |
| 删除设备 | `command.{agent_id}.device.delete` | 删除设备 |
| 重启设备 | `command.{agent_id}.device.restart` | 重启设备 |
| 点击 | `command.{agent_id}.input.tap` | 触控点击 |
| 滑动 | `command.{agent_id}.input.swipe` | 滑动操作 |
| 按键 | `command.{agent_id}.input.key` | 按键事件 |
| 文本 | `command.{agent_id}.input.text` | 文本输入 |
| 开始推流 | `command.{agent_id}.stream.start` | 开始屏幕推流 |
| 停止推流 | `command.{agent_id}.stream.stop` | 停止推流 |
| 截图 | `command.{agent_id}.device.screenshot` | 获取截图 |

## 命令示例

### 创建设备
```json
{
  "device_id": "ios-001",
  "resolution": {"width": 1170, "height": 2532},
  "ipsw_path": "/path/to/iOS.ipsw"
}
```

### 点击
```json
{
  "device_id": "ios-001",
  "x": 100,
  "y": 200
}
```

### 滑动
```json
{
  "device_id": "ios-001",
  "start_x": 100,
  "start_y": 500,
  "end_x": 100,
  "end_y": 100,
  "duration": 300
}
```

## 部署

### 系统要求

- Apple Silicon Mac (M1/M2/M3)
- macOS 14.0+ (Sonoma)
- Xcode 15.0+
- Python 3.11+

### 使用 systemd 管理 (macOS 使用 launchd)

**launchd plist** (`~/Library/LaunchAgents/com.cloudphone.ios-agent.plist`):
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
</dict>
</plist>
```

## 开发

### 安装依赖

**Swift**:
```bash
cd ios-vm-manager
swift package resolve
```

**Python**:
```bash
cd agent
pip install -e ".[ios]"
```

### 运行测试

```bash
# Swift 测试
cd ios-vm-manager
swift test

# Python 测试
cd agent
pytest tests/ios/
```

## 注意事项

1. **硬件要求**: 必须在 Apple Silicon Mac 上运行
2. **iOS 固件**: 需要自备 iOS IPSW 文件
3. **法律风险**: iOS 虚拟化可能涉及 Apple 许可问题
4. **私有 API**: 部分功能使用 Virtualization.framework 私有 API

## 故障排除

### VM Manager 无法启动
- 检查是否为 Apple Silicon Mac
- 检查 macOS 版本 >= 14.0
- 检查 Xcode 命令行工具: `xcode-select --install`

### Agent 无法连接 NATS
- 检查 NATS URL 格式
- 检查网络连接
- 检查认证信息

### 虚拟机创建失败
- 检查 IPSW 文件是否存在
- 检查磁盘空间
- 查看日志: `/var/log/ios-vm-manager/`
