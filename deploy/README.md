# 云手机系统部署指南

## 架构概览

```
┌─────────────────────────────────────────────────────────────────────┐
│                    中央服务集群 (111.231.192.204)                      │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐                 │
│  │   NATS      │  │   MinIO     │  │  MongoDB    │                 │
│  │  (消息队列)  │  │   (存储)    │  │   (数据库)   │                 │
│  │  :4222      │  │  :9000/9001 │  │  :27017     │                 │
│  └──────┬──────┘  └──────┬──────┘  └──────┬──────┘                 │
│         │                │                │                        │
│         └────────────────┼────────────────┘                        │
│                          │                                         │
│  ┌───────────────────────┴───────────────────────┐                 │
│  │              API Gateway + Frontend            │                 │
│  │              :80 (Nginx) / :8080 (API)         │                 │
│  └───────────────────────┬───────────────────────┘                 │
│                          │                                         │
│  ┌───────────────────────┴───────────────────────┐                 │
│  │              Stream Server (无状态)            │                 │
│  │              :8081 (WebSocket)                 │                 │
│  └───────────────────────────────────────────────┘                 │
│                                                                     │
│  ┌───────────────────────────────────────────────┐                 │
│  │  微服务 (内部访问)                             │                 │
│  │  Auth:8085 / Device:8086 / Session:8087       │                 │
│  │  Event Processor:8083 / Scheduler:8084        │                 │
│  └───────────────────────────────────────────────┘                 │
└─────────────────────────────────────────────────────────────────────┘
                           │
         ┌─────────────────┼─────────────────┐
         │                 │                 │
         ▼                 ▼                 ▼
┌─────────────────┐ ┌─────────────────┐ ┌─────────────────┐
│    Agent-1      │ │    Agent-2      │ │    Agent-3      │
│  (北京机房)      │ │  (上海机房)      │ │  (广州机房)      │
│ 192.168.1.100   │ │ 192.168.2.100   │ │ 192.168.3.100   │
│                 │ │                 │ │                 │
│ 只需 NATS_URL   │ │ 只需 NATS_URL   │ │ 只需 NATS_URL   │
└─────────────────┘ └─────────────────┘ └─────────────────┘
```

**关键设计:**
- **Agent NATS-Only**: Agent 只连接 NATS，不直接访问其他服务
- **Stream Server 无状态**: 使用 JWT session_key，可横向扩展
- **预签名 URL**: 存储操作通过命令传递预签名 URL

## 连接流程

```
1. 用户登录
   前端 → Nginx → API Gateway → Auth Service
                              ↓
                         返回 JWT Token

2. 用户连接设备
   前端 → Nginx → API Gateway → 分配 Stream Server
                              ↓
                         返回 Stream Server 地址 + session_key
                              ↓
   前端 ←──────────────────→ Stream Server (直接 WebSocket 连接)
                              ↓
                         NATS → Agent 开始推流

3. Agent 注册
   Agent → NATS → Device Service (注册设备)
```

## 对外端口

| 端口 | 服务 | 说明 |
|------|------|------|
| **80** | Nginx | HTTP 入口 (前端 + API) |
| **4222** | NATS | Agent 连接 |
| **8081+** | Stream Server | WebSocket (可多实例) |
| 9000 | MinIO | 对象存储 API |
| 9001 | MinIO | 管理界面 |
| 3000 | Grafana | 监控 (可选) |

## 部署方式

### 1. 中央服务器部署 (111.231.192.204)

```bash
# 构建所有组件 (在开发机上)
make build

# 部署基础设施
make deploy-infra DEPLOY_HOST=root@111.231.192.204

# 部署 API 服务
make deploy-api DEPLOY_HOST=root@111.231.192.204

# 在服务器上启动
cd /opt/cloudphone
docker-compose -f docker-compose.infra.yml up -d
docker-compose -f docker-compose.api.yml up -d
```

### 2. Agent 分布式部署 (不同机房)

**Agent 只需要 3 个配置项:**

