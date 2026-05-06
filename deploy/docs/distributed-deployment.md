# Cloud Phone 分布式部署指南

## 架构概览

```
┌─────────────────────────────────────────────────────────────────────┐
│                       中央服务集群 (111.231.192.204)                   │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐                 │
│  │   NATS      │  │   MinIO     │  │  MongoDB    │                 │
│  │  (消息队列)  │  │   (存储)    │  │   (数据库)   │                 │
│  └──────┬──────┘  └──────┬──────┘  └──────┬──────┘                 │
│         │                │                │                        │
│         └────────────────┼────────────────┘                        │
│                          │                                         │
│  ┌───────────────────────┴───────────────────────┐                 │
│  │              API Gateway + Frontend            │                 │
│  │              (111.231.192.204:8080)              │                 │
│  └───────────────────────┬───────────────────────┘                 │
│                          │                                         │
│  ┌───────────────────────┴───────────────────────┐                 │
│  │              Stream Server                     │                 │
│  │              (111.231.192.204:8081)              │                 │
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

## Agent 通信架构

### Agent 只订阅 NATS，不需要预配置其他服务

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
│     │   ...                                                   │    │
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
│     - 设备状态变更、截图完成、备份完成等                            │
│                                                                     │
└─────────────────────────────────────────────────────────────────────┘
```

## Agent 配置

### 必需配置 (仅需 3 项)

| 变量 | 说明 | 示例 |
|------|------|------|
| `AGENT_ID` | Agent 唯一标识 | `agent-beijing-01` |
| `AGENT_HOST` | Agent 外部访问地址 (可选) | `192.168.1.100` |
| `NATS_URL` | NATS 服务器地址 | `nats://111.231.192.204:4222` |

### 不需要的配置

| 变量 | 原因 |
|------|------|
| ~~`MINIO_ENDPOINT`~~ | 存储使用预签名 URL，通过命令传递 |
| ~~`STREAM_SERVER_URL`~~ | 推流地址通过命令传递 |
| ~~`API_GATEWAY_URL`~~ | 所有通信通过 NATS |

## 部署示例

### 中央节点 (111.231.192.204)

```bash
# 部署基础设施
make deploy-infra DEPLOY_HOST=root@111.231.192.204

# 部署 API 服务
make deploy-api DEPLOY_HOST=root@111.231.192.204
```

### Agent 节点 (分布式)

```bash
# 北京机房 (使用 docker-compose)
AGENT_ID=agent-beijing-01 \
AGENT_HOST=192.168.1.100 \
NATS_URL=nats://admin:cloudphone123@111.231.192.204:4222 \
docker-compose -f docker-compose.agent.standalone.yml up -d

# 上海机房
AGENT_ID=agent-shanghai-01 \
AGENT_HOST=192.168.2.100 \
NATS_URL=nats://admin:cloudphone123@111.231.192.204:4222 \
docker-compose -f docker-compose.agent.standalone.yml up -d
```

**或者使用 docker run (已验证):**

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

# 验证
docker logs cloudphone-agent | grep "NATS connected"
docker logs cloudphone-agent | grep "Agent registered"
docker exec cloudphone-agent pgrep -f "python.*main.py"
```

> **注意**: Agent 是纯后台服务，无 HTTP 端口，只通过 NATS 通信。

## 命令数据流

### 截图命令示例

```
用户请求截图
    │
    ▼
API Gateway
    │ 1. 生成预签名上传 URL
    │ 2. 发送 NATS 命令
    ▼
NATS: command.agent-beijing-01.screenshot.capture
{
  "device_id": "device-001",
  "screenshot_id": "scr-xxx",
  "upload_url": "https://minio/bucket/scr-xxx.jpg?X-Amz-Signature=..."
}
    │
    ▼
Agent (北京)
    │ 1. 接收命令
    │ 2. 执行截图
    │ 3. PUT 到 upload_url (直接访问 MinIO)
    │ 4. 发布完成事件
    ▼
NATS: event.screenshot.completed
{
  "screenshot_id": "scr-xxx",
  "status": "completed"
}
```

### 推流命令示例

```
用户请求连接设备
    │
    ▼
