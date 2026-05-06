# 云手机系统 - 运维文档

> 本文档面向 DevOps 工程师，涵盖 CI/CD 流程、环境配置、自动化部署、运维监控和故障排查。

## 目录

1. [CI/CD 流程](#1-cicd-流程)
2. [环境配置](#2-环境配置)
3. [构建系统](#3-构建系统)
4. [容器化部署](#4-容器化部署)
5. [自动化部署](#5-自动化部署)
6. [运维监控](#6-运维监控)
7. [日志管理](#7-日志管理)
8. [故障排查指南](#8-故障排查指南)
9. [备份与恢复](#9-备份与恢复)
10. [安全加固](#10-安全加固)

---

## 1. CI/CD 流程

### 1.1 CI/CD 架构

```
┌─────────────────────────────────────────────────────────────────┐
│                        开发者提交代码                             │
│                         (Git Push)                              │
└─────────────────────────────────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────────────┐
│                       GitLab CI / GitHub Actions                 │
│  ┌───────────────────────────────────────────────────────────┐  │
│  │  1. 代码检查 (lint / format)                              │  │
│  │  2. 单元测试                                              │  │
│  │  3. 构建镜像 (make build)                                 │  │
│  │  4. 推送镜像 (Registry)                                   │  │
│  └───────────────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────────────┐
│                        部署环境选择                               │
│   ┌──────────┐  ┌──────────┐  ┌──────────┐  ┌──────────┐      │
│   │ 开发环境   │  │ 测试环境   │  │ 预发环境   │  │ 生产环境   │      │
│   │  Dev     │  │   Test   │  │  Staging │  │  Prod    │      │
│   └──────────┘  └──────────┘  └──────────┘  └──────────┘      │
└─────────────────────────────────────────────────────────────────┘
```

### 1.2 推荐的 CI/CD 配置

#### GitHub Actions 示例

```yaml
# .github/workflows/deploy.yml

name: Build and Deploy

on:
  push:
    branches: [main, develop]
  pull_request:
    branches: [main]

env:
  REGISTRY: ghcr.io
  IMAGE_NAME: ${{ github.repository }}

jobs:
  build:
    runs-on: ubuntu-latest
    permissions:
      contents: read
      packages: write

    steps:
      - name: Checkout code
        uses: actions/checkout@v4

      - name: Set up Go
        uses: actions/setup-go@v5
        with:
          go-version: '1.21'

      - name: Set up Node.js
        uses: actions/setup-node@v4
        with:
          node-version: '20'

      - name: Install dependencies
        run: |
          go mod download
          cd frontend && npm ci

      - name: Run tests
        run: |
          go test ./...
          cd frontend && npm test

      - name: Build
        run: make build

      - name: Log in to registry
        uses: docker/login-action@v3
        with:
          registry: ${{ env.REGISTRY }}
          username: ${{ github.actor }}
          password: ${{ secrets.GITHUB_TOKEN }}

      - name: Build and push images
        run: |
          docker build -t ${{ env.REGISTRY }}/${{ env.IMAGE_NAME }}/api-gateway:${{ github.sha }} -f api-gateway/Dockerfile api-gateway
          docker build -t ${{ env.REGISTRY }}/${{ env.IMAGE_NAME }}/agent:${{ github.sha }} -f agent/Dockerfile agent
          docker build -t ${{ env.REGISTRY }}/${{ env.IMAGE_NAME }}/frontend:${{ github.sha }} -f frontend/Dockerfile frontend
          docker push ${{ env.REGISTRY }}/${{ env.IMAGE_NAME }}/api-gateway:${{ github.sha }}
          docker push ${{ env.REGISTRY }}/${{ env.IMAGE_NAME }}/agent:${{ github.sha }}
          docker push ${{ env.REGISTRY }}/${{ env.IMAGE_NAME }}/frontend:${{ github.sha }}

  deploy-dev:
    needs: build
    if: github.ref == 'refs/heads/develop'
    runs-on: ubuntu-latest
    steps:
      - name: Deploy to Dev
        run: |
          echo "Deploying to development environment..."
          # 实际部署脚本

  deploy-prod:
    needs: build
    if: github.ref == 'refs/heads/main'
    runs-on: ubuntu-latest
    environment:
      name: production
      url: https://cloudphone.example.com
    steps:
      - name: Deploy to Production
        run: |
          echo "Deploying to production environment..."
          # 实际部署脚本
```

---

## 2. 环境配置

### 2.1 环境分层

| 环境 | 用途 | 分支 | 部署方式 |
|------|------|------|----------|
| 开发环境 (Dev) | 日常开发调试 | `feature/*` | Docker Compose 本地 |
| 测试环境 (Test) | 自动化测试 | `develop` | Docker Compose 远程 |
| 预发环境 (Staging) | 生产前验证 | `release/*` | Kubernetes / Docker Swarm |
| 生产环境 (Prod) | 正式运行 | `main` | Kubernetes / Docker Swarm |

### 2.2 测试服务器配置

#### 服务器信息

| 配置项 | 值 |
|--------|-----|
| 服务器 IP | 111.231.192.204 |
| SSH 端口 | 22 |
| 用户名 | root |
| 密码 | Shenlan@123 |
| 部署目录 | /opt/cloudphone |

#### SSH 连接方式

```bash
# 使用 sshpass 自动登录（推荐用于脚本）
sshpass -p 'Shenlan@123' ssh -o StrictHostKeyChecking=no root@111.231.192.204

# 使用密钥认证（推荐用于生产）
ssh root@111.231.192.204

# 使用 scp 传输文件
sshpass -p 'Shenlan@123' scp -o StrictHostKeyChecking=no \
    local-file.txt root@111.231.192.204:/opt/cloudphone/

# 使用 rsync 同步文件
rsync -avz --delete \
    -e "ssh -o StrictHostKeyChecking=no" \
    deploy/ root@111.231.192.204:/opt/cloudphone/
```

#### 部署到测试服务器

```bash
# 方法 1: 使用 Makefile 部署
DEPLOY_HOST=root@111.231.192.204 make deploy

# 方法 2: 手动部署
# 1. 本地构建
make build

# 2. 传输到服务器
rsync -avz --delete \
    -e "ssh -o StrictHostKeyChecking=no" \
    deploy/ root@111.231.192.204:/opt/cloudphone/

# 3. SSH 登录服务器启动服务
ssh root@111.231.192.204
cd /opt/cloudphone
docker-compose -f docker-compose.infra.yml up -d
docker-compose -f docker-compose.api.yml up -d
```

#### 常用运维命令（远程）

```bash
# 查看服务状态
ssh root@111.231.192.204 "cd /opt/cloudphone && docker-compose ps"

# 查看服务日志
ssh root@111.231.192.204 "cd /opt/cloudphone && docker-compose logs -f api-gateway"

# 重启服务
ssh root@111.231.192.204 "cd /opt/cloudphone && docker-compose restart api-gateway"

# 停止所有服务
ssh root@111.231.192.204 "cd /opt/cloudphone && docker-compose down"

# 更新代码并重启
rsync -avz --delete deploy/ root@111.231.192.204:/opt/cloudphone/
ssh root@111.231.192.204 "cd /opt/cloudphone && docker-compose up -d --build"
```

### 2.3 环境变量管理

#### 基础配置模板 (`deploy/.env.example`)

```bash
# ==================== 安全配置 (必须修改) ====================
JWT_SECRET=change-me-in-production-32-chars-min

# ==================== 数据库配置 ====================
MONGO_USERNAME=admin
MONGO_PASSWORD=change-me-in-production
MONGO_DATABASE=cloudphone
MONGO_URI=mongodb://admin:${MONGO_PASSWORD}@mongodb:27017/${MONGO_DATABASE}?authSource=admin

# ==================== Redis 配置 ====================
REDIS_PASSWORD=change-me-in-production
REDIS_URL=redis://:${REDIS_PASSWORD}@redis:6379/0

# ==================== NATS 配置 ====================
NATS_USER=admin
NATS_PASSWORD=change-me-in-production
NATS_URL=nats://${NATS_USER}:${NATS_PASSWORD}@nats:4222

# ==================== 存储配置 ====================
STORAGE_TYPE=minio
MINIO_ROOT_USER=admin
MINIO_ROOT_PASSWORD=change-me-in-production
MINIO_BUCKET=cloudphone
MINIO_ENDPOINT=minio:9000
MINIO_USE_SSL=false

# 腾讯云 COS (可选)
# COS_SECRET_ID=your-secret-id
# COS_SECRET_KEY=your-secret-key
# COS_REGION=ap-guangzhou
# COS_BUCKET=cloudphone-bucket

# ==================== 服务端口 ====================
FRONTEND_PORT=80
API_PORT=8080
STREAM_PORT=8081
NATS_PORT=4222
MINIO_API_PORT=9000
MINIO_CONSOLE_PORT=9001

# ==================== 日志配置 ====================
LOG_LEVEL=info              # debug, info, warn, error
LOG_FORMAT=json             # json, text

# ==================== 时区 ====================
TZ=Asia/Shanghai

# ==================== 监控配置 ====================
ENABLE_MONITORING=false
PROMETHEUS_PORT=9090
GRAFANA_PORT=3000
GRAFANA_USER=admin
GRAFANA_PASSWORD=change-me

# ==================== Agent 配置 ====================
AGENT_ID=agent-001
AGENT_NAME=Agent Node 1
ANDROID_MAX_DEVICES=50
```

### 2.4 不同环境的配置差异

| 配置项 | 开发环境 | 测试环境 | 生产环境 |
|--------|----------|----------|----------|
| LOG_LEVEL | debug | info | warn |
| JWT_SECRET | 开发密钥 | 测试密钥 | 生产密钥 (32+ 位) |
| 数据库密码 | 简单密码 | 较强密码 | 强密码 |
| 副本数 | 1 | 1-2 | 3+ |
| 资源限制 | 无限制 | 中等限制 | 严格限制 |

---

## 3. 构建系统

### 3.1 Makefile 指令

#### 构建命令

```bash
# 查看所有可用命令
make help

# 构建所有组件 (核心 + 微服务)
make build

# 仅构建核心组件
make build-core          # 等价于: make api stream frontend agent

# 仅构建微服务
make build-services      # auth-service device-service session-service event-processor scheduler

# 单独构建
make api                 # API Gateway
make stream              # Stream Server
make frontend            # Frontend
make agent               # Agent
make auth-service        # Auth Service
make device-service      # Device Service
make session-service     # Session Service
make event-processor     # Event Processor
make scheduler           # Scheduler

# 清理编译产物
make clean

# 下载依赖
make tidy-all            # 所有 Go 模块
```

#### 部署命令

```bash
# 部署到测试服务器
DEPLOY_HOST=root@111.231.192.204 make deploy

# 部署到生产服务器
DEPLOY_HOST=root@111.231.192.204 make deploy

# 分模块部署
DEPLOY_HOST=root@111.231.192.204 make deploy-infra      # 基础设施
DEPLOY_HOST=root@111.231.192.204 make deploy-api        # API 服务
DEPLOY_HOST=root@111.231.192.204 make deploy-services   # 微服务
DEPLOY_HOST=root@111.231.192.204 make deploy-agent      # Agent
```

### 3.2 构建参数

```makefile
# Alpine 兼容性构建参数
GO_BUILD_FLAGS = CGO_ENABLED=0 GOOS=linux GOARCH=amd64
GO_LDFLAGS = -ldflags="-w -s -extldflags '-static'"
```

### 3.3 构建产物

构建后的文件位于 `deploy/` 目录：

```
deploy/
├── api-gateway/
│   └── cloudphone-server       # API Gateway 二进制
├── stream-server/
│   └── stream-server           # Stream Server 二进制
├── frontend/
│   └── dist/                   # 前端静态资源
├── agent/                      # Agent 源码
├── auth-service/
│   └── auth-service            # Auth Service 二进制
├── device-service/
│   └── device-service          # Device Service 二进制
├── session-service/
│   └── session-service         # Session Service 二进制
├── event-processor/
│   └── event-processor         # Event Processor 二进制
└── scheduler/
    └── scheduler               # Scheduler 二进制
```

---

## 4. 容器化部署

### 4.1 Docker 镜像构建

#### 多阶段构建示例

```dockerfile
# api-gateway/Dockerfile

# Build stage
FROM golang:1.21-alpine AS builder

WORKDIR /app

# 安装依赖
RUN apk add --no-cache git ca-certificates tzdata

# 设置 Go 代理
ARG GOPROXY=https://goproxy.cn,direct
ENV GOPROXY=${GOPROXY}

# 复制依赖文件
COPY go.mod go.sum ./
RUN go mod download

# 复制源代码
COPY . .

# 构建
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /api-gateway ./cmd/server

# Runtime stage
FROM alpine:3.19

WORKDIR /app

# 安装运行时依赖
RUN apk add --no-cache ca-certificates tzdata

# 复制二进制文件
COPY --from=builder /api-gateway /app/

# 设置时区
ENV TZ=Asia/Shanghai

# 健康检查
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8080/health || exit 1

EXPOSE 8080
ENTRYPOINT ["/app/api-gateway"]
```

### 4.2 服务镜像列表

| 服务 | 基础镜像 | 说明 |
|------|----------|------|
| API Gateway | alpine:3.19 | Go 静态二进制 |
| Stream Server | alpine:3.19 | Go 静态二进制 |
| Frontend | nginx:alpine | 静态文件服务 |
| Agent | python:3.11-slim | Python 运行时 |
| Auth Service | alpine:3.19 | Go 静态二进制 |
| Device Service | alpine:3.19 | Go 静态二进制 |
| Session Service | alpine:3.19 | Go 静态二进制 |
| Event Processor | alpine:3.19 | Go 静态二进制 |
| Scheduler | alpine:3.19 | Go 静态二进制 |

---

## 5. 自动化部署

### 5.1 Docker Compose 部署模式

#### 模式 1: 单机简化版 (`docker-compose.simple.yml`)

适合开发测试环境：

```bash
cd deploy

# 启动所有服务
docker-compose -f docker-compose.simple.yml up -d

# 查看状态
docker-compose -f docker-compose.simple.yml ps

# 查看日志
docker-compose -f docker-compose.simple.yml logs -f
```

#### 模式 2: 分层部署

适合生产环境，按需部署：

```bash
# 1. 启动基础设施
docker-compose -f docker-compose.infra.yml up -d

# 2. 启动 API 服务
docker-compose -f docker-compose.api.yml up -d

# 3. 启动微服务 (可选)
docker-compose -f docker-compose.services.yml up -d

# 4. 启动 Agent (分布式节点)
docker-compose -f docker-compose.agent.yml up -d

# 5. 启动监控 (可选)
docker-compose -f docker-compose.monitor.yml up -d
```

### 5.2 Agent 分布式部署

Agent 仅需 3 个环境变量即可连接：

```bash
# 北京机房
docker run -d \
  --name cloudphone-agent \
  --privileged \
  --add-host host.docker.internal:host-gateway \
  -e AGENT_ID=agent-beijing-01 \
  -e AGENT_HOST=192.168.1.100 \
  -e NATS_URL='nats://admin:cloudphone123@111.231.192.204:4222' \
  -v /var/run/docker.sock:/var/run/docker.sock \
  cloudphone-agent:latest

# 上海机房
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

### 5.3 Stream Server 横向扩展

Stream Server 使用 JWT session_key，无状态设计：

```bash
# Stream Server 1
export SERVER_ID=stream-1
export ADVERTISE_HOST=111.231.192.204
export SERVER_PORT=8081
export NATS_URL=nats://111.231.192.204:4222
export JWT_SECRET=your-jwt-secret

docker-compose -f docker-compose.stream.yml up -d

# Stream Server 2 (横向扩展示例)
export SERVER_ID=stream-2
export ADVERTISE_HOST=111.231.192.204  # 多机部署时使用不同服务器 IP
# ... 其他配置同上
```

---

## 6. 运维监控

### 6.1 监控架构

```
┌─────────────────────────────────────────────────────────────────┐
│                          应用层                                  │
│  ┌───────────┐ ┌───────────┐ ┌───────────┐ ┌───────────┐       │
│  │ API GW    │ │ Stream    │ │ Agent     │ │ Services  │       │
│  │ :8080     │ │ :8081     │ │           │ │           │       │
│  └─────┬─────┘ └─────┬─────┘ └─────┬─────┘ └─────┬─────┘       │
│        │             │             │             │               │
│        │ /metrics    │ /metrics    │ heartbeat   │ /metrics      │
│        ▼             ▼             ▼             ▼               │
└────────┼─────────────┼─────────────┼─────────────┼───────────────┘
         │             │             │             │
         ▼             ▼             ▼             ▼
┌─────────────────────────────────────────────────────────────────┐
│                       Prometheus                                 │
│                      (指标采集)                                  │
│                         :9090                                    │
└─────────────────────────────┬───────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────────────┐
│                        Grafana                                   │
│                      (可视化展示)                                │
│                         :3000                                    │
└─────────────────────────────────────────────────────────────────┘
```

### 6.2 Prometheus 配置

```yaml
# deploy/configs/prometheus/prometheus.yml

global:
  scrape_interval: 15s
  evaluation_interval: 15s

scrape_configs:
  # API Gateway
  - job_name: 'api-gateway'
    static_configs:
      - targets: ['api-gateway:8080']
    metrics_path: /metrics

  # Stream Server
  - job_name: 'stream-server'
    static_configs:
      - targets: ['stream-server:8081']
    metrics_path: /metrics

  # NATS
  - job_name: 'nats'
    static_configs:
      - targets: ['nats:8222']

  # Redis (需要 redis_exporter)
  - job_name: 'redis'
    static_configs:
      - targets: ['redis-exporter:9121']

  # MongoDB (需要 mongodb_exporter)
  - job_name: 'mongodb'
    static_configs:
      - targets: ['mongodb-exporter:9216']

  # Node Exporter (系统指标)
  - job_name: 'node'
    static_configs:
      - targets: ['node-exporter:9100']
```

### 6.3 监控指标

#### 应用指标

| 指标 | 类型 | 说明 |
|------|------|------|
| `http_requests_total` | Counter | HTTP 请求总数 |
| `http_request_duration_seconds` | Histogram | 请求延迟分布 |
| `websocket_connections_total` | Gauge | WebSocket 连接数 |
| `agent_online_count` | Gauge | 在线 Agent 数量 |
| `device_running_count` | Gauge | 运行中设备数 |

#### 系统指标

| 指标 | 类型 | 说明 |
|------|------|------|
| `cpu_usage_percent` | Gauge | CPU 使用率 |
| `memory_usage_bytes` | Gauge | 内存使用量 |
| `disk_usage_percent` | Gauge | 磁盘使用率 |
| `network_bytes_total` | Counter | 网络流量 |

### 6.4 告警规则

```yaml
# prometheus/alerts.yml

groups:
  - name: cloudphone
    rules:
      # API 服务不可用
      - alert: APIServiceDown
        expr: up{job="api-gateway"} == 0
        for: 1m
        labels:
          severity: critical
        annotations:
          summary: "API 服务不可用"

      # 高错误率
      - alert: HighErrorRate
        expr: rate(http_requests_total{status=~"5.."}[5m]) > 0.05
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "API 错误率过高"

      # Agent 离线
      - alert: AgentOffline
        expr: agent_online_count < 3
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "Agent 数量不足"

      # 高内存使用
      - alert: HighMemoryUsage
        expr: memory_usage_bytes / memory_total_bytes > 0.9
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "内存使用率过高"
```

---

## 7. 日志管理

### 7.1 日志配置

#### 日志驱动配置 (`/etc/docker/daemon.json`)

```json
{
  "log-driver": "json-file",
  "log-opts": {
    "max-size": "100m",
    "max-file": "3",
    "labels": "com.docker.compose.service"
  }
}
```

### 7.2 日志查看

```bash
# 查看所有服务日志
docker-compose -f docker-compose.yml logs

# 查看特定服务日志
docker-compose -f docker-compose.yml logs -f api-gateway
docker logs -f cloudphone-api-gateway

# 查看最近 100 行
docker-compose -f docker-compose.yml --tail=100 logs agent

# 查看带时间戳的日志
docker-compose -f docker-compose.yml logs -t api-gateway
```

### 7.3 结构化日志

日志格式使用 JSON，便于解析和查询：

```json
{
  "level": "info",
  "ts": "2024-03-16T10:30:45.123Z",
  "caller": "api-gateway/main.go:45",
  "msg": "Request received",
  "method": "GET",
  "path": "/api/v1/devices",
  "status": 200,
  "duration_ms": 45,
  "trace_id": "abc123"
}
```

---

## 8. 故障排查指南

### 8.1 常见问题排查

| 问题 | 排查命令 | 解决方案 |
|------|----------|----------|
| 服务无法启动 | `docker logs <container>` | 检查配置文件、环境变量 |
| 端口占用 | `netstat -tlnp \| grep <port>` | 修改端口或停止占用进程 |
| 数据库连接失败 | `docker exec mongodb mongosh -u admin -p <pass>` | 检查密码、网络 |
| Agent 无法连接 NATS | `docker logs agent \| grep NATS` | 检查 NATS 地址、认证 |
| 磁盘空间不足 | `df -h` | 清理日志、扩展磁盘 |

### 8.2 健康检查脚本

```bash
#!/bin/bash
# deploy/scripts/health-check.sh

# 颜色定义
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

# 服务列表
SERVICES=(
    "mongodb:mongodb:27017"
    "redis:redis:6379"
    "nats:nats:4222"
    "api-gateway:api-gateway:8080"
    "stream-server:stream-server:8081"
)

echo "=================================="
echo "Cloud Phone System Health Check"
echo "=================================="
echo ""

healthy=0
unhealthy=0

for service in "${SERVICES[@]}"; do
    IFS=':' read -r name host port <<< "$service"

    if docker ps --format '{{.Names}}' | grep -q "cloudphone-${name}"; then
        status=$(docker inspect --format='{{.State.Health.Status}}' cloudphone-${name} 2>/dev/null || echo "unknown")
        case $status in
            healthy)
                echo -e "${GREEN}✓${NC} ${name}: ${status}"
                ((healthy++))
                ;;
            unhealthy)
                echo -e "${RED}✗${NC} ${name}: ${status}"
                ((unhealthy++))
                ;;
            *)
                echo -e "${YELLOW}?${NC} ${name}: ${status}"
                ;;
        esac
    else
        echo -e "${RED}✗${NC} ${name}: not running"
        ((unhealthy++))
    fi
done

echo ""
echo "Summary:"
echo "--------"
echo -e "Healthy:   ${GREEN}${healthy}${NC}"
echo -e "Unhealthy: ${RED}${unhealthy}${NC}"

if [ ${unhealthy} -gt 0 ]; then
    exit 1
fi
```

### 8.3 网络问题排查

```bash
# 检查容器网络
docker network inspect cloudphone_cloudphone-network

# 检查容器间连通性
docker exec cloudphone-api-gateway ping mongodb
docker exec cloudphone-api-gateway curl http://nats:8222/healthz

# 检查 NATS 连接
docker exec cloudphone-agent curl -v telnet://nats:4222
```

---

## 9. 备份与恢复

### 9.1 MongoDB 备份

```bash
# 备份
docker exec cloudphone-mongodb mongodump \
    -u admin \
    -p ${MONGO_PASSWORD} \
    -d cloudphone \
    -o /backup

# 从容器复制到主机
docker cp cloudphone-mongodb:/backup /opt/mongodb-backup

# 恢复
docker exec -i cloudphone-mongodb mongorestore \
    -u admin \
    -p ${MONGO_PASSWORD} \
    -d cloudphone \
    --drop < /opt/mongodb-backup/cloudphone
```

### 9.2 Redis 备份

```bash
# 触发 RDB 快照
docker exec cloudphone-redis redis-cli -a ${REDIS_PASSWORD} BGSAVE

# 复制 RDB 文件
docker cp cloudphone-redis:/data/dump.rdb /opt/redis-backup/

# 恢复
docker cp /opt/redis-backup/dump.rdb cloudphone-redis:/data/dump.rdb
docker-compose restart redis
```

### 9.3 MinIO 备份

```bash
# 使用 mc 工具
mc alias set minio http://localhost:9000 ${MINIO_ROOT_USER} ${MINIO_ROOT_PASSWORD}

# 同步到本地
mc mirror minio/cloudphone /opt/minio-backup/

# 恢复
mc mirror /opt/minio-backup/ minio/cloudphone
```

### 9.4 自动备份脚本

```bash
#!/bin/bash
# deploy/scripts/backup.sh

BACKUP_DIR="/opt/backup"
DATE=$(date +%Y%m%d_%H%M%S)

mkdir -p ${BACKUP_DIR}

# MongoDB 备份
docker exec cloudphone-mongodb mongodump \
    -u admin \
    -p ${MONGO_PASSWORD} \
    -d cloudphone \
    -o /backup/mongodb_${DATE}

# 复制到主机
docker cp cloudphone-mongodb:/backup/mongodb_${DATE} ${BACKUP_DIR}/

# 保留最近 7 天的备份
find ${BACKUP_DIR} -mtime +7 -type d -exec rm -rf {} \;
```

---

## 10. 安全加固

### 10.1 网络安全

```yaml
# 仅暴露必要端口
ports:
  - "${FRONTEND_PORT}:80"      # HTTP
  - "${STREAM_PORT}:8081"      # WebSocket
  - "${NATS_PORT}:4222"        # NATS (Agent 连接)

# 内部服务不对外暴露
# MongoDB, Redis 等仅在 Docker 网络内访问
```

### 10.2 容器安全

```yaml
# 使用非 root 用户运行
user: "1000:1000"

# 只读文件系统
read_only: true

# 限制能力
cap_drop:
  - ALL
cap_add:
  - NET_BIND_SERVICE

# 资源限制
deploy:
  resources:
    limits:
      cpus: '1'
      memory: 1G
    reservations:
      cpus: '0.5'
      memory: 512M
```

### 10.3 HTTPS 配置

```nginx
# nginx/conf.d/https.conf

server {
    listen 443 ssl http2;
    server_name your-domain.com;

    ssl_certificate /etc/nginx/ssl/cert.pem;
    ssl_certificate_key /etc/nginx/ssl/key.pem;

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

## 附录 A: 服务端口清单

| 端口 | 服务 | 说明 | 对外暴露 |
|------|------|------|----------|
| 80 | Nginx | HTTP 入口 | 是 |
| 443 | Nginx | HTTPS 入口 | 是 |
| 8080 | API Gateway | API 服务 | 否 |
| 8081 | Stream Server | WebSocket | 是 |
| 4222 | NATS | 消息队列 | 是 |
| 8222 | NATS | HTTP 监控 | 否 |
| 9000 | MinIO | 对象存储 API | 是 |
| 9001 | MinIO | 管理界面 | 可选 |
| 9090 | Prometheus | 监控 | 否 |
| 3000 | Grafana | 可视化 | 否 |
| 27017 | MongoDB | 数据库 | 否 |
| 6379 | Redis | 缓存 | 否 |

---

## 附录 B: 常用命令速查

```bash
# 构建
make build              # 构建所有
make build-core         # 构建核心组件
make build-services     # 构建微服务
make clean              # 清理编译产物

# 部署
DEPLOY_HOST=user@host make deploy
docker-compose -f docker-compose.infra.yml up -d
docker-compose -f docker-compose.api.yml up -d
docker-compose -f docker-compose.agent.yml up -d

# 服务管理
docker-compose ps
docker-compose logs -f [service]
docker-compose restart [service]
docker-compose down

# 健康检查
./deploy/scripts/health-check.sh
curl http://localhost:8080/health

# 备份恢复
./deploy/scripts/backup.sh
```

---

## 附录 C: 联系方式

- GitHub Issues: https://github.com/your-org/cloudphone/issues
- 文档中心: https://docs.cloudphone.example.com
- 技术支持: support@cloudphone.example.com