| 变量 | 说明 | 示例 |
|------|------|------|
| `AGENT_ID` | Agent 唯一标识 | `agent-beijing-01` |
| `AGENT_HOST` | Agent 外部地址 (可选) | `192.168.1.100` |
| `NATS_URL` | NATS 服务器地址 | `nats://111.231.192.204:4222` |

> **ADB_HOST 说明**: Agent 默认使用 `host.docker.internal` 连接 redroid ADB。在 Docker Desktop for Linux 上该地址解析到 `198.18.0.x`，可能无法正确处理 ADB 协议握手。如果遇到 ADB 连接 `offline` 问题，添加 `-e ADB_HOST=172.17.0.1`（Docker bridge 网关）。

#### 方式 1: 使用 docker run 命令
**北京机房 (192.168.1.100):**
```bash
docker run -d \
  --name cloudphone-agent \
  --privileged \
  --add-host host.docker.internal:host-gateway \
  -e AGENT_ID=agent-beijing-01 \
  -e AGENT_HOST=192.168.1.100 \
  -e NATS_URL='nats://admin:cloudphone123@111.231.192.204:4222' \
  -v /var/run/docker.sock:/var/run/docker.sock \
  cloudphone-agent:latest
```

**上海机房 (192.168.2.100):**
```bash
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

#### 方式 2: 使用 Docker Compose
**北京机房 (192.168.1.100):**
```bash
# 1. 克隆代码
git clone https://github.com/your-org/cloudphone.git /opt/cloudphone
cd /opt/cloudphone/deploy

# 2. 配置环境变量（可选）
# 编辑 .env 文件，设置 NATS_URL 等配置

# 3. 启动 Agent
AGENT_ID=agent-beijing-01 \
AGENT_NAME="Beijing Agent" \
NATS_URL=nats://admin:cloudphone123@111.231.192.204:4222 \
docker-compose -f docker-compose.agent.yml up -d
```

**上海机房 (192.168.2.100):**
```bash
# 1. 克隆代码
git clone https://github.com/your-org/cloudphone.git /opt/cloudphone
cd /opt/cloudphone/deploy

# 2. 配置环境变量（可选）
# 编辑 .env 文件，设置 NATS_URL 等配置

# 3. 启动 Agent
AGENT_ID=agent-shanghai-01 \
AGENT_NAME="Shanghai Agent" \
NATS_URL=nats://admin:cloudphone123@111.231.192.204:4222 \
docker-compose -f docker-compose.agent.yml up -d
```

> **注意**: Agent 是纯后台服务，无 HTTP 端口，只通过 NATS 通信。

### 3. Stream Server 横向扩展

Stream Server 使用 JWT session_key，无状态设计，可横向扩展：

**服务器 A (111.231.192.204):**
```bash
export SERVER_ID=stream-1
export ADVERTISE_HOST=111.231.192.204
export SERVER_PORT=8081
export NATS_URL=nats://111.231.192.204:4222
export JWT_SECRET=your-jwt-secret

docker-compose -f docker-compose.stream.yml up -d
```

**服务器 B (多机扩展示例):**
```bash
export SERVER_ID=stream-2
export ADVERTISE_HOST=<服务器B的IP>  # 多机部署时使用不同 IP
export SERVER_PORT=8081
export NATS_URL=nats://111.231.192.204:4222
export JWT_SECRET=your-jwt-secret

docker-compose -f docker-compose.stream.yml up -d
```

## 访问地址

| 服务 | 地址 | 说明 |
|------|------|------|
| 前端 | http://111.231.192.204/ | Nginx |
| API | http://111.231.192.204:8080/ | API Gateway |
| Stream | ws://111.231.192.204:8081/ | WebSocket |
| NATS | 111.231.192.204:4222 | Agent 连接 |

## 健康检查

```bash
# 基础设施
curl http://111.231.192.204:8222/healthz  # NATS
curl http://111.231.192.204:9000/minio/health/live  # MinIO

# API 服务
curl http://111.231.192.204:8080/health
curl http://111.231.192.204:8081/health  # Stream Server