API Gateway
    │ 1. 选择 Stream Server (负载均衡)
    │ 2. 生成 session_key (JWT)
    │ 3. 发送推流命令
    ▼
NATS: command.agent-beijing-01.stream.start
{
  "device_id": "device-001",
  "stream_url": "ws://111.231.192.204:8081/ws/agent",
  "session_key": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."
}
    │
    ▼
Agent (北京)
    │ 1. 接收命令
    │ 2. 连接 stream_url
    │ 3. 开始推流
```

## 部署文件

| 文件 | 用途 |
|------|------|
| `docker-compose.infra.yml` | 基础设施 (NATS, MinIO, MongoDB, Redis) |
| `docker-compose.api.yml` | API 服务 (Gateway, Stream Server, Frontend) |
| `docker-compose.agent.yml` | Agent (支持集群模式和独立部署) |

## Stream Server 构建与部署

Stream Server 是 Go 编写的无状态中转服务，需要先在服务器上用 Docker 构建二进制文件，再启动容器。

### 1. 上传源码到服务器

```bash
# 本地打包 (排除 .git 和 node_modules)
git archive --format=tar.gz -o deploy.tar.gz HEAD
scp deploy.tar.gz root@111.231.192.204:/opt/cloudphone-build/

# 服务器解压
ssh root@111.231.192.204 "mkdir -p /opt/cloudphone-build && cd /opt/cloudphone-build && tar xzf deploy.tar.gz"
```

### 2. Docker 构建二进制文件

```bash
# 在服务器上构建 Stream Server 镜像
cd /opt/cloudphone-build/api-gateway
docker build -f Dockerfile.stream -t stream-server-builder .

# 从镜像中提取二进制文件
mkdir -p /opt/cloudphone/stream-server
docker create --name extract-stream stream-server-builder:latest
docker cp extract-stream:/app/stream-server /opt/cloudphone/stream-server/stream-server
docker rm extract-stream
chmod +x /opt/cloudphone/stream-server/stream-server
```

### 3. 启动 Stream Server 容器

```bash
docker run -d \
  --name stream \
  --restart unless-stopped \
  --network cloudphone \
  -p 8081:8081 \
  -v /opt/cloudphone/stream-server/stream-server:/app/server:ro \
  -e SERVER_HOST=0.0.0.0 \
  -e SERVER_PORT=8081 \
  -e ADVERTISE_HOST=111.231.192.204 \
  -e REDIS_URL=redis://:VDa7XqODG1J3re0lHiu2l7O8@redis:6379/0 \
  -e NATS_URL=nats://admin:guZOJ6uEb1bm5Jw5YH59fE16@nats:4222 \
  -e JWT_SECRET=UerkqLVoGcXoHUQT7R8RpIbLIKy5bU4nvhGfkyQHMouClEfZ \
  -e LOG_LEVEL=info \
  alpine:latest /app/server
```

> **注意**: `ADVERTISE_HOST` 必须设置为服务器的公网 IP，这样 API Gateway 才能正确生成 WebSocket URL。

### 4. 验证 Stream Server

```bash
# 检查容器状态
docker ps | grep stream

# 查看日志，确认注册成功
docker logs stream | grep "Registered to service discovery"
# 预期输出: Registered to service discovery id="stream-xxx" address="111.231.192.204:8081"
```

## nginx 代理配置

浏览器通过 HTTPS 访问时，WebSocket 连接必须使用 `wss://` 协议。nginx 负责将 `/ws/` 路径的请求代理到 Stream Server。

### 关键配置 (default.conf)

```nginx
upstream stream_server {
    server stream:8081;   # Docker 容器名
    keepalive 32;
}

server {
    listen 443 ssl;

    # WebSocket 代理 - 用户和 Agent 都通过此路径连接 Stream Server
    location /ws/ {
        proxy_pass http://stream_server;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 86400s;
        proxy_send_timeout 86400s;
    }
}
```

### WebSocket 连接流程

```
浏览器 (HTTPS)                    nginx (443)              Stream Server (8081)
    │                                │                          │
    │  wss://111.231.192.204/ws/user │                          │
    │ ──────────────────────────────>│                          │
    │                                │  ws://stream:8081/ws/user│
    │                                │ ────────────────────────>│
    │                                │                          │
    │     WebSocket Upgrade          │     WebSocket Upgrade    │
    │ <──────────────────────────────│ <────────────────────────│
```

