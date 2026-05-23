# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

CloudPhone is a cloud-based Android device management system that allows users to control remote Android devices through a browser in real-time (<50ms latency). The system uses redroid containers to run Android in the cloud.

## Quick Reference

```bash
make build          # Build all components
make dev            # Start local infrastructure (MongoDB, NATS, MinIO, Redis)
cd agent && pytest  # Run Agent tests
cd api-gateway && go test ./...  # Run Go tests
```

## Build Commands

```bash
# Build all components (core + microservices)
make build

# Build only core components (api/stream/frontend/agent)
make build-core

# Build only microservices (event-processor/scheduler)
make build-services

# Individual component builds
make api              # API Gateway (Go)
make stream           # Stream Server (Go)
make frontend         # Vue 3 frontend
make agent            # Python Agent

# Clean build artifacts
make clean

# Download all dependencies
make tidy-all

# Check build dependencies
make check-deps
```

## Test Commands

```bash
# API health check
make test-api

# Frontend HTTP test
make test-frontend

# All microservice health checks
make test-services

# Agent tests (Python)
cd agent && pytest                      # All tests
cd agent && pytest tests/unit/          # Unit tests only
cd agent && pytest tests/integration/   # Integration tests
cd agent && pytest -v --cov=stream      # Verbose with coverage

# Frontend tests
cd frontend && npm run lint             # ESLint
cd frontend && npm run format           # Prettier

# Go tests
cd api-gateway && go test ./...         # API Gateway tests
```

## Deployment

```bash
# Full deployment (requires DEPLOY_HOST)
DEPLOY_HOST=root@111.231.192.204 make deploy

# Selective deployment
make deploy-infra       # Infrastructure only (MongoDB, NATS, MinIO, Redis)
make deploy-api         # API Gateway + Frontend
make deploy-services    # Microservices only
make deploy-agent       # Agent node (requires AGENT_ID)

# Local development infrastructure
make dev               # Start local infra (docker-compose.infra.yml)
make dev-down          # Stop local infra
```

### Agent 宿主机环境准备

在部署 Agent 之前，目标服务器需要满足以下条件：

```bash
# 运行环境检查脚本（自动检测并修复问题）
bash deploy/scripts/setup-agent-host.sh --fix
```

检查项包括：Docker、daemon.json 配置、KVM、GPU、binderfs、端口、磁盘等。
详见 `deploy/scripts/setup-agent-host.sh`。

### 关键环境要求

| 项目 | 要求 | 说明 |
|------|------|------|
| Docker | >= 29.0 | `--privileged` 自动提供 binder 设备 |
| daemon.json | 不能有 `userland-proxy: false` | 否则 redroid ADB 不可达 |
| binderfs | 必须挂载 | `deploy/configs/binderfs.service` systemd 服务自动挂载 |
| KVM | 可选，bridge 网络下安全 | `--network host` + KVM = 内核崩溃 |
| GPU | 可选，`/dev/dri/renderD128` | 支持 Intel Mesa 渲染 (gpu_mode=host) |
| 网络 | `cloudphone` Docker 网络 | Agent 和 redroid 容器共用 |

### Agent 环境变量

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `AGENT_ID` | 必填 | Agent 唯一标识 |
| `NATS_URL` | `nats://admin:cloudphone123@nats:4222` | NATS 地址 |
| `ANDROID_USE_KVM` | `true` | KVM 加速 |
| `ANDROID_KVM_AUTO_DETECT` | `true` | 自动检测 KVM |
| `ANDROID_USE_GPU` | `true` | GPU 加速 |
| `ANDROID_GPU_AUTO_DETECT` | `true` | 自动检测 GPU |
| `ADB_HOST` | `host.docker.internal` | ADB 连接地址，Docker Desktop for Linux 需改为 `172.17.0.1` |

### Docker Compose Files

| File | Purpose |
|------|---------|
| `docker-compose.yml` | Full stack deployment |
| `docker-compose.infra.yml` | Infrastructure only (MongoDB, NATS, MinIO, Redis) |
| `docker-compose.api.yml` | API Gateway + Stream Server + Frontend |
| `docker-compose.services.yml` | Event Processor + Scheduler |
| `docker-compose.agent.yml` | Agent node (distributed deployment) |
| `docker-compose.stream.yml` | Standalone Stream Server |
| `docker-compose.simple.yml` | Minimal deployment for testing |
| `docker-compose.monitor.yml` | Prometheus + Grafana monitoring |

## Architecture

### Three-Plane Design

```
Control Plane (Central)     : API Gateway, Event Processor, Scheduler, MongoDB, Redis, NATS, MinIO
Data Plane (Distributed)    : Agent nodes (Python, NATS for control, manage Android containers)
Stream Plane (Distributed)  : Stream Servers (Go, stateless WebSocket relay, JWT-based auth)
```

### Cluster Control

CloudPhone supports cluster control functionality, allowing users to control multiple devices simultaneously:

1. **Multi-device Preview**: View multiple devices in a grid layout (2x2, 3x3, 4x4)
2. **Base Device Selection**: Select one device as the base device
3. **Sync Control**: Enable sync control to mirror operations from the base device to all selected devices
4. **Batch Operations**: Perform batch operations on selected devices (start, stop, restart, capture, install app)

#### How it works:
1. User selects multiple devices in the multi-view interface
2. User sets one device as the base device
3. User enables sync control
4. All operations (touch, swipe, key press, text input) on the base device are automatically synchronized to other selected devices
5. Real-time visual feedback shows which device is the base device

#### Key Features:
- **Low Latency**: Operations are synchronized in real-time
- **Visual Indicators**: Clear visual indicators for base device and sync status
- **Error Handling**: Graceful handling of device connection errors
- **Scalability**: Support for up to 9 devices simultaneously
- **Flexible Layout**: Adjustable grid layout for different screen sizes

### Actual Data Flow

```
┌─────────────┐                                           ┌─────────────────────────────┐
│   Browser   │                                           │      服务集群 (单机/分布式)    │
│  (Vue 3)    │                                           │  ┌───────┐    ┌──────────┐  │
└──────┬──────┘                                           │  │ NATS  │    │API Gateway│  │
       │                                                  │  │:4222 │    │  :8080   │  │
       │ WebSocket (session_key JWT)                      │  └───┬──┘    └────┬─────┘  │
       ▼                                                  │      │            │        │
┌──────────────────┐                                      │      │ 命令/事件   │        │
│  Stream Server   │◄─────────────────────────────────────┤      ▼            ▼        │
│    :8081         │         NATS (注册/心跳)             │  ┌─────────────────────┐   │
│ (无状态中转)     │                                      │  │   Agent Node        │   │
│                  │                                      │  │   (Python, NATS)    │   │
└────────┬─────────┘                                      │  │   - docker.sock      │   │
         │                                                │  │   - KVM / GPU       │   │
         │ WebSocket (session_key JWT)                    │  └────────┬────────────┘   │
         ▼                                                │           │ Docker API       │
┌──────────────────┐                                      │           ▼                  │
│  Agent Node      │                                      │  ┌──────────────────┐   │
│  (Python)        │◄────── NATS 命令: command.{agent_id}.>│  │  redroid 容器    │   │
│  - scrcpy 采集   │◄────── 存储 URL: storage.upload.request│  │  (Android 12)     │   │
│  - KVM/GPU 加速  │                                      │  │  gpu_mode=host    │   │
│  - WebSocket 出站│                                      │  └──────────────────┘   │
└──────────────────┘                                      └─────────────────────────────┘
```

### Data Flow Summary

| 流向 | 路径 | 协议 |
|------|------|------|
| 控制命令 | User → API Gateway → NATS → Agent | REST + NATS |
| 视频流 | Android → scrcpy → Agent → WebSocket → Stream Server → WebSocket → User | WebSocket |
| 输入控制 | User → WebSocket → Stream Server → WebSocket → Agent → scrcpy | WebSocket |
| Agent 注册 | Agent → NATS → Event Processor → MongoDB | NATS JetStream |
| 存储操作 | Agent → NATS request → API Gateway → presigned URL → Agent → MinIO | NATS + HTTP |

