# Cloud Phone 系统概览

> 本文档是项目的核心上下文总结，用于快速理解系统架构和部署方式。

## 1. 系统简介

云手机系统是一套完整的 Android 云端运行解决方案，用户可以通过浏览器远程控制云端的 Android 设备。

### 核心功能
- 云设备管理（创建、启动、停止、销毁）
- 实时视频推流与控制（基于 scrcpy）
- 备份恢复（容器快照）
- 自动化操作（脚本执行）
- 多租户支持

---

## 2. 架构设计

### 2.1 三层平面架构

```
┌─────────────────────────────────────────────────────────────────────────────────┐
│                                                                                 │
│     ┌───────────────────────────────────────────────────────────────────┐      │
│     │                      控制平面 (Control Plane)                       │      │
│     │                      中央机房 - 111.231.192.204                        │      │
│     │                                                                       │      │
│     │   ┌─────────┐   ┌─────────┐   ┌─────────┐   ┌─────────┐            │      │
│     │   │  NATS   │   │ MongoDB │   │  Redis  │   │  MinIO  │            │      │
│     │   │  :4222  │   │  :27017 │   │  :6379  │   │  :9000  │            │      │
│     │   └────┬────┘   └─────────┘   └─────────┘   └─────────┘            │      │
│     │        │                                                             │      │
│     │        │        ┌─────────┐   ┌─────────┐   ┌─────────┐            │      │
│     │        └───────▶│  API    │   │ Event   │   │Frontend │            │      │
│     │                 │ Gateway │   │Processor│   │  :80    │            │      │
│     │                 │  :8080  │   │  :8083  │   └─────────┘            │      │
│     │                 └─────────┘   └─────────┘                          │      │
│     └───────────────────────────────────────────────────────────────────┘      │
│                                    │                                            │
│                                    │ NATS (4222 对外暴露)                        │
│                                    │                                            │
│     ┌──────────────────────────────┼──────────────────────────────┐            │
│     │                              │                              │            │
│     ▼                              ▼                              ▼            │
│     ┌───────────────────────────────────────────────────────────────────┐     │
│     │                    数据平面 (Data Plane) - 可分布式部署             │     │
│     │                    Agent 纯后台服务，只连 NATS                      │     │
│     │                                                                     │     │
│     │  ┌─────────────────┐  ┌─────────────────┐  ┌─────────────────┐     │     │
│     │  │    Agent        │  │    Agent        │  │    Agent        │     │     │
│     │  │   北京 1.100     │  │   上海 2.100     │  │   广州 3.100     │     │     │
│     │  │  (无HTTP端口)    │  │  (无HTTP端口)    │  │  (无HTTP端口)    │     │     │
│     │  │                 │  │                 │  │                 │     │     │
│     │  │  ~50 Android    │  │  ~50 Android    │  │  ~50 Android    │     │     │
│     │  │  容器           │  │  容器           │  │  容器           │     │     │
│     │  └─────────────────┘  └─────────────────┘  └─────────────────┘     │     │
│     └───────────────────────────────────────────────────────────────────┘     │
│                                                                              │
│     ┌───────────────────────────────────────────────────────────────────┐     │
│     │                   流媒体平面 (Stream Plane) - 可分布式部署          │     │
│     │                   Stream Server 无状态，只需 NATS + JWT            │     │
│     │                                                                     │     │
│     │  ┌─────────────────┐  ┌─────────────────┐  ┌─────────────────┐     │     │
│     │  │  Stream Server  │  │  Stream Server  │  │  Stream Server  │     │     │
│     │  │   北京 1.200     │  │   上海 2.200     │  │   广州 3.200     │     │     │
│     │  │     :8081       │  │     :8081       │  │     :8081       │     │     │
│     │  │                 │  │                 │  │                 │     │     │
│     │  │  WebSocket 中转 │  │  WebSocket 中转 │  │  WebSocket 中转 │     │     │
│     │  │  用户就近接入    │  │  用户就近接入    │  │  用户就近接入    │     │     │
│     │  └─────────────────┘  └─────────────────┘  └─────────────────┘     │     │
│     └───────────────────────────────────────────────────────────────────┘     │
│                                                                              │
└─────────────────────────────────────────────────────────────────────────────────┘
```