> **重要**: `upstream stream_server` 必须使用 Docker 容器名 `stream:8081`，不能使用公网 IP。确保 `stream` 容器与 `web` (nginx) 容器在同一个 Docker 网络 (`cloudphone`) 中。

## 端口配置

| 服务 | 端口 | 说明 |
|------|------|------|
| nginx (HTTPS) | 443 | 用户访问入口，代理 API 和 WebSocket |
| nginx (HTTP) | 80 | 自动跳转到 HTTPS |
| API Gateway | 8080 | REST API (nginx 内部代理) |
| Stream Server | 8081 | WebSocket 中转 (nginx 内部代理 + 直接暴露) |
| NATS | 4222 | Agent 必须能访问 |
| NATS Monitor | 8222 | NATS 监控面板 |
| MongoDB | 27017 | 数据库 |
| Redis | 6379 | 缓存/分布式锁 |
| MinIO API | 9000 | 对象存储 API (Agent 下载用) |
| MinIO Console | 9001 | MinIO 管理控制台 |
| Agent | - | 纯后台服务，无 HTTP 端口 |

## 健康检查

```bash
# 检查 Agent 进程
docker exec cloudphone-agent pgrep -f "python.*main.py"

# 检查 NATS 连接
docker logs cloudphone-agent-agent-beijing-01 | grep "NATS connected"

# 检查 Agent 注册
docker logs cloudphone-agent-agent-beijing-01 | grep "Agent registered"
```

## 验证结果 (2026-03-10)

独立 Agent 部署已验证成功:

**测试配置:**
- Agent ID: `agent-test-01`
- NATS URL: `nats://admin:cloudphone123@172.28.0.4:4222` (容器内网地址)

**验证结果:**
1. ✅ NATS 连接成功
2. ✅ Agent 注册到 MongoDB (`agents` 集合)
3. ✅ 进程运行正常

**跨机器部署命令:**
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

> **注意**: Agent 是纯后台服务，无 HTTP 端口，只通过 NATS 通信。

**注意事项:**
- NATS 端口 4222 必须对外暴露 (在 `docker-compose.infra.yml` 中已配置)
- 使用 `--add-host host.docker.internal:host-gateway` 让容器能访问宿主机网络
- 如果 NATS 有认证，URL 格式为 `nats://user:password@host:port`

## 生产环境要求

### KVM 硬件加速 (必需)

**生产环境必须支持 KVM (Kernel-based Virtual Machine)**，这是 Android 容器正常运行的关键。

#### 为什么需要 KVM

redroid (Remote Android) 容器依赖 KVM 进行硬件加速虚拟化。没有 KVM 时：

1. **网络问题**: Android 的 `netd` 服务在 QEMU 软件模拟模式下会反复崩溃
   - 症状: `init: Service 'netd' (pid XXXXX) received signal 6`
   - 导致: 容器内网络完全不可用

2. **性能问题**: QEMU 软件模拟性能极差，无法满足实时交互需求

3. **稳定性问题**: 多个 Android 系统服务在模拟模式下不稳定

#### KVM 检测方法

```bash
# 检查 KVM 支持
ls -la /dev/kvm
# 输出: crw-rw---- 1 root kvm 10, 232 Mar 19 10:00 /dev/kvm

# 检查 CPU 虚拟化支持
grep -E 'vmx|svm' /proc/cpuinfo
# Intel CPU: vmx
# AMD CPU: svm

# 检查 KVM 内核模块
lsmod | grep kvm
# kvm_intel 或 kvm_amd
```

#### Agent 自动检测

Agent 会在启动时自动检测 KVM 支持：

- **KVM 可用**: 使用内部网络模式，容器间直接通信
- **KVM 不可用**: 自动切换到 host 网络模式（仅用于开发/测试）

```python
# Agent 日志示例
INFO - KVM supported: /dev/kvm is accessible
# 或
WARNING - KVM not supported: /dev/kvm does not exist
INFO - Using host network mode for device xxx (no KVM)
```

#### 生产环境部署检查清单

