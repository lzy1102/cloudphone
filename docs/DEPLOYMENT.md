# 云手机系统部署文档

## 1. 环境要求

### 1.1 硬件要求

| 组件 | 最低配置 | 推荐配置 |
|-----|---------|---------|
| CPU | 8 核 | 16+ 核 |
| 内存 | 32 GB | 64+ GB |
| GPU | 无 (软编码) | NVIDIA GPU (硬编码) |
| 存储 | 500 GB SSD | 1+ TB NVMe SSD |
| 网络 | 100 Mbps | 1 Gbps |

### 1.2 软件要求

| 软件 | 版本 |
|-----|------|
| 操作系统 | Ubuntu 22.04 / CentOS 8+ |
| Docker | 24.0+ |
| Docker Compose | 2.20+ |
| NVIDIA Driver | 535+ (如使用 GPU) |
| NVIDIA Container Toolkit | 1.14+ (如使用 GPU) |

### 1.3 网络要求

| 端口 | 用途 |
|-----|------|
| 80/443 | HTTP/HTTPS |
| 8080 | API Gateway |
| 50051 | gRPC (Agent 通信) |
| 27017 | MongoDB |
| 4222 | NATS |
| 9000/9001 | MinIO |
| 4555-4600 | Android ADB |
| 8000-8100 | WebSocket (视频流) |

---

## 2. 快速开始

### 2.1 克隆项目

```bash
git clone https://github.com/your-org/cloudphone.git
cd cloudphone
```

### 2.2 配置环境变量

```bash
cp .env.example .env
vim .env
```

`.env` 文件内容:

```bash
# 数据库配置
MONGODB_URI=mongodb://mongodb:27017/cloudphone
MONGODB_USER=admin
MONGODB_PASSWORD=your_password

# JWT 配置
JWT_SECRET=your_jwt_secret_key_here
JWT_EXPIRE_HOURS=24

# MinIO 配置
MINIO_ENDPOINT=minio:9000
MINIO_ACCESS_KEY=minioadmin
MINIO_SECRET_KEY=minioadmin
MINIO_BUCKET=cloudphone-backups

# NATS 配置
NATS_URL=nats://nats:4222

# Agent 配置
AGENT_ID=agent-001
AGENT_REGION=cn-east-1
```

### 2.3 启动服务

```bash
# 构建并启动所有服务
docker-compose up -d

# 查看服务状态
docker-compose ps

# 查看日志
docker-compose logs -f api-gateway
```

### 2.4 验证安装

```bash
# 检查 API 健康状态
curl http://localhost:8080/health

# 检查 Agent 注册状态
curl http://localhost:8080/api/v1/admin/agents
```

---

## 3. 详细部署步骤

### 3.1 安装 Docker

```bash
# Ubuntu
curl -fsSL https://get.docker.com | sh
sudo usermod -aG docker $USER

# 安装 Docker Compose
sudo curl -L "https://github.com/docker/compose/releases/download/v2.20.0/docker-compose-$(uname -s)-$(uname -m)" -o /usr/local/bin/docker-compose
sudo chmod +x /usr/local/bin/docker-compose
```

### 3.2 安装 NVIDIA 支持 (可选，用于 GPU 加速)

```bash
# 添加 NVIDIA 仓库
distribution=$(. /etc/os-release;echo $ID$VERSION_ID)
curl -s -L https://nvidia.github.io/nvidia-docker/gpgkey | sudo apt-key add -
curl -s -L https://nvidia.github.io/nvidia-docker/$distribution/nvidia-docker.list | sudo tee /etc/apt/sources.list.d/nvidia-docker.list

# 安装 NVIDIA Container Toolkit
sudo apt-get update
sudo apt-get install -y nvidia-container-toolkit

# 配置 Docker
sudo nvidia-ctk runtime configure --runtime=docker
sudo systemctl restart docker

# 验证
docker run --rm --gpus all nvidia/cuda:11.8.0-base-ubuntu22.04 nvidia-smi
```

### 3.3 部署 MongoDB

```bash
# 创建数据目录
mkdir -p /data/mongodb

# 启动 MongoDB
docker run -d \
    --name mongodb \
    --restart always \
    -p 27017:27017 \
    -v /data/mongodb:/data/db \
    -e MONGO_INITDB_ROOT_USERNAME=admin \
    -e MONGO_INITDB_ROOT_PASSWORD=your_password \
    mongo:7
```

### 3.4 部署 MinIO

```bash
# 创建数据目录
mkdir -p /data/minio

# 启动 MinIO
docker run -d \
    --name minio \
    --restart always \
    -p 9000:9000 \
    -p 9001:9001 \
    -v /data/minio:/data \
    -e MINIO_ROOT_USER=minioadmin \
    -e MINIO_ROOT_PASSWORD=minioadmin \
    minio/minio server /data --console-address ":9001"
```

**创建备份存储桶**:

```bash
# 方式1: 使用独立的 mc 容器创建 bucket
docker run --rm --link minio:minio minio/mc \
    alias set local http://minio:9000 minioadmin minioadmin

docker run --rm --link minio:minio minio/mc \
    mb local/cloudphone-backups

# 方式2: 通过 MinIO Console 手动创建
# 1. 访问 http://localhost:9001
# 2. 登录 (用户名: minioadmin, 密码: minioadmin)
# 3. 进入 Buckets -> Create Bucket
# 4. 输入 bucket 名称: cloudphone-backups
# 5. 点击 Create Bucket

# 方式3: 使用 mc 命令行工具（需本地安装）
# macOS: brew install minio/stable/mc
# Linux: wget https://dl.min.io/client/mc/release/linux-amd64/mc && chmod +x mc

mc alias set local http://localhost:9000 minioadmin minioadmin
mc mb local/cloudphone-backups

# 设置 bucket 策略（可选，允许公开访问下载链接）
mc anonymous set download local/cloudphone-backups
```