# Agent (进程检查)
docker exec cloudphone-agent pgrep -f "python.*main.py"
docker logs cloudphone-agent | grep "NATS connected"
```

## 必须配置

创建 `.env` 文件：

```bash
# ===== 安全配置 (必须修改) =====
JWT_SECRET=your-very-long-random-secret-key-at-least-32-characters

# ===== 数据库密码 =====
MONGO_PASSWORD=SecureMongoPassword123
REDIS_PASSWORD=SecureRedisPassword123
MINIO_PASSWORD=SecureMinioPassword123

# ===== 云端服务器地址 =====
CLOUD_SERVER=111.231.192.204
```

## 完整部署示例

### 云端服务器 (111.231.192.204)

```bash
# 1. 克隆代码
git clone xxx /opt/cloudphone
cd /opt/cloudphone/deploy

# 2. 创建配置
cat > .env << EOF
JWT_SECRET=$(openssl rand -hex 32)
MONGO_PASSWORD=$(openssl rand -hex 16)
REDIS_PASSWORD=$(openssl rand -hex 16)
MINIO_PASSWORD=$(openssl rand -hex 16)
EOF

# 3. 启动服务
docker-compose -f docker-compose.simple.yml up -d --build

# 4. 检查状态
docker-compose -f docker-compose.simple.yml ps
```

### Stream 服务器 (111.231.192.204)

```bash
# 1. 克隆代码
git clone xxx /opt/cloudphone
cd /opt/cloudphone/deploy

# 2. 启动 Stream Server
SERVER_ID=stream-1 \
SERVER_PORT=8081 \
REDIS_URL=redis://:password@111.231.192.204:6379/0 \
NATS_URL=nats://111.231.192.204:4222 \
JWT_SECRET=your-jwt-secret \
docker-compose -f docker-compose.stream.yml up -d
```

### Agent 服务器 (示例)

```bash
# 1. 克隆代码
git clone xxx /opt/cloudphone
cd /opt/cloudphone/deploy

# 2. 启动 Agent
AGENT_ID=agent-001 \
AGENT_NAME="Agent Node 1" \
NATS_URL=nats://111.231.192.204:4222 \
docker-compose -f docker-compose.agent.yml up -d
```

## 故障排查

```bash
# 检查云端服务
docker-compose -f docker-compose.simple.yml ps
docker logs cloudphone-api-gateway -f

# 检查 Stream Server
curl http://localhost:8081/health
docker logs cloudphone-stream-stream-1 -f

# 检查 NATS 连接
curl http://localhost:8222/healthz

# 测试 API
curl http://localhost/api/v1/health

# 测试 Stream Server
wscat -c ws://localhost:8081/ws/test
```

## ⚠️ KVM 注意事项

**重要**: KVM 硬件加速可能导致服务器崩溃！

### 问题现象
- 创建 Android 设备后服务器死机
- 服务器无响应，需要硬重启

### 原因
- KVM 自动检测到 `/dev/kvm` 存在时会启用硬件加速
- 某些服务器硬件不支持 KVM 或配置不正确
- redroid 容器尝试使用 KVM 时触发内核问题

### 解决方案
在 `docker-compose.agent.yml` 中：
1. 设置 `ANDROID_KVM_AUTO_DETECT=false` 禁用自动检测
2. 注释掉 `/dev/kvm:/dev/kvm` 挂载

```yaml
environment:
  - ANDROID_USE_KVM=false
  - ANDROID_KVM_AUTO_DETECT=false  # 必须禁用自动检测
volumes:
  # - /dev/kvm:/dev/kvm  # 注释掉，防止意外启用 KVM
```

### 无 KVM 模式影响
- Android 容器使用软件模拟，性能较低
- 适合开发和测试环境
- 生产环境建议使用支持 KVM 的服务器

## 目录结构

```
deploy/
├── docker-compose.simple.yml   # 云端主服务
├── docker-compose.stream.yml   # Stream Server (独立扩展)
├── docker-compose.agent.yml    # Agent 节点
├── docker-compose.infra.yml    # 基础设施
├── nginx/
│   ├── nginx.conf
│   └── conf.d/default.conf
├── monitoring/
├── scripts/
└── .env.example
```
