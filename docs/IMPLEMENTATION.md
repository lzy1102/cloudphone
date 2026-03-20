# 云手机系统落地实施指南

## 目录

1. [系统概述](#1-系统概述)
2. [架构设计](#2-架构设计)
3. [环境准备](#3-环境准备)
4. [快速部署](#4-快速部署)
5. [配置说明](#5-配置说明)
6. [功能验证](#6-功能验证)
7. [运维管理](#7-运维管理)
8. [故障排查](#8-故障排查)
9. [扩容方案](#9-扩容方案)

---

## 1. 系统概述

### 1.1 产品定位

云手机系统是一套完整的云端 Android 设备管理解决方案，支持：

- **云设备管理**：创建、启动、停止、删除云手机实例
- **实时操控**：通过 WebSocket 实现低延迟远程控制
- **视频流传输**：基于 scrcpy 的高清画面传输
- **自动化脚本**：支持 Python 自动化任务执行
- **数据备份**：设备快照、应用数据备份与恢复

### 1.2 系统组件

| 组件 | 技术栈 | 端口 | 说明 |
|------|--------|------|------|
| API Gateway | Go 1.21 | 8080 | 统一入口，业务逻辑处理 |
| Stream Server | Go 1.21 | 8081 | WebSocket 视频流服务 |
| Agent | Python 3.11 | - | 边缘节点，管理 Android 容器 |
| Nginx | Alpine | 80 | 前端静态资源 + 反向代理 |
| MongoDB | 7.0 | 27017 | 主数据库 |
| Redis | 7 | 6379 | 缓存 + 会话存储 |
| NATS | 2.10 | 4222 | 消息队列 |
| MinIO | Latest | 9000/9001 | 对象存储 |

### 1.3 技术架构

```
┌─────────────────────────────────────────────────────────────────┐
│                        用户终端                                  │
│                    (Web / Mobile App)                           │
└─────────────────────────────────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────────────┐
│                      Nginx (80)                                  │
│              前端静态资源 + API 反向代理                          │
└─────────────────────────────────────────────────────────────────┘
                              │
              ┌───────────────┴───────────────┐
              ▼                               ▼
┌─────────────────────────┐     ┌─────────────────────────┐
│    API Gateway (8080)    │     │   Stream Server (8081)   │
│  ┌───────────────────┐  │     │  ┌───────────────────┐  │
│  │   Auth Service    │  │     │  │   WebSocket Hub   │  │
│  │   User Service    │  │     │  │   Video Stream    │  │
│  │  Device Service   │  │     │  └───────────────────┘  │
│  │  Agent Service    │  │     └─────────────────────────┘
│  │ Billing Service   │  │
│  │ Backup Service    │  │
│  └───────────────────┘  │
└─────────────────────────┘
              │
              ▼
┌─────────────────────────────────────────────────────────────────┐
│                      基础设施层                                  │
│  ┌──────────┐  ┌──────────┐  ┌──────────┐  ┌──────────┐       │
│  │ MongoDB  │  │  Redis   │  │   NATS   │  │  MinIO   │       │
│  │  数据库   │  │   缓存   │  │  消息队列 │  │ 对象存储  │       │
│  └──────────┘  └──────────┘  └──────────┘  └──────────┘       │
└─────────────────────────────────────────────────────────────────┘
                              │
                              ▼ (NATS)
┌─────────────────────────────────────────────────────────────────┐
│                      Agent 集群 (边缘节点)                       │
│  ┌─────────────────┐  ┌─────────────────┐  ┌─────────────────┐ │
│  │    Agent-001    │  │    Agent-002    │  │    Agent-003    │ │
│  │  ┌───────────┐  │  │  ┌───────────┐  │  │  ┌───────────┐  │ │
│  │  │ Android 1 │  │  │  │ Android 1 │  │  │  │ Android 1 │  │ │
│  │  │ Android 2 │  │  │  │ Android 2 │  │  │  │ Android 2 │  │ │
│  │  │   ...     │  │  │  │   ...     │  │  │  │   ...     │  │ │
│  │  └───────────┘  │  │  └───────────┘  │  │  └───────────┘  │ │
│  └─────────────────┘  └─────────────────┘  └─────────────────┘ │
└─────────────────────────────────────────────────────────────────┘
```

---

## 2. 架构设计

### 2.1 单体架构 (简化版)

适用于开发测试和小规模部署：

```
docker-compose.simple.yml
├── nginx          # 入口网关
├── api-gateway    # API 服务 (包含所有业务逻辑)
├── stream-server  # 流媒体服务
├── agent          # 边缘节点 (可选)
├── mongodb        # 数据库
├── redis          # 缓存
├── nats           # 消息队列
└── minio          # 对象存储
```

### 2.2 分布式架构 (生产版)

适用于大规模生产环境：

```
┌─────────────────────────────────────────────────────────────┐
│                      负载均衡层                              │
│                    (Nginx / SLB)                            │
└─────────────────────────────────────────────────────────────┘
                           │
         ┌─────────────────┼─────────────────┐
         ▼                 ▼                 ▼
┌─────────────────┐ ┌─────────────────┐ ┌─────────────────┐
│  API Gateway 1  │ │  API Gateway 2  │ │  API Gateway N  │
└─────────────────┘ └─────────────────┘ └─────────────────┘
         │                 │                 │
         └─────────────────┼─────────────────┘
                           ▼
┌─────────────────────────────────────────────────────────────┐
│                    基础设施集群                              │
│  MongoDB Replica Set  │  Redis Cluster  │  NATS Cluster    │
└─────────────────────────────────────────────────────────────┘
                           │
         ┌─────────────────┼─────────────────┐
         ▼                 ▼                 ▼
┌─────────────────┐ ┌─────────────────┐ ┌─────────────────┐
│   Agent Node 1  │ │   Agent Node 2  │ │   Agent Node N  │
│  (物理机/VM)    │ │  (物理机/VM)    │ │  (物理机/VM)    │
└─────────────────┘ └─────────────────┘ └─────────────────┘
```

### 2.3 Agent 解耦设计

Agent 作为边缘节点，仅通过 NATS 与中心通信：

```
┌─────────────────────────────────────────────────────────────┐
│                        Agent 节点                            │
│  ┌─────────────────────────────────────────────────────┐   │
│  │                   NATS Client                        │   │
│  │  - 注册/心跳                                          │   │
│  │  - 命令接收                                           │   │
│  │  - 事件发布                                           │   │
│  └─────────────────────────────────────────────────────┘   │
│                           │                                 │
│  ┌────────────┐  ┌────────────┐  ┌────────────┐           │
│  │  Device    │  │   Stream   │  │   Backup   │           │
│  │  Manager   │  │   Server   │  │  Handler   │           │
│  └────────────┘  └────────────┘  └────────────┘           │
│                           │                                 │
│  ┌─────────────────────────────────────────────────────┐   │
│  │              Android Containers (Docker)             │   │
│  │  ┌─────────┐  ┌─────────┐  ┌─────────┐             │   │
│  │  │ Phone 1 │  │ Phone 2 │  │ Phone N │             │   │
│  │  └─────────┘  └─────────┘  └─────────┘             │   │
│  └─────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────┘
          │
          │ NATS (唯一通信通道)
          ▼
┌─────────────────────────────────────────────────────────────┐
│                      中心服务                                │
│              (API Gateway + 基础设施)                        │
└─────────────────────────────────────────────────────────────┘
```

---

## 3. 环境准备

### 3.1 硬件要求

#### 中心服务器 (API Gateway + 基础设施)

| 配置项 | 最低要求 | 推荐配置 |
|--------|----------|----------|
| CPU | 4 核 | 8 核+ |
| 内存 | 8 GB | 16 GB+ |
| 存储 | 100 GB SSD | 500 GB NVMe SSD |
| 网络 | 100 Mbps | 1 Gbps |

#### Agent 节点 (边缘计算)

| 配置项 | 最低要求 | 推荐配置 |
|--------|----------|----------|
| CPU | 8 核 (支持虚拟化) | 16 核+ |
| 内存 | 32 GB | 64 GB+ |
| 存储 | 500 GB SSD | 1 TB NVMe SSD |
| 网络 | 1 Gbps | 10 Gbps |
| GPU | 可选 | 推荐 (硬件编解码) |

### 3.2 软件要求

```bash
# 操作系统
Ubuntu 22.04 LTS / CentOS 8+ / Debian 11+

# 必需软件
Docker 24.0+
Docker Compose 2.20+
Git 2.30+

# 可选软件 (Agent 节点)
KVM/QEMU (Android 虚拟化)
Android SDK (ADB 工具)
```

### 3.3 安装 Docker

```bash
# Ubuntu/Debian
curl -fsSL https://get.docker.com | bash
sudo usermod -aG docker $USER

# 安装 Docker Compose
sudo curl -L "https://github.com/docker/compose/releases/download/v2.23.0/docker-compose-$(uname -s)-$(uname -m)" -o /usr/local/bin/docker-compose
sudo chmod +x /usr/local/bin/docker-compose

# 验证安装
docker --version
docker-compose --version
```

### 3.4 网络规划

```
# 对外端口
80      - Nginx (HTTP)
443     - Nginx (HTTPS, 推荐)
8081    - Stream Server (WebSocket)
4222    - NATS (Agent 连接)
9000    - MinIO API
9001    - MinIO Console

# 内部端口 (仅容器网络)
8080    - API Gateway
27017   - MongoDB
6379    - Redis
8222    - NATS HTTP 监控
9090    - Prometheus
3000    - Grafana
```

---

## 4. 快速部署

### 4.1 获取代码

```bash
# 克隆仓库
git clone https://github.com/your-org/cloudphone.git
cd cloudphone
```

### 4.2 配置环境变量

```bash
# 进入部署目录
cd deploy

# 复制环境变量模板
cp .env.example .env

# 编辑配置 (重要！修改默认密码)
vim .env
```

`.env` 配置示例：

```bash
# MongoDB
MONGO_USERNAME=admin
MONGO_PASSWORD=your-secure-password-here
MONGO_DATABASE=cloudphone

# Redis
REDIS_PASSWORD=your-secure-password-here

# MinIO
MINIO_ROOT_USER=admin
MINIO_ROOT_PASSWORD=your-secure-password-here
MINIO_BUCKET=cloudphone

# JWT (至少 32 位随机字符串)
JWT_SECRET=your-jwt-secret-key-at-least-32-chars

# NATS
NATS_USER=admin
NATS_PASSWORD=your-secure-password-here

# Agent
AGENT_ID=agent-001
AGENT_NAME=Agent Node 1

# 日志级别
LOG_LEVEL=info
TZ=Asia/Shanghai
```

### 4.3 构建所有组件

```bash
cd /path/to/cloudphone

# 构建所有组件
make build

# 或者单独构建
make api       # 仅构建 API Gateway
make stream    # 仅构建 Stream Server
make frontend  # 仅构建前端
make agent     # 仅构建 Agent
```

### 4.4 启动服务

```bash
cd deploy

# 启动所有服务
docker-compose -f docker-compose.simple.yml up -d

# 查看服务状态
docker-compose -f docker-compose.simple.yml ps

# 查看日志
docker-compose -f docker-compose.simple.yml logs -f
```

### 4.5 验证部署

```bash
# 检查服务健康状态
curl http://localhost/health
curl http://localhost:8080/health
curl http://localhost:8081/health

# 运行测试脚本
cd tests
chmod +x test_all.sh
./test_all.sh http://localhost:8080
```

---

## 5. 配置说明

### 5.1 API Gateway 配置

环境变量配置：

| 变量名 | 说明 | 默认值 |
|--------|------|--------|
| SERVER_HOST | 监听地址 | 0.0.0.0 |
| SERVER_PORT | 监听端口 | 8080 |
| MONGO_URI | MongoDB 连接串 | - |
| REDIS_URL | Redis 连接串 | - |
| NATS_URL | NATS 连接串 | - |
| MINIO_ACCESS_KEY | MinIO 访问密钥 | - |
| MINIO_SECRET_KEY | MinIO 密钥 | - |
| MINIO_BUCKET | 存储桶名称 | cloudphone |
| LOG_LEVEL | 日志级别 | info |

### 5.2 Stream Server 配置

| 变量名 | 说明 | 默认值 |
|--------|------|--------|
| SERVER_HOST | 监听地址 | 0.0.0.0 |
| SERVER_PORT | 监听端口 | 8081 |
| REDIS_URL | Redis 连接串 | - |
| NATS_URL | NATS 连接串 | - |
| JWT_SECRET | JWT 密钥 | - |

### 5.3 Agent 配置

**必需配置 (仅 3 项即可分布式部署):**

| 变量名 | 说明 | 默认值 |
|--------|------|--------|
| AGENT_ID | Agent 唯一标识 | agent-001 |
| AGENT_HOST | Agent 外部访问地址 | - |
| NATS_URL | NATS 连接串 | nats://localhost:4222 |

**可选配置:**

| 变量名 | 说明 | 默认值 |
|--------|------|--------|
| AGENT_NAME | Agent 名称 | (使用 AGENT_ID) |
| MAX_DEVICES | 最大设备数 | 50 |
| LOG_LEVEL | 日志级别 | INFO |

> **注意**: Agent 是纯后台服务，不暴露 HTTP 端口。所有通信通过 NATS 进行。

**代理配置 (可选):**

| 变量名 | 说明 | 默认值 |
|--------|------|--------|
| PROXY_ENABLED | 是否启用代理 | false |
| PROXY_URL | 代理地址 | - |
| PROXY_DNS | DNS 服务器 | 8.8.8.8 |

> ⚠️ **注意**: Agent 不再需要 MINIO 配置。存储操作使用预签名 URL，由 API Gateway 生成并通过命令传递。

### 5.4 Nginx 配置

配置文件位置：`deploy/nginx/conf.d/default.conf`

主要配置：

```nginx
# API 反向代理
upstream api {
    server api-gateway:8080;
}

upstream stream {
    server stream-server:8081;
}

server {
    listen 80;

    # 前端静态资源
    location / {
        root /usr/share/nginx/html;
        try_files $uri $uri/ /index.html;
    }

    # API 代理
    location /api/ {
        proxy_pass http://api/;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
    }

    # WebSocket 代理
    location /ws/ {
        proxy_pass http://stream/;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
    }
}
```

---

## 6. 功能验证

### 6.1 健康检查

```bash
# API Gateway
curl http://localhost:8080/health
curl http://localhost:8080/ready
curl http://localhost:8080/live

# Stream Server
curl http://localhost:8081/health

# 基础设施
docker exec cloudphone-mongodb mongosh -u admin -p YOUR_PASSWORD --eval "db.runCommand('ping')"
docker exec cloudphone-redis redis-cli -a YOUR_PASSWORD ping
curl http://localhost:9000/minio/health/live
```

### 6.2 用户认证测试

```bash
# 注册用户
curl -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{
    "email": "test@example.com",
    "password": "Test123456!",
    "username": "testuser"
  }'

# 登录
curl -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{
    "email": "test@example.com",
    "password": "Test123456!"
  }'
```

### 6.3 设备管理测试

```bash
# 获取 Token
TOKEN=$(curl -s -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"test@example.com","password":"Test123456!"}' \
  | jq -r '.data.token')

# 创建设备
curl -X POST http://localhost:8080/api/v1/devices \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Test Device",
    "config": {
      "cpu": 2,
      "memory": 2048,
      "storage": 4096
    }
  }'

# 获取设备列表
curl http://localhost:8080/api/v1/devices \
  -H "Authorization: Bearer $TOKEN"
```

### 6.4 运行完整测试

```bash
cd deploy/tests
./test_all.sh http://localhost:8080
```

---

## 7. 运维管理

### 7.1 服务管理

```bash
# 启动服务
docker-compose -f docker-compose.simple.yml up -d

# 停止服务
docker-compose -f docker-compose.simple.yml down

# 重启服务
docker-compose -f docker-compose.simple.yml restart

# 查看日志
docker-compose -f docker-compose.simple.yml logs -f [service-name]

# 查看资源使用
docker stats
```

### 7.2 数据备份

```bash
# MongoDB 备份
docker exec cloudphone-mongodb mongodump \
  -u admin -p YOUR_PASSWORD \
  --authenticationDatabase admin \
  -d cloudphone \
  -o /backup/$(date +%Y%m%d)

# 复制备份文件
docker cp cloudphone-mongodb:/backup ./mongodb-backup

# Redis 备份 (RDB)
docker exec cloudphone-redis redis-cli -a YOUR_PASSWORD BGSAVE

# MinIO 备份
mc mirror local/cloudphone ./minio-backup
```

### 7.3 日志管理

```bash
# 查看服务日志
docker-compose logs -f api-gateway
docker-compose logs -f stream-server
docker-compose logs -f agent

# 日志位置
/var/lib/docker/containers/[container-id]/[container-id]-json.log
```

### 7.4 监控告警

启用监控服务：

```bash
# 启动 Prometheus + Grafana
docker-compose -f docker-compose.simple.yml --profile monitoring up -d

# 访问 Grafana
http://localhost:3000
默认账号: admin / cloudphone123
```

---

## 8. 故障排查

### 8.1 常见问题

#### 服务无法启动

```bash
# 检查端口占用
netstat -tlnp | grep -E '80|8080|8081|27017|6379|4222|9000'

# 检查 Docker 网络
docker network ls
docker network inspect cloudphone_cloudphone-net

# 检查容器日志
docker logs cloudphone-api-gateway
```

#### 数据库连接失败

```bash
# 检查 MongoDB 状态
docker exec cloudphone-mongodb mongosh -u admin -p YOUR_PASSWORD --eval "db.runCommand('ping')"

# 检查连接串格式
# mongodb://username:password@host:port/database?authSource=admin
```

#### Agent 无法连接

```bash
# 检查 NATS 状态
docker exec cloudphone-nats wget -q -O- http://localhost:8222/varz

# 检查 Agent 日志
docker logs cloudphone-agent

# 验证 NATS 认证
nats-server --user admin --pass YOUR_PASSWORD
```

### 8.2 性能问题

```bash
# 检查资源使用
docker stats --no-stream

# 检查 MongoDB 慢查询
docker exec cloudphone-mongodb mongosh -u admin -p YOUR_PASSWORD \
  --eval "db.setProfilingLevel(1, { slowms: 100 })"

# 检查 Redis 内存
docker exec cloudphone-redis redis-cli -a YOUR_PASSWORD INFO memory
```

---

## 9. 扩容方案

### 9.1 水平扩容

#### API Gateway 扩容

```bash
# 在新服务器上部署
DEPLOY_HOST=new-server.example.com make deploy-api

# 配置负载均衡
upstream api-gateway {
    server api-gateway-1:8080;
    server api-gateway-2:8080;
    server api-gateway-3:8080;
}
```

#### Agent 节点扩容

```bash
# 部署新 Agent 节点
AGENT_ID=agent-002 DEPLOY_HOST=new-agent.example.com make deploy-agent
```

### 9.2 垂直扩容

```yaml
# docker-compose.simple.yml
services:
  api-gateway:
    deploy:
      resources:
        limits:
          cpus: '4'
          memory: 8G
        reservations:
          cpus: '2'
          memory: 4G
```

### 9.3 数据库扩容

#### MongoDB 副本集

```yaml
# docker-compose.infra.yml
services:
  mongodb-primary:
    image: mongo:7.0
    command: mongod --replSet rs0

  mongodb-secondary-1:
    image: mongo:7.0
    command: mongod --replSet rs0

  mongodb-secondary-2:
    image: mongo:7.0
    command: mongod --replSet rs0
```

#### Redis 集群

```yaml
services:
  redis-1:
    image: redis:7-alpine
    command: redis-server --cluster-enabled yes

  redis-2:
    image: redis:7-alpine
    command: redis-server --cluster-enabled yes

  redis-3:
    image: redis:7-alpine
    command: redis-server --cluster-enabled yes
```

---

## 附录

### A. 端口汇总

| 服务 | 端口 | 协议 | 说明 |
|------|------|------|------|
| Nginx | 80 | HTTP | 前端入口 |
| Nginx | 443 | HTTPS | 前端入口 (推荐) |
| API Gateway | 8080 | HTTP | API 服务 |
| Stream Server | 8081 | WS | WebSocket |
| NATS | 4222 | TCP | 消息队列 |
| NATS | 8222 | HTTP | 监控端点 |
| MongoDB | 27017 | TCP | 数据库 |
| Redis | 6379 | TCP | 缓存 |
| MinIO | 9000 | HTTP | 对象存储 API |
| MinIO | 9001 | HTTP | 管理控制台 |
| Prometheus | 9090 | HTTP | 监控 |
| Grafana | 3000 | HTTP | 可视化 |

### B. 常用命令

```bash
# 构建所有组件
make build

# 清理构建产物
make clean

# 部署到服务器
DEPLOY_HOST=user@server make deploy

# 查看服务状态
docker-compose ps

# 查看日志
docker-compose logs -f [service]

# 进入容器
docker exec -it [container] sh

# 重启服务
docker-compose restart [service]
```

### C. 联系支持

- GitHub Issues: https://github.com/your-org/cloudphone/issues
- 文档: https://docs.cloudphone.example.com