### 3.5 部署 NATS

```bash
docker run -d \
    --name nats \
    --restart always \
    -p 4222:4222 \
    -p 8222:8222 \
    nats:2 --http_port 8222
```

### 3.6 部署 API Gateway

```bash
# 构建镜像
cd api-gateway
docker build -t cloudphone/api-gateway:latest .

# 启动服务
docker run -d \
    --name api-gateway \
    --restart always \
    -p 8080:8080 \
    -e MONGODB_URI=mongodb://admin:your_password@mongodb:27017/cloudphone?authSource=admin \
    -e JWT_SECRET=your_jwt_secret \
    -e NATS_URL=nats://nats:4222 \
    --link mongodb:mongodb \
    --link nats:nats \
    cloudphone/api-gateway:latest
```

### 3.7 部署 Agent

```bash
# 构建 Agent 镜像
cd agent
docker build -t cloudphone/agent:latest .

# 启动 Agent (需要 privileged 权限来管理 Docker)
docker run -d \
    --name agent-001 \
    --restart always \
    --privileged \
    -p 50051:50051 \
    -p 4555-4600:4555-4600 \
    -p 8000-8100:8000-8100 \
    -v /var/run/docker.sock:/var/run/docker.sock \
    -v /data/agent:/data \
    -e AGENT_ID=agent-001 \
    -e AGENT_REGION=cn-east-1 \
    -e API_GATEWAY_URL=api-gateway:8080 \
    --link api-gateway:api-gateway \
    cloudphone/agent:latest
```

### 3.8 部署前端

```bash
# 构建前端
cd frontend
npm install
npm run build

# 使用 Nginx 托管
docker run -d \
    --name frontend \
    --restart always \
    -p 80:80 \
    -p 443:443 \
    -v $(pwd)/dist:/usr/share/nginx/html \
    -v $(pwd)/nginx.conf:/etc/nginx/nginx.conf \
    nginx:alpine
```

---

## 4. Docker Compose 完整部署

### 4.1 拆分部署模式（推荐）

项目使用拆分的 compose 文件，便于独立管理基础设施和应用服务：

```
deploy/
├── docker-compose.yml           # 主入口（include 引用其他文件）
├── docker-compose.infra.yml     # 基础设施（MongoDB、Redis、NATS、MinIO）
├── docker-compose.api.yml       # 应用服务（API Gateway、Stream Server、Frontend）
├── docker-compose.agent.yml     # Agent 节点
├── docker-compose.monitor.yml   # 监控服务（Prometheus、Grafana）
├── docker-compose.stream.yml    # 流媒体服务
├── docker-compose.services.yml  # 通用服务
├── docker-compose.simple.yml    # 简化部署
├── .env.example                 # 环境变量模板
├── mongodb/
│   └── init.js                  # MongoDB 初始化脚本（创建默认用户）
├── nginx/
│   ├── nginx.conf
│   ├── conf.d/
│   ├── server.crt
│   └── server.key
└── prometheus/
    └── prometheus.yml
```

#### 4.1.1 分步部署

```bash
# 1. 启动基础设施
cd /opt/cloudphone
docker-compose -f docker-compose.infra.yml up -d

# 2. 等待基础设施就绪
sleep 10

# 3. 启动应用服务
docker-compose -f docker-compose.api.yml up -d

# 4. 在 Agent 节点上启动 Agent
docker-compose -f docker-compose.agent.yml up -d
```

#### 4.1.2 常用运维命令

```bash
# 查看服务状态
docker-compose -f docker-compose.infra.yml ps
docker-compose -f docker-compose.api.yml ps

# 重启基础设施
docker-compose -f docker-compose.infra.yml restart nats

# 重启 API Gateway
docker-compose -f docker-compose.api.yml restart api-gateway

# 查看日志
docker-compose -f docker-compose.api.yml logs -f api-gateway
docker-compose -f docker-compose.infra.yml logs -f nats

# 重建并启动 API Gateway（代码更新后）
# 注意：需要先构建新镜像
docker build -t cloudphone-api-gateway:latest -f api-gateway/Dockerfile api-gateway/
docker-compose -f docker-compose.api.yml up -d api-gateway
```

> **注意**: `docker-compose.api.yml` 中的服务使用 `external: true` 网络 `cloudphone`，
> 该网络由 `docker-compose.infra.yml` 创建。因此必须先启动基础设施，再启动应用服务。
> API Gateway 的端口映射为 `8080:8080`，NATS 监控端口为 `8222`。

#### 4.1.3 NATS 配置说明

NATS 启动时需启用 JetStream 和监控端口：

```yaml
nats:
  image: nats:2-alpine
  container_name: nats
  restart: unless-stopped
  command: ["--js", "--user", "admin", "--pass", "<password>", "-m", "8222"]
  ports:
    - "4222:4222"
    - "8222:8222"    # 监控端口，用于调试和健康检查
  volumes:
    - nats_data:/data/jetstream
```

- `--js`: 启用 JetStream 持久化
- `-m 8222`: 启用 HTTP 监控端口（可通过 `http://host:8222/connz?subs=true` 查看连接和订阅）
- `nats_data` 卷挂载确保 JetStream 数据持久化

### 4.2 目录结构

```
cloudphone/
├── docker-compose.yml
├── docker-compose.prod.yml
├── .env
├── .env.prod
├── frontend/
│   ├── Dockerfile
│   └── nginx.conf
├── api-gateway/
│   └── Dockerfile
├── agent/
│   └── Dockerfile
├── deploy/
│   ├── mongodb/
│   │   └── init.js
│   ├── minio/
│   │   └── init.sh
│   └── prometheus/
│       └── prometheus.yml
└── scripts/
    ├── start.sh
    ├── stop.sh
    └── backup.sh
```