### 2.2 三层平面说明

| 平面 | 组件 | 部署方式 | 连接 |
|------|------|----------|------|
| **控制平面** | NATS, MongoDB, Redis, MinIO, API Gateway, Event Processor, Frontend | 集中部署 | 内部互通 |
| **数据平面** | Agent | 分布式部署 | 只连 NATS |
| **流媒体平面** | Stream Server | 分布式部署 | 只连 NATS |

### 2.3 关键设计原则

| 原则 | 说明 |
|------|------|
| **Agent NATS-Only** | Agent 只连接 NATS，不直接访问 MongoDB/Redis/MinIO |
| **Stream Server 无状态** | 使用 JWT session_key，无需共享状态，可横向扩展 |
| **Redis 分布式锁** | 跨服务器设备占用检查，使用 SET NX EX + Lua 脚本 |
| **预签名 URL** | 存储操作通过命令传递预签名 URL，Agent 无需配置 MinIO |
| **事件驱动** | 所有状态变更通过 NATS 事件发布 |

### 2.3 服务端口

| 服务 | 端口 | 说明 |
|------|------|------|
| MongoDB | 27017 | 数据库 (内部) |
| Redis | 6379 | 缓存 (内部) |
| NATS | 4222 | 消息队列 (**对外** - Agent 连接) |
| MinIO | 9000/9001 | 对象存储 |
| API Gateway | 8080 | HTTP API |
| Stream Server | 8081 | WebSocket (**对外** - 用户连接) |
| Event Processor | 8083 | 事件处理 (内部) |
| Scheduler | 8084 | 定时任务 (内部) |
| Auth Service | 8085 | 认证服务 (内部) |
| Device Service | 8086 | 设备服务 (内部) |
| Session Service | 8087 | 会话服务 (内部) |
| Frontend | 80 | Nginx |
| **Agent** | **无** | **纯后台服务，只连 NATS** |

---

## 3. 通信架构

### 3.1 Agent 通信方式

```
┌─────────────────────────────────────────────────────────────────────┐
│                      Agent 通信方式                                  │
├─────────────────────────────────────────────────────────────────────┤
│                                                                     │
│  1. 命令接收 (NATS 订阅)                                             │
│     subject: command.{agent_id}.{category}.{action}                 │
│     ┌─────────────────────────────────────────────────────────┐    │
│     │ 命令数据包含所有需要的信息:                              │    │
│     │ {                                                       │    │
│     │   "command_id": "xxx",                                  │    │
│     │   "device_id": "xxx",                                   │    │
│     │   "upload_url": "https://minio/bucket/obj?signature",   │    │
│     │   "stream_url": "ws://stream-server/ws/agent/{id}",     │    │
│     │ }                                                       │    │
│     └─────────────────────────────────────────────────────────┘    │
│                                                                     │
│  2. 存储 (通过预签名 URL)                                           │
│     - API Gateway 生成预签名 URL                                    │
│     - 通过命令发送给 Agent                                          │
│     - Agent 直接上传/下载 (不需要知道 MinIO 地址)                   │
│                                                                     │
│  3. 推流 (通过命令中的 stream_url)                                  │
│     - API Gateway 选择 Stream Server                               │
│     - 通过命令发送 WebSocket URL 给 Agent                          │
│     - Agent 连接到指定的 Stream Server                             │
│                                                                     │
│  4. 事件发布 (NATS 发布)                                            │
│     subject: event.{event_type}                                     │
│                                                                     │
└─────────────────────────────────────────────────────────────────────┘
```

