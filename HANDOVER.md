# 云手机项目交接文档

> 最后更新: 2026-05-13 | 仓库: `github.com:lzy1102/cloudphone.git` | 分支: `main`

---

## 一、项目概述

云手机系统是一套完整的 Android 云端运行解决方案，用户通过浏览器远程控制云端 Android 设备，支持实时推流、自动化操作、备份恢复、代理配置等功能。

### 技术栈

| 层级 | 技术 |
|------|------|
| 前端 | Vue 3 + TypeScript + Pinia + Element Plus + WebCodecs |
| API Gateway | Go 1.24 + Gin + NATS + MongoDB Driver |
| Stream Server | Go 1.24 (独立二进制，无状态中转) |
| Agent | Python 3.11 + asyncio + docker-py + scrcpy |
| 数据库 | MongoDB 7 |
| 消息队列 | NATS JetStream |
| 对象存储 | MinIO |
| 缓存 | Redis 7 |
| 容器运行时 | Docker + redroid (Android 12) |
| 推流 | scrcpy-server → H.264 → WebSocket → WebCodecs |

### 核心架构

```
浏览器 ←WebSocket→ Stream Server ←WebSocket→ Agent → scrcpy → redroid容器
                         ↑
API Gateway ←NATS→ Agent (控制平面)
     ↓
MongoDB / Redis / MinIO
```

**关键设计**:
- 控制平面 (NATS) 与数据平面 (WebSocket) 分离
- Stream Server 无状态中转，JWT session_key 验证，可横向扩展
- Agent 主动出站 WebSocket，无需开放入站端口，可部署在 NAT 后
- Agent 仅通过 NATS 通信，不直连 MongoDB/Redis/MinIO

---

## 二、服务器与部署拓扑

### 2.1 主服务器 (111.231.192.204)

运行所有基础设施和应用服务:

| 服务 | 容器名 | 端口 | 说明 |
|------|--------|------|------|
| MongoDB | mongodb | 27017 | 数据库 |
| Redis | redis | 6379 | 缓存/分布式锁 |
| NATS | nats | 4222/8222 | 消息队列 (JetStream) |
| MinIO | minio | 9000/9001 | 对象存储 |
| API Gateway | api | 8080 | REST API |
| Stream Server | stream | 8081 | 视频流中转 |
| Frontend | web | 80/443 | Nginx 托管 |

**部署目录**: `/opt/cloudphone/`
**Docker Compose 文件**:
- `docker-compose.infra.yml` — 基础设施 (MongoDB, Redis, NATS, MinIO)
- `docker-compose.api.yml` — 应用服务 (API, Stream, Frontend)
- `docker-compose.agent.yml` — Agent 节点

**启动顺序**:
```bash
cd /opt/cloudphone
docker-compose -f docker-compose.infra.yml up -d   # 先启动基础设施
docker-compose -f docker-compose.api.yml up -d      # 再启动应用
```

### 2.2 Agent 服务器 1 (192.168.3.60)

| 属性 | 值 |
|------|------|
| IP | 192.168.3.60 |
| SSH | `ssh root@192.168.3.60` |
| Agent ID | agent-001 |
| 平台 | x86_64 Linux |
| KVM | 支持 |
| GPU | 无 (软编码) |

### 2.3 Agent 服务器 2 (192.168.3.117)

| 属性 | 值 |
|------|------|
| IP | 192.168.3.117 |
| SSH | 需通过 3.60 跳转: `ssh root@3.60` → `sshpass -p myt ssh user@3.117` |
| Agent ID | agent-arm-001 |
| 平台 | ARM64 (RK3588) |
| KVM | 不支持 |
| GPU | Mali-G610 (必须用 `gpu_mode=guest`) |

**3.117 特殊配置**:
- Binder 设备: RK3588 内核未启用 `CONFIG_ANDROID_BINDERFS`，只有 `/dev/binder1..36`，需 `--device` 映射
- GPU 模式: Mali GPU 不兼容 `gpu_mode=host`，必须用 `gpu_mode=guest` (VirGL)
- sudo 密码: `myt`
- Agent 部署目录: `/home/user/cloudphone-agent/`