### 4.2 Docker Compose 配置

**docker-compose.yml** (开发环境):

```yaml
version: '3.8'

services:
  # ==================== 基础设施 ====================

  # MongoDB 数据库
  mongodb:
    image: mongo:7
    container_name: cloudphone-mongodb
    restart: unless-stopped
    ports:
      - "27017:27017"
    volumes:
      - mongodb_data:/data/db
      - mongodb_config:/data/configdb
      - ./deploy/mongodb/init.js:/docker-entrypoint-initdb.d/init.js:ro
    environment:
      MONGO_INITDB_ROOT_USERNAME: ${MONGO_ROOT_USER:-admin}
      MONGO_INITDB_ROOT_PASSWORD: ${MONGO_ROOT_PASSWORD:-admin123}
      MONGO_INITDB_DATABASE: cloudphone
    networks:
      - cloudphone-net
    healthcheck:
      test: echo 'db.runCommand("ping").ok' | mongosh localhost:27017/test --quiet
      interval: 30s
      timeout: 10s
      retries: 3

  # MinIO 对象存储
  minio:
    image: minio/minio:latest
    container_name: cloudphone-minio
    restart: unless-stopped
    ports:
      - "9000:9000"
      - "9001:9001"
    volumes:
      - minio_data:/data
    environment:
      MINIO_ROOT_USER: ${MINIO_USER:-minioadmin}
      MINIO_ROOT_PASSWORD: ${MINIO_PASSWORD:-minioadmin}
    command: server /data --console-address ":9001"
    networks:
      - cloudphone-net
    healthcheck:
      test: ["CMD", "curl", "-f", "http://localhost:9000/minio/health/live"]
      interval: 30s
      timeout: 20s
      retries: 3

  # NATS 消息队列
  nats:
    image: nats:2-alpine
    container_name: cloudphone-nats
    restart: unless-stopped
    ports:
      - "4222:4222"
      - "8222:8222"
    command:
      - "--http_port=8222"
      - "--port=4222"
      - "--cluster_name=cloudphone"
    networks:
      - cloudphone-net
    healthcheck:
      test: ["CMD", "wget", "-q", "--spider", "http://localhost:8222/healthz"]
      interval: 30s
      timeout: 10s
      retries: 3

  # Redis 缓存 (可选)
  redis:
    image: redis:7-alpine
    container_name: cloudphone-redis
    restart: unless-stopped
    ports:
      - "6379:6379"
    volumes:
      - redis_data:/data
    command: redis-server --appendonly yes
    networks:
      - cloudphone-net
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 30s
      timeout: 10s
      retries: 3

  # ==================== 应用服务 ====================

  # API Gateway
  api-gateway:
    build:
      context: ./api-gateway
      dockerfile: Dockerfile
    container_name: cloudphone-api
    restart: unless-stopped
    ports:
      - "8080:8080"
    environment:
      # 数据库
      MONGODB_URI: mongodb://${MONGO_ROOT_USER:-admin}:${MONGO_ROOT_PASSWORD:-admin123}@mongodb:27017/cloudphone?authSource=admin
      # JWT
      JWT_SECRET: ${JWT_SECRET:-your-jwt-secret-change-me}
      JWT_EXPIRE_HOURS: ${JWT_EXPIRE_HOURS:-24}
      # MinIO
      MINIO_ENDPOINT: minio:9000
      MINIO_ACCESS_KEY: ${MINIO_USER:-minioadmin}
      MINIO_SECRET_KEY: ${MINIO_PASSWORD:-minioadmin}
      MINIO_BUCKET: ${MINIO_BUCKET:-cloudphone-backups}
      MINIO_SECURE: "false"
      # NATS
      NATS_URL: nats://nats:4222
      # Redis
      REDIS_URL: redis://redis:6379
      # 服务配置
      GIN_MODE: release
      LOG_LEVEL: ${LOG_LEVEL:-info}
    volumes:
      - api_logs:/app/logs
    depends_on:
      mongodb:
        condition: service_healthy
      minio:
        condition: service_healthy
      nats:
        condition: service_healthy
    networks:
      - cloudphone-net
    healthcheck:
      test: ["CMD", "wget", "-q", "--spider", "http://localhost:8080/health"]
      interval: 30s
      timeout: 10s
      retries: 3

  # Agent
  agent:
    build:
      context: ./agent
      dockerfile: Dockerfile
    container_name: cloudphone-agent
    restart: unless-stopped
    privileged: true
    ports:
      - "50051:50051"           # gRPC
      - "4555-4600:4555-4600"   # ADB
      - "8000-8100:8000-8100"   # WebSocket 视频流
    environment:
      AGENT_ID: ${AGENT_ID:-agent-001}
      AGENT_REGION: ${AGENT_REGION:-cn-east-1}
      API_GATEWAY_URL: http://api-gateway:8080
      MONGODB_URI: mongodb://${MONGO_ROOT_USER:-admin}:${MONGO_ROOT_PASSWORD:-admin123}@mongodb:27017/cloudphone?authSource=admin
      MINIO_ENDPOINT: minio:9000
      MINIO_ACCESS_KEY: ${MINIO_USER:-minioadmin}
      MINIO_SECRET_KEY: ${MINIO_PASSWORD:-minioadmin}
      NATS_URL: nats://nats:4222
      # 设备配置
      MAX_DEVICES: ${MAX_DEVICES:-20}
      DEVICE_NETWORK_BASE: ${DEVICE_NETWORK_BASE:-172.20.0}
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - agent_data:/data
      - agent_logs:/app/logs
    depends_on:
      - api-gateway
    networks:
      - cloudphone-net
    healthcheck:
      test: ["CMD", "python", "-c", "import requests; requests.get('http://localhost:50051/health')"]
      interval: 30s
      timeout: 10s
      retries: 3

  # 前端
  frontend:
    build:
      context: ./frontend
      dockerfile: Dockerfile
      args:
        VITE_API_URL: ${VITE_API_URL:-http://localhost:8080}
        VITE_WS_URL: ${VITE_WS_URL:-ws://localhost:8080}
    container_name: cloudphone-frontend
    restart: unless-stopped
    ports:
      - "80:80"
      - "443:443"
    volumes:
      - ./deploy/nginx/nginx.conf:/etc/nginx/nginx.conf:ro
      - ./deploy/nginx/ssl:/etc/nginx/ssl:ro
    depends_on:
      - api-gateway
    networks:
      - cloudphone-net
    healthcheck:
      test: ["CMD", "wget", "-q", "--spider", "http://localhost/"]
      interval: 30s
      timeout: 10s
      retries: 3

# ==================== 网络配置 ====================
networks:
  cloudphone-net:
    driver: bridge
    ipam:
      config:
        - subnet: 172.20.0.0/16

# ==================== 数据卷 ====================
volumes:
  mongodb_data:
  mongodb_config:
  minio_data:
  redis_data:
  agent_data:
  api_logs:
  agent_logs:
```

