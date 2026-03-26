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
DEPLOY_HOST=root@192.168.3.62 make deploy

# Selective deployment
make deploy-infra       # Infrastructure only (MongoDB, NATS, MinIO, Redis)
make deploy-api         # API Gateway + Frontend
make deploy-services    # Microservices only
make deploy-agent       # Agent node (requires AGENT_ID)

# Local development infrastructure
make dev               # Start local infra (docker-compose.infra.yml)
make dev-down          # Stop local infra
```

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
│   Browser   │                                           │      中央服务集群            │
│  (Vue 3)    │                                           │  ┌───────┐    ┌──────────┐  │
└──────┬──────┘                                           │  │ NATS  │    │API Gateway│  │
       │                                                  │  │:4222 │    │  :8080   │  │
       │ WebSocket (session_key JWT)                      │  └───┬──┘    └────┬─────┘  │
       ▼                                                  │      │            │        │
┌──────────────────┐                                      │      │ 命令/事件   │        │
│  Stream Server   │◄─────────────────────────────────────┤      ▼            ▼        │
│    :8081         │         NATS (注册/心跳)             │  ┌─────────────────────┐   │
│ (无状态中转)     │                                      │  │   Agent Node        │   │
│                  │                                      │  │   (分布式部署)       │   │
└────────┬─────────┘                                      │  │   - NATS: 命令订阅   │   │
         │                                                │  │   - 无 HTTP 服务     │   │
         │ WebSocket (session_key JWT)                    │  │   - WebSocket 出站   │   │
         ▼                                                │  └─────────────────────┘   │
┌──────────────────┐                                      └─────────────────────────────┘
│  Agent Node      │
│  (Python)        │◄────── NATS 命令: command.{agent_id}.>
│  - scrcpy 采集   │◄────── 存储 URL: storage.upload.request
│  - WebSocket 出站│
└────────┬─────────┘
         │ Docker API
         ▼
┌──────────────────┐
│  redroid 容器    │
│  (Android)       │
└──────────────────┘
```

### Data Flow Summary

| 流向 | 路径 | 协议 |
|------|------|------|
| 控制命令 | User → API Gateway → NATS → Agent | REST + NATS |
| 视频流 | Android → scrcpy → Agent → WebSocket → Stream Server → WebSocket → User | WebSocket |
| 输入控制 | User → WebSocket → Stream Server → WebSocket → Agent → scrcpy | WebSocket |
| Agent 注册 | Agent → NATS → Event Processor → MongoDB | NATS JetStream |
| 存储操作 | Agent → NATS request → API Gateway → presigned URL → Agent → MinIO | NATS + HTTP |

### Key Architectural Principles

1. **Agent NATS-Only (Control Plane)**: Agents use NATS for ALL control plane operations (commands, events, storage URLs). No direct access to MongoDB, Redis, or MinIO. Storage uses presigned URLs obtained via NATS request-response.

2. **Agent WebSocket Outbound (Stream Plane)**: For video streaming, Agent initiates outbound WebSocket connection to Stream Server. Stream Server relays frames to User WebSocket. This allows Agent to be behind NAT/firewall.

3. **Stream Server Stateless**: Uses JWT session_key for authentication. No shared state required. Can horizontally scale without coordination. Acts as pure relay between User and Agent.

4. **Redis Distributed Device Lock**: Cross-server device occupation check using `device:lock:{deviceID}` key with Lua script for safe release.

5. **Event-Driven**: All state changes published as NATS events. Event Processor handles all event processing.

### Distributed Agent Deployment

Agents can be deployed on any machine with Docker and NATS connectivity. Only 3 environment variables required:

```bash
docker run -d --name cloudphone-agent --privileged \
  -e AGENT_ID=agent-beijing-01 \
  -e AGENT_HOST=192.168.1.100 \
  -e NATS_URL='nats://user:pass@192.168.3.62:4222' \
  -v /var/run/docker.sock:/var/run/docker.sock \
  cloudphone-agent:latest
```

**Verification:**
```bash
docker logs cloudphone-agent | grep "NATS connected"
docker logs cloudphone-agent | grep "Agent registered"
```

See `deploy/docs/distributed-deployment.md` for full details.

### Service Entry Points

| Service | Entry Point | Port | Status |
|---------|-------------|------|--------|
| API Gateway | `api-gateway/cmd/server/main.go` | 8080 | ✅ 使用中 |
| Stream Server | `api-gateway/cmd/stream/main.go` | 8081 | ✅ 使用中 |
| Event Processor | `event-processor/main.go` | 8083 | ✅ NATS订阅 |
| Scheduler | `scheduler/main.go` | 8084 | ✅ NATS订阅 |
| Android Agent | `agent/main.py` | 无 (NATS-only) | ✅ 使用中 |
| iOS Agent | `agent/ios/agent_main.py` | 无 (NATS-only) | 🆕 实验性 |
| iOS VM Manager | `ios-vm-manager/Sources/iOSVMManager/main.swift` | 8090 | 🆕 实验性 |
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
├── configs/           # Service configs
└── nginx/             # Reverse proxy config
```

### NATS Message Subjects

```
# Android Agent
agent.register / agent.unregister / agent.heartbeat
command.{agent_id}.device.create/start/stop/delete/restart
command.{agent_id}.input.tap/swipe/key/text
command.{agent_id}.stream.start/stop/config
command.{agent_id}.backup.create/restore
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
| Database | MongoDB 7.0 |
| Cache/Lock | Redis 7 |
| Message Queue | NATS JetStream |
| Object Storage | MinIO (S3-compatible) |
| Android Container | Docker + redroid (Android 10-14) |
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

## Architecture Refactoring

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

## Environment Configuration

Copy `.env.example` to `.env` and configure:
- MongoDB connection
- NATS URL (with auth)
- MinIO credentials
- Redis URL
- JWT secret

## Default Users (for testing)

| Username | Password | Role |
|----------|----------|------|
| admin | Admin@123 | super_admin |
| operator | Operator@123 | admin |
| user | User@123 | user |
| trial | Trial@123 | trial |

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
  --nats-url nats://admin:password@192.168.3.62:4222 \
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
