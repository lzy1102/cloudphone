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
| Agent | `agent/main.py` | 无 (NATS-only) | ✅ 使用中 |
| Frontend | `frontend/src/main.ts` | 80 (Nginx) | ✅ 使用中 |

> **注意**: auth-service, device-service, session-service 代码存在但未被调用，API Gateway 内置了相关逻辑。

### Key Directories

```
agent/                 # Python Agent (NATS-only edge node)
├── automation/        # Airtest automation scripts
├── container/         # Android container management
├── control/           # Input control (scrcpy + ADB)
├── core/              # Core services (config, NATS client, device manager)
└── stream/            # Video streaming (scrcpy, WebSocket)

api-gateway/           # Go API Gateway
├── cmd/server/        # API Gateway entry
├── cmd/stream/        # Stream Server entry
├── internal/          # Handlers, services, repositories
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
agent.register / agent.unregister / agent.heartbeat
command.{agent_id}.device.create/start/stop/delete/restart
command.{agent_id}.input.tap/swipe/key/text
command.{agent_id}.stream.start/stop/config
command.{agent_id}.backup.create/restore
device.{device_id}.status/metrics/screenshot
event.device.* / event.agent.* / event.stream.* / event.billing.*
```

## Technology Stack

| Component | Technology |
|-----------|------------|
| Frontend | Vue 3 + TypeScript + Vite + WebCodecs |
| Backend | Go 1.24 + Gin |
| Agent | Python 3.11 + asyncio + docker-py + Airtest |
| Database | MongoDB 7.0 |
| Cache/Lock | Redis 7 |
| Message Queue | NATS JetStream |
| Object Storage | MinIO (S3-compatible) |
| Android Container | Docker + redroid (Android 10-14) |
| Video Streaming | scrcpy-server + WebSocket |

## Development Patterns

### Go Services
- Static linking for Alpine: `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s -extldflags '-static'"`
- Dependency management: `go mod tidy` in each service directory
- Testing: `go test ./...`

### Python Agent
- Dependencies in `pyproject.toml` with hatchling backend
- Formatting: `black` (line length 100), linting: `ruff`
- Type checking: `mypy` with strict mode
- Testing: `pytest` with asyncio support

### Frontend
- Build: Vite with fast HMR
- Auto-imports: unplugin-auto-import for Vue APIs
- Component auto-registration: unplugin-vue-components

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