### 4.3 Dockerfile 文件

**api-gateway/Dockerfile**:

```dockerfile
# 构建阶段
FROM golang:1.21-alpine AS builder

WORKDIR /app

# 安装依赖
RUN apk add --no-cache git ca-certificates tzdata

# 复制 go mod 文件
COPY go.mod go.sum ./
RUN go mod download

# 复制源码并构建
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s" -o api-gateway ./cmd/server

# 运行阶段
FROM alpine:3.18

WORKDIR /app

# 安装必要工具
RUN apk add --no-cache ca-certificates tzdata wget

# 复制二进制文件
COPY --from=builder /app/api-gateway .
COPY --from=builder /app/config ./config

# 创建非 root 用户
RUN adduser -D -g '' appuser
USER appuser

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=10s --retries=3 \
    CMD wget -q --spider http://localhost:8080/health || exit 1

CMD ["./api-gateway"]
```

**agent/Dockerfile**:

```dockerfile
# 构建阶段
FROM python:3.11-slim AS builder

WORKDIR /app

# 安装系统依赖
RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential \
    && rm -rf /var/lib/apt/lists/*

# 安装 Python 依赖
COPY requirements.txt .
RUN pip install --no-cache-dir --user -r requirements.txt

# 运行阶段
FROM python:3.11-slim

WORKDIR /app

# 安装运行时依赖
RUN apt-get update && apt-get install -y --no-install-recommends \
    adb \
    ffmpeg \
    curl \
    wget \
    && rm -rf /var/lib/apt/lists/*

# 复制 Python 包
COPY --from=builder /root/.local /root/.local
ENV PATH=/root/.local/bin:$PATH

# 复制应用代码
COPY . .

# 创建必要目录
RUN mkdir -p /data/backups /data/temp /app/logs

EXPOSE 50051 4555-4600 8000-8100

HEALTHCHECK --interval=30s --timeout=10s --retries=3 \
    CMD python -c "import requests; requests.get('http://localhost:50051/health')" || exit 1

CMD ["python", "-m", "agent.main"]
```

**frontend/Dockerfile**:

```dockerfile
# 构建阶段
FROM node:20-alpine AS builder

WORKDIR /app

# 复制 package 文件
COPY package*.json ./
RUN npm ci

# 复制源码
COPY . .

# 构建参数 (环境变量)
ARG VITE_API_URL
ARG VITE_WS_URL

ENV VITE_API_URL=$VITE_API_URL
ENV VITE_WS_URL=$VITE_WS_URL

# 构建
RUN npm run build

# 运行阶段
FROM nginx:alpine

# 复制构建产物
COPY --from=builder /app/dist /usr/share/nginx/html

# 复制 nginx 配置
COPY nginx.conf /etc/nginx/nginx.conf

# 复制启动脚本
COPY docker-entrypoint.sh /docker-entrypoint.sh
RUN chmod +x /docker-entrypoint.sh

EXPOSE 80 443

HEALTHCHECK --interval=30s --timeout=10s --retries=3 \
    CMD wget -q --spider http://localhost/ || exit 1

ENTRYPOINT ["/docker-entrypoint.sh"]
CMD ["nginx", "-g", "daemon off;"]
```

### 4.4 环境变量配置

**.env** (开发环境):

```bash
# ==================== 数据库配置 ====================
MONGO_ROOT_USER=admin
MONGO_ROOT_PASSWORD=admin123

# ==================== MinIO 配置 ====================
MINIO_USER=minioadmin
MINIO_PASSWORD=minioadmin
MINIO_BUCKET=cloudphone-backups

# ==================== JWT 配置 ====================
JWT_SECRET=your-jwt-secret-please-change-in-production
JWT_EXPIRE_HOURS=24

# ==================== Agent 配置 ====================
AGENT_ID=agent-001
AGENT_REGION=cn-east-1
MAX_DEVICES=20
DEVICE_NETWORK_BASE=172.20.0

# ==================== 前端配置 ====================
VITE_API_URL=http://localhost:8080
VITE_WS_URL=ws://localhost:8080

# ==================== 日志配置 ====================
LOG_LEVEL=debug
```

**.env.prod** (生产环境):