### Redroid ADB Connectivity

redroid adbd 只绑定 IPv6 `:::5555`，Agent 通过宿主机端口映射连接：

```
Agent 容器 (cloudphone 网络)
  → host.docker.internal:{mapped_port}
  → docker-proxy (IPv4→IPv6 转发)
  → redroid adbd (:::5555)
```

**关键约束**：
- 不能使用 `userland-proxy: false`（iptables DNAT 无法转发 IPv4→IPv6）
- 不能通过容器名直接连接 ADB（redroid 内核不接受发往 bridge IP 的 TCP）
- 宿主机必须有 binderfs 挂载（否则 Android 启动崩溃）
- `--network host` + `--privileged` + KVM = 内核崩溃（必须用 bridge 网络）
- Docker Desktop for Linux 上 `host.docker.internal` 解析到 `198.18.0.81`，该 IP 无法正确处理 ADB 协议握手（TCP 可连但 adbd 不响应）。此时需设置 `ADB_HOST=172.17.0.1`（Docker bridge 网关）

### Redroid GPU 加速

redroid 支持两种 GPU 渲染模式：

| 模式 | 说明 | 性能 | 适用场景 |
|------|------|------|----------|
| `guest` | 软件渲染 (SwiftShader) | CPU 300-400% | 无 GPU 或 NVIDIA 闭源驱动 |
| `host` | 硬件 GPU 渲染 (Mesa) | CPU <1% | Intel 集显 / AMD GPU / NVIDIA + nouveau |

**NVIDIA GPU 支持方案**：
- NVIDIA 闭源驱动 (`nvidia-drm`) 不支持 GBM gralloc，只能用 `guest` 模式
- 卸载闭源驱动后使用 `nouveau` 开源驱动可启用 `gpu_mode=host`
- Agent 自动检测驱动类型：nouveau → host，nvidia_drm → guest，Intel → host

**配置**：

```bash
# 环境变量（在 docker-compose.agent.yml 中）
ANDROID_GPU_MODE=host      # 强制 host 模式
ANDROID_GPU_AUTO_DETECT=true  # 自动检测驱动类型
```

**Agent GPU 检测逻辑** (`agent/container/android_manager.py`)：

```
_detect_gpu_type()
  └── renderD128 → Intel 集显
  └── renderD129+ → NVIDIA/AMD（通过 /sys/class/drm/renderD*/device/vendor 识别）

_is_nouveau_driver()
  └── lsmod 或 /proc/modules 中检测 nouveau（无 nvidia_drm）

_find_nvidia_render_node()
  └── 扫描 /sys/class/drm/renderD{128..255}，匹配 vendor=0x10de (NVIDIA)
```

**容器启动参数**：

```bash
# Intel GPU
--device /dev/dri:/dev/dri androidboot.redroid_gpu_mode=host

# NVIDIA GPU (nouveau 驱动)
--device /dev/dri:/dev/dri \
  androidboot.redroid_gpu_mode=host \
  androidboot.redroid_gpu_node=/dev/dri/renderD129

# 无 GPU / NVIDIA 闭源驱动
（不添加 --device /dev/dri）→ gpu_mode=guest (SwiftShader)
```

**验证 GPU 是否生效**：

```bash
docker exec cloudphone-{DEVICE_ID} getprop ro.hardware.gralloc  # 应为 gbm
docker exec cloudphone-{DEVICE_ID} getprop ro.hardware.egl      # 应为 mesa
docker exec cloudphone-{DEVICE_ID} logcat -d | grep RenderEngine  # 应显示 GPU 型号
# Intel: renderer = llvmpipe 或 iris
# NVIDIA (nouveau): renderer = NV167 (TU117 = GTX 1650)
```

**渲染器标识**：

| GPU | 渲染器名称 | PCI ID |
|-----|-----------|--------|
| Intel UHD/Iris | `iris` / `llvmpipe` | 0x8086 |
| NVIDIA GTX 1650 | `NV167` | 0x10de |
| NVIDIA GTX 1660 | `NV168` | 0x10de |
| NVIDIA RTX 3060 | `NV176` | 0x10de |

### Key Architectural Principles

1. **Agent NATS-Only (Control Plane)**: Agents use NATS for ALL control plane operations (commands, events, storage URLs). No direct access to MongoDB, Redis, or MinIO. Storage uses presigned URLs obtained via NATS request-response.

2. **Agent WebSocket Outbound (Stream Plane)**: For video streaming, Agent initiates outbound WebSocket connection to Stream Server. Stream Server relays frames to User WebSocket. This allows Agent to be behind NAT/firewall.

3. **Stream Server Stateless**: Uses JWT session_key for authentication. No shared state required. Can horizontally scale without coordination. Acts as pure relay between User and Agent.

4. **Redis Distributed Device Lock**: Cross-server device occupation check using `device:lock:{deviceID}` key with Lua script for safe release.

5. **Event-Driven**: All state changes published as NATS events. Event Processor handles all event processing.

### Distributed Agent Deployment

Agents can be deployed on any machine with Docker and NATS connectivity.

**1. 部署前准备** (目标服务器):
```bash
# 运行环境检查
bash deploy/scripts/setup-agent-host.sh --fix
# 确保 binderfs 服务已启用 (重启后自动挂载)
systemctl is-enabled binderfs.service
```

**2. 部署 Agent**:
```bash
# 本地编译并推送
DEPLOY_HOST=root@111.231.192.204 AGENT_ID=agent-60-01 make deploy-agent

# 服务器上启动
ssh root@111.231.192.204
cd /opt/cloudphone
AGENT_ID=agent-60-01 NATS_URL=nats://admin:cloudphone123@111.231.192.204:4222 \
  docker compose -f docker-compose.agent.yml up -d --build
```

**3. 验证**:
```bash
docker logs agent-60-01 | grep "NATS connected"
docker logs agent-60-01 | grep "Agent registered"
docker logs agent-60-01 | grep "KVM\|GPU"  # 确认加速启用
```

**重要**: Agent 必须通过宿主机端口映射 (`host.docker.internal:port`) 连接 redroid ADB，因为 redroid adbd 只监听 IPv6 `:::5555`，Docker bridge 网络无法直接转发。

See `deploy/docs/distributed-deployment.md` for full details.

### Service Entry Points

| Service | Entry Point | Port | Status |
|---------|-------------|------|--------|
| API Gateway | `api-gateway/cmd/server/main.go` | 8080 | ✅ 使用中 |
| Stream Server | `api-gateway/cmd/stream/main.go` | 8081 | ✅ 使用中 |
| Event Processor | `event-processor/main.go` | 8083 | ✅ NATS订阅 |
| Scheduler | `scheduler/main.go` | 8084 | ✅ NATS订阅 |
| Android Agent | `agent/main.py` | 无 (NATS-only) | ✅ 使用中 |
| iOS Agent | `agent/ios/agent_main.py` | 无 (NATS-only) | 🚧 开发中 |
| iOS VM Manager | `ios-vm-manager/Sources/iOSVMManager/main.swift` | 8090 | 🚧 开发中 |
| Frontend | `frontend/src/main.ts` | 80 (Nginx) | ✅ 使用中 |

> **注意**:
> - auth-service, device-service, session-service 代码存在但未被调用，API Gateway 内置了相关逻辑
> - iOS Agent 需要 Apple Silicon Mac 硬件支持

### Key Directories