**3.117 Agent 启动命令**:
```bash
cd /home/user/cloudphone-agent
AGENT_ID=agent-arm-001 \
NATS_URL=nats://admin:guZOJ6uEb1bm5Jw5YH59fE16@111.231.192.204:4222 \
ANDROID_USE_KVM=false \
ANDROID_GPU_MODE=guest \
docker-compose -f docker-compose.agent.yml up -d
```

---

## 三、关键凭据

| 服务 | 地址/凭据 |
|------|----------|
| MongoDB | `mongodb://admin:kSdjgowp5Tx8XLscCdzTTFsd@mongodb:27017/cloudphone?authSource=admin` |
| Redis | `redis://:VDa7XqODG1J3re0lHiu2l7O8@redis:6379/0` |
| NATS | `nats://admin:guZOJ6uEb1bm5Jw5YH59fE16@nats:4222` |
| MinIO | Endpoint: `minio:9000`, External: `http://111.231.192.204:9000`, Key: `minioadmin` / `9RreFxgGwTcJnDkgi9c3OUAt` |
| JWT Secret | `UerkqLVoGcXoHUQT7R8RpIbLIKy5bU4nvhGfkyQHMouClEfZ` |
| 3.117 SSH | User: `user`, Password: `myt`, sudo: `myt` |

---

## 四、代码仓库结构

```
cloudphone/
├── agent/                    # Python Agent (设备管理核心)
│   ├── container/
│   │   ├── android_manager.py  # ★ Android 容器生命周期管理 (redroid)
│   │   ├── port_manager.py     # ADB/Stream 端口分配
│   │   └── adb_client.py       # ADB 通信
│   ├── core/
│   │   ├── command_handler.py  # ★ NATS 命令处理 (start/stop/restart)
│   │   ├── device_manager.py   # 设备状态机
│   │   ├── agent_registry.py   # Agent 注册/心跳
│   │   ├── nats_client.py      # NATS 连接管理
│   │   └── config.py           # Agent 配置 + labels 检测
│   ├── stream/
│   │   ├── scrcpy.py           # scrcpy-server 启动/帧解析
│   │   ├── unified_stream.py   # 统一推流管理
│   │   └── websocket_handler.py# WebSocket 出站连接
│   ├── control/               # 输入控制、文件管理、应用管理
│   ├── automation/             # 自动化脚本引擎
│   └── ios/                   # iOS 虚拟化 (实验性)
│
├── api-gateway/               # Go API Gateway
│   ├── cmd/server/main.go     # ★ API Gateway 入口 (NATS 订阅、路由初始化)
│   ├── cmd/stream/main.go     # Stream Server 入口
│   ├── internal/
│   │   ├── handler/           # HTTP Handler 层
│   │   ├── service/
│   │   │   ├── device_lifecycle_service.go  # ★ 设备创建/启动/停止核心逻辑
│   │   │   ├── agent_service.go             # ★ Agent 调度/选择
│   │   │   ├── interfaces.go                # 服务接口定义
│   │   │   └── ...
│   │   ├── router/router.go   # ★ 路由定义 (权限分组)
│   │   ├── model/             # 数据模型
│   │   └── repository/        # MongoDB 数据访问
│   └── pkg/
│       ├── agent/client.go    # ★ NATS Agent 客户端 (DeviceResponse 含 Success)
│       ├── scheduler/         # ★ 调度器 (4种策略)
│       ├── mq/nats.go         # NATS 连接管理
│       └── ...
│
├── frontend/                  # Vue 3 前端
│   ├── src/
│   │   ├── api/
│   │   │   ├── agent.ts       # ★ Agent API (新增)
│   │   │   ├── device.ts      # 设备 API (含 agent_id)
│   │   │   └── ...
│   │   ├── views/device/
│   │   │   └── index.vue      # ★ 设备管理页 (含 Agent 选择器)
│   │   └── ...
│   └── ...
│
├── deploy/                    # 部署配置
│   ├── docker-compose.infra.yml
│   ├── docker-compose.api.yml
│   ├── docker-compose.agent.yml
│   ├── nginx/                 # Nginx 配置
│   ├── mongodb/init.js        # MongoDB 初始化 (默认用户)
│   └── scripts/               # 部署/运维脚本
│
└── docs/                      # 项目文档
    ├── ARCHITECTURE.md        # 架构设计
    ├── API.md                 # API 文档
    ├── DEPLOYMENT.md          # 部署文档
    └── frontend.md            # 前端文档
```

