# 云手机系统 (CloudPhone)

一套完整的云手机解决方案，支持通过浏览器实时控制和自动化操作云端 Android 设备。

## 功能特性

- **实时控制**: 网页端实时查看和控制云手机，延迟 < 50ms
- **文字输入**: 支持英文、中文输入，键盘按键映射
- **剪贴板同步**: 电脑与云手机之间双向同步剪贴板
- **代理池管理**: 批量导入代理，按设备分配，状态监控
- **多版本支持**: Android 10/11/12/13/14 多版本可选
- **自动化操作**: 支持 Python 脚本自动化（刷视频、自动任务等）
- **多租户支持**: 支持多用户、多 Agent 扩展
- **备份恢复**: 容器快照备份与快速恢复
- **GPU 加速**: 支持 NVIDIA GPU 硬件编解码

## 技术栈

| 组件 | 技术 |
|-----|------|
| 前端 | Vue 3 + TypeScript + WebCodecs |
| 后端 | Golang + Gin + NATS |
| Agent | Python 3.11+ + asyncio + Airtest |
| 数据库 | MongoDB |
| 缓存/锁 | Redis |
| 存储 | MinIO (S3 兼容) |
| 消息队列 | NATS JetStream |
| Android 容器 | redroid (Android 10-14) |
| 推流 | scrcpy-server + WebSocket |
| 控制 | scrcpy control protocol |

## 快速开始

### 环境要求

- Docker 24.0+
- Docker Compose 2.20+
- 8+ 核 CPU
- 32+ GB 内存
- Linux 内核 5.0+ (推荐 5.10+)
- **KVM 支持** (生产环境必需) - 用于 Android 容器硬件加速

