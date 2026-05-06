# 云手机系统架构设计文档

> 本文档从架构师视角描述云手机系统的整体设计、技术选型、服务拆分和通信机制。

---

## 目录

1. [系统架构概述](#1-系统架构概述)
2. [三层平面架构](#2-三层平面架构)
3. [技术选型](#3-技术选型)
4. [服务拆分与职责](#4-服务拆分与职责)
5. [通信机制](#5-通信机制)
6. [分布式部署架构](#6-分布式部署架构)
7. [关键设计决策](#7-关键设计决策)
8. [数据流设计](#8-数据流设计)
9. [安全设计](#9-安全设计)
10. [可扩展性设计](#10-可扩展性设计)

---

## 1. 系统架构概述

### 1.1 系统定位

云手机系统是一套完整的云端 Android 设备管理解决方案，核心特点：

- **云端运行**：Android 设备以容器形态运行在云端
- **实时控制**：用户通过浏览器实时操控云手机
- **分布式架构**：支持跨机房、跨地域的 Agent 部署
- **事件驱动**：基于 NATS 的异步消息通信
- **无状态设计**：关键服务无状态，支持水平扩展

### 1.2 整体架构图

```
┌─────────────────────────────────────────────────────────────────────────────────┐
│                              用户访问层                                         │
│  ┌─────────────────────────────────────────────────────────────────────────┐   │
│  │                     Nginx (80/443)                                      │   │
│  │              前端静态资源 + API 反向代理 + WebSocket 代理                │   │
│  └─────────────────────────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────────────────────────┘
                                          │
                    ┌─────────────────────┴─────────────────────┐
                    ▼                                           ▼
┌───────────────────────────────────────────┐   ┌───────────────────────────────────┐
│              控制平面                      │   │              流媒体平面             │
│          (Control Plane)                  │   │         (Stream Plane)            │
│                                           │   │                                   │
│  ┌─────────────────────────────────────┐ │   │  ┌─────────────────────────────┐ │
│  │         API Gateway (8080)          │ │   │  │      Stream Server (8081)    │ │
│  │  ┌───────────────────────────────┐  │ │   │  │  ┌─────────────────────────┐ │ │
│  │  │  Auth / User / Device         │  │ │   │  │  │   WebSocket Hub         │ │ │
│  │  │  Agent / Backup / Billing     │  │ │   │  │  │   JWT Session           │ │ │
│  │  └───────────────────────────────┘  │ │   │  │  │   Video Stream          │ │ │
│  └─────────────────────────────────────┘ │   │  │  └─────────────────────────┘ │ │
│                                         │ │   │  └─────────────────────────────┘ │
│  ┌─────────────────────────────────────┐ │   └───────────────────────────────────┘
│  │      Event Processor (8083)         │ │
│  │      Scheduler (8084)               │ │
│  └─────────────────────────────────────┘ │
└───────────────────────────────────────────┘
                    │
                    ▼ NATS (4222)
┌─────────────────────────────────────────────────────────────────────────────────┐
│                              消息层 (NATS JetStream)                            │
│  ┌──────────┐  ┌──────────┐  ┌──────────┐  ┌──────────┐  ┌──────────┐        │
│  │ Commands │  │ Events   │  │ Requests │  │ Streams  │  │  Queue   │        │
│  └──────────┘  └──────────┘  └──────────┘  └──────────┘  └──────────┘        │
└─────────────────────────────────────────────────────────────────────────────────┘
                    │
                    ▼
┌─────────────────────────────────────────────────────────────────────────────────┐
│                              数据层                                              │
│  ┌──────────┐  ┌──────────┐  ┌──────────┐  ┌──────────┐                      │
│  │ MongoDB  │  │  Redis   │  │   NATS   │  │  MinIO   │                      │
│  │  :27017  │  │  :6379   │  │  :4222   │  │  :9000   │                      │
│  └──────────┘  └──────────┘  └──────────┘  └──────────┘                      │
└─────────────────────────────────────────────────────────────────────────────────┘
                    │
                    ▼ NATS (唯一通信通道)
┌─────────────────────────────────────────────────────────────────────────────────┐
│                              数据平面                                            │
│                          (Data Plane - Agent)                                   │
│                                                                                  │
│  ┌─────────────────────┐  ┌─────────────────────┐  ┌─────────────────────┐    │
│  │   Agent (北京)      │  │   Agent (上海)      │  │   Agent (广州)      │    │
│  │   agent-bj-01      │  │   agent-sh-01      │  │   agent-gz-01      │    │
│  │                     │  │                     │  │                     │    │
│  │  ┌───────────────┐  │  │  ┌───────────────┐  │  │  ┌───────────────┐  │    │
│  │  │  Android 1-N  │  │  │  │  Android 1-N  │  │  │  │  Android 1-N  │  │    │
│  │  │  (Redroid)   │  │  │  │  (Redroid)   │  │  │  │  (Redroid)   │  │    │
│  │  └───────────────┘  │  │  └───────────────┘  │  │  └───────────────┘  │    │
│  │  ┌───────────────┐  │  │  ┌───────────────┐  │  │  ┌───────────────┐  │    │
│  │  │ scrcpy Server│  │  │  │ scrcpy Server│  │  │  │ scrcpy Server│  │    │
│  │  └───────────────┘  │  │  └───────────────┘  │  │  └───────────────┘  │    │
│  └─────────────────────┘  └─────────────────────┘  └─────────────────────┘    │
└─────────────────────────────────────────────────────────────────────────────────┘
```

### 1.3 架构分层

| 层级 | 组件 | 部署方式 | 可扩展性 |
|------|------|----------|----------|
| **访问层** | Nginx + 前端 | 负载均衡 | 水平扩展 |
| **控制平面** | API Gateway, Event Processor, Scheduler | 集中部署 | 水平扩展 |
| **流媒体平面** | Stream Server | 分布式部署 | 水平扩展（无状态） |
| **消息层** | NATS JetStream | 集群部署 | 水平扩展 |
| **数据层** | MongoDB, Redis, MinIO | 集群部署 | 垂直/水平扩展 |
| **数据平面** | Agent | 分布式部署 | 水平扩展 |

---

## 2. 三层平面架构

### 2.1 控制平面 (Control Plane)

**部署位置**：中央机房（111.231.192.204）

**核心组件**：

| 组件 | 端口 | 职责 |
|------|------|------|
| API Gateway | 8080 | 业务逻辑处理、API 服务 |
| Event Processor | 8083 | 事件处理、状态同步 |
| Scheduler | 8084 | 定时任务、计费、清理 |
| Frontend | 80 | Web UI |

**特点**：
- 集中部署，统一管理
- 通过 NATS 与 Agent 通信
- 支持 HTTP/WebSocket 访问

### 2.2 流媒体平面 (Stream Plane)

**部署位置**：可分布式部署（就近接入）

**核心组件**：

| 组件 | 端口 | 职责 |
|------|------|------|
| Stream Server | 8081 | WebSocket 视频流中转 |

**特点**：
- **完全无状态**：使用 JWT session_key 验证
- **就近接入**：用户连接最近的 Stream Server
- **水平扩展**：无需共享状态

### 2.3 数据平面 (Data Plane)

**部署位置**：可分布式部署（边缘机房）

**核心组件**：

| 组件 | 端口 | 职责 |
|------|------|------|
| Agent | 无（纯后台） | Android 容器管理 |

**特点**：
- **纯后台服务**：不暴露 HTTP 端口
- **NATS-Only**：只连接 NATS，不直连其他服务
- **边缘部署**：可部署在任意机房

---

## 3. 技术选型

### 3.1 前端技术栈

| 技术 | 版本 | 用途 |
|------|------|------|
| Vue | 3.4+ | 渐进式框架 |
| TypeScript | 5.0+ | 类型安全 |
| Vite | 5.0+ | 构建工具 |
| WebCodecs API | - | 硬件视频解码 |
| WebSocket | - | 实时通信 |

**选型理由**：
- Vue 3 组合式 API 提高代码复用
- TypeScript 减少运行时错误
- WebCodecs 利用硬件加速，降低 CPU 占用

### 3.2 后端技术栈

| 技术 | 版本 | 用途 |
|------|------|------|
| Go | 1.21+ | API Gateway, Stream Server, 微服务 |
| Gin | 1.9+ | HTTP 框架 |
| NATS | 2.10+ | 消息队列 |
| MongoDB Driver | 1.12+ | 数据库驱动 |
| Redis | 8.0+ | 缓存与分布式锁 |

**选型理由**：
- Go 高并发、低内存占用
- Gin 轻量高效
- NATS 轻量消息队列，支持 JetStream 持久化

### 3.3 Agent 技术栈

| 技术 | 版本 | 用途 |
|------|------|------|
| Python | 3.11+ | Agent 核心逻辑 |
| asyncio | - | 异步 I/O |
| Nats.py | - | NATS 客户端 |
| Docker SDK | - | 容器管理 |
| ADB | - | Android 调试桥 |
| scrcpy | - | 屏幕捕获与控制 |

**选型理由**：
- Python 生态丰富，易于集成自动化工具
- asyncio 高性能异步编程
- scrcpy 低延迟屏幕捕获

### 3.4 存储技术栈

| 技术 | 版本 | 用途 |
|------|------|------|
| MongoDB | 7.0+ | 主数据库（文档存储） |
| Redis | 7.0+ | 缓存、会话、分布式锁 |
| MinIO | Latest | 对象存储（备份、截图） |

**选型理由**：
- MongoDB 灵活的文档模型
- Redis 高性能缓存和分布式锁
- MinIO S3 兼容，支持私有化部署

### 3.5 Android 容器技术

| 技术 | 版本 | 用途 |
|------|------|------|
| Redroid | 10-14 | Android 容器镜像 |
| scrcpy-server | 2.4+ | 屏幕捕获与控制服务 |

**选型理由**：
- Redroid 官方 Docker 镜像，稳定可靠
- scrcpy 低延迟、高性能

---

## 4. 服务拆分与职责

### 4.1 API Gateway

**职责**：
- 用户认证与授权
- 设备管理 API
- Agent 调度
- 备份管理
- 计费管理

**端口**：8080

**依赖**：MongoDB, Redis, NATS, MinIO

### 4.2 Stream Server

**职责**：
- WebSocket 连接管理
- 视频流中转
- 控制命令转发
- JWT 会话验证

**端口**：8081

**依赖**：NATS（服务注册）, JWT_SECRET（令牌验证）

**无状态设计**：
- session_key 使用 JWT 格式
- JWT 包含：device_id, agent_id, user_id, session_id, permissions, exp
- 无需共享状态，可横向扩展

### 4.3 Event Processor

**职责**：
- 订阅 NATS 事件
- 更新数据库状态
- 处理设备状态变更
- 处理 Agent 事件

**端口**：8083

**依赖**：MongoDB, NATS

### 4.4 Scheduler

**职责**：
- 定时任务调度
- 用户计费
- 清理过期资源
- 生成统计报表

**端口**：8084

**依赖**：MongoDB, NATS

### 4.5 Agent

**职责**：
- Android 容器生命周期管理
- 屏幕捕获（scrcpy）
- 控制输入处理
- 备份恢复
- 状态上报

**端口**：无（纯后台服务）

**依赖**：NATS（唯一外部通信）

**关键特性**：
- 纯后台服务，不暴露 HTTP
- 只连接 NATS，不直连其他服务
- 存储使用预签名 URL

### 4.6 微服务

| 服务 | 端口 | 职责 |
|------|------|------|
| Auth Service | 8085 | 用户认证与授权 |
| Device Service | 8086 | 设备管理 |
| Session Service | 8087 | 会话管理 |

---

## 5. 通信机制

### 5.1 NATS 消息模式

系统采用 **发布-订阅** 和 **请求-响应** 两种模式：

#### 发布-订阅 (Pub/Sub)

用于事件广播：

```
# Agent 注册事件
agent.register

# Agent 心跳事件
agent.heartbeat

# 设备状态事件
event.device.created
event.device.started
event.device.stopped
event.device.deleted

# 流状态事件
event.stream.started
event.stream.stopped
event.stream.error
```

#### 请求-响应 (Request-Reply)

用于命令执行：

```
# 设备命令
command.{agent_id}.device.create
command.{agent_id}.device.start
command.{agent_id}.device.stop
command.{agent_id}.device.delete

# 输入命令
command.{agent_id}.input.tap
command.{agent_id}.input.swipe
command.{agent_id}.input.key
command.{agent_id}.input.text

# 流控制命令
command.{agent_id}.stream.start
command.{agent_id}.stream.stop
command.{agent_id}.stream.config
```

### 5.2 Agent 通信流程

```
┌─────────────┐                      ┌─────────────┐
│ API Gateway │                      │    Agent    │
└──────┬──────┘                      └──────┬──────┘
       │                                    │
       │ 1. 发布命令到 NATS                 │
       │    command.agent-001.device.start  │
       ▼                                    │
┌─────────────┐                            │
│    NATS     │◄───────────────────────────││
└─────────────┘                            │
       │                                    │
       │ 2. Agent 订阅并处理命令            │
       │                                    ▼
       │                            ┌─────────────┐
       │                            │  Android    │
       │                            │  Container  │
       │                            └─────────────┘
       │                                    │
       │ 3. 发布事件到 NATS                 │
       │    event.device.started            │
       ▼                                    │
┌─────────────┐                            │
│    NATS     │────────────────────────────►│
└─────────────┘                            │
       │                                    │
       │ 4. Event Processor 订阅并处理      │
       ▼                                    ▼
┌─────────────┐                      ┌─────────────┐
│    Event    │                      │    Agent    │
│  Processor  │                      └─────────────┘
└─────────────┘
```

### 5.3 视频流传输

视频流采用 **WebSocket 中转** 模式：

```
┌──────────┐         WebSocket         ┌──────────────┐         WebSocket         ┌──────────┐
│ Browser  │◄──────────────────────────►│ Stream Server│◄──────────────────────────►│  Agent   │
│ (用户)   │      视频 + 控制命令       │   (中转)     │      H.264 + 控制命令      │          │
└──────────┘                            └──────────────┘                          └────┬─────┘
                                                                                       │
                                                                                       ▼
                                                                              ┌──────────────┐
                                                                              │   Android    │
                                                                              │ (scrcpy srv) │
                                                                              └──────────────┘
```

**流程**：
1. 用户连接 Stream Server，携带 JWT token
2. Stream Server 验证 token，获取 device_id
3. Agent 连接到 Stream Server，携带 session_key
4. Stream Server 中转视频帧和控制命令

---

## 6. 分布式部署架构

### 6.1 部署模式

#### 单机房部署

适用于小规模部署：

```
┌─────────────────────────────────────────────────────────────┐
│                      单机房 (111.231.192.204)                  │
│  ┌───────────────────────────────────────────────────────┐  │
│  │  控制平面 + 流媒体平面 + 数据平面                       │  │
│  │                                                       │  │
│  │  API Gateway + Stream Server + Agent                  │  │
│  │  MongoDB + Redis + NATS + MinIO                       │  │
│  └───────────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────────────┘
```

#### 多机房部署

适用于大规模生产环境：

```
┌─────────────────────────────────────────────────────────────────────────────────┐
│                              中央机房 (111.231.192.204)                            │
│  ┌─────────────────────────────────────────────────────────────────────────┐   │
│  │                     控制平面 + 数据层                                      │   │
│  │  API Gateway + Event Processor + Scheduler                               │   │
│  │  MongoDB + Redis + NATS + MinIO                                           │   │
│  └─────────────────────────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────────────────────────┘
                              │ NATS (4222 对外)
         ┌────────────────────┼────────────────────┐
         ▼                    ▼                    ▼
┌──────────────────┐  ┌──────────────────┐  ┌──────────────────┐
│   北京机房        │  │   上海机房        │  │   广州机房        │
│                  │  │                  │  │                  │
│ ┌──────────────┐ │  │ ┌──────────────┐ │  │ ┌──────────────┐ │
│ │Stream Server │ │  │ │Stream Server │ │  │ │Stream Server │ │
│ │    :8081     │ │  │ │    :8081     │ │  │ │    :8081     │ │
│ └──────────────┘ │  │ └──────────────┘ │  │ └──────────────┘ │
│ ┌──────────────┐ │  │ ┌──────────────┐ │  │ ┌──────────────┐ │
│ │Agent 1-N     │ │  │ │Agent 1-N     │ │  │ │Agent 1-N     │ │
│ │(后台服务)     │ │  │ │(后台服务)     │ │  │ │(后台服务)     │ │
│ └──────────────┘ │  │ └──────────────┘ │  │ └──────────────┘ │
└──────────────────┘  └──────────────────┘  └──────────────────┘
```

### 6.2 Agent 分布式部署

Agent 采用 **纯 NATS 通信**，可部署在任意位置：

```bash
# 北京机房 Agent
docker run -d \
  --name cloudphone-agent \
  --privileged \
  --add-host host.docker.internal:host-gateway \
  -e AGENT_ID=agent-beijing-01 \
  -e AGENT_HOST=192.168.1.100 \
  -e NATS_URL='nats://admin:cloudphone123@111.231.192.204:4222' \
  -v /var/run/docker.sock:/var/run/docker.sock \
  cloudphone-agent:latest

# 上海机房 Agent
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

**特点**：
- 只需 3 个环境变量：`AGENT_ID`, `AGENT_HOST`, `NATS_URL`
- 无需配置 MongoDB、Redis、MinIO
- 自动注册到控制平面

### 6.3 Stream Server 分布式部署

Stream Server 是 **无状态** 的，可就近部署：

```bash
# 北京机房 Stream Server
docker run -d --name cloudphone-stream \
  -e SERVER_ID=stream-beijing-01 \
  -e ADVERTISE_HOST=192.168.1.200 \
  -e NATS_URL='nats://admin:cloudphone123@111.231.192.204:4222' \
  -e JWT_SECRET=your-jwt-secret \
  -p 8081:8081 \
  cloudphone-stream:latest
```

**特点**：
- 完全无状态，使用 JWT 验证
- 用户就近接入，降低延迟
- 水平扩展，无需共享状态

---

## 7. 关键设计决策

### 7.1 Agent NATS-Only 架构

**设计**：Agent 只连接 NATS，不直连其他服务。

**理由**：
- 简化 Agent 配置（只需 NATS_URL）
- 解耦 Agent 与基础设施
- 支持跨机房部署
- 便于 NATS 集群扩展

**实现**：
- 命令通过 NATS 发送
- 存储使用预签名 URL（由 API Gateway 生成）
- 状态通过 NATS 事件上报

### 7.2 Stream Server 无状态设计

**设计**：session_key 使用 JWT 格式，无需存储会话状态。

**JWT 结构**：
```json
{
  "device_id": "device-001",
  "agent_id": "agent-001",
  "user_id": "user-001",
  "session_id": "session-xxx",
  "permissions": ["control", "clipboard"],
  "exp": 1678900000
}
```

**理由**：
- 无需共享会话状态
- 水平扩展无限制
- 自动过期，无需清理

### 7.3 Redis 分布式设备锁

**设计**：使用 Redis 实现跨服务器的设备占用检查。

**实现**：
- 锁 Key: `device:lock:{deviceID}`
- 锁 Value: `sessionID`
- 使用 `SET NX EX` 原子操作
- Lua 脚本安全释放（只有持有者可释放）
- TTL 与 session TTL 一致

**降级策略**：
- Redis 不可用时，降级为单服务器检查
- 记录警告日志，服务继续运行

### 7.4 事件驱动架构

**设计**：所有状态变更通过 NATS 事件发布。

**事件格式**：
```json
{
  "event_id": "evt-xxx",
  "event_type": "device.started",
  "timestamp": 1678900000,
  "correlation_id": "corr-xxx",
  "data": {
    "device_id": "device-001",
    "agent_id": "agent-001",
    "user_id": "user-001"
  }
}
```

**理由**：
- 解耦服务依赖
- 异步处理，提高性能
- 便于审计和调试
- 支持事件溯源

### 7.5 预签名 URL 存储设计

**设计**：Agent 通过预签名 URL 访问 MinIO，无需配置。

**流程**：
1. API Gateway 生成预签名 URL
2. 通过命令发送给 Agent
3. Agent 直接上传/下载
4. MinIO 验证签名

**理由**：
- Agent 无需配置 MinIO
- 支持临时授权（URL 过期）
- 安全性高（不暴露密钥）

---

## 8. 数据流设计

### 8.1 用户登录流程

```
┌──────────┐     POST /api/v1/auth/login      ┌──────────────┐
│ Browser  │─────────────────────────────────►│ API Gateway  │
└──────────┘                                  └──────┬───────┘
                                                    │
                                                    ▼
                                            ┌──────────────┐
                                            │  MongoDB     │
                                            │  验证用户     │
                                            └──────────────┘
                                                    │
                                                    ▼
┌──────────┐     JWT Token                     ┌──────┬───────┐
│ Browser  │◄──────────────────────────────────│ API │Gateway │
└──────────┘                                   └──────────────┘
```

### 8.2 设备创建流程

```
┌──────────┐     POST /api/v1/devices          ┌──────────────┐
│ Browser  │─────────────────────────────────►│ API Gateway  │
│ + JWT    │                                  └──────┬───────┘
└──────────┘                                         │
                                                       │ 1. 选择 Agent
                                                       ▼
                                                ┌──────────────┐
                                                │    NATS      │
                                                │              │
                                                │ command.xxx  │
                                                │ .device.create
                                                └──────┬───────┘
                                                       │
                                                       │ 2. 订阅命令
                                                       ▼
┌──────────┐                                   ┌──────┬───────┐
│ Android  │◄──────────────────────────────────│Agent │创建容器│
│ Container│                                   └──────┬───────┘
└──────────┘                                          │
                                                       │ 3. 发布事件
                                                       ▼
                                                ┌──────────────┐
                                                │    NATS      │
                                                │              │
                                                │ event.device │
                                                │ .created
                                                └──────┬───────┘
                                                       │
                                                       │ 4. 更新数据库
                                                       ▼
┌──────────┐                                   ┌──────────────┐
│ Browser  │◄──────────────────────────────────│ Event Proc.  │
└──────────┘     200 OK + device_id            └──────────────┘
```

### 8.3 视频流建立流程

```
┌──────────┐     1. POST /api/v1/devices/:id/connect
│ Browser  │───────────────────────────────────────────────┐
└──────────┘                                               │
                                                           ▼
                                                    ┌──────────────┐
                                                    │ API Gateway  │
                                                    │ - 验证权限    │
                                                    │ - 选择 SS     │
                                                    │ - 生成 JWT    │
                                                    └──────┬───────┘
                                                           │
┌──────────├──── 2. JWT Token ──────────────────────────────┘
│ Browser  │
└───┬──────┘
    │
    │ 3. WebSocket + JWT
    ▼
┌──────────────────┐     4. WebSocket + session_key     ┌──────────────┐
│ Stream Server    │────────────────────────────────────►│    Agent     │
│ - 验证 JWT       │                                     │ - 启动 scrcpy│
│ - 转发视频       │◄────────────────────────────────────│ - 推送视频   │
└──────────────────┘     H.264 帧                        └──────┬───────┘
    │                                                        │
    │ 5. 转发视频帧                                           │
    ▼                                                        ▼
┌──────────┐                                           ┌──────────────┐
│ Browser  │                                           │   Android    │
│ - 解码显示│                                           │  scrcpy srv  │
└──────────┘                                           └──────────────┘
```

### 8.4 控制命令流程

```
┌──────────┐     1. tap(x,y) via WebSocket
│ Browser  │─────────────────────────────────────┐
└──────────┘                                     │
                                                 ▼
                                          ┌──────────────┐
                                          │ Stream Server │
                                          │ - 验证 JWT    │
                                          └──────┬───────┘
                                                 │
                                                 │ 2. 转发控制命令
                                                 ▼
┌──────────────────┐     3. 控制命令             ┌──────────────┐
│    Agent         │◄───────────────────────────│ Stream Server │
│ - InputController│                            └──────┬───────┘
└────────┬─────────┘                                   │
         │                                              │
         │ 4. scrcpy control message (~5ms)             │
         ▼                                              │
┌──────────────────┐                                    │
│   Android        │                                    │
│  scrcpy server   │                                    │
└──────────────────┘                                    │
         │                                              │
         │ 5. 执行触摸                                  │
         ▼                                              ▼
┌──────────────────────────────────────────────────────────────┐
│                      屏幕更新                                 │
└──────────────────────────────────────────────────────────────┘
```

---

## 9. 安全设计

### 9.1 认证与授权

**认证方式**：JWT Token

```json
{
  "user_id": "user-001",
  "username": "test",
  "role": "user",
  "permissions": ["device.create", "device.control"],
  "exp": 1678900000
}
```

**授权模型**：
- 基于角色的访问控制（RBAC）
- 细粒度权限控制
- 设备级别权限隔离

### 9.2 网络安全

**端口暴露策略**：
- 对外：80 (HTTP), 443 (HTTPS), 8081 (Stream Server)
- 内部：8080 (API), 4222 (NATS), 27017 (Mongo), 6379 (Redis)
- Agent：无对外端口

**通信加密**：
- API 通信：HTTPS (生产环境)
- WebSocket：WSS (生产环境)
- NATS：TLS (可选)

### 9.3 数据安全

**敏感数据保护**：
- 密码：bcrypt 哈希
- MinIO 密钥：环境变量隔离
- JWT：签名验证，防止篡改

**数据隔离**：
- 多租户数据隔离
- 用户设备隔离
- 会话数据隔离

### 9.4 审计日志

**事件日志**：
- 所有操作事件记录到 MongoDB
- 包含 correlation_id 追踪
- 支持事件溯源

---

## 10. 可扩展性设计

### 10.1 水平扩展

| 服务 | 扩展方式 | 限制 |
|------|----------|------|
| API Gateway | 负载均衡 | 无 |
| Stream Server | 负载均衡（无状态） | 无 |
| Agent | 增加 Agent 节点 | 资源限制 |
| MongoDB | 副本集 | 最多 50 节点 |
| Redis | 集群 | 最多 16384 槽 |
| NATS | 集群 | 推荐 3 节点 |

### 10.2 垂直扩展

**资源配置**：
- Agent：根据设备数调整 CPU/内存
- MongoDB：根据数据量调整存储
- Stream Server：根据并发数调整带宽

### 10.3 自动扩展

**Kubernetes HPA**：
- 基于 CPU/内存自动扩展
- 基于请求量自动扩展

**KEDA**：
- 基于 NATS 队列长度扩展 Agent
- 基于并发连接数扩展 Stream Server

---

## 附录

### A. 服务端口汇总

| 服务 | 端口 | 对外 | 说明 |
|------|------|------|------|
| Nginx | 80 | 是 | HTTP |
| Nginx | 443 | 是 | HTTPS |
| API Gateway | 8080 | 否 | HTTP API |
| Stream Server | 8081 | 是 | WebSocket |
| Event Processor | 8083 | 否 | 事件处理 |
| Scheduler | 8084 | 否 | 定时任务 |
| Auth Service | 8085 | 否 | 认证服务 |
| Device Service | 8086 | 否 | 设备服务 |
| Session Service | 8087 | 否 | 会话服务 |
| MongoDB | 27017 | 否 | 数据库 |
| Redis | 6379 | 否 | 缓存 |
| NATS | 4222 | 是 | 消息队列 (Agent 连接) |
| NATS | 8222 | 否 | HTTP 监控 |
| MinIO | 9000 | 否 | 对象存储 API |
| MinIO | 9001 | 是 | 管理控制台 |
| Agent | 无 | 否 | 纯后台服务 |

### B. NATS Subject 设计

```
# Agent 管理
agent.register          # Agent 注册
agent.unregister        # Agent 注销
agent.heartbeat         # Agent 心跳

# 设备命令
command.{agent_id}.device.create
command.{agent_id}.device.start
command.{agent_id}.device.stop
command.{agent_id}.device.delete
command.{agent_id}.device.restart

# 输入命令
command.{agent_id}.input.tap
command.{agent_id}.input.swipe
command.{agent_id}.input.key
command.{agent_id}.input.text

# 流控制命令
command.{agent_id}.stream.start
command.{agent_id}.stream.stop
command.{agent_id}.stream.config

# 备份命令
command.{agent_id}.backup.create
command.{agent_id}.backup.restore

# 事件
event.device.created
event.device.started
event.device.stopped
event.device.deleted
event.agent.registered
event.agent.unregistered
event.agent.heartbeat
event.stream.started
event.stream.stopped
event.stream.error
```

### C. 环境变量配置

**API Gateway**：
```
SERVER_HOST=0.0.0.0
SERVER_PORT=8080
MONGO_URI=mongodb://...
REDIS_URL=redis://...
NATS_URL=nats://...
JWT_SECRET=...
```

**Stream Server**：
```
SERVER_HOST=0.0.0.0
SERVER_PORT=8081
NATS_URL=nats://...
JWT_SECRET=...
```

**Agent**：
```
AGENT_ID=agent-001
AGENT_HOST=192.168.1.100
NATS_URL=nats://...
```

### D. 部署文件

| 文件 | 用途 |
|------|------|
| docker-compose.yml | 全量部署（开发） |
| docker-compose.infra.yml | 基础设施 |
| docker-compose.api.yml | API 服务 |
| docker-compose.stream.yml | Stream Server |
| docker-compose.agent.yml | Agent |
| docker-compose.services.yml | 微服务 |

---

> 文档版本：v1.0
> 更新时间：2026-03-16
> 维护者：架构团队