---

## 五、核心流程

### 5.1 设备创建流程

```
前端 POST /devices (name, agent_id?, config)
  → API Gateway CreateDevice()
    → 如果指定 agent_id: 验证 Agent 存在+在线 → 直接使用
    → 如果未指定: AgentService.SelectBestAgentWithLabels()
      → 过滤: online + 心跳未超时 + 未满容量 + labels 匹配
      → 评分: 按 scheduler 策略 (默认 resource_aware)
      → 选择: 最高分 Agent
    → NATS command.{agent_id}.device.create
    → Agent android_manager.create_device()
      → docker run redroid (含 binder/gpu 检测)
    → 返回 DeviceResponse {success, device_id, container_id, ...}
    → 如果 !success: 设备状态设为 error
    → 存入 MongoDB
```

### 5.2 Agent 调度策略

| 策略 | 代码 | 说明 |
|------|------|------|
| 资源感知 | `resource_aware` | **默认**，综合 CPU/内存/设备数评分 |
| 最少设备 | `least_devices` | 运行设备数最少 |
| 轮询 | `round_robin` | 顺序轮流 |
| 加权 | `weighted` | 按权重比例 |

### 5.3 视频推流流程

```
redroid → scrcpy-server (H.264) → Agent (帧解析)
  → WebSocket 出站 → Stream Server (中转)
  → WebSocket → 浏览器 (WebCodecs 解码渲染)
```

### 5.4 Agent 注册与心跳

```
Agent 启动 → NATS publish agent.register → API Gateway 订阅 → 存入 MongoDB
Agent 每 30s → NATS publish agent.heartbeat → API Gateway 更新 last_heartbeat
Agent 停止 → NATS publish agent.unregister
```

---

## 六、部署与更新操作

### 6.1 更新 API Gateway

```bash
# 本地构建 (Windows)
cd d:\project\android\cloudphone
tar -czf api-gateway-src.tar.gz -C api-gateway .

# 上传到主服务器
scp api-gateway-src.tar.gz root@111.231.192.204:/opt/cloudphone/

# 远程重建
ssh root@111.231.192.204
cd /opt/cloudphone
tar -xzf api-gateway-src.tar.gz -C api-gateway/
docker-compose -f docker-compose.api.yml build api-gateway
docker-compose -f docker-compose.api.yml up -d api-gateway

# 查看日志
docker logs -f api --tail 100
```

### 6.2 更新 Agent (3.60 x86)

```bash
# 本地打包
tar -czf agent-src.tar.gz -C agent .

# 上传
scp agent-src.tar.gz root@192.168.3.60:/opt/cloudphone/

# 远程重建
ssh root@192.168.3.60
cd /opt/cloudphone
tar -xzf agent-src.tar.gz -C agent/
docker-compose -f docker-compose.agent.yml build
AGENT_ID=agent-001 docker-compose -f docker-compose.agent.yml up -d
```

### 6.3 更新 Agent (3.117 ARM)

```bash
# ⚠️ 注意: PowerShell 传输文件时 UTF-8 BOM 会损坏文件!
# 使用 Python 脚本处理 base64 编码传输，或直接在 3.60 上中转

# 方法1: 通过 3.60 中转
scp agent-src.tar.gz root@192.168.3.60:/tmp/
ssh root@192.168.3.60 "scp /tmp/agent-src.tar.gz user@192.168.3.117:/home/user/cloudphone-agent/"

# 方法2: 在 3.117 上直接重建
ssh root@192.168.3.60  # 先跳到 3.60
sshpass -p myt ssh user@192.168.3.117
cd /home/user/cloudphone-agent
tar -xzf agent-src.tar.gz
echo myt | sudo -S docker-compose -f docker-compose.agent.yml build
AGENT_ID=agent-arm-001 NATS_URL=nats://admin:guZOJ6uEb1bm5Jw5YH59fE16@111.231.192.204:4222 \
ANDROID_USE_KVM=false ANDROID_GPU_MODE=guest \
echo myt | sudo -S docker-compose -f docker-compose.agent.yml up -d
```