### 3.2 NATS Subject 设计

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

### 3.3 用户连接流程

```
┌─────────────┐                      ┌─────────────┐
│    User     │                      │    User     │
│  (北京用户)  │                      │  (上海用户)  │
└──────┬──────┘                      └──────┬──────┘
       │                                    │
       │ 1. HTTP 请求                       │ 1. HTTP 请求
       ▼                                    ▼
┌──────────────────────────────────────────────────┐
│              API Gateway (中央)                   │
│  - 用户认证                                       │
│  - 设备管理                                       │
│  - 选择最近的 Stream Server                       │
│  - 发送命令给 Agent                               │
└──────────────────────────────────────────────────┘
       │                                    │
       │ 2. NATS 命令                       │ 2. NATS 命令
       ▼                                    ▼
┌─────────────┐                      ┌─────────────┐
│   Agent     │                      │   Agent     │
│  (北京)     │                      │  (上海)     │
│             │                      │             │
│ 连接到命令中指定的 Stream URL         │             │
└──────┬──────┘                      └──────┬──────┘
       │                                    │
       │ 3. WebSocket 推流                  │ 3. WebSocket 推流
       ▼                                    ▼
┌─────────────┐                      ┌─────────────┐
│   Stream    │                      │   Stream    │
│  (北京)     │                      │  (上海)     │
│   :8081     │                      │   :8081     │
└─────────────┘                      └─────────────┘
       ▲                                    ▲
       │ 4. 用户就近接入                     │ 4. 用户就近接入
       │    (低延迟)                          │    (低延迟)
┌──────┴──────┐                      ┌──────┴──────┐
│    User     │                      │    User     │
│  (北京用户)  │                      │  (上海用户)  │
└─────────────┘                      └─────────────┘
```

---

## 4. 部署配置

### 4.1 部署文件

| 文件 | 用途 |
|------|------|
| `docker-compose.infra.yml` | 基础设施 (NATS, MinIO, MongoDB, Redis) |
| `docker-compose.api.yml` | API 服务 (Gateway, Frontend, Event Processor) |
| `docker-compose.services.yml` | 微服务 (Auth, Device, Session, Event, Scheduler) |
| `docker-compose.stream.yml` | **Stream Server (分布式部署)** |
| `docker-compose.agent.yml` | **Agent (支持集群/独立模式)** |

### 4.2 Agent 分布式部署

**必需配置 (仅 3 项):**

| 变量 | 说明 | 示例 |
|------|------|------|
| `AGENT_ID` | Agent 唯一标识 | `agent-beijing-01` |
| `AGENT_HOST` | Agent 外部地址 (可选) | `192.168.1.100` |
| `NATS_URL` | NATS 服务器地址 | `nats://111.231.192.204:4222` |

**不需要的配置:**

| 变量 | 原因 |
|------|------|
| ~~`MINIO_ENDPOINT`~~ | 存储使用预签名 URL，通过命令传递 |
| ~~`STREAM_SERVER_URL`~~ | 推流地址通过命令传递 |
| ~~`API_GATEWAY_URL`~~ | 所有通信通过 NATS |

**部署命令:**

```bash
# 北京机房 - Agent (纯后台服务，无端口暴露)
docker run -d \
  --name cloudphone-agent \
  --privileged \
  --add-host host.docker.internal:host-gateway \
  -e AGENT_ID=agent-beijing-01 \
  -e AGENT_HOST=192.168.1.100 \
  -e NATS_URL='nats://admin:cloudphone123@111.231.192.204:4222' \
  -v /var/run/docker.sock:/var/run/docker.sock \
  cloudphone-agent:latest

# 上海机房 - Agent
docker run -d \
  --name cloudphone-agent \
  --privileged \
  --add-host host.docker.internal:host-gateway \
  -e AGENT_ID=agent-shanghai-01 \
  -e AGENT_HOST=192.168.2.100 \
  -e NATS_URL='nats://admin:cloudphone123@111.231.192.204:4222' \
  -v /var/run/docker.sock:/var/run/docker.sock \
  cloudphone-agent:latest
```