```
agent/                 # Python Agent (NATS-only edge node)
├── automation/        # Airtest automation scripts
├── container/         # Android container management
├── control/           # Input control (scrcpy + ADB)
├── core/              # Core services (config, NATS client, device manager)
├── stream/            # Video streaming (scrcpy, WebSocket)
└── ios/               # iOS Agent module (Apple Silicon only)
    ├── vm_client.py       # Swift VM Manager HTTP client
    ├── device_manager.py  # iOS device management
    ├── stream.py          # iOS screen streaming
    ├── nats_handler.py    # NATS command handler
    └── agent_main.py      # iOS Agent entry point

ios-vm-manager/        # Swift VM Manager (Apple Silicon Mac)
├── Sources/iOSVMManager/
│   ├── main.swift         # Entry point
│   ├── VMManager.swift    # VM lifecycle management
│   ├── iOSVirtualMachine.swift  # iOS VM wrapper
│   ├── HTTPServer.swift   # HTTP API server
│   ├── ScreenCapture.swift  # Screen capture
│   └── InputHandler.swift # Input event handling
└── README.md              # iOS Agent documentation

api-gateway/           # Go API Gateway
├── cmd/server/        # API Gateway entry
├── cmd/stream/        # Stream Server entry
├── internal/          # Handlers, services, repositories
│   ├── handler/       # HTTP handlers (refactored from monolithic DeviceHandler)
│   │   ├── device_handler.go         # Core device management
│   │   ├── stream_session_handler.go # Stream session management
│   │   ├── device_group_handler.go   # Device grouping
│   │   ├── automation_handler.go     # Automation scripts and tasks
│   │   ├── proxy_handler.go          # Proxy management
│   │   ├── app_market_handler.go     # App market functionality
│   │   ├── notification_handler.go   # Notification management
│   │   ├── api_key_handler.go        # API key management
│   │   └── security_handler.go       # Security features
└── pkg/               # Shared packages (jwt, redis, events, storage)

frontend/              # Vue 3 Frontend
├── src/api/           # API client
├── src/components/    # Vue components
├── src/stores/        # Pinia stores
└── src/utils/         # Utilities

deploy/                # Deployment configurations
├── docker-compose.*.yml
├── configs/           # Service configs + binderfs.service
├── scripts/           # Deploy scripts (setup-agent-host.sh)
├── nginx/             # Reverse proxy config
└── mongodb/           # MongoDB init script
```

### NATS Message Subjects

```
# Android Agent
agent.register / agent.unregister / agent.heartbeat
command.{agent_id}.device.create/start/stop/delete/restart
command.{agent_id}.input.tap/swipe/key/text
command.{agent_id}.stream.start/stop/config
command.{agent_id}.backup.create/restore
command.{agent_id}.file.push
command.{agent_id}.file.list
command.{agent_id}.file.delete
device.{device_id}.status/metrics/screenshot
event.device.* / event.agent.* / event.stream.* / event.billing.*

# iOS Agent (experimental)
command.{ios_agent_id}.device.create/start/stop/delete/restart
command.{ios_agent_id}.input.tap/swipe/key/text
command.{ios_agent_id}.stream.start/stop
command.{ios_agent_id}.device.screenshot
```

### Cluster Control API

#### Batch Control API
- **POST /api/v1/devices/batch/control**
  - **Description**: Batch control multiple devices simultaneously
  - **Request Body**:
    ```json
    {
      "device_ids": ["device1", "device2"],
      "control_type": "touch", // touch, swipe, key, text
      "x": 100,
      "y": 200,
      "x2": 300, // for swipe
      "y2": 400, // for swipe
      "duration": 500, // for swipe (ms)
      "text": "hello", // for text
      "key_code": 46, // for key
    }
    ```
  - **Response**:
    ```json
    {
      "success": true,
      "data": {
        "results": {
          "device1": "success",
          "device2": "success"
        },
        "errors": {}
      }
    }
    ```

#### Batch Operations API
- **POST /api/v1/devices/batch/start** - Batch start devices
- **POST /api/v1/devices/batch/stop** - Batch stop devices
- **POST /api/v1/devices/batch/restart** - Batch restart devices
- **POST /api/v1/devices/batch/delete** - Batch delete devices
- **POST /api/v1/devices/batch/capture** - Batch capture screenshots

### Using Cluster Control

1. **Access Multi-View Interface**:
   - Navigate to `/device/multi-view` in the web interface

2. **Add Devices**:
   - Click "Add Device" button
   - Select devices from the list
   - Click "Confirm Add"

3. **Set Base Device**:
   - Select one or more devices
   - Click "Set as Base" button on the device you want to use as base

4. **Enable Sync Control**:
   - Toggle "Sync Control" switch in the toolbar
   - Ensure at least one base device is set

5. **Perform Operations**:
   - Interact with the base device (tap, swipe, type)
   - All operations will be synchronized to other selected devices

6. **Batch Operations**:
   - Select multiple devices
   - Click "Batch Operations" dropdown
   - Choose the operation to perform (start, stop, restart, capture, install app)

### Best Practices

1. **Device Selection**:
   - Start with a small number of devices (2-4) to test sync performance
   - Ensure all devices are running and responsive

2. **Network Considerations**:
   - For best performance, use a stable network connection
   - Avoid high-latency networks for real-time control

3. **Device Configuration**:
   - Use similar device configurations for consistent behavior
   - Ensure all devices have the same app versions when testing app interactions

4. **Error Handling**:
   - If some devices fail to respond, check their connection status
   - Retry operations if necessary

5. **Performance Optimization**:
   - Use WebRTC protocol for lower latency
   - Close unused device connections to free up resources

## Technology Stack

| Component | Technology |
|-----------|------------|
| Frontend | Vue 3 + TypeScript + Vite + WebCodecs |
| Backend | Go 1.24 + Gin |
| Android Agent | Python 3.11 + asyncio + docker-py + Airtest |
| iOS Agent | Python 3.11 + Swift (VM Manager) + Virtualization.framework |
| Database | MongoDB 4.4 (兼容旧 CPU 无 AVX) |
| Cache/Lock | Redis 7 |
| Message Queue | NATS JetStream |
| Object Storage | MinIO (S3-compatible) |
| Android Container | Docker + redroid 12.0.0 (KVM/GPU 加速) |
| iOS Container | Apple Silicon Mac + VZVirtualMachine |
| Video Streaming | scrcpy-server + WebSocket (Android) / Screen Capture (iOS) |

## Development Patterns

### Go Services
- Static linking for Alpine: `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s -extldflags '-static'"`
- Dependency management: `go mod tidy` in each service directory
- Testing: `go test ./...`
- Handler Pattern: Use interfaces for better testability and maintainability

### Python Agent
- Dependencies in `pyproject.toml` with hatchling backend
- Formatting: `black` (line length 100), linting: `ruff`
- Type checking: `mypy` with strict mode
- Testing: `pytest` with asyncio support

### Frontend
- Build: Vite with fast HMR
- Auto-imports: unplugin-auto-import for Vue APIs
- Component auto-registration: unplugin-vue-components

## 架构改进记录

### 模块化重构 — 三端解耦 (2026-04-28)

#### 目标
消除上帝对象、全局单例和交叉依赖，核心功能独立封装，其他位置只调用不修改。

#### 前端重构

**1. 视频流独立模块** — `frontend/src/modules/video-stream/`
- `types.ts` — 视频帧、解码器配置类型定义
- `player.ts` — VideoStreamPlayer 类（封装 WebSocket + FrameDecoder + Canvas 渲染）
- `index.ts` — 统一导出
- DeviceStreamPlayer.vue 和 DevicePreviewPlayer.vue 统一使用 VideoStreamPlayer API

**2. 共享工具函数提取** — `frontend/src/utils/`
- `coords.ts` — 坐标转换（屏幕→设备坐标），消除 4 处重复代码
- `deviceStatus.ts` — 设备状态映射
- `wsSecurity.ts` — HTTPS 混合内容处理（ws:// → wss://）

**3. 取色板可拖动** — `frontend/src/components/ColorPickerOverlay.vue`
- 面板标题栏添加 mousedown/mousemove/mouseup 拖动
- panelX/panelY 跟踪位置，约束在视频区域内
- 标题栏显示 ⣿ 拖动手柄，cursor: move