> **⚠️ KVM 说明**: 生产环境必须支持 KVM (`/dev/kvm` 存在且可访问)。没有 KVM 时，Android 网络服务会崩溃，仅能用于功能测试。详见 [分布式部署文档](deploy/docs/distributed-deployment.md#生产环境要求)。

### 支持的 Android 版本

| 版本 | 镜像 | 状态 | 推荐 |
|-----|------|------|------|
| Android 10 | `redroid/redroid:10.0.0_64only-latest` | 稳定 | 兼容老旧应用 |
| Android 11 | `redroid/redroid:11.0.0_64only-latest` | 稳定 | ✅ 推荐 |
| Android 12 | `redroid/redroid:12.0.0_64only-latest` | 稳定 | ✅ 推荐 |
| Android 13 | `redroid/redroid:13.0.0_64only-latest` | 稳定 | 新特性 |
| Android 14 | `redroid/redroid:14.0.0_64only-latest` | 最新 | 测试用 |

### 安装步骤

```bash
# 克隆项目
git clone https://github.com/your-org/cloudphone.git
cd cloudphone

# 配置环境变量
cp .env.example .env
vim .env

# 启动服务
docker-compose up -d

# 访问前端
open http://localhost:3000
```

### 创建第一个设备

```bash
# 注册用户
curl -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"username":"test","email":"test@example.com","password":"Password123!"}'

# 登录获取 Token
curl -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"test","password":"Password123!"}'

# 创建设备
curl -X POST http://localhost:8080/api/v1/devices \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "My Device",
    "android_version": "12",
    "config": {"width": 1080, "height": 2340}
  }'
```

### Android 版本选择

```bash
# 创建 Android 11 设备
curl -X POST http://localhost:8080/api/v1/devices \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"name":"Android 11 Device","android_version":"11"}'

# 创建 Android 14 设备（最新）
curl -X POST http://localhost:8080/api/v1/devices \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"name":"Android 14 Device","android_version":"14"}'
```

## 项目结构

```
cloudphone/
├── frontend/           # Vue 3 前端
├── api-gateway/        # Go 后端
│   ├── cmd/server/     # API Gateway (:8080)
│   ├── cmd/stream/     # Stream Server (:8081)
│   └── internal/       # 业务逻辑
├── agent/              # Python Agent (NATS-only, 无HTTP)
│   ├── stream/         # scrcpy 推流
│   ├── control/        # 输入控制
│   ├── container/      # Android 容器管理
│   └── core/           # NATS 通信、配置
├── event-processor/    # 事件处理服务 (:8083)
├── scheduler/          # 定时任务服务 (:8084)
├── docs/               # 文档
└── deploy/             # 部署配置
    └── docker-compose.*.yml
```

## 架构图

```
┌─────────────┐                                          ┌─────────────────────────────┐
│   Browser   │                                          │      中央服务集群            │
│  (Vue 3)    │                                          │  ┌───────┐   ┌───────────┐  │
└──────┬──────┘                                          │  │ NATS  │   │API Gateway│  │
       │                                                 │  │:4222 │   │  :8080    │  │
       │ HTTPS                                           │  └───┬──┘   └─────┬─────┘  │
       │ REST API + WebSocket                            │      │            │        │
       ▼                                                 │      │            │        │
┌──────────────────┐                                     │      │  REST API  │        │
│  nginx (443)     │                                     │      ▼            ▼        │
│  /api/ → Gateway │                                     │  ┌─────────────────────┐   │
│  /ws/  → Stream  │                                     │  │   Agent Node        │   │
└──────┬───────────┘                                     │  │   (分布式部署)       │   │
       │                                                 │  │   - NATS: 命令订阅   │   │
       │ wss:// → ws:// (代理)                            │  │   - 无 HTTP 服务     │   │
       ▼                                                 │  │   - WebSocket 出站   │   │
┌──────────────────┐                                     │  └─────────────────────┘   │
│  Stream Server   │◄────────────────────────────────────┤                            │
│    :8081         │       NATS (注册/心跳/命令)          │  ┌──────┐ ┌──────┐ ┌─────┐ │
│ (无状态中转)     │                                     │  │MongoDB│ │Redis │ │MinIO│ │
└────────┬─────────┘                                     │  └──────┘ └──────┘ └─────┘ │
         │                                               │                            │
         │ WebSocket                                     │                            │
         │ (JWT session_key)                             │                            │
         ▼                                               │                            │
┌──────────────────┐                                     │                            │
│  Agent Node      │◄────── NATS 命令                    │                            │
│  (Python)        │                                     │                            │
│  - scrcpy 采集   │                                     │                            │
│  - WebSocket 出站│                                     │                            │
└────────┬─────────┘                                     │                            │
         │ Docker API                                    │                            │
         ▼                                               │                            │
┌──────────────────┐                                     │                            │
│  redroid 容器    │                                     │                            │
│  (Android)       │                                     │                            │
└──────────────────┘                                     │                            │

数据流:
- 控制命令: Browser → nginx → API Gateway → NATS → Agent
- 视频流: Android → Agent → Stream Server → nginx → Browser
- 输入: Browser → nginx → Stream Server → Agent → Android
- WebSocket: Browser 通过 wss:// 连接 nginx，nginx 代理到 Stream Server 的 ws://
```

## 代理配置

带代理创建设备时，Agent 会起两个容器：`cloudphone-proxy-{id}`（透明网关）
+ `cloudphone-{id}`（redroid，用 `--network container:` 共享前者的网络栈，
设备内零配置，所有出站流量自动进隧道）。

默认引擎是 **sing-box**（TUN 入站 + SOCKS 出站），备选 `tun2socks`：

```bash
# Agent 环境变量（docker-compose.agent.yml）
PROXY_ENGINE=sing-box          # sing-box（默认）/ tun2socks
```

或通过 API 创建设备时指定（`proxy.enabled=true`，`url` 需包含认证信息）：

```bash
curl -X POST http://localhost:8080/api/v1/devices \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "My Device",
    "config": {"cpu": 2, "memory": 2048, "width": 720, "height": 1280},
    "proxy": {
      "enabled": true,
      "type": "socks5h",
      "host": "proxy.example.com",
      "port": 1080,
      "url": "socks5h://user:pass@proxy.example.com:1080",
      "region": "US"
    },
    "auto_start": true
  }'
```

实现要点（Agent 侧，`agent/container/android_manager.py`）：

- sing-box 进程**延迟到 Android 开机完成后才启动**（等 `sys.boot_completed`
  + 15 秒）：Android 的 netd 开机时会清掉外来策略路由，启动早了流量全部直出。
  容器先跑 sh 等待循环（端口映射不受影响），Agent 再 `docker exec touch`
  触发，崩溃 5 秒自愈。**绝不能重启 proxy 容器**（stop/start 会换 netns，
  与 android 容器裂脑，只能删设备重建）。
- 路由手工装（不用 sing-box auto_route，在 netd 的地盘里装不上）：
  `pref 9000 from all → table 250`（默认走 tun0，直连 DNS/docker 网段走
  eth0），主表默认保持走 eth0。每 60 秒对账补一次。
- DNS 走 DoH + `hijack-dns` 拦截全部 53 端口（部分代理商禁 UDP relay 和
  53 直连）；UDP/443 直接 reject，逼客户端秒回退 TCP。
- 出站填代理域名字面量 + 分流 DNS/路由走直连（入口 IP 会轮换，不硬编码）。
- Agent 重启后从容器恢复 `adb_port`（找兄弟 proxy 容器的端口绑定）和端口
  分配，并把真实状态回写数据库（否则库里一直是 running，页面点启动被拒）。

## 运维说明

- 宿主机重启后：基础设施（Mongo/Redis/NATS/MinIO）自动恢复（均有数据卷，
  NATS JetStream 持久化）；设备容器默认不自动启动（无 restart 策略），
  在页面点启动即可。代理设备启动时 Agent 会先起 proxy 容器再起 android
 （顺序反了 android 进不了 netns），随后自动重建隧道。
- 设备状态页对 creating/starting/stopping 做 5 秒轮询，跑稳后自动停。

## ADB 与第三方自动化

平台不内置自动化脚本引擎。如需自动化，请用 ADB 直连设备，自行使用
AutoX、按键精灵等工具（屏幕找图找色都由这些工具自己完成）：

1. 在设备详情页右侧找到 **ADB 调试** 卡片，复制连接命令，形如：
   `adb connect 192.168.3.70:5556`（host 取你访问页面的地址，端口每设备不同）
2. 点 **生成一对钥匙**，把私钥保存为你工具的 adbkey 文件
   （本机 `~/.android/adbkey`，或 AutoX/按键精灵自带 adb 目录下同名文件），
   公钥会自动授权。然后执行连接命令，`adb devices` 显示 `device` 即连上
3. 在 AutoX/按键精灵里填入上述地址即可

注意：

- 设备必须处于运行中，连接才有效；设备删除/重建后端口和授权会变，以页面显示为准
- **不要自己贴 ssh-rsa 开头的公钥**：这版 redroid 的 adbd 只认新版 adb
  生成的裸 base64 格式，一律用页面生成（格式保证兼容）
- 缺省谁都连不上（含陌生人）：`unauthorized` 说明没授权，先加钥匙
- ADB 无密码，靠密钥 + 网络隔离保护：仅在可信内网暴露端口，不要直接映射到公网
  （如需公网使用，请走 VPN/跳板机，不要把 555x 端口暴露出去）

## 自动化脚本示例

```python
async def main(api):
    """自动刷视频脚本"""
    while api.running:
        # 上滑刷下一个视频
        await api.swipe_up(distance=800, duration=0.3)

        # 随机观看 5-15 秒
        await api.sleep(random.randint(5, 15))

        # 如果发现点赞按钮，随机点赞
        if await api.find_image("like_button.png", threshold=0.8):
            if random.random() > 0.7:  # 30% 概率点赞
                await api.tap_image("like_button.png")
```

## 备份恢复

备份系统采用 **MinIO + MongoDB** 双存储架构，确保数据可靠性和一致性。

```bash
# CLI 工具使用

# 创建备份（自动上传到 MinIO，记录到 MongoDB）
python backup_cli.py create -d dev-001 -n "每日备份"

# 列出备份（从数据库查询）
python backup_cli.py list
python backup_cli.py list --device dev-001

# 恢复备份（通过 backup_id 从 MinIO 下载）
python backup_cli.py restore --id backup-xxx -d dev-002

# 恢复备份（使用本地文件）
python backup_cli.py restore -f ./backups/backup-xxx.tar.zst -d dev-002

# 删除备份（同时删除 MinIO 文件和数据库记录）
python backup_cli.py delete --id backup-xxx

# 跨机器迁移
python backup_cli.py download --id backup-xxx
scp ./backups/backup-xxx.tar.zst server-b:/cloudphone/backups/
```

备份特点：
- **单文件**: 一个 .tar.zst 文件包含镜像和数据
- **云存储**: 自动上传到 MinIO，元数据存入 MongoDB
- **一一对应**: MinIO 文件与数据库记录一一对应
- **跨 Agent**: 可在任意 Agent 上恢复
- **脱机可用**: 下载后无需网络即可恢复

## API 概览

### RESTful API

```
POST   /api/v1/auth/register     # 用户注册
POST   /api/v1/auth/login        # 用户登录
GET    /api/v1/devices           # 获取设备列表
POST   /api/v1/devices           # 创建设备
POST   /api/v1/devices/:id/start # 启动设备
POST   /api/v1/backups           # 创建备份
```

### WebSocket

```
WS /ws/device/:device_id   # 设备实时连接
```

详细 API 文档请参考 [API.md](docs/API.md)

## 文档

- [架构设计](docs/ARCHITECTURE.md) - 系统架构和技术方案
- [API 文档](docs/API.md) - 完整的 API 接口文档
- [部署文档](docs/DEPLOYMENT.md) - 部署和运维指南
- [默认用户账号](docs/DEFAULT_USERS.md) - 内置用户和配额说明

## 默认用户账号

系统初始化时自动创建以下内置用户：

| 用户名 | 密码 | 角色 | 余额(分钟) | 说明 |
|--------|------|------|------------|------|
| **admin** | Admin@123 | super_admin | 999,999 | 超级管理员，拥有所有权限 |
| **operator** | Operator@123 | admin | 10,000 | 运营管理员 |
| **reseller** | Reseller@123 | reseller | 50,000 | 代理商，可发展子用户 |
| **enterprise** | Enterprise@123 | enterprise | 20,000 | 企业用户，高配额 |
| **user** | User@123 | user | 1,000 | 普通用户，标准配额 |
| **trial** | Trial@123 | trial | 60 | 试用用户，1小时体验 |

> ⚠️ **安全提示**: 生产环境部署后请立即修改默认密码！

详细配额说明请查看 [DEFAULT_USERS.md](docs/DEFAULT_USERS.md)

## 性能指标

| 指标 | 目标值 |
|-----|-------|
| 视频延迟 | < 50ms |
| 控制响应 | < 20ms |
| 帧率 | 60 FPS |
| 单 Agent 设备数 | 20+ |

## License

MIT License