```bash
# ==================== 数据库配置 ====================
MONGO_ROOT_USER=cloudphone_admin
MONGO_ROOT_PASSWORD=<strong-password-here>

# ==================== MinIO 配置 ====================
MINIO_USER=cloudphone_minio
MINIO_PASSWORD=<strong-password-here>
MINIO_BUCKET=cloudphone-backups

# ==================== JWT 配置 ====================
JWT_SECRET=<generate-with-openssl-rand-base64-32>
JWT_EXPIRE_HOURS=24

# ==================== Agent 配置 ====================
AGENT_ID=agent-prod-001
AGENT_REGION=cn-east-1
MAX_DEVICES=50
DEVICE_NETWORK_BASE=172.20.0

# ==================== 前端配置 ====================
VITE_API_URL=https://api.yourdomain.com
VITE_WS_URL=wss://api.yourdomain.com

# ==================== 日志配置 ====================
LOG_LEVEL=info
```

### 4.5 生产环境 Docker Compose

**docker-compose.prod.yml**:

```yaml
version: '3.8'

services:
  # 覆盖开发环境配置
  api-gateway:
    deploy:
      replicas: 2
      resources:
        limits:
          cpus: '2'
          memory: 2G
        reservations:
          cpus: '1'
          memory: 1G
      restart_policy:
        condition: on-failure
        delay: 5s
        max_attempts: 3
    logging:
      driver: "json-file"
      options:
        max-size: "100m"
        max-file: "5"

  agent:
    deploy:
      resources:
        limits:
          cpus: '4'
          memory: 8G
        reservations:
          cpus: '2'
          memory: 4G
    logging:
      driver: "json-file"
      options:
        max-size: "200m"
        max-file: "5"

  mongodb:
    deploy:
      resources:
        limits:
          cpus: '2'
          memory: 4G
    logging:
      driver: "json-file"
      options:
        max-size: "100m"
        max-file: "3"

  minio:
    deploy:
      resources:
        limits:
          cpus: '2'
          memory: 2G
    logging:
      driver: "json-file"
      options:
        max-size: "50m"
        max-file: "3"

  # Prometheus 监控
  prometheus:
    image: prom/prometheus:latest
    container_name: cloudphone-prometheus
    restart: unless-stopped
    ports:
      - "9090:9090"
    volumes:
      - ./deploy/prometheus/prometheus.yml:/etc/prometheus/prometheus.yml:ro
      - prometheus_data:/prometheus
    command:
      - '--config.file=/etc/prometheus/prometheus.yml'
      - '--storage.tsdb.path=/prometheus'
      - '--web.enable-lifecycle'
    networks:
      - cloudphone-net

  # Grafana 可视化
  grafana:
    image: grafana/grafana:latest
    container_name: cloudphone-grafana
    restart: unless-stopped
    ports:
      - "3000:3000"
    volumes:
      - grafana_data:/var/lib/grafana
      - ./deploy/grafana/provisioning:/etc/grafana/provisioning:ro
    environment:
      GF_SECURITY_ADMIN_USER: ${GRAFANA_USER:-admin}
      GF_SECURITY_ADMIN_PASSWORD: ${GRAFANA_PASSWORD:-admin}
      GF_INSTALL_PLUGINS: ""
    networks:
      - cloudphone-net

volumes:
  prometheus_data:
  grafana_data:
```

### 4.6 部署脚本

**scripts/start.sh**:

```bash
#!/bin/bash

set -e

ENV_FILE="${1:-.env}"

echo "=========================================="
echo "  云手机系统 - 启动脚本"
echo "=========================================="

# 检查 Docker
if ! command -v docker &> /dev/null; then
    echo "错误: Docker 未安装"
    exit 1
fi

if ! command -v docker-compose &> /dev/null; then
    echo "错误: Docker Compose 未安装"
    exit 1
fi

# 检查环境文件
if [ ! -f "$ENV_FILE" ]; then
    echo "错误: 环境文件 $ENV_FILE 不存在"
    echo "请复制 .env.example 为 .env 并配置"
    exit 1
fi

echo "使用环境文件: $ENV_FILE"

# 创建网络
echo "创建 Docker 网络..."
docker network create cloudphone-net 2>/dev/null || true

# 拉取基础镜像
echo "拉取基础镜像..."
docker-compose --env-file $ENV_FILE pull

# 构建镜像
echo "构建应用镜像..."
docker-compose --env-file $ENV_FILE build

# 启动服务
echo "启动服务..."
docker-compose --env-file $ENV_FILE up -d

# 等待服务就绪
echo "等待服务启动..."
sleep 10

# 检查服务状态
echo ""
echo "服务状态:"
docker-compose --env-file $ENV_FILE ps

# 健康检查
echo ""
echo "健康检查:"
curl -s http://localhost:8080/health | python3 -m json.tool 2>/dev/null || echo "API Gateway 未就绪"

echo ""
echo "=========================================="
echo "  启动完成!"
echo "=========================================="
echo "  前端:     http://localhost"
echo "  API:      http://localhost:8080"
echo "  MinIO:    http://localhost:9001"
echo "  Grafana:  http://localhost:3000"
echo "=========================================="
```

**scripts/stop.sh**:

```bash
#!/bin/bash

set -e

echo "停止所有服务..."
docker-compose down

echo "完成"
```

**scripts/backup.sh**:

```bash
#!/bin/bash

set -e

BACKUP_DIR="/backup/$(date +%Y%m%d_%H%M%S)"
mkdir -p $BACKUP_DIR

echo "开始备份..."

# 备份 MongoDB
echo "备份 MongoDB..."
docker exec cloudphone-mongodb mongodump \
    --username admin \
    --password admin123 \
    --authenticationDatabase admin \
    --out /tmp/mongodump

docker cp cloudphone-mongodb:/tmp/mongodump $BACKUP_DIR/mongodb

# 备份 MinIO
echo "备份 MinIO 配置..."
docker exec cloudphone-minio mc alias set local http://localhost:9000 minioadmin minioadmin
# 注意: MinIO 数据量大，建议使用镜像级别备份

# 备份配置文件
echo "备份配置文件..."
cp .env $BACKUP_DIR/
cp docker-compose.yml $BACKUP_DIR/

echo "备份完成: $BACKUP_DIR"
```