- [ ] 服务器 CPU 支持虚拟化 (Intel VT-x / AMD-V)
- [ ] BIOS/UEFI 中已启用虚拟化
- [ ] KVM 内核模块已加载 (`kvm_intel` 或 `kvm_amd`)
- [ ] `/dev/kvm` 存在且可访问
- [ ] Docker 有权限访问 `/dev/kvm`

#### 云服务器选择

| 云服务商 | 支持 KVM 的实例类型 |
|----------|---------------------|
| AWS | 所有 EC2 实例 (默认支持) |
| 阿里云 | 通用型 g7, 计算型 c7, 内存型 r7 |
| 腾讯云 | 标准型 S5/S6, 计算型 C5/C6 |
| 华为云 | 通用计算增强型 C6 |

> **注意**: 某些廉价 VPS 或容器化 PaaS 平台可能不支持嵌套虚拟化，无法运行 redroid。

### 非 KVM 环境 (开发/测试)

如果没有 KVM 支持，Agent 会自动使用 host 网络模式：

- Android 容器使用 `--network host`
- ADB 通过 `host.docker.internal:5555` 连接
- 功能受限，仅用于功能测试，不适用于生产

## 常见问题排查

### 1. Agent NATS 认证失败

**症状**: Agent 日志显示 `nats: 'Authorization Violation'`

**原因**: NATS_URL 没有包含正确的认证信息

**解决方案**:
```bash
# 错误配置
NATS_URL=nats://nats:4222

# 正确配置 (必须包含用户名密码)
NATS_URL=nats://admin:cloudphone123@nats:4222
```

### 2. 创建设备时 "Agent 不可用"

**症状**: API 返回 `{"code": 3007, "message": "Agent 不可用"}`

**原因**: Agent 数据库记录缺少 `labels.platform` 字段

**解决方案**:
```bash
# 检查 Agent labels
docker exec mongodb mongo cloudphone -u admin -p cloudphone123 --authenticationDatabase admin \
  --quiet --eval 'db.agents.find({}, {agent_id: 1, labels: 1}).pretty()'

# 如果 labels 为空，手动更新
docker exec mongodb mongo cloudphone -u admin -p cloudphone123 --authenticationDatabase admin \
  --quiet --eval 'db.agents.updateMany({}, {$set: {labels: {platform: "android"}}})'
```

**永久解决**: 使用更新后的 `deploy/mongodb/init.js`，会自动创建带 labels 的 Agent 记录。

### 3. 登录 API 返回 "参数错误"

**症状**: 登录时返回 `Key: 'LoginRequest.Email' Error:Field validation for 'Email' failed on the 'required' tag`

**原因**: 使用了 `username` 字段而不是 `email`

**正确请求**:
```bash
# 正确 ✅
curl -X POST http://localhost/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"admin@cloudphone.local","password":"Admin@123"}'

# 错误 ❌
curl -X POST http://localhost/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"Admin@123"}'
```

### 4. Android 容器启动导致服务器崩溃

**症状**: 启动 Android 设备时服务器无响应/重启

**可能原因**:
1. 内存不足 - Android 容器启动时内存峰值可达 4-6GB
2. 资源限制未设置 - 没有限制并发设备数
3. redroid 镜像不存在 - Docker 拉取失败

**预防措施**:

```bash
# 1. 根据 RAM 计算最大设备数
# 公式: RAM_GB / 4GB = 设备数 (保守)
# 例如: 16GB RAM -> 3 设备

# 2. 设置环境变量
ANDROID_MAX_DEVICES=3

# 3. 增加 Swap (至少 8GB)
fallocate -l 8G /swap.img
chmod 600 /swap.img
mkswap /swap.img
swapon /swap.img

# 4. 添加内存监控 cron
echo '*/5 * * * * /usr/local/bin/memory_monitor.sh' | crontab -
```

### 5. 默认账户信息

MongoDB init.js 会创建以下默认账户:

| 用户名 | 邮箱 | 密码 | 角色 |
|--------|------|------|------|
| admin | admin@cloudphone.local | Admin@123 | super_admin |
| operator | operator@cloudphone.local | Admin@123 | admin |
| user | user@cloudphone.local | Admin@123 | user |
| trial | trial@cloudphone.local | Admin@123 | trial |

> **注意**: 生产环境请务必修改这些默认密码！