**4. 应用商店页面** — `frontend/src/views/app-market/index.vue`
- 搜索、分类、安装到设备、上传 APK
- API 客户端 `appMarket.ts`，匹配后端 `/api/v1/apps` 路由
- 路由 `/app-market`，侧边栏 Goods 图标

#### Go 后端重构

**1. DeviceService 上帝对象拆分**
- `ProxyService` — 8 个代理方法（ListProxies/CreateProxy/ImportProxies/GetProxy/UpdateProxy/DeleteProxy/TestProxy/BatchTestProxies）
- `GroupService` — 9 个分组方法（ListGroups/GetGroupTree/CreateGroup/GetGroup/UpdateGroup/DeleteGroup/MoveGroup/GetGroupDevices）
- `DeviceService` 删除 440 行 TODO 空壳方法 + 代理/分组方法

**2. DeviceHandler 重复方法清理**
- 删除 970 行重复方法（分组/脚本/代理/应用市场/通知/APIKey/安全/IP白名单）
- 这些方法已在专门 Handler 中实现：DeviceGroupHandler、AutomationHandler、ProxyHandler 等

**3. WebSocket 层 Repository 直接访问消除**
- `websocket/handler.go`：`*repository.DeviceRepository` → `service.DeviceServiceInterface`
- `websocket/hub.go`：`DeviceRepository` 接口 → `service.DeviceServiceInterface`
- `service/interfaces.go`：新增 `GetDeviceByDeviceID()` 和 `UpdateDeviceStatus()`
- 5 处直接 Repository 调用全部改为通过 Service 层

**4. 测试更新**
- `hub_test.go`：`MockDeviceRepository` → `MockDeviceService`（实现 `service.DeviceServiceInterface`）
- 新增 `GetDeviceByDeviceID` 和 `UpdateDeviceStatus` 测试

#### Python Agent 重构

**1. DeviceManager 上帝对象拆分**
- `control/input_controller.py` — InputController（10 个输入方法：tap/swipe/input_text/key_event/long_press/scroll/set_clipboard/get_clipboard/rotate_device/pinch）
- `control/file_manager.py` — FileManager（4 个文件方法 + `_get_serial()` 辅助，消除 5x 重复 ADB 连接代码）
- `control/location_manager.py` — LocationManager（mock_location + `_get_serial()` 辅助）
- DeviceManager 5 个内联方法替换为委托调用，从 ~978 行减少到 ~755 行（-220 行）

**2. 全局单例消除 — AgentContext 依赖注入**
- `core/context.py` — AgentContext 集中管理 message_bus、device_manager、input_manager
- `CommandHandler`：全局 `nats_client` → 构造函数注入 `message_bus`
- `stream/video.py`：全局 `input_manager` → `AgentContext.input_manager`
- `stream/websocket_handler.py`：4 处延迟导入 → `AgentContext`
- `stream/webrtc_handler.py`：5 处延迟导入 → `AgentContext`
- 消除 20+ 处方法内延迟导入

**3. 共享模型提取** — `core/models.py`
- Device/DeviceConfig/DeviceStatus 从 device_manager.py 提取
- interfaces.py 改为从 models.py 导入（修复反向依赖：接口层不应依赖实现层）
- control/input.py 8 处延迟导入改为从 models.py 导入

**4. 测试**
- `tests/unit/test_context.py` — AgentContext 初始化/获取/未初始化异常/可选字段测试

#### Nginx HTTPS 强化

- 80 端口从同时服务内容改为 301 重定向到 HTTPS 443
- 所有 HTTP 请求自动跳转到 HTTPS

### 视频黑屏修复 — WebCodecs codec string 格式 (2026-04-27)

#### 问题
远程设备画面黑屏，WebSocket 有数据但画面不显示。多个修复（HTTPS 安全上下文、WebSocket 混合内容、requestKeyFrame 未定义）后仍黑屏。

#### 根因
`frameDecoder.ts` 中 `detectCodecInfo()` 生成的 H.264 codec string 格式错误：

```typescript
// 错误: avc1.641F (4位hex) — 缺少 constraint_set 标志字节
const codec = `avc1.${profileHex}${levelHex}`

// 正确: avc1.64001F (6位hex) — PP CC LL
const codec = `avc1.${profileHex}${constraintHex}${levelHex}`
```

WebCodecs 规范要求 `avc1.PPCCLL`（6位hex），其中 PP=profile_idc, CC=constraint_set_flags, LL=level_idc。缺少 CC 字节导致 `VideoDecoder.isConfigSupported()` 返回 `{supported: false}`，解码器永远无法初始化，所有帧走了 `decodeAsJPEG()` 降级路径（H.264 不是 JPEG → 失败 → 黑屏）。

#### 修复

**1. codec string 格式** — `frontend/src/utils/frameDecoder.ts`
- 从 SPS NAL 中提取 `constraint_set_flags`（SPS 第3字节）
- codec string 从 `avc1.PPLL` 改为 `avc1.PPCCLL`

**2. 帧延迟计算** — `frontend/src/utils/frameDecoder.ts`
- Agent 发送 `time.time()`（Unix 秒级时间戳），前端用 `performance.now()`（毫秒）计算帧年龄
- 结果完全错误（巨大负数），导致帧被误判为延迟帧丢弃
- 修复：使用相对时间差计算（首帧对齐 + 服务器时间增量 vs 本地时间增量）

**3. requestKeyFrame 空 chunk** — `frontend/src/utils/frameDecoder.ts`
- `requestKeyFrame()` 发送空的 `EncodedVideoChunk({type:'key', data:new Uint8Array(0)})` 导致解码错误
- 改为空操作（关键帧请求通过 WebSocket `request_key_frame` 消息发给 Agent）

**4. DeviceStreamPlayer 延迟计算** — `frontend/src/components/DeviceStreamPlayer.vue`
- `handleFrame` 中 `Date.now() - frame.timestamp` 计算延迟完全错误
- 移除错误计算，延迟由 FrameDecoder 统计信息提供

### HTTPS 安全上下文支持 (2026-04-27)

#### 问题
WebCodecs API 需要 Secure Context（HTTPS 或 localhost）。通过 `http://111.231.192.204` 访问时 `'VideoDecoder' in window` 返回 false。

#### 修复

**1. nginx HTTPS** — `deploy/nginx/conf.d/default.conf`
- 添加 443 监听 + SSL 配置（TLSv1.2/1.3）
- 自签名证书挂载到容器

**2. 证书自动生成** — `deploy/scripts/generate-certs.sh`
- 支持 alpine/apt/yum 自动安装 openssl
- 通过 `SERVER_IP` 环境变量指定 IP（Docker 内 `hostname -I` 返回内部 IP）
- SAN 包含指定 IP + 127.0.0.1 + localhost
- 证书已存在且 IP 匹配时跳过

**3. cert-generator init 容器** — `deploy/docker-compose.api.yml`
- `alpine:latest` 运行证书生成脚本
- `frontend` 容器 `depends_on: cert-generator: condition: service_completed_successfully`

**4. WebSocket 混合内容** — `DeviceStreamPlayer.vue` + `DevicePreviewPlayer.vue`
- HTTPS 页面不能连接 `ws://`（Mixed Content Policy）
- 前端自动将 `ws://` 转为 `wss://`
- 直接连接 Stream Server 端口时重写为 nginx 代理路径

**5. nginx 缓存策略** — `deploy/nginx/conf.d/default.conf`
- JS/CSS 缓存从 `immutable`（1年）改为 `must-revalidate`（7天）
- `index.html` 设置 `Cache-Control: no-cache`

### 设备暂停/启动状态同步修复 (2026-04-26)

#### 新增功能

**1. 剪贴板同步** — 电脑↔设备双向剪贴板
- Agent: `GetClipboardMessage`/`SetClipboardMessage` scrcpy 控制消息序列化
- NATS 命令: `clipboard.get`/`clipboard.set`（paste=true 时自动触发粘贴）
- 前端: 控制栏"粘贴到设备"按钮 + `Ctrl+V` 快捷键直接读取电脑剪贴板
- API: `POST /api/v1/devices/:id/clipboard`、`GET /api/v1/devices/:id/clipboard`