### 6.4 更新前端

```bash
# 本地构建
cd d:\project\android\cloudphone\frontend
npm run build

# 上传 dist
scp -r dist root@111.231.192.204:/opt/cloudphone/frontend/dist

# 重启 Nginx 容器
ssh root@111.231.192.204
docker restart web
```

### 6.5 常用排查命令

```bash
# 查看所有容器状态
docker ps -a

# 查看 API Gateway 日志
docker logs -f api --tail 200

# 查看 Agent 日志
docker logs -f agent-001 --tail 200      # 3.60
docker logs -f agent-arm-001 --tail 200  # 3.117

# 检查 NATS 连接和订阅
curl -s http://111.231.192.204:8222/connz?subs=true | python3 -m json.tool

# 检查 Agent 心跳
docker exec mongodb mongosh cloudphone -u admin -p kSdjgowp5Tx8XLscCdzTTFsd \
  --authenticationDatabase admin --quiet \
  --eval 'db.agents.find({},{agent_id:1,status:1,last_heartbeat:1,_id:0}).toArray()'

# 检查设备状态
docker exec mongodb mongosh cloudphone -u admin -p kSdjgowp5Tx8XLscCdzTTFsd \
  --authenticationDatabase admin --quiet \
  --eval 'db.devices.find({},{device_id:1,name:1,status:1,agent_id:1,_id:0}).toArray()'

# 测试 API
curl -s http://111.231.192.204:8080/health
```

---

## 七、近期完成的变更 (最近 5 次 commit)

| Commit | 说明 | 涉及模块 |
|--------|------|----------|
| `8dc6790` | 新增项目交接文档 | docs |
| `6d447a4` | 更新 API/架构/前端文档 | docs |
| `34c4975` | 前端设备创建对话框增加 Agent 选择器 | frontend, api-gateway/router |
| `183a1dd` | 修复设备生命周期管理三个关键 Bug | api-gateway, agent |
| `e13b299` | Agent 增加 Binder 设备映射和 Mali GPU 检测 | agent |
| `1ab6d23` | NATS 连接共享和重连韧性增强 | api-gateway, agent |

### Bug 修复详情 (183a1dd)

1. **agent_id 路由**: `CreateDeviceRequest` 新增 `agent_id` 字段，指定时跳过自动调度直接使用
2. **StartDevice 状态误报**: `StartDevice` 现在检查 Agent 返回的 `Success` 字段，失败时设为 `error` 状态
3. **_handle_device_start 返回值**: Agent 端 start/stop/restart handler 现在检查设备状态，失败返回 `success: False`

### 前端 Agent 选择器 (34c4975)

- 新增 `frontend/src/api/agent.ts` — Agent API 模块
- `device.ts` 增加 `agent_id` 字段
- `device/index.vue` 创建设备对话框增加节点选择下拉框
- `router.go` 开放 `/api/v1/agents` 给普通用户

### ARM 服务器适配 (e13b299)

- `android_manager.py` 自动检测 Binder 设备映射 (`/dev/binder1..36`)
- 自动检测 Mali GPU 并切换 `gpu_mode=guest`
- `config.py` 增加 `get_labels()` 返回 `platform` 和 `kvm_supported`

### 浏览器后台 session 过期修复

- `stream_session_handler.go`: `RefreshDeviceLock` TTL 从 30s 延长到 120s
- `DeviceStreamPlayer.vue`: 增加 `visibilitychange` 监听，切回前台立即刷新 session
- `DeviceStreamPlayer.vue`: 定时刷新遇到 `session expired` 自动触发重连
- 所有 Dockerfile: Alpine apk 和 npm 使用阿里云/淘宝镜像源

---

## 八、已知问题与待办

### 🔴 高优先级

| # | 问题 | 说明 | 位置 |
|---|------|------|------|
| 1 | **同宿主机多 redroid 容器 VirGL 冲突** | 第二个容器 SurfaceFlinger 崩溃 "no suitable EGLConfig found"，疑似 VirGL 资源竞争 | agent/container/android_manager.py |
| 2 | **3.117 Agent 部署流程繁琐** | 需通过 3.60 跳转，PowerShell BOM 问题，sudo 权限限制 | 部署流程 |