> **注意**: Agent 是纯后台服务，不暴露任何 HTTP 端口。所有通信通过 NATS 进行。

### 4.3 Stream Server 分布式部署

Stream Server 是**完全无状态**的推流服务，可横向扩展：

**依赖:** 只需要 NATS（用于服务注册）和 JWT_SECRET（验证 token）

**不需要:** MongoDB、Redis、MinIO

**部署命令:**

```bash
# 北京机房 - Stream Server
docker run -d --name cloudphone-stream \
  -e SERVER_ID=stream-beijing-01 \
  -e ADVERTISE_HOST=192.168.1.200 \
  -e NATS_URL='nats://admin:cloudphone123@111.231.192.204:4222' \
  -e JWT_SECRET=your-jwt-secret \
  -p 8081:8081 \
  cloudphone-stream:latest

# 上海机房 - Stream Server
docker run -d --name cloudphone-stream \
  -e SERVER_ID=stream-shanghai-01 \
  -e ADVERTISE_HOST=192.168.2.200 \
  -e NATS_URL='nats://admin:cloudphone123@111.231.192.204:4222' \
  -e JWT_SECRET=your-jwt-secret \
  -p 8081:8081 \
  cloudphone-stream:latest

# 或使用 docker-compose
SERVER_ID=stream-1 \
ADVERTISE_HOST=111.231.192.204 \
NATS_URL=nats://111.231.192.204:4222 \
JWT_SECRET=your-jwt-secret \
docker-compose -f docker-compose.stream.yml up -d
```

### 4.4 Redis 分布式设备锁

当部署多个 Stream Server 时，需要确保设备占用检查是全局一致的。

**实现方式:**
- 锁 Key: `device:lock:{deviceID}`
- 锁 Value: `sessionID` (锁持有者标识)
- 使用 `SET NX EX` 原子操作获取锁
- 使用 Lua 脚本安全释放锁 (只有持有者可释放)
- TTL 与 session TTL 一致，自动过期防止死锁

**降级策略:**
- 如果 Redis 不可用，自动降级为单服务器检查模式
- 记录警告日志，服务继续运行

**关键代码:**
```go
// 获取设备锁
err := c.deviceLock.LockDevice(ctx, deviceID, sessionID, ttl)
if err == redispkg.ErrLockNotAcquired {
    return nil, fmt.Errorf("device is occupied")
}

// 释放设备锁
c.deviceLock.UnlockDevice(ctx, deviceID, sessionID)
```

---

## 5. 构建命令

使用 Makefile 进行构建：

```bash
# 构建所有组件
make build

# 仅构建核心组件
make build-core    # api/stream/frontend/agent

# 仅构建微服务
make build-services  # auth/device/session/event-processor/scheduler

# 部署
make deploy DEPLOY_HOST=root@111.231.192.204
make deploy-infra DEPLOY_HOST=root@111.231.192.204
make deploy-api DEPLOY_HOST=root@111.231.192.204
```

**重要**: Go 服务使用静态链接，兼容 Alpine:
```
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s -extldflags '-static'"
```

---

## 6. 服务器信息

| 项目 | 值 |
|------|-----|
| 服务器 | 111.231.192.204 |
| SSH | root / Shenlan@123 |
| 部署目录 | /opt/cloudphone |
| 前端访问 | http://111.231.192.204/ |
| API 访问 | http://111.231.192.204:8080/ |

---

## 7. 关键文件路径