**2. 旋转屏幕** — 一键旋转设备方向
- Agent: `RotateDeviceMessage` scrcpy 控制消息
- NATS 命令: `device.rotate`
- 前端: 控制栏旋转按钮
- API: `POST /api/v1/devices/:id/rotate`

**3. 远程文件浏览器** — 浏览设备文件系统
- 前端: `FileBrowser.vue` 组件（面包屑导航 + 目录浏览 + 删除 + 下载）
- 集成到设备详情页右侧面板（设备运行时显示）
- 后端已有 `ListFiles`/`DeleteFile` API，前端新增文件浏览器 UI

**4. 设备定位模拟** — 模拟 GPS 位置
- Agent: `mock_location()` 通过 ADB 命令设置（`emu geo fix` + `settings put`）
- NATS 命令: `location.mock`
- 前端: 控制栏定位按钮 + 8个城市快捷预设
- API: `POST /api/v1/devices/:id/location`

#### 修复
用户点击暂停按钮后再点击启动，设备一直停留在暂停状态。根因是数据库状态与Docker容器状态不同步：`stop_device()` 执行后容器实际未停，数据库却标记为 stopped；`start_device()` 尝试启动已在运行的容器导致失败。

#### 修复

**1. start_device() 容器状态检查** — `agent/container/android_manager.py`

```python
# 启动前先检查容器是否已在运行
container_info = await self.runtime.get_container_info(device.container_id)
is_running = container_info is not None and container_info.status == ContainerStatus.RUNNING
if is_running:
    logger.info(f"Container already running, skipping start")
else:
    await self.runtime.start_container(device.container_id)
```

**2. stop_device() 容器状态检查** — `agent/container/android_manager.py`

```python
# 停止前先检查容器是否已停止
container_info = await self.runtime.get_container_info(device.container_id)
is_running = container_info is not None and container_info.status == ContainerStatus.RUNNING
if is_running:
    await self.runtime.stop_container(device.container_id, timeout)
else:
    logger.info(f"Container already stopped, skipping")
```

**3. 移除 config.device_profile 错误引用** — `start_device()` 中引用了不存在的 `config.device_profile`，已移除。

### 可视化脚本编辑器增强 (2026-04-26)

#### 改进

**1. 控制流积木** — `frontend/src/views/script/components/VisualScriptEditor.vue`
- 新增 `if_image`（找图判断）、`if_color`（找色判断）条件积木
- 新增 `loop`（循环：次数/找图退出/找色退出）积木
- 新增 `loop_wait`（等待图片/颜色出现）积木
- 支持容器块嵌套子步骤（children 数组）
- 支持拖拽排序（HTML5 drag API）
- 支持复制积木

**2. 导出 Python** — VisualScriptEditor
- `blockToPython()` 函数将 JSON 积木块转换为等效 Python `async def main()`
- 导出弹窗支持预览、复制、一键创建为 Python 脚本

**3. Agent 脚本引擎控制流** — `agent/automation/script.py`
- `_execute_blocks()` 递归执行，支持 if/loop 嵌套
- `_execute_if_image()` / `_execute_if_color()` 条件判断
- `_execute_loop()` 三种循环模式（count/until_image/until_color）
- `_execute_loop_wait()` 等待图片/颜色出现
- ScriptLanguage 枚举移除 LUA

### 设备伪装功能 (2026-04-26)

#### 功能

Agent 支持通过预设 Profile 伪装 redroid 设备属性，绕过基础环境检测。

**1. DEVICE_PROFILES** — `agent/container/android_manager.py`
- 5 种预设：xiaomi_10 / samsung_s21 / pixel_6 / huawei_p40 / oppo_find_x3
- 包含 manufacturer、brand、model、fingerprint、android_version 等字段

**2. _build_spoof_params()** — 生成 redroid 启动参数
- `ro.product.manufacturer` / `ro.product.brand` / `ro.product.model` 等 Build 属性覆盖
- `ro.build.type=user` / `ro.build.tags=release-keys` / `ro.debuggable=0` 反调试标记
- `ro.serialno` / `ril.*` / `gsm.*` 通信属性

**3. _apply_spoof_after_boot()** — ADB 连接后执行伪装命令
- `settings put global device_name` / `settings put secure android_id`
- `dumpsys battery set` / `settings put global wifi_on` / `settings put global bluetooth_on`
- 基于 profile 哈希生成唯一 serial 和 android_id

**4. AndroidDeviceConfig** 新增 `device_profile` 字段

### Agent 架构优化 (2026-04-23)

#### 问题
Python Agent 存在严重的架构缺陷：全局单例泛滥、DeviceManager 是上帝对象（800+ 行）、无接口抽象导致无法测试和扩展、iOS Agent 完全独立重写。

#### 改进

**1. 新增核心接口定义** — `agent/core/interfaces.py`

```python
@runtime_checkable
class MessageBus(Protocol):
    async def connect(self) -> None: ...
    async def publish_jetstream(self, subject: str, data: Dict) -> None: ...
    async def subscribe_commands(self, agent_id: str, handler: Callable) -> None: ...

@runtime_checkable
class DeviceLifecycleManager(Protocol): ...

@runtime_checkable
class InputController(Protocol): ...

@runtime_checkable
class StreamProvider(Protocol): ...
```

**2. 依赖注入替代全局单例** — `agent/main.py`

```python
# 旧：硬编码全局单例
class AgentService:
    async def start(self):
        await nats_client.connect()  # 全局单例
        await device_manager.initialize()

# 新：构造函数注入
class AgentService:
    def __init__(self, message_bus: NatsClient, device_manager: DeviceManager):
        self._message_bus = message_bus
        self._device_manager = device_manager
```

**3. 拆分 StatusReporter** — `agent/core/device_manager.py`
- 状态上报逻辑从 DeviceManager 提取为独立 `StatusReporter` 类
- 消除 3 处重复的状态映射代码（`_map_android_status()`）
- 消除 3 处重复的端口提取代码（`_extract_ports()`）
- DeviceManager 构造函数支持注入 `message_bus`（兼容旧模式）

**4. 前端代码拆分** — `frontend/src/`
- 提取 `utils/keyCodeMap.ts`：Android 键码映射表（从 DeviceStreamPlayer 提取）
- 路由守卫复用 `userStore.checkAuth()`（消除 12 行重复代码）

### Go API Gateway 优化 (2026-04-23)

**1. Service 层接口定义** — `api-gateway/internal/service/interfaces.go`

```go
type DeviceServiceInterface interface {
    CreateDevice(ctx context.Context, userID primitive.ObjectID, req *CreateDeviceRequest) (*model.Device, error)
    StartDevice(ctx context.Context, id, userID primitive.ObjectID) error
    // ...
}
var _ DeviceServiceInterface = (*DeviceService)(nil)  // 编译期校验
```

**2. 合并重复的 Storage 接口** — `api-gateway/pkg/storage/adapter.go`
- `BackupStorage` + `Storage` 两个重复接口 → 统一为 `Storage`
- `BackupObjectInfo` + `ObjectInfo` → 统一为 `ObjectInfo`
- `StorageAdapter` → 重命名为 `MinIOStorageAdapter`

### Handler Refactoring (2026-03-21)

#### Problem
The original `DeviceHandler` was a God class containing over 10,000 lines of code, violating the Single Responsibility Principle and making maintenance difficult.

#### Solution
Refactored the monolithic `DeviceHandler` into multiple focused handlers:

| Handler | Responsibility | Key Methods |
|---------|----------------|-------------|
| `device_handler.go` | Core device management | Create, Start, Stop, Delete, Restart, Get, List |
| `stream_session_handler.go` | Stream session management | GetStreamSession, BatchStreamSessions, ReleaseSession |
| `device_group_handler.go` | Device grouping | ListGroups, CreateGroup, UpdateGroup, DeleteGroup, MoveGroup |
| `automation_handler.go` | Automation scripts and tasks | Script management, Task management, Schedule management |
| `proxy_handler.go` | Proxy management | ListProxies, CreateProxy, UpdateProxy, DeleteProxy, TestProxy |
| `app_market_handler.go` | App market functionality | ListApps, InstallApp, UninstallApp, UploadApp, SearchApps |
| `notification_handler.go` | Notification management | GetNotifications, MarkRead, UpdateSettings |
| `api_key_handler.go` | API key management | ListAPIKeys, CreateAPIKey, UpdateAPIKey, DeleteAPIKey |
| `security_handler.go` | Security features | GetLoginHistory, GetAuditLogs, IP whitelist management |

#### Benefits
1. **Improved Maintainability**: Each handler has a single responsibility
2. **Better Testability**: Smaller, focused handlers are easier to test
3. **Enhanced Scalability**: New features can be added without modifying existing handlers
4. **Clearer Code Structure**: Easier to navigate and understand
5. **Reduced Cognitive Load**: Developers can focus on specific areas without being overwhelmed

#### Testing
Created comprehensive unit tests for the refactored handlers, including:
- `stream_session_handler_test.go`: Tests for stream session management
- Mock services using interfaces for isolated testing
- Coverage of both success and error scenarios

#### Architectural Improvements
- **Interface-Based Design**: Handlers now depend on interfaces rather than concrete implementations
- **Dependency Injection**: Easier to inject mock services for testing
- **Clear Separation of Concerns**: Each handler handles only its specific domain
- **Consistent Error Handling**:统一的错误处理模式 across all handlers

## Scrcpy Video Stream Protocol (scrcpy 3.3.4)

Agent 使用 scrcpy 3.3.4 server 捕获 redroid 屏幕视频流。视频流通过 WebSocket 中转到浏览器。

### scrcpy 3.3.4 协议格式

基于 scrcpy 源码 (Streamer.java, demuxer.c)。视频 socket 上的字节布局：

```
[Dummy byte: 1 byte, 0x00]
[Device name: 64 bytes, null-padded UTF-8]
[Codec ID: 4 bytes, big-endian uint32]  (H264=0x68323634, H265=0x68323635)
[Width: 4 bytes, big-endian uint32]
[Height: 4 bytes, big-endian uint32]
[帧数据循环...]
```

每个帧的格式（固定 12 字节帧头）：
```
[pts_and_flags: 8 bytes, big-endian int64]
  - bit 63 (0x8000000000000000): config packet (SPS/PPS)
  - bit 62 (0x4000000000000000): key frame (IDR)
  - bits 0-61: PTS in microseconds
[packet_size: 4 bytes, big-endian int32]
[Frame Data: packet_size bytes]
```

**关键**：Codec ID 是 ASCII 打包的 uint32（"h264"=0x68323634），不是 Android MediaCodec 常量。帧头固定 12 字节，标志位在 pts_and_flags 的高 2 位。

### Handler 初始化注意事项

`cmd/server/main.go` 中创建 `router.Handlers` 时，所有路由使用的 Handler 都必须初始化。遗漏任何字段会导致 nil pointer panic (500)。未使用的 Handler 可传 `nil`，但对应路由会 panic。

设备被占用时应返回 409 Conflict (`appErrors.ErrDeviceBusy`)，不是 500。

## 端到端部署验证 (2026-04-01)

### 已修复的问题

1. **StreamSessionHandler 未初始化** — `main.go` 漏了 `StreamSession: streamSessionHandler`，导致 `/api/v1/devices/:id/stream-session` 返回 500 nil panic
2. **设备锁返回 500** — `GenerateSessionTokens` 用 `fmt.Errorf("device is occupied")` 返回错误，应使用 `appErrors.ErrDeviceBusy` (409 Conflict)
3. **备份接口 404** — `/api/v1/devices/:id/backups` 路由只在 admin 组下，普通用户访问设备详情页会触发。已添加到用户设备路由组
4. **前端 logo.svg 404** — `index.html` 引用 `/logo.svg` 但文件在 `src/assets/` 下，Vite 不处理 HTML 中的路径。已复制到 `public/`
5. **备份功能对普通用户可见** — 设备详情页 `onMounted` 无条件调用 `fetchBackups()`，备份按钮和信息卡片对普通用户应隐藏（`v-if="isAdmin"`）
6. **scrcpy 协议解析错误** — 升级到 v3.3.4 并基于源码重写协议解析：
   - Dummy byte 在设备名称之前（不是之后）
   - Codec meta 12 字节必须读取（codec_id + width + height）
   - 帧头固定 12 字节（8 bytes pts_and_flags + 4 bytes size），标志位在高 2 位
   - Codec ID 是 ASCII 打包 uint32（H264=0x68323634），不是 MediaCodec 常量

## 文件上传到手机功能 (2026-04-25)

### 功能概述

支持从浏览器上传文件到远程 Android 设备，全链路：前端 → API Gateway → MinIO → NATS → Agent → adb push → Android MediaScanner。

### 数据流

```
Browser (FormData) → API Gateway (multipart) → MinIO (存储) → presigned URL → NATS command → Agent (下载+adb push) → Android
```

### 关键实现

**1. 前端** — `frontend/src/api/request.ts`

axios 实例默认 `Content-Type: application/json`，发送 FormData 时必须删除此 header，让浏览器自动设置带 boundary 的 `multipart/form-data`：

```typescript
if (config.data instanceof FormData) {
  delete config.headers['Content-Type']
}
```

**2. API Gateway** — `device_handler.go` + `device_service.go`

- Handler 接收 multipart 文件 + path 参数
- Service 上传到 MinIO → 生成 presigned URL → 通过 NATS 发送 `file.push` 命令给 Agent
- 5 分钟后自动清理 MinIO 临时文件

**3. Agent** — `command_handler.py` + `device_manager.py`

- `_handle_file_push`: 从 MinIO 下载 → adb push 到设备
- `scan_media()`: push 后发送 `MEDIA_SCANNER_SCAN_FILE` 广播，通知 Android 文件管理器刷新

**4. 前端路径选择** — `detail.vue` + `multi-view.vue`

- 支持 Download/Pictures/Music/Movies/Documents/自定义路径
- 上传前弹出对话框确认目标路径

### 已修复的问题

1. **FormData Content-Type 覆盖** — axios 默认 `application/json` 覆盖了 FormData 的 `multipart/form-data; boundary=...`，导致 Go `FormFile()` 无法解析。修复：请求拦截器中检测 FormData 并删除 Content-Type
2. **nginx 上传大小限制** — `client_max_body_size 100M` 改为 `0`（不限制）

## 文件库功能 (2026-04-25)

### 功能概述

文件库是独立于设备的文件存储，用户上传文件到 MinIO，然后在设备远程界面选择文件库中的文件推送到手机。

### 架构

```
文件库（MinIO + MongoDB）  ←→  设备远程界面（选择文件 → 推送到手机）
```

### 数据流

**上传到文件库：**
```
Browser (FormData) → POST /api/v1/files/upload → MinIO (存储) + MongoDB (记录)
```

**推送到手机：**
```
Browser → POST /api/v1/files/:id/push → API Gateway 生成 presigned URL → NATS file.push → Agent 下载 → adb push → Android
```

### 关键实现

**1. API Gateway** — `file_library_handler.go` + `file_library_service.go`

- `Upload`: 接收 multipart 文件 → 上传到 MinIO `file-library/{userId}/` → 保存记录到 MongoDB `file_library` 集合
- `List`: 查询 MongoDB，支持关键词搜索和分页
- `Delete`: 同时删除 MinIO 对象和 MongoDB 记录
- `PushToDevice`: 生成 presigned URL → NATS `file.push` 命令给 Agent

**2. 前端** — `files/index.vue` + `fileLibrary.ts`

