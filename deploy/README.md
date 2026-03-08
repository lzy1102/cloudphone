# 云手机系统部署指南

## 架构概览

```
┌──────────────────────────────────────────────────────────────────────────────┐
│                              云手机系统架构                                    │
├──────────────────────────────────────────────────────────────────────────────┤
│                                                                              │
│  ┌─────────────┐                    ┌─────────────────────────────────────┐ │
│  │   前端      │                    │         Stream Server 集群           │ │
│  │  (Vue 3)    │                    │  ┌─────────┐ ┌─────────┐ ┌────────┐ │ │
│  │             │                    │  │Stream-1 │ │Stream-2 │ │Stream-N│ │ │
│  └──────┬──────┘                    │  │ :8081   │ │ :8082   │ │ :808N  │ │ │
│         │                           │  │服务器A  │ │服务器B  │ │服务器C │ │ │
│         │                           │  └────┬────┘ └────┬────┘ └───┬────┘ │ │
│         │                           └───────┼───────────┼───────────┼──────┘ │
│         │                                   │           │           │        │
│         │                                   └───────────┼───────────┘        │
│         │                                               │                    │
│         │  HTTP                                         │ WebSocket          │
│         ▼                                               ▼                    │
│  ┌─────────────────────────────────────────────────────────────────────────┐│
│  │                         云端服务器 (192.168.3.240)                       ││
│  │                                                                         ││
│  │  ┌───────────────────────────────────────────────────────────────────┐ ││
│  │  │                      Nginx :80 (入口)                              │ ││
│  │  │  - 前端静态文件                                                    │ ││
│  │  │  - API 代理 → API Gateway                                         │ ││
│  │  └───────────────────────────────┬───────────────────────────────────┘ ││
│  │                                  │                                      ││
│  │                                  ▼                                      ││
│  │  ┌───────────────────────────────────────────────────────────────────┐ ││
│  │  │                     API Gateway :8080 (内部)                       │ ││
│  │  │  - 分配 Stream Server (负载均衡)                                   │ ││
│  │  │  - 调用 Auth/Device/Session 服务                                   │ ││
│  │  └───────┬───────────────┬───────────────┬───────────────────────────┘ ││
│  │          │               │               │                              ││
│  │          ▼               ▼               ▼                              ││
│  │  ┌────────────┐  ┌────────────┐  ┌────────────┐                        ││
│  │  │Auth Service│  │Device Svc  │  │Session Svc │  ← 全部内部访问         ││
│  │  │   :8085    │  │   :8086    │  │   :8087    │                        ││
│  │  └────────────┘  └────────────┘  └────────────┘                        ││
│  │                                                                         ││
│  │  ┌───────────────────────────────────────────────────────────────────┐ ││
│  │  │  MongoDB :27017    Redis :6379    NATS :4222    MinIO :9000      │ ││
│  │  │  (内部)            (内部)         (对外)        (对外)             │ ││
│  │  └───────────────────────────────────────────────────────────────────┘ ││
│  └─────────────────────────────────────────────────────────────────────────┘│
│                                                                              │
│  ┌─────────────────────────────────────────────────────────────────────────┐│
│  │                          Agent 节点集群                                  ││
│  │  ┌─────────┐  ┌─────────┐  ┌─────────┐                                 ││
│  │  │ Agent-1 │  │ Agent-2 │  │ Agent-N │                                 ││
│  │  │         │  │         │  │         │                                 ││
│  │  │ 连接:   │  │ 连接:   │  │ 连接:   │                                 ││
│  │  │ - NATS  │  │ - NATS  │  │ - NATS  │  ← 只连接 NATS                  ││
│  │  │ - Stream│  │ - Stream│  │ - Stream│  ← 直接连接分配的 Stream Server ││
│  │  └─────────┘  └─────────┘  └─────────┘                                 ││
│  └─────────────────────────────────────────────────────────────────────────┘│
└──────────────────────────────────────────────────────────────────────────────┘
```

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

### 1. 云端服务器部署

```bash
cd /opt/cloudphone/deploy

# 启动所有服务
docker-compose -f docker-compose.simple.yml up -d --build

# 查看状态
docker-compose -f docker-compose.simple.yml ps
```

### 2. Stream Server 横向扩展

**方式一：单机多实例**

```bash
# 实例 1
SERVER_ID=stream-1 SERVER_PORT=8081 \
  docker-compose -f docker-compose.stream.yml up -d

# 实例 2
SERVER_ID=stream-2 SERVER_PORT=8082 \
  docker-compose -f docker-compose.stream.yml up -d
```

**方式二：多机部署**

服务器 A (192.168.3.241):
```bash
export SERVER_ID=stream-1
export SERVER_PORT=8081
export REDIS_URL=redis://:cloudphone123@192.168.3.240:6379/0
export NATS_URL=nats://192.168.3.240:4222
export JWT_SECRET=your-jwt-secret

docker-compose -f docker-compose.stream.yml up -d
```

服务器 B (192.168.3.242):
```bash
export SERVER_ID=stream-2
export SERVER_PORT=8081
export REDIS_URL=redis://:cloudphone123@192.168.3.240:6379/0
export NATS_URL=nats://192.168.3.240:4222
export JWT_SECRET=your-jwt-secret

docker-compose -f docker-compose.stream.yml up -d
```

### 3. Agent 节点部署

```bash
# 设置环境变量
export AGENT_ID=agent-001
export AGENT_NAME="Agent Node 1"
export NATS_URL=nats://192.168.3.240:4222

# 启动 Agent
docker-compose -f docker-compose.agent.yml up -d
```

## 访问地址

```bash
# 前端
http://192.168.3.240/

# API
http://192.168.3.240/api/v1/

# Stream Server (直接连接)
ws://192.168.3.240:8081/
ws://192.168.3.241:8081/  # 扩展服务器
ws://192.168.3.242:8081/  # 扩展服务器

# 健康检查
http://192.168.3.240/health
http://192.168.3.240:8081/health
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
CLOUD_SERVER=192.168.3.240
```

## 完整部署示例

### 云端服务器 (192.168.3.240)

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

### Stream 服务器 (192.168.3.241)

```bash
# 1. 克隆代码
git clone xxx /opt/cloudphone
cd /opt/cloudphone/deploy

# 2. 启动 Stream Server
SERVER_ID=stream-1 \
SERVER_PORT=8081 \
REDIS_URL=redis://:password@192.168.3.240:6379/0 \
NATS_URL=nats://192.168.3.240:4222 \
JWT_SECRET=your-jwt-secret \
docker-compose -f docker-compose.stream.yml up -d
```

### Agent 服务器 (192.168.3.250)

```bash
# 1. 克隆代码
git clone xxx /opt/cloudphone
cd /opt/cloudphone/deploy

# 2. 启动 Agent
AGENT_ID=agent-001 \
AGENT_NAME="Agent Node 1" \
NATS_URL=nats://192.168.3.240:4222 \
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