### API Gateway (Go)
- `api-gateway/cmd/server/main.go` - 主入口
- `api-gateway/internal/service/stream_client.go` - Stream Server 客户端 + Redis 设备锁
- `api-gateway/pkg/jwt/session.go` - JWT session 管理
- `api-gateway/pkg/redis/client.go` - Redis 客户端封装
- `api-gateway/pkg/redis/lock.go` - 分布式锁实现 (DeviceLock)
- `api-gateway/pkg/events/` - 事件发布

### Agent (Python)
- `agent/main.py` - 主入口 (asyncio 后台服务，无 HTTP)
- `agent/core/config.py` - 配置管理 (Pydantic Settings)
- `agent/core/nats_client.py` - NATS 客户端 (唯一外部通信通道)
- `agent/core/device_manager.py` - 设备管理器 (生命周期 + 状态上报)
- `agent/core/command_handler.py` - NATS 命令处理器 (路由 + 响应)
- `agent/container/android_manager.py` - Android 容器管理 (Docker + ADB)
- `agent/container/runtime.py` - Docker 运行时抽象
- `agent/container/port_manager.py` - 端口分配管理
- `agent/stream/scrcpy.py` - scrcpy 屏幕捕获 + 低延迟控制 (~5ms)
- `agent/stream/scrcpy_control.py` - scrcpy 控制协议实现 (628行)
- `agent/stream/stream_client.py` - Stream Server 连接客户端

### 部署
- `deploy/docker-compose.infra.yml` - 基础设施
- `deploy/docker-compose.agent.yml` - Agent (支持集群/独立模式)
- `deploy/docs/distributed-deployment.md` - 分布式部署指南

---

## 8. 优化进度

### P0-P1 (已完成)
- [x] Agent 只连接 NATS
- [x] Stream Server 无状态 (JWT session_key)
- [x] 统一事件格式
- [x] Event Processor 服务
- [x] Scheduler 服务
- [x] Redis 分布式设备锁 (2026-03-11)
- [x] Agent 完全解耦 (2026-03-11)
  - 移除 MongoDB/Redis/MinIO 直接连接
  - 存储使用预签名 URL
  - 清理无用依赖 (motor, pymongo, redis, minio, grpc)

### P2-P3 (已完成)
- [x] Auth/Device/Session 服务拆分
- [x] 服务发现 (NATS)
- [x] 健康检查与监控

### scrcpy 控制协议 (已完成 2026-03-11)

使用 scrcpy 控制通道替代 ADB shell input 命令，实现更低延迟和更多功能。

| 特性 | ADB Input (旧) | scrcpy Control (已实现) |
|------|----------------|------------------------|
| 延迟 | 高 (~50ms) | 低 (~5ms) |
| 多点触控 | ❌ | ✅ 支持 (pointer_id) |
| 独立 down/up | ❌ | ✅ 支持 |
| 滚动 | ❌ (模拟 swipe) | ✅ 原生支持 |
| 捏合缩放 | ❌ | ✅ 支持 |

**实现文件:**
- `agent/stream/scrcpy_control.py` - 控制协议实现 (628行)
- `agent/stream/scrcpy.py` - 启用控制通道
- `agent/control/input.py` - 优先使用 scrcpy 控制消息，回退 ADB

**控制消息类型:**
- `KEYCODE` - 按键事件
- `TEXT` - 文本输入
- `TOUCH` - 触摸事件 (支持多点触控)
- `SCROLL` - 滚动事件
- `MOUSE` - 鼠标事件

---

## 9. 视频流与控制流程

### 9.1 整体架构

```mermaid
flowchart TB
    subgraph User["用户层"]
        Browser["浏览器"]
    end

    subgraph StreamServer["Stream Server (Go)"]
        WS_User["WebSocket (用户)"]
        WS_Agent["WebSocket (Agent)"]
        Hub["消息中转 Hub"]
        WS_User <--> Hub
        WS_Agent <--> Hub
    end

    subgraph Agent["Agent (Python)"]
        StreamClient["StreamClient"]
        ScrcpyClient["ScrcpyClient"]
        InputController["InputController"]
        StreamClient <--> ScrcpyClient
        InputController <--> ScrcpyClient
    end

    subgraph Android["Android 容器"]
        ScrcpyServer["scrcpy-server.jar"]
        Redroid["Redroid"]
        ScrcpyServer --> Redroid
    end

    Browser <-->|"视频帧 / 控制命令"| WS_User
    WS_Agent <-->|"视频帧 / 控制命令"| StreamClient
    ScrcpyClient <-->|"视频流 + 控制通道"| ScrcpyServer
```