- 文件库页面：上传（带真实进度条 `onUploadProgress`）、列表、删除、推送到手机
- 设备详情页：点"推送文件" → 从文件库选择 → 选路径 → 确认推送
- 多设备页面：批量操作"从文件库推送" → 选文件 → 选路径 → 推到多个设备

**3. 数据模型** — `model/file_library.go`

```go
type FileLibraryItem struct {
    ID         primitive.ObjectID  // MongoDB _id
    UserID     primitive.ObjectID  // 所属用户
    FileName   string              // 原始文件名
    ObjectName string              // MinIO 对象路径
    FileSize   int64               // 文件大小
    BucketName string              // MinIO bucket
    CreatedAt  primitive.DateTime  // 上传时间
}
```

### API 路由

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/api/v1/files/upload` | 上传文件到文件库 |
| GET | `/api/v1/files` | 列出文件库文件 |
| DELETE | `/api/v1/files/:id` | 删除文件 |
| POST | `/api/v1/files/:id/push` | 推送到手机 |

### 已修复的问题

1. **MinIO Access Key 不匹配** — API Gateway 用 `admin`，MinIO 容器实际 root 用户是 `minioadmin`，修复 `.env`
2. **Go 编译缓存** — `go build` 使用缓存导致新代码未编译，需 `go build -a` 强制重编译
3. **Repository 类型错误** — `*repository.FileLibraryRepository` 是指向接口的指针，应使用接口类型 `repository.FileLibraryRepository`
4. **上传进度条** — 使用 axios `onUploadProgress` 回调替代假的进度

## 多设备同步控制修复 (2026-04-25)

### 修复内容

1. **屏幕截断** — CSS Grid 布局：`grid-auto-rows: 1fr` + `min-height: 0` + `flex: 1` 解决 flex/grid 子元素溢出
2. **坐标 NaN** — `screenToDeviceCoords` 中元素零尺寸时返回 null，Agent `send_input` 防御 None 坐标
3. **CSS 宽高** — `.preview-player` 设置 `width: 100%; height: 100%` 确保视频流填充容器
4. **前端部署路径** — scp 目标为 `/opt/cloudphone/frontend/dist/`（不是 `/opt/cloudphone/frontend/`）
5. **nginx 缓存** — `index.html` 设置 `Cache-Control: no-cache`，避免浏览器缓存旧版引用旧 JS

## 视频解码架构优化 (2026-04-26)

### 移除 jmuxer，统一 WebCodecs + Canvas

移除了 jmuxer (MSE) 解码方案，所有 WebSocket 视频流统一使用 WebCodecs `VideoDecoder` + Canvas 渲染。

#### 变更内容

1. **DeviceStreamPlayer.vue** — 移除 jmuxer fallback 分支，WebCodecs 不可用时直接报错提示用户升级浏览器
2. **DevicePreviewPlayer.vue** — 从 jmuxer MSE 改为 WebCodecs `FrameDecoder` + `<canvas>` 渲染
3. **package.json** — 移除 `jmuxer` 依赖（减少 ~46KB gzip ~15KB）
4. **FrameDecoder** — 新增 `onFirstRender` 回调，在真正 `drawImage` 到 canvas 后触发

#### 性能对比

| | jmuxer (MSE) | WebCodecs + Canvas |
|---|---|---|
| 延迟 | ~100-200ms（MSE 内部缓冲） | ~30-50ms（直接控制帧时机） |
| 丢帧控制 | 无法控制，MSE 自行缓冲 | 完全可控，SmartFrameBuffer 智能丢帧 |
| 首帧时间 | 较慢（MSE 初始化 + 缓冲） | 更快（解码即渲染） |
| 兼容性 | 所有现代浏览器 | Chrome 94+ / Edge 94+ |

#### 当前视频解码架构

| 场景 | 解码方式 | 渲染目标 |
|------|---------|---------|
| 主播放器 WebSocket | WebCodecs `VideoDecoder` | `<canvas>` |
| 多设备预览 WebSocket | WebCodecs `VideoDecoder` | `<canvas>` |
| WebRTC 模式 | 浏览器内置 WebRTC | `<video>` |

### 连接过渡特效

远程连接时添加了过渡动画，消除黑屏间隙：

1. **手机轮廓动画** — 蓝色边框手机骨架 + 屏幕渐变光晕 + 扫描线动画
2. **三步连接进度** — 获取会话 → 建立连接 → 视频流就绪（蓝色脉冲/绿色完成）
3. **首帧淡入** — `firstFrameRendered` 追踪首帧真正渲染到 canvas 的时刻，loading overlay 0.6s 淡出 + 视频 0.4s 淡入
4. **FrameDecoder.onFirstRender** — 在 `renderFrame()` 真正 `drawImage` 后触发，而非帧收到时

### 自动化脚本引擎精简

移除 JavaScript 和 Lua 脚本语言支持，只保留：

- **可视化脚本 (Visual)** — 图形化拖拽编排
- **Python** — 代码脚本

### 浏览器后台保活

修复浏览器切换 Tab 或最小化后远程画面暂停的问题：

1. **frameDecoder.ts** — `scheduleRender()` 在 `document.hidden` 时用 `setTimeout(33ms)` 替代 `requestAnimationFrame`
2. **websocket.ts** — 新增 `REQUEST_KEY_FRAME` 消息类型和 `requestKeyFrame()` 方法
3. **DeviceStreamPlayer.vue** — 页面恢复可见时调用 `client.requestKeyFrame()` 请求关键帧
4. **DevicePreviewPlayer.vue** — 添加 `visibilitychange` 监听，恢复时发送 `request_key_frame`
5. **Agent stream_client.py** — 处理 `request_key_frame` 消息，发送缓存的关键帧

## 应用商店 APK 安装功能 (2026-04-29)

### 功能概述

应用商店支持从文件库选择 APK/ZIP/XAPK 文件安装到远程 Android 设备。支持单 APK 直接安装和分包 APK（ZIP/XAPK）自动解压后 `install-multiple` 安装。

### 数据流

```
Browser → POST /api/v1/apps/:id/install (async) → 返回 task_id
  ↓
Frontend 轮询 GET /api/v1/apps/install/tasks/:id
  ↓
API Gateway → NATS command.{agent_id}.app.install → Agent
  ↓