### 🟢 已修复

| # | 问题 | 修复方案 | 相关文件 |
|---|------|----------|----------|
| 3 | **浏览器后台 session 过期报错** | TTL 延长到 120s + visibilitychange 监听 + 自动重连 | `stream_session_handler.go`, `DeviceStreamPlayer.vue` |
| 4 | **Docker 构建国外源慢/失败** | Alpine 使用阿里云源，npm 使用淘宝源 | 所有 `Dockerfile` |
| 5 | **视频画面卡住但流继续推送** | 页面从后台切回时，先 `flushPendingFrame()` 再延迟请求关键帧，修复 RAF 状态不一致 | `player.ts` (`VideoStreamPlayer._bindVisibilityChange`) |
| 6 | **设备列表页无法编辑设备名称** | 设备列表页缺少编辑按钮，只能在详情页编辑；已在列表页操作列添加编辑按钮和对话框 | `frontend/src/views/device/index.vue` |
| 7 | **设备最后活跃时间显示为 0001-01-01** | 创建设备时未初始化 `LastActive` 字段，启动/重启时也未更新；已修复为创建时初始化为当前时间，启动和重启时更新 | `api-gateway/internal/service/device_lifecycle_service.go` |

### 🟡 中优先级

| # | 问题 | 说明 | 位置 |
|---|------|------|------|
| 8 | **iOS 虚拟化模块未完成** | `agent/ios/` 和 `ios-vm-manager/` 仅有框架代码 | agent/ios/, ios-vm-manager/ |
| 9 | **deploy/agent/ 与 agent/ 代码重复** | deploy 目录下有一份 Agent 代码副本，未同步 | deploy/agent/ |
| 10 | **api-gateway-src.tar.gz 未清理** | 项目根目录有两个部署临时文件 | 根目录 |

### 🟢 低优先级

| # | 问题 | 说明 | 位置 |
|---|------|------|------|
| 11 | **Agent 测试覆盖率不足** | 部分 handler 和 manager 缺少单元测试 | agent/tests/ |
| 12 | **前端 dist.tar.gz 残留** | frontend 目录下有构建产物 | frontend/ |
| 13 | **旧微服务残留** | auth-service/, device-service/, event-processor/, scheduler/, session-service/ 为早期微服务架构残留，当前已合并到 api-gateway | 根目录 |

---

## 九、开发环境

### 本地环境 (Windows)

| 工具 | 路径 |
|------|------|
| Git | `C:\Program Files\Git\cmd\git.exe` |
| SSH | `C:\Windows\System32\OpenSSH\ssh.exe` |
| Node | 前端构建用 |
| Go 1.24 | API Gateway 构建 (Docker 内) |
| Python 3.11 | Agent 运行 (Docker 内) |

### PowerShell 注意事项

- PowerShell 的 `&&` 不是有效语句分隔符，用 `;` 代替
- PowerShell 的 `curl` 是 `Invoke-WebRequest` 别名，不是真正的 curl
- PowerShell 写文件默认带 UTF-8 BOM，会损坏二进制/base64 文件传输
- SSH 嵌套引号在 PowerShell 中极易出错，复杂命令建议写脚本文件

---

## 十、关键文件速查

| 需求 | 文件 |
|------|------|
| 修改设备创建逻辑 | `api-gateway/internal/service/device_lifecycle_service.go` |
| 修改 Agent 调度策略 | `api-gateway/pkg/scheduler/scheduler.go` |
| 修改 Agent 选择逻辑 | `api-gateway/internal/service/agent_service.go` |
| 修改 Android 容器管理 | `agent/container/android_manager.py` |
| 修改 NATS 命令处理 | `agent/core/command_handler.py` |
| 修改路由/权限 | `api-gateway/internal/router/router.go` |
| 修改前端设备页面 | `frontend/src/views/device/index.vue` |
| 修改前端 API 层 | `frontend/src/api/device.ts`, `frontend/src/api/agent.ts` |
| 修改部署配置 | `deploy/docker-compose.*.yml` |
| 修改 Nginx 配置 | `deploy/nginx/nginx.conf` |
| 修改 MongoDB 初始化 | `deploy/mongodb/init.js` |