### 4.7 使用方法

```bash
# 开发环境
./scripts/start.sh .env

# 生产环境
./scripts/start.sh .env.prod

# 或者直接使用 docker-compose
docker-compose up -d                    # 开发环境
docker-compose -f docker-compose.yml -f docker-compose.prod.yml up -d  # 生产环境

# 查看日志
docker-compose logs -f api-gateway
docker-compose logs -f agent

# 重启服务
docker-compose restart api-gateway

# 停止服务
./scripts/stop.sh
# 或
docker-compose down

# 停止并删除数据卷
docker-compose down -v
```

### 4.8 常用运维命令

```bash
# 查看服务状态
docker-compose ps

# 查看资源使用
docker stats

# 进入容器
docker exec -it cloudphone-api sh
docker exec -it cloudphone-agent bash
docker exec -it cloudphone-mongodb mongosh

# 查看日志
docker-compose logs -f --tail=100 api-gateway

# 重建单个服务
docker-compose up -d --build api-gateway

# 拉取最新镜像并重启
docker-compose pull api-gateway && docker-compose up -d api-gateway

# 清理未使用的资源
docker system prune -a

# 备份数据卷
docker run --rm -v cloudphone_mongodb_data:/data -v $(pwd):/backup alpine tar czf /backup/mongodb_backup.tar.gz /data
```

---

## 5. Kubernetes 部署

### 4.1 命名空间

```yaml
# namespace.yaml
apiVersion: v1
kind: Namespace
metadata:
    name: cloudphone
```

### 4.2 ConfigMap

```yaml
# configmap.yaml
apiVersion: v1
kind: ConfigMap
metadata:
    name: cloudphone-config
    namespace: cloudphone
data:
    MONGODB_URI: "mongodb://mongodb:27017/cloudphone"
    NATS_URL: "nats://nats:4222"
    MINIO_ENDPOINT: "minio:9000"
```

### 4.3 Secrets

```yaml
# secrets.yaml
apiVersion: v1
kind: Secret
metadata:
    name: cloudphone-secrets
    namespace: cloudphone
type: Opaque
stringData:
    MONGODB_USER: "admin"
    MONGODB_PASSWORD: "your_password"
    JWT_SECRET: "your_jwt_secret"
    MINIO_ACCESS_KEY: "minioadmin"
    MINIO_SECRET_KEY: "minioadmin"
```

### 4.4 MongoDB StatefulSet

```yaml
# mongodb.yaml
apiVersion: apps/v1
kind: StatefulSet
metadata:
    name: mongodb
    namespace: cloudphone
spec:
    serviceName: mongodb
    replicas: 3
    selector:
        matchLabels:
            app: mongodb
    template:
        metadata:
            labels:
                app: mongodb
        spec:
            containers:
                - name: mongodb
                  image: mongo:7
                  ports:
                      - containerPort: 27017
                  volumeMounts:
                      - name: mongodb-data
                        mountPath: /data/db
                  env:
                      - name: MONGO_INITDB_ROOT_USERNAME
                        valueFrom:
                            secretKeyRef:
                                name: cloudphone-secrets
                                key: MONGODB_USER
                      - name: MONGO_INITDB_ROOT_PASSWORD
                        valueFrom:
                            secretKeyRef:
                                name: cloudphone-secrets
                                key: MONGODB_PASSWORD
    volumeClaimTemplates:
        - metadata:
              name: mongodb-data
          spec:
              accessModes: ["ReadWriteOnce"]
              resources:
                  requests:
                      storage: 100Gi
```

### 4.5 API Gateway Deployment

```yaml
# api-gateway.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
    name: api-gateway
    namespace: cloudphone
spec:
    replicas: 3
    selector:
        matchLabels:
            app: api-gateway
    template:
        metadata:
            labels:
                app: api-gateway
        spec:
            containers:
                - name: api-gateway
                  image: cloudphone/api-gateway:latest
                  ports:
                      - containerPort: 8080
                  envFrom:
                      - configMapRef:
                            name: cloudphone-config
                      - secretRef:
                            name: cloudphone-secrets
                  resources:
                      requests:
                          cpu: "500m"
                          memory: "512Mi"
                      limits:
                          cpu: "2000m"
                          memory: "2Gi"
                  livenessProbe:
                      httpGet:
                          path: /health
                          port: 8080
                      initialDelaySeconds: 10
                      periodSeconds: 10
---
apiVersion: v1
kind: Service
metadata:
    name: api-gateway
    namespace: cloudphone
spec:
    selector:
        app: api-gateway
    ports:
        - port: 80
          targetPort: 8080
    type: ClusterIP
```

### 4.6 Agent DaemonSet

```yaml
# agent.yaml
apiVersion: apps/v1
kind: DaemonSet
metadata:
    name: agent
    namespace: cloudphone
spec:
    selector:
        matchLabels:
            app: agent
    template:
        metadata:
            labels:
                app: agent
        spec:
            hostNetwork: true
            containers:
                - name: agent
                  image: cloudphone/agent:latest
                  securityContext:
                      privileged: true
                  ports:
                      - containerPort: 50051
                  volumeMounts:
                      - name: docker-sock
                        mountPath: /var/run/docker.sock
                      - name: agent-data
                        mountPath: /data
                  env:
                      - name: AGENT_ID
                        valueFrom:
                            fieldRef:
                                fieldPath: spec.nodeName
                      - name: AGENT_REGION
                        value: "cn-east-1"
            volumes:
                - name: docker-sock
                  hostPath:
                      path: /var/run/docker.sock
                - name: agent-data
                  hostPath:
                      path: /data/cloudphone-agent
```