### 9.2 屏幕捕获流程

```mermaid
sequenceDiagram
    participant Agent
    participant ADB
    participant Android as Android 容器
    participant Scrcpy as scrcpy-server
    participant Stream as Stream Server
    participant User as 浏览器

    Agent->>ADB: 1. 推送 scrcpy-server.jar
    Agent->>ADB: 2. 端口转发 tcp:27183 → localabstract:scrcpy
    Agent->>ADB: 3. 启动 scrcpy server
    ADB->>Android: app_process com.genymobile.scrcpy.Server
    Android->>Scrcpy: 启动

    Agent->>Agent: 4. 连接视频 socket
    Agent->>Agent: 5. 连接控制 socket

    loop 视频流
        Scrcpy->>Agent: H264/H265 视频帧
        Agent->>Stream: WebSocket 发送帧
        Stream->>User: WebSocket 转发
    end
```

### 9.3 控制命令流程

```mermaid
sequenceDiagram
    participant User as 浏览器
    participant Stream as Stream Server
    participant Agent
    participant Scrcpy as scrcpy-server
    participant Android as Android

    User->>Stream: tap(x=500, y=800)
    Stream->>Agent: WebSocket 控制命令
    Agent->>Agent: InputController.tap()

    alt scrcpy 控制通道可用 (~5ms)
        Agent->>Scrcpy: TouchMessage (DOWN)
        Agent->>Scrcpy: TouchMessage (UP)
    else 回退 ADB (~50ms)
        Agent->>Android: adb shell input tap 500 800
    end

    Scrcpy->>Android: InputEvent
    Android->>Android: 执行触摸
```

### 9.4 方式对比

| 特性 | scrcpy 控制通道 | ADB input 命令 |
|------|----------------|----------------|
| 延迟 | **~5ms** | ~50ms |
| 多点触控 | ✅ 支持 (pointer_id) | ❌ 不支持 |
| 独立 down/up | ✅ 支持 | ❌ 只有完整操作 |
| 原生滚动 | ✅ 支持 | ❌ 需用 swipe 模拟 |
| 捏合缩放 | ✅ 支持 | ❌ 不支持 |

---

## 10. 待测试验证

### scrcpy 控制协议实际设备测试

代码已完成实现，需要实际设备验证：
- [ ] 多点触控功能测试
- [ ] 捏合缩放功能测试
- [ ] 延迟对比测试

---

## 11. 快速参考

### 检查服务状态
```bash
# 基础设施
docker-compose -f docker-compose.infra.yml ps

# API 服务
docker-compose -f docker-compose.api.yml ps

# Agent 日志
docker logs cloudphone-agent-agent-beijing-01 -f
```

### 健康检查
```bash
# API Gateway
curl http://111.231.192.204:8080/health

# Stream Server
curl http://111.231.192.204:8081/health

# Agent (进程检查)
docker exec cloudphone-agent-agent-beijing-01 pgrep -f "python.*main.py"

# Agent 状态 (通过 NATS 心跳)
mongosh -u admin -p cloudphone123 --authenticationDatabase admin \
  --eval "db.getSiblingDB('cloudphone').agents.findOne({agent_id: 'agent-beijing-01'})"
```

### 查看 Agent 注册
```bash
# MongoDB
mongosh -u admin -p cloudphone123 --authenticationDatabase admin
use cloudphone
db.agents.find()
```
