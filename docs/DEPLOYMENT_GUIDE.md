# 云手机系统部署指南

> 本文档基于当前架构编写，包含 Agent 解耦设计、NATS 通信、单机/分布式部署方案。

## 目录

1. [部署概述](#1-部署概述)
2. [部署模式](#2-部署模式)
3. [单机部署](#3-单机部署)
4. [分布式部署](#4-分布式部署)
5. [生产环境部署](#5-生产环境部署)
6. [配置详解](#6-配置详解)
7. [SSL/HTTPS 配置](#7-sslhttps-配置)
8. [监控部署](#8-监控部署)
9. [升级迁移](#9-升级迁移)

---

## 1. 部署概述

### 1.1 当前架构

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
                              ▼ (NATS 消息队列)
┌─────────────────────────────────────────────────────────────────┐
│                      Agent 集群 (边缘节点)                       │
│  ┌─────────────────┐  ┌─────────────────┐  ┌─────────────────┐ │
│  │    Agent-001    │  │    Agent-002    │  │    Agent-003    │ │
│  │  ┌───────────┐  │  │  ┌───────────┐  │  │  ┌───────────┐  │ │
│  │  │ Android 1 │  │  │  │ Android 1 │  │  │  │ Android 1 │  │ │
│  │  │ Android 2 │  │  │  │ Android 2 │  │  │  │ Android 2 │  │ │
│  │  └───────────┘  │  │  └───────────┘  │  │  └───────────┘  │ │
│  └─────────────────┘  └─────────────────┘  └─────────────────┘ │
└─────────────────────────────────────────────────────────────────┘
```

### 1.2 核心设计

#### Agent 解耦架构

Agent 作为边缘节点，**仅通过 NATS 与中心服务通信**：

```
Agent 节点
├── NATS Client (唯一通信通道)
│   ├── 注册/心跳
│   ├── 命令接收
│   └── 事件发布
├── Device Manager
├── Stream Server
├── Backup Handler
└── Android Containers

✅ Agent 不直连 MongoDB
✅ Agent 不直连 Redis
✅ Agent 不直连 API Gateway
```

### 1.3 组件清单

| 组件 | 技术栈 | 端口 | 说明 |
|------|--------|------|------|
| Nginx | Alpine | 80 | 入口网关 |
| API Gateway | Go 1.21 | 8080 | 业务逻辑 |
| Stream Server | Go 1.21 | 8081 | WebSocket |
| Agent | Python 3.11 | - | 边缘节点 |
| MongoDB | 7.0 | 27017 | 主数据库 |
| Redis | 7 | 6379 | 缓存 |
| NATS | 2.10 | 4222 | 消息队列 |
| MinIO | Latest | 9000/9001 | 对象存储 |

---

## 2. 部署模式

### 2.1 模式对比

| 模式 | 配置文件 | 适用场景 | 复杂度 |
|------|----------|----------|--------|
| 单机简化版 | `docker-compose.simple.yml` | 开发测试、POC | 低 |
| 单机完整版 | `docker-compose.yml` | 小规模生产 | 中 |
| 分布式 | 多个 compose 文件 | 中大规模生产 | 高 |

### 2.2 端口规划

```
对外端口:
80      - Nginx (HTTP)
443     - Nginx (HTTPS)
8081    - Stream Server (WebSocket)
4222    - NATS (Agent 连接)
9000    - MinIO API
9001    - MinIO Console

内部端口:
8080    - API Gateway
27017   - MongoDB
6379    - Redis
8222    - NATS HTTP 监控
9090    - Prometheus
3000    - Grafana
```

---

## 3. 单机部署

### 3.1 环境准备

```bash
# 1. 安装 Docker
curl -fsSL https://get.docker.com | bash
sudo usermod -aG docker $USER

# 2. 安装 Docker Compose
sudo curl -L "https://github.com/docker/compose/releases/download/v2.23.0/docker-compose-$(uname -s)-$(uname -m)" -o /usr/local/bin/docker-compose
sudo chmod +x /usr/local/bin/docker-compose

# 3. 验证
docker --version
docker-compose --version

# 4. 系统优化
sudo sysctl -w vm.max_map_count=262144
echo "vm.max_map_count=262144" | sudo tee -a /etc/sysctl.conf
```

### 3.2 获取代码并构建

```bash
# 克隆代码
git clone https://github.com/your-org/cloudphone.git
cd cloudphone

# 构建所有组件
make build

# 输出示例:
# [INFO] 构建 API Gateway...
# [SUCCESS] API Gateway 构建完成
# [INFO] 构建 Stream Server...
# [SUCCESS] Stream Server 构建完成
# [INFO] 构建前端...
# [SUCCESS] 前端构建完成
# [INFO] 构建 Agent...
# [SUCCESS] Agent 构建完成
# [SUCCESS] 所有组件构建完成！
```

### 3.3 配置环境变量

```bash
cd deploy

# 创建配置文件
cp .env.example .env
vim .env
```

**必须修改的配置**：

```bash
# ==================== MongoDB ====================
MONGO_USERNAME=admin
MONGO_PASSWORD=your-secure-mongo-password  # 必须修改
MONGO_DATABASE=cloudphone

# ==================== Redis ====================
REDIS_PASSWORD=your-secure-redis-password  # 必须修改

# ==================== MinIO ====================
MINIO_ROOT_USER=admin
MINIO_ROOT_PASSWORD=your-secure-minio-password  # 必须修改
MINIO_BUCKET=cloudphone

# ==================== JWT (至少32位) ====================
JWT_SECRET=your-jwt-secret-key-at-least-32-characters  # 必须修改

# ==================== NATS ====================
NATS_USER=admin
NATS_PASSWORD=your-secure-nats-password  # 必须修改
NATS_URL=nats://admin:your-password@nats:4222

# ==================== Agent ====================
AGENT_ID=agent-001
AGENT_NAME=Agent Node 1

# ==================== 其他 ====================
LOG_LEVEL=info
TZ=Asia/Shanghai
```

### 3.4 启动服务

```bash
# 启动所有服务
docker-compose -f docker-compose.simple.yml up -d

# 查看状态
docker-compose -f docker-compose.simple.yml ps

# 预期输出:
# NAME                      STATUS    PORTS
# cloudphone-nginx          running   0.0.0.0:80->80/tcp
# cloudphone-api-gateway    running   8080/tcp
# cloudphone-stream-server  running   0.0.0.0:8081->8081/tcp
# cloudphone-mongodb        running   27017/tcp
# cloudphone-redis          running   6379/tcp
# cloudphone-nats           running   0.0.0.0:4222->4222/tcp
# cloudphone-minio          running   0.0.0.0:9000-9001->9000-9001/tcp
# cloudphone-agent          running   (如果启用)
```

### 3.5 验证部署

```bash
# 健康检查
curl http://localhost/health
curl http://localhost:8080/health
curl http://localhost:8081/health

# 基础设施检查
docker exec cloudphone-mongodb mongosh -u admin -p $MONGO_PASSWORD --eval "db.runCommand('ping')"
docker exec cloudphone-redis redis-cli -a $REDIS_PASSWORD ping
curl http://localhost:9000/minio/health/live

# 运行测试
cd tests
chmod +x test_all.sh
./test_all.sh http://localhost:8080
```

---

## 4. 分布式部署

### 4.1 架构设计

```
┌─────────────────────────────────────────────────────────────────┐
│                        负载均衡器                                │
│                     (Nginx / HAProxy / SLB)                     │
└─────────────────────────────────────────────────────────────────┘
                              │
         ┌────────────────────┼────────────────────┐
         ▼                    ▼                    ▼
┌─────────────────┐  ┌─────────────────┐  ┌─────────────────┐
│  API Server 1   │  │  API Server 2   │  │  API Server 3   │
└─────────────────┘  └─────────────────┘  └─────────────────┘
         │                    │                    │
         └────────────────────┼────────────────────┘
                              │
┌─────────────────────────────────────────────────────────────────┐
│                      基础设施集群                                │
│  ┌─────────────────┐  ┌─────────────────┐  ┌─────────────────┐ │
│  │ MongoDB Replica │  │  Redis Cluster  │  │  NATS Cluster   │ │
│  │    Set (3节点)   │  │    (3节点)       │  │    (3节点)      │ │
│  └─────────────────┘  └─────────────────┘  └─────────────────┘ │
└─────────────────────────────────────────────────────────────────┘
                              │
         ┌────────────────────┼────────────────────┐
         ▼                    ▼                    ▼
┌─────────────────┐  ┌─────────────────┐  ┌─────────────────┐
│  Agent Node 1   │  │  Agent Node 2   │  │  Agent Node N   │
│  (agent-001)    │  │  (agent-002)    │  │  (agent-NNN)    │
└─────────────────┘  └─────────────────┘  └─────────────────┘
```

### 4.2 部署步骤

#### 4.2.1 部署基础设施

```bash
# 在基础设施服务器上
DEPLOY_HOST=infra-001.example.com make deploy-infra

# 启动服务
cd /opt/cloudphone/deploy
docker-compose -f docker-compose.infra.yml up -d
```

#### 4.2.2 部署 API 服务

```bash
# 配置环境变量
export MONGO_URI="mongodb://admin:password@mongo-001:27017,mongo-002:27017,mongo-003:27017/cloudphone?replicaSet=rs0"
export REDIS_URL="redis://:password@redis-cluster:6379/0"
export NATS_URL="nats://admin:password@nats-001:4222,nats-002:4222,nats-003:4222"

# 部署
DEPLOY_HOST=api-001.example.com make deploy-api
DEPLOY_HOST=api-002.example.com make deploy-api
DEPLOY_HOST=api-003.example.com make deploy-api
```

#### 4.2.3 部署 Agent 节点

```bash
# 每个节点使用唯一 ID
AGENT_ID=agent-001 DEPLOY_HOST=agent-001.example.com make deploy-agent
AGENT_ID=agent-002 DEPLOY_HOST=agent-002.example.com make deploy-agent
AGENT_ID=agent-003 DEPLOY_HOST=agent-003.example.com make deploy-agent
```

---

## 5. 生产环境部署

### 5.1 服务器规划

#### 小规模 (100 并发设备)

| 角色 | 数量 | 配置 | 说明 |
|------|------|------|------|
| 基础设施 | 3 | 8C16G | MongoDB + Redis + NATS |
| API 服务 | 2 | 4C8G | API Gateway |
| Stream 服务 | 2 | 4C8G | Stream Server |
| Agent 节点 | 5 | 16C64G | Android 容器 |

#### 中规模 (500 并发设备)

| 角色 | 数量 | 配置 | 说明 |
|------|------|------|------|
| 基础设施 | 5 | 16C32G | 分布式集群 |
| API 服务 | 4 | 8C16G | 负载均衡 |
| Stream 服务 | 4 | 8C16G | 负载均衡 |
| Agent 节点 | 20 | 32C128G | Android 容器 |

### 5.2 系统优化

```bash
# /etc/sysctl.conf
net.core.somaxconn = 65535
net.ipv4.tcp_max_syn_backlog = 65535
net.ipv4.tcp_fin_timeout = 30
vm.max_map_count = 262144
vm.swappiness = 10
fs.file-max = 2097152

# 应用
sudo sysctl -p
```

```bash
# /etc/security/limits.conf
* soft nofile 655350
* hard nofile 655350
```

### 5.3 Docker 优化

```json
// /etc/docker/daemon.json
{
  "storage-driver": "overlay2",
  "log-driver": "json-file",
  "log-opts": {
    "max-size": "100m",
    "max-file": "3"
  },
  "live-restore": true
}
```

---

## 6. 配置详解

### 6.1 环境变量完整列表

```bash
# ==================== MongoDB ====================
MONGO_USERNAME=admin
MONGO_PASSWORD=your-secure-password
MONGO_DATABASE=cloudphone
MONGO_URI=mongodb://...  # 分布式部署使用

# ==================== Redis ====================
REDIS_PASSWORD=your-secure-password
REDIS_URL=redis://:password@host:6379/0

# ==================== MinIO ====================
MINIO_ROOT_USER=admin
MINIO_ROOT_PASSWORD=your-secure-password
MINIO_BUCKET=cloudphone
MINIO_ENDPOINT=minio:9000
MINIO_USE_SSL=false

# ==================== JWT ====================
JWT_SECRET=your-jwt-secret-32chars-min

# ==================== NATS ====================
NATS_USER=admin
NATS_PASSWORD=your-secure-password
NATS_URL=nats://user:pass@host:4222

# ==================== Agent ====================
AGENT_ID=agent-001
AGENT_NAME=Agent Node 1

# ==================== 服务 ====================
SERVER_HOST=0.0.0.0
SERVER_PORT=8080
LOG_LEVEL=info

# ==================== 时区 ====================
TZ=Asia/Shanghai
```

### 6.2 Nginx 配置

```nginx
# nginx/conf.d/default.conf

upstream api_gateway {
    least_conn;
    server api-gateway:8080;
    keepalive 32;
}

upstream stream_server {
    least_conn;
    server stream-server:8081;
}

server {
    listen 80;

    # 安全头
    add_header X-Frame-Options "SAMEORIGIN" always;
    add_header X-Content-Type-Options "nosniff" always;

    # Gzip
    gzip on;
    gzip_types text/plain text/css application/json application/javascript;

    # 前端
    location / {
        root /usr/share/nginx/html;
        try_files $uri $uri/ /index.html;
    }

    # API
    location /api/ {
        proxy_pass http://api_gateway/;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }

    # WebSocket
    location /ws/ {
        proxy_pass http://stream_server/;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 7d;
    }

    # 健康检查
    location /health {
        access_log off;
        return 200 'OK';
    }
}
```

---

## 7. SSL/HTTPS 配置

### 7.1 Let's Encrypt

```bash
# 安装 certbot
sudo apt install certbot python3-certbot-nginx

# 获取证书
sudo certbot --nginx -d your-domain.com

# 自动续期
sudo certbot renew --dry-run
```

### 7.2 Nginx HTTPS

```nginx
server {
    listen 443 ssl http2;
    server_name your-domain.com;

    ssl_certificate /etc/letsencrypt/live/your-domain.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/your-domain.com/privkey.pem;

    ssl_protocols TLSv1.2 TLSv1.3;
    ssl_ciphers ECDHE-ECDSA-AES128-GCM-SHA256:ECDHE-RSA-AES128-GCM-SHA256;
    ssl_prefer_server_ciphers off;

    add_header Strict-Transport-Security "max-age=31536000" always;

    # ... 其他配置
}

server {
    listen 80;
    server_name your-domain.com;
    return 301 https://$server_name$request_uri;
}
```

---

## 8. 监控部署

### 8.1 启动监控

```bash
# 启动 Prometheus + Grafana
docker-compose -f docker-compose.simple.yml --profile monitoring up -d

# 访问
# Prometheus: http://localhost:9090
# Grafana: http://localhost:3000 (admin/cloudphone123)
```

### 8.2 监控指标

- API 请求 QPS / 延迟
- WebSocket 连接数
- Agent 在线状态
- 设备运行数量
- MongoDB 慢查询
- Redis 内存使用
- 系统 CPU/Memory/Disk/Network

---

## 9. 升级迁移

### 9.1 版本升级

```bash
# 1. 备份
docker exec cloudphone-mongodb mongodump -u admin -p $MONGO_PASSWORD -d cloudphone -o /backup

# 2. 更新代码
git pull origin main

# 3. 重新构建
make clean build

# 4. 重启服务
docker-compose -f docker-compose.simple.yml down
docker-compose -f docker-compose.simple.yml up -d

# 5. 验证
./tests/test_all.sh
```

### 9.2 数据迁移

```bash
# MongoDB
docker exec cloudphone-mongodb mongodump -u admin -p $PASSWORD -d cloudphone --archive > backup.archive
docker exec -i cloudphone-mongodb mongorestore -u admin -p $PASSWORD --archive < backup.archive

# MinIO
mc mirror source-minio/cloudphone target-minio/cloudphone
```

---

## 附录

### A. 常用命令

```bash
# 构建
make build          # 构建所有
make api            # 仅 API Gateway
make stream         # 仅 Stream Server
make frontend       # 仅前端
make agent          # 仅 Agent
make clean          # 清理

# 部署
DEPLOY_HOST=user@server make deploy

# 服务管理
docker-compose -f docker-compose.simple.yml up -d
docker-compose -f docker-compose.simple.yml down
docker-compose -f docker-compose.simple.yml ps
docker-compose -f docker-compose.simple.yml logs -f [service]

# 测试
./tests/test_all.sh http://localhost:8080
```

### B. 故障排查

| 问题 | 排查命令 |
|------|----------|
| 服务无法启动 | `docker logs cloudphone-api-gateway` |
| 端口占用 | `netstat -tlnp \| grep 8080` |
| 数据库连接失败 | `docker exec cloudphone-mongodb mongosh -u admin -p $PASSWORD` |
| Agent 无法连接 | `docker logs cloudphone-agent` |
| 网络问题 | `docker network inspect cloudphone_cloudphone-net` |

### C. 联系支持

- GitHub Issues: https://github.com/your-org/cloudphone/issues
- 文档中心: https://docs.cloudphone.example.com