### 4.7 Ingress

```yaml
# ingress.yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
    name: cloudphone-ingress
    namespace: cloudphone
    annotations:
        kubernetes.io/ingress.class: nginx
        cert-manager.io/cluster-issuer: letsencrypt-prod
spec:
    tls:
        - hosts:
              - api.cloudphone.example.com
              - app.cloudphone.example.com
          secretName: cloudphone-tls
    rules:
        - host: api.cloudphone.example.com
          http:
              paths:
                  - path: /
                    pathType: Prefix
                    backend:
                        service:
                            name: api-gateway
                            port:
                                number: 80
        - host: app.cloudphone.example.com
          http:
              paths:
                  - path: /
                    pathType: Prefix
                    backend:
                        service:
                            name: frontend
                            port:
                                number: 80
```

---

## 6. Nginx 配置

### 5.1 前端 Nginx 配置

```nginx
# nginx.conf
user nginx;
worker_processes auto;

events {
    worker_connections 10240;
}

http {
    include /etc/nginx/mime.types;
    default_type application/octet-stream;

    # 日志格式
    log_format main '$remote_addr - $remote_user [$time_local] "$request" '
                    '$status $body_bytes_sent "$http_referer" '
                    '"$http_user_agent" "$http_x_forwarded_for"';

    access_log /var/log/nginx/access.log main;
    error_log /var/log/nginx/error.log;

    # 性能优化
    sendfile on;
    tcp_nopush on;
    tcp_nodelay on;
    keepalive_timeout 65;
    types_hash_max_size 2048;

    # Gzip 压缩
    gzip on;
    gzip_vary on;
    gzip_min_length 1024;
    gzip_proxied any;
    gzip_types text/plain text/css text/xml application/json application/javascript application/xml;

    # 上游服务器
    upstream api_gateway {
        server api-gateway:8080;
    }

    # HTTP 重定向到 HTTPS
    server {
        listen 80;
        server_name _;
        return 301 https://$host$request_uri;
    }

    # HTTPS 服务器
    server {
        listen 443 ssl http2;
        server_name app.cloudphone.example.com;

        # SSL 配置
        ssl_certificate /etc/nginx/ssl/tls.crt;
        ssl_certificate_key /etc/nginx/ssl/tls.key;
        ssl_protocols TLSv1.2 TLSv1.3;
        ssl_ciphers ECDHE-ECDSA-AES128-GCM-SHA256:ECDHE-RSA-AES128-GCM-SHA256;
        ssl_prefer_server_ciphers off;

        # 安全头
        add_header X-Frame-Options "SAMEORIGIN" always;
        add_header X-Content-Type-Options "nosniff" always;
        add_header X-XSS-Protection "1; mode=block" always;

        # 前端静态文件
        location / {
            root /usr/share/nginx/html;
            index index.html;
            try_files $uri $uri/ /index.html;
        }

        # API 代理
        location /api/ {
            proxy_pass http://api_gateway;
            proxy_set_header Host $host;
            proxy_set_header X-Real-IP $remote_addr;
            proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
            proxy_set_header X-Forwarded-Proto $scheme;
        }

        # WebSocket 代理
        location /ws/ {
            proxy_pass http://api_gateway;
            proxy_http_version 1.1;
            proxy_set_header Upgrade $http_upgrade;
            proxy_set_header Connection "upgrade";
            proxy_set_header Host $host;
            proxy_set_header X-Real-IP $remote_addr;
            proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
            proxy_read_timeout 86400;
        }
    }
}
```

---

## 7. 监控与告警

### 6.1 Prometheus 配置

```yaml
# prometheus.yml
global:
    scrape_interval: 15s

scrape_configs:
    - job_name: 'api-gateway'
      static_configs:
          - targets: ['api-gateway:8080']

    - job_name: 'agent'
      static_configs:
          - targets: ['agent-001:50051', 'agent-002:50051']

    - job_name: 'mongodb'
      static_configs:
          - targets: ['mongodb-exporter:9216']

    - job_name: 'minio'
      static_configs:
          - targets: ['minio:9000']
      metrics_path: /minio/v2/metrics/cluster
```

### 6.2 Grafana Dashboard

导入以下 Dashboard:
- Node Exporter Full
- MongoDB Dashboard
- Docker Dashboard
- Go Metrics (API Gateway)
- Python Metrics (Agent)

### 6.3 告警规则

```yaml
# alert_rules.yml
groups:
    - name: cloudphone
      rules:
          - alert: HighCPUPercentage
            expr: 100 - (avg by(instance) (irate(node_cpu_seconds_total{mode="idle"}[5m])) * 100) > 80
            for: 5m
            labels:
                severity: warning
            annotations:
                summary: "High CPU usage detected"

          - alert: HighMemoryUsage
            expr: (1 - (node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes)) * 100 > 85
            for: 5m
            labels:
                severity: warning
            annotations:
                summary: "High memory usage detected"

          - alert: AgentDown
            expr: up{job="agent"} == 0
            for: 1m
            labels:
                severity: critical
            annotations:
                summary: "Agent {{ $labels.instance }} is down"

          - alert: MongoDBDown
            expr: mongodb_up == 0
            for: 1m
            labels:
                severity: critical
            annotations:
                summary: "MongoDB is down"
```

---

## 8. 备份策略

### 7.1 MongoDB 备份

