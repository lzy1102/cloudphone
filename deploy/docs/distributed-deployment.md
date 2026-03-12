# Cloud Phone 分布式部署指南

## 架构概览

```
┌─────────────────────────────────────────────────────────────────────┐
│                       中央服务集群 (192.168.3.240)                   │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐                 │
│  │   NATS      │  │   MinIO     │  │  MongoDB    │                 │
│  │  (消息队列)  │  │   (存储)    │  │   (数据库)   │                 │
│  └──────┬──────┘  └──────┬──────┘  └──────┬──────┘                 │
│         │                │                │                        │
│         └────────────────┼────────────────┘                        │
│                          │                                         │
│  ┌───────────────────────┴───────────────────────┐                 │
│  │              API Gateway + Frontend            │                 │
│  │              (192.168.3.240:8080)              │                 │
│  └───────────────────────┬───────────────────────┘                 │
│                          │                                         │
│  ┌───────────────────────┴───────────────────────┐                 │
│  │              Stream Server                     │                 │
│  │              (192.168.3.240:8081)              │                 │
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
| `NATS_URL` | NATS 服务器地址 | `nats://192.168.3.240:4222` |

### 不需要的配置

| 变量 | 原因 |
|------|------|
| ~~`MINIO_ENDPOINT`~~ | 存储使用预签名 URL，通过命令传递 |
| ~~`STREAM_SERVER_URL`~~ | 推流地址通过命令传递 |
| ~~`API_GATEWAY_URL`~~ | 所有通信通过 NATS |

## 部署示例

### 中央节点 (192.168.3.240)

```bash
# 部署基础设施
make deploy-infra DEPLOY_HOST=root@192.168.3.240

# 部署 API 服务
make deploy-api DEPLOY_HOST=root@192.168.3.240
```

### Agent 节点 (分布式)

```bash
# 北京机房 (使用 docker-compose)
AGENT_ID=agent-beijing-01 \
AGENT_HOST=192.168.1.100 \
NATS_URL=nats://admin:cloudphone123@192.168.3.240:4222 \
docker-compose -f docker-compose.agent.standalone.yml up -d

# 上海机房
AGENT_ID=agent-shanghai-01 \
AGENT_HOST=192.168.2.100 \
NATS_URL=nats://admin:cloudphone123@192.168.3.240:4222 \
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
  -e NATS_URL='nats://admin:cloudphone123@192.168.3.240:4222' \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -p 8082:8080 \
  cloudphone-agent:latest

# 验证
docker logs cloudphone-agent | grep "NATS connected"
docker logs cloudphone-agent | grep "Agent registered"
curl http://localhost:8082/health
```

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
  "stream_url": "ws://192.168.3.240:8081/ws/agent",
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
| `docker-compose.infra.yml` | 基础设施 (NATS, MinIO, MongoDB) |
| `docker-compose.api.yml` | API 服务 (Gateway, Stream, Frontend) |
| `docker-compose.agent.yml` | Agent 集群模式 (同一 Docker 网络) |
| `docker-compose.agent.standalone.yml` | **Agent 独立模式 (分布式部署)** |

## 端口配置

| 服务 | 端口 | 说明 |
|------|------|------|
| NATS | 4222 | Agent 必须能访问 |
| API Gateway | 8080 | 用户访问 |
| Stream Server | 8081 | 用户 WebSocket / Agent 推流 |
| Agent | 8082 | 本地管理 API (可选) |

## 健康检查

```bash
# 检查 Agent 状态
curl http://192.168.1.100:8082/health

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
3. ✅ 健康检查正常: `{"status":"healthy","agent_id":"agent-test-01"}`

**跨机器部署命令:**
```bash
docker run -d \
  --name cloudphone-agent \
  --privileged \
  --add-host host.docker.internal:host-gateway \
  -e AGENT_ID=agent-beijing-01 \
  -e AGENT_HOST=192.168.1.100 \
  -e NATS_URL='nats://admin:cloudphone123@192.168.3.240:4222' \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -p 8082:8080 \
  cloudphone-agent:latest
```

**注意事项:**
- NATS 端口 4222 必须对外暴露 (在 `docker-compose.infra.yml` 中已配置)
- 使用 `--add-host host.docker.internal:host-gateway` 让容器能访问宿主机网络
- 如果 NATS 有认证，URL 格式为 `nats://user:password@host:port`