Agent → 从 MinIO 下载 → 解压（如 ZIP/XAPK）→ adb install / install-multiple → Android
```

### 关键实现

**1. Agent — `agent/control/app_manager.py`**

- `AppManager` 类：封装 APK 安装、卸载、已安装列表查询
- `install_from_url()`: 从 presigned URL 下载文件
  - `.apk`: 单文件直接 `adb install`
  - `.zip/.xapk`: 解压后按文件大小排序，最大 APK 为主包，使用 `adb install-multiple` 安装所有 APK
- `_extract_zip_apks()`: 解压 ZIP/XAPK 到临时目录，过滤 `.apk` 文件
- `_get_serial()`: 通过 DeviceManager 获取设备 ADB serial

**2. API Gateway — `api-gateway/internal/service/app_market_service.go`**

- `AsyncInstallApp()`: 异步安装，创建后台任务后立即返回 `task_id`
- `InstallAppByDeviceID()`: 同步安装（5 分钟超时），用于批量操作
- `ListInstalledAppsByDeviceID()`: 查询设备已安装应用包名列表
- `UninstallAppByDeviceID()`: 卸载指定包名应用

**3. 后台任务管理器 — `api-gateway/internal/service/app_install_task.go`**

```go
type BackgroundTask struct {
    ID          string               // task_{nano}_{rand}
    Type        BackgroundTaskType   // install / push
    UserID      string
    AppID       string
    FileID      string
    DeviceID    string
    Status      BackgroundTaskStatus // pending / running / completed / failed / cancelled
    Progress    int                  // 0-100
    Message     string
    Result      any
    Error       string
    CreatedAt   time.Time
    StartedAt   *time.Time
    CompletedAt *time.Time
}
```

- `CreateTask`: 创建任务（状态 pending）
- `UpdateTaskStatus`: 更新状态和消息
- `UpdateTaskProgress`: 更新进度（0-100）
- `SetTaskResult/SetTaskError`: 设置结果或错误，自动标记 completed/failed
- `GetUserTasks`: 按创建时间倒序获取用户任务列表
- `CleanupOldTasks`: 清理 24 小时前完成的任务

**4. 前端 — `frontend/src/views/app-market/index.vue`**

- 应用列表：从文件库过滤 `.apk/.zip/.xapk` 文件
- 安装对话框：选择目标设备（按 `device_id` 字符串）
- 异步安装：调用 `installApp()` 获取 `task_id`，然后 `pollTaskStatus()` 轮询（2 秒间隔，最长 10 分钟）
- 任务状态展示：进度条 + 状态文字（等待执行 → 下载中 → 安装中 → 完成/失败）

**5. 文件推送异步化 — `frontend/src/views/files/index.vue`**

- 推送文件到手机同样使用异步模式：调用 `pushToDevice()` 获取 `task_id`，轮询任务状态

### API 路由

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/api/v1/apps/:id/install` | 异步安装应用（返回 task_id） |
| GET | `/api/v1/apps/install/tasks/:id` | 查询安装任务状态 |
| GET | `/api/v1/apps/install/tasks` | 列出当前用户的安装任务 |
| GET | `/api/v1/apps/installed` | 查询设备已安装应用 |
| DELETE | `/api/v1/apps/installed/:id` | 卸载应用 |
| POST | `/api/v1/apps/batch/install` | 批量安装应用 |
| POST | `/api/v1/files/:id/push` | 异步推送文件到手机（返回 task_id） |
| GET | `/api/v1/files/push/tasks/:id` | 查询推送任务状态 |
| GET | `/api/v1/files/push/tasks` | 列出当前用户的推送任务 |

### 已修复的问题

1. **device_id 格式不匹配** — 前端发送 `device_id` 字符串（如 `device-001`），后端原使用 `primitive.ObjectIDFromHex` 解析导致 1004 错误。修复：使用 `FindByDeviceIDAndUserID` 按字符串字段查询
2. **ZIP 内 APK 排序** — 分包应用解压后没有 `base.apk` 而是 `com.xxx.apk`。修复：按文件大小排序，最大的作为主 APK
3. **ADB install 路径** — `adb install` 需要宿主机本地路径，不是设备远程路径。修复：使用 Agent 本地临时文件路径
4. **HTTP 超时** — 395MB APK 安装需要 50+ 秒，30 秒超时导致失败。修复：同步安装 5 分钟超时，异步安装无超时限制
5. **前端 undefined 错误** — 异步模式返回 `{task_id, status, message}`，前端仍按旧格式访问 `resp.data.length`。修复：更新前端处理异步响应

### 测试覆盖

**Go 测试：**
- `api-gateway/internal/service/app_install_task_test.go` — 11 个测试用例覆盖 BackgroundTaskManager 的 CRUD、状态流转、并发安全、任务清理
- `api-gateway/internal/handler/app_market_handler_test.go` — 12 个测试用例覆盖应用市场 Handler 的获取分类、列表、安装、任务查询、批量安装、上传验证、搜索
- `api-gateway/internal/handler/stream_session_handler_test.go` — 流会话 Handler 测试（修复了 `NewStreamSessionHandler` 3 参数构造函数适配）

**Agent 测试：**
- `agent/tests/unit/test_app_manager.py` — AppManager 的 APK 安装、ZIP 解压、卸载、列表查询测试

### 日志覆盖

**Agent (`agent/control/app_manager.py`)：**
- `[APP_INSTALL]` 前缀日志覆盖：参数接收、下载开始/完成、解压结果、push 到设备、install/install-multiple 执行、成功/失败结果

**API Gateway (`api-gateway/internal/service/app_market_service.go`)：**
- `[AppMarketService]` 前缀日志覆盖：参数接收、设备查询、文件查询、NATS 命令发送、Agent 响应、成功/失败

**API Gateway (`api-gateway/internal/service/file_library_service.go`)：**
- `[FileLibraryService]` 前缀日志覆盖：Upload 参数、存储上传、数据库保存、PushToDevice 参数、权限检查、presigned URL 生成、Agent 调用

## Environment Configuration

Copy `.env.example` to `.env` and configure:
- MongoDB connection
- NATS URL (with auth)
- MinIO credentials
- Redis URL
- JWT secret

## Default Users (for testing)

登录使用 email 字段。

| Email | Password | Username | Role |
|-------|----------|----------|------|
| admin@cloudphone.local | Admin@123 | admin | super_admin |
| operator@cloudphone.local | Operator@123 | operator | admin |
| reseller@cloudphone.local | Reseller@123 | reseller | reseller |
| enterprise@cloudphone.local | Enterprise@123 | enterprise | enterprise |

## iOS Virtualization (Experimental)

### Overview

CloudPhone supports iOS virtualization on Apple Silicon Macs, allowing users to control virtual iOS devices through the same web interface.

### Architecture

```
┌────────────────────────────────────────────────────────────┐
│                    Apple Silicon Mac                       │
│                                                            │
│  ios-vm-manager (Swift)          agent/ios (Python)       │
│  ├── HTTP API :8090              ├── NATS Handler          │
│  ├── VM Manager                  ├── Device Manager        │
│  ├── Screen Capture              ├── Stream Manager        │
│  └── Input Handler               └── VM Client             │
│         ▲                                │                 │
│         │ HTTP                           │                 │
│         └────────────────────────────────┘                 │
│                                                            │
│  iOS Virtual Machines (VZVirtualMachine)                   │
└────────────────────────────────────────────────────────────┘
                           │
                           │ NATS
                           ▼
              ┌─────────────────────────┐
              │   CloudPhone Cluster    │
              │   API Gateway + NATS    │
              └─────────────────────────┘
```

### Requirements

- **Hardware**: Apple Silicon Mac (M1/M2/M3)
- **OS**: macOS 14.0+ (Sonoma)
- **Tools**: Xcode 15.0+, Python 3.11+
- **iOS Firmware**: IPSW file (download from ipsw.me)

### Build & Run

```bash
# Build Swift VM Manager
cd ios-vm-manager
swift build -c release

# Run VM Manager
.build/release/ios-vm-manager \
  --port 8090 \
  --ipsw /path/to/iOS.ipsw

# Run iOS Agent (in another terminal)
python -m agent.ios.agent_main \
  --agent-id ios-agent-001 \
  --nats-url nats://admin:password@111.231.192.204:4222 \
  --vm-manager-url http://localhost:8090
```

### Supported Commands

| Command | NATS Subject | Description |
|---------|--------------|-------------|
| Create Device | `command.{agent_id}.device.create` | Create iOS VM |
| Start Device | `command.{agent_id}.device.start` | Start iOS VM |
| Stop Device | `command.{agent_id}.device.stop` | Stop iOS VM |
| Delete Device | `command.{agent_id}.device.delete` | Delete iOS VM |
| Tap | `command.{agent_id}.input.tap` | Touch input |
| Swipe | `command.{agent_id}.input.swipe` | Swipe gesture |
| Key | `command.{agent_id}.input.key` | Key event |
| Text | `command.{agent_id}.input.text` | Text input |
| Screenshot | `command.{agent_id}.device.screenshot` | Capture screen |
| Start Stream | `command.{agent_id}.stream.start` | Start screen stream |
| Stop Stream | `command.{agent_id}.stream.stop` | Stop screen stream |

### Important Notes

1. **Hardware Requirement**: iOS virtualization only works on Apple Silicon Macs
2. **Legal Consideration**: iOS virtualization may involve Apple licensing issues
3. **Private APIs**: Some features use Virtualization.framework private APIs
4. **Experimental Status**: iOS Agent is experimental and not production-ready

### Documentation

See `ios-vm-manager/README.md` for detailed documentation.