```bash
#!/bin/bash
# backup-mongodb.sh

DATE=$(date +%Y%m%d_%H%M%S)
BACKUP_DIR="/backups/mongodb"
MONGODB_URI="mongodb://admin:password@localhost:27017"

# 创建备份目录
mkdir -p $BACKUP_DIR

# 执行备份
mongodump --uri="$MONGODB_URI" --out="$BACKUP_DIR/dump_$DATE"

# 压缩
tar -czf "$BACKUP_DIR/mongodb_$DATE.tar.gz" -C "$BACKUP_DIR" "dump_$DATE"

# 上传到 S3
aws s3 cp "$BACKUP_DIR/mongodb_$DATE.tar.gz" s3://cloudphone-backups/mongodb/

# 清理本地备份 (保留7天)
find $BACKUP_DIR -name "*.tar.gz" -mtime +7 -delete

echo "MongoDB backup completed: mongodb_$DATE.tar.gz"
```

### 7.2 定时任务

```bash
# crontab -e

# MongoDB 每天凌晨2点备份
0 2 * * * /opt/cloudphone/scripts/backup-mongodb.sh >> /var/log/cloudphone/backup.log 2>&1

# MinIO 每周日凌晨3点备份
0 3 * * 0 /opt/cloudphone/scripts/backup-minio.sh >> /var/log/cloudphone/backup.log 2>&1
```

---

## 9. 故障排查

### 9.1 常见问题

#### 创建设备报 "Agent 不可用"

**症状**: 用户创建设备时返回错误 "agent不可用"，但 Agent 节点实际在线。

**根因**: API Gateway 的 NATS 订阅未成功注册，导致收不到 Agent 心跳，调度器因心跳超时（>60s）过滤掉所有 Agent。

**排查步骤**:

```bash
# 1. 检查 Agent 心跳是否更新
docker exec mongodb mongosh cloudphone -u admin -p <password> \
  --authenticationDatabase admin --quiet \
  --eval 'db.agents.find({},{agent_id:1,status:1,last_heartbeat:1,_id:0}).toArray()'

# 如果 last_heartbeat 时间过旧（>60秒），说明 API Gateway 未收到心跳

# 2. 检查 API Gateway 的 NATS 订阅
docker logs api 2>&1 | grep "Subscribed to NATS subject"

# 应该看到 5 个订阅：
# - agent.heartbeat (valid:true)
# - agent.register (valid:true)
# - agent.unregister (valid:true)
# - stream.session.request.* (valid:true)
# - device.*.status (valid:true)

# 3. 通过 NATS 监控 API 验证订阅
curl -s http://localhost:8222/connz?subs=true | python3 -m json.tool

# 查找 API Gateway 的连接，确认其 subscriptions 列表包含上述 5 个 subject

# 4. 检查 NATS 连接
docker logs api 2>&1 | grep -i "nats\|subscribe"
```

**解决方案**: 确保 `initNATSSubscription()` 使用顺序订阅而非并发 goroutine。详见 `api-gateway/cmd/server/main.go`。

#### Agent 无法连接到 API Gateway

```bash
# 检查网络连通性
docker exec agent-001 ping api-gateway

# 检查 gRPC 端口
docker exec agent-001 nc -zv api-gateway 8080

# 查看 Agent 日志
docker logs agent-001
```

#### Android 容器启动失败

```bash
# 检查 Docker 权限
docker exec agent-001 docker ps

# 检查 redroid 镜像
docker exec agent-001 docker images | grep redroid

# 查看 Android 容器日志
docker logs pixel4a-01
```

#### 视频流卡顿

```bash
# 检查网络延迟
ping agent-001

# 检查 GPU 使用率
nvidia-smi

# 检查 scrcpy 进程
docker exec agent-001 ps aux | grep scrcpy
```

### 8.2 日志收集

```yaml
# fluentd-config.yaml
<source>
    @type forward
    port 24224
</source>

<match **>
    @type elasticsearch
    host elasticsearch
    port 9200
    logstash_format true
</match>
```

---

## 10. 性能调优

### 9.1 系统参数

```bash
# /etc/sysctl.conf

# 网络优化
net.core.somaxconn = 65535
net.ipv4.tcp_max_syn_backlog = 65535
net.ipv4.tcp_tw_reuse = 1
net.ipv4.tcp_fin_timeout = 30

# 内存优化
vm.swappiness = 10
vm.dirty_ratio = 60
vm.dirty_background_ratio = 30

# 应用参数
# 应用
sysctl -p
```

### 9.2 Docker 参数

```bash
# /etc/docker/daemon.json
{
    "log-driver": "json-file",
    "log-opts": {
        "max-size": "100m",
        "max-file": "3"
    },
    "storage-driver": "overlay2",
    "live-restore": true,
    "default-ulimits": {
        "nofile": {
            "Name": "nofile",
            "Hard": 65535,
            "Soft": 65535
        }
    }
}
```

### 9.3 MongoDB 优化

```javascript
// MongoDB 配置
db.adminCommand({
    setParameter: 1,
    wiredTigerConcurrentReadTransactions: 128
});

db.adminCommand({
    setParameter: 1,
    wiredTigerConcurrentWriteTransactions: 128
});
```

---

## 11. 安全加固

### 10.1 防火墙配置

```bash
# UFW 配置
ufw default deny incoming
ufw default allow outgoing

# 允许 SSH
ufw allow 22/tcp

# 允许 HTTP/HTTPS
ufw allow 80/tcp
ufw allow 443/tcp

# 允许 WebSocket (仅内网)
ufw allow from 10.0.0.0/8 to any port 8000:8100

# 启用防火墙
ufw enable
```

### 10.2 SSL/TLS 配置

```bash
# 使用 Let's Encrypt
certbot certonly --nginx -d api.cloudphone.example.com
certbot certonly --nginx -d app.cloudphone.example.com

# 自动续期
certbot renew --dry-run
```

### 10.3 访问控制

```yaml
# RBAC 配置示例
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
    name: cloudphone-admin
    namespace: cloudphone
rules:
    - apiGroups: [""]
      resources: ["pods", "services", "configmaps", "secrets"]
      verbs: ["get", "list", "watch", "create", "update", "delete"]
```
