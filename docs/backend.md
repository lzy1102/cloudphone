# 后端开发文档

## 技术栈概述

### 核心技术
- **Go 1.21+** - 后端服务开发语言
- **Gin** - HTTP Web 框架
- **MongoDB** - 主数据库，存储用户、设备、会话等数据
- **Redis** - 缓存和分布式锁
- **NATS JetStream** - 消息队列和事件流

### 项目结构

```
api-gateway/
├── cmd/
│   ├── server/        # API Gateway 服务入口
│   └── stream/        # Stream Server 服务入口
├── internal/
│   ├── handler/       # HTTP 请求处理器
│   ├── service/       # 业务逻辑层
│   ├── repository/    # 数据访问层
│   ├── model/         # 数据模型定义
│   ├── middleware/    # 中间件
│   ├── router/        # 路由配置
│   ├── websocket/     # WebSocket 处理
│   ├── stream/        # 流媒体处理
│   └── config/        # 配置管理
├── pkg/
│   ├── jwt/           # JWT 工具（认证和会话管理）
│   ├── redis/         # Redis 客户端和分布式锁
│   ├── mq/            # NATS 客户端封装
│   ├── events/        # 事件发布器
│   ├── agent/         # Agent 客户端
│   ├── storage/       # 对象存储适配器
│   ├── loadbalancer/  # 负载均衡器
│   ├── scheduler/     # 调度器
│   ├── logger/        # 日志工具
│   ├── errors/        # 错误定义
│   └── response/      # 统一响应格式
└── go.mod
```

## API 接口设计

### 统一响应格式

```go
// 成功响应
{
  "code": 0,
  "message": "success",
  "data": { ... }
}

// 错误响应
{
  "code": 40001,
  "message": "参数错误"
}

// 分页响应
{
  "code": 0,
  "message": "success",
  "data": { ... },
  "page": 1,
  "page_size": 20,
  "total": 100
}
```

### 认证接口

#### 用户注册
```
POST /api/v1/auth/register
Content-Type: application/json

{
  "username": "testuser",
  "email": "test@example.com",
  "password": "password123",
  "phone": "13800138000"
}

Response:
{
  "code": 0,
  "data": {
    "user_id": "U507f1f77bcf86cd799439011",
    "username": "testuser",
    "email": "test@example.com"
  }
}
```

#### 用户登录
```
POST /api/v1/auth/login
Content-Type: application/json

{
  "email": "test@example.com",
  "password": "password123",
  "two_fa_code": "123456"  // 可选，启用 2FA 时需要
}

Response:
{
  "code": 0,
  "data": {
    "access_token": "eyJhbGciOiJIUzI1NiIs...",
    "refresh_token": "eyJhbGciOiJIUzI1NiIs...",
    "expires_in": 86400,
    "user": {
      "user_id": "U507f1f77bcf86cd799439011",
      "username": "testuser",
      "email": "test@example.com",
      "role": "user"
    }
  }
}
```

#### Token 刷新
```
POST /api/v1/auth/refresh
Content-Type: application/json

{
  "refresh_token": "eyJhbGciOiJIUzI1NiIs..."
}

Response:
{
  "code": 0,
  "data": {
    "access_token": "eyJhbGciOiJIUzI1NiIs...",
    "refresh_token": "eyJhbGciOiJIUzI1NiIs...",
    "expires_in": 86400
  }
}
```

#### 登出
```
POST /api/v1/auth/logout
Authorization: Bearer {access_token}

Response:
{
  "code": 0,
  "message": "登出成功"
}
```

#### 获取会话列表
```
GET /api/v1/auth/sessions
Authorization: Bearer {access_token}

Response:
{
  "code": 0,
  "data": [
    {
      "id": "507f1f77bcf86cd799439011",
      "device_name": "Chrome on Windows",
      "ip_address": "192.168.1.100",
      "expires_at": "2026-03-17T10:30:00Z",
      "created_at": "2026-03-16T10:30:00Z"
    }
  ]
}
```

### 设备管理接口

#### 列出设备
```
GET /api/v1/devices?page=1&page_size=20&status=running&group_id=xxx&search=keyword
Authorization: Bearer {access_token}

Response:
{
  "code": 0,
  "data": [
    {
      "id": "507f1f77bcf86cd799439011",
      "device_id": "D507F1F77",
      "name": "测试设备1",
      "status": "running",
      "agent_id": "agent-beijing-01",
      "config": {
        "cpu": 2,
        "memory": 2048,
        "width": 1080,
        "height": 2340
      },
      "created_at": "2026-03-16T10:00:00Z"
    }
  ],
  "page": 1,
  "page_size": 20,
  "total": 5
}
```

#### 获取设备详情
```
GET /api/v1/devices/{id}
Authorization: Bearer {access_token}

Response:
{
  "code": 0,
  "data": {
    "id": "507f1f77bcf86cd799439011",
    "device_id": "D507F1F77",
    "name": "测试设备1",
    "status": "running",
    "config": { ... },
    "metrics": {
      "cpu_percent": 15.5,
      "memory_usage": 1073741824,
      "network_rx": 1048576
    }
  }
}
```

#### 创建设备
```
POST /api/v1/devices
Authorization: Bearer {access_token}
Content-Type: application/json

{
  "name": "新设备",
  "group_id": "507f1f77bcf86cd799439011",
  "config": {
    "cpu": 2,
    "memory": 2048,
    "storage": 8192,
    "width": 1080,
    "height": 2340,
    "dpi": 443,
    "fps": 60,
    "android_version": "12"
  },
  "proxy": {
    "enabled": true,
    "proxy_id": "507f1f77bcf86cd799439011"
  },
  "tags": ["测试", "开发"]
}

Response:
{
  "code": 0,
  "data": {
    "id": "507f1f77bcf86cd799439011",
    "device_id": "D507F1F77",
    "status": "creating"
  }
}
```

#### 启动设备
```
POST /api/v1/devices/{id}/start
Authorization: Bearer {access_token}

Response:
{
  "code": 0,
  "message": "设备启动中"
}
```

#### 停止设备
```
POST /api/v1/devices/{id}/stop
Authorization: Bearer {access_token}

Response:
{
  "code": 0,
  "message": "设备停止中"
}
```

#### 重启设备
```
POST /api/v1/devices/{id}/restart
Authorization: Bearer {access_token}

Response:
{
  "code": 0,
  "message": "设备重启中"
}
```

#### 获取设备指标
```
GET /api/v1/devices/{id}/metrics
Authorization: Bearer {access_token}

Response:
{
  "code": 0,
  "data": {
    "cpu_percent": 15.5,
    "memory_usage": 1073741824,
    "memory_limit": 2147483648,
    "network_rx": 1048576,
    "network_tx": 524288
  }
}
```

#### 获取设备截图
```
GET /api/v1/devices/{id}/screenshot
Authorization: Bearer {access_token}

Response:
Content-Type: image/png
{binary image data}
```

### 会话管理接口

#### 获取流会话 Token
```
GET /api/v1/devices/{id}/stream-session
Authorization: Bearer {access_token}

Response:
{
  "code": 0,
  "data": {
    "session_id": "sess_507f1f77bcf86cd799439011",
    "user_token": "eyJhbGciOiJIUzI1NiIs...",
    "agent_token": "eyJhbGciOiJIUzI1NiIs...",
    "stream_url": "ws://stream-server:8081",
    "user_ws_url": "ws://stream-server:8081/ws/user",
    "agent_ws_url": "ws://stream-server:8081/ws/agent",
    "expires_at": 1678900000
  }
}
```

#### 释放设备会话（释放设备锁）
```
POST /api/v1/devices/{id}/release-session
Authorization: Bearer {access_token}
Content-Type: application/json

{
  "session_id": "sess_507f1f77bcf86cd799439011"
}

Response:
{
  "code": 0,
  "message": "会话已释放"
}
```

## 数据库模型设计 (MongoDB)

### User 用户模型

```go
type User struct {
    ID                  primitive.ObjectID `bson:"_id,omitempty" json:"-"`
    UserID              string             `bson:"user_id" json:"user_id"`
    Username            string             `bson:"username" json:"username"`
    Email               string             `bson:"email" json:"email"`
    Phone               string             `bson:"phone,omitempty" json:"phone,omitempty"`
    Password            string             `bson:"password" json:"-"` // bcrypt 加密
    Role                string             `bson:"role" json:"role"` // user, admin, reseller, etc.
    Status              string             `bson:"status" json:"status"` // active, suspended, deleted
    EmailVerified       bool               `bson:"email_verified" json:"email_verified"`
    TwoFAEnabled        bool               `bson:"two_fa_enabled" json:"two_fa_enabled"`
    TwoFASecret         string             `bson:"two_fa_secret,omitempty" json:"-"`
    ParentID            primitive.ObjectID `bson:"parent_id,omitempty" json:"parent_id,omitempty"` // 代理商ID
    Sessions            []Session          `bson:"sessions,omitempty" json:"sessions,omitempty"`
    Plan                *UserPlan          `bson:"plan,omitempty" json:"plan,omitempty"`
    Quota               *UserQuota         `bson:"quota,omitempty" json:"quota,omitempty"`
    Usage               *UserUsage         `bson:"usage,omitempty" json:"usage,omitempty"`
    Balance             *UserBalance       `bson:"balance,omitempty" json:"balance,omitempty"`
    Profile             *UserProfile       `bson:"profile,omitempty" json:"profile,omitempty"`
    NotificationSettings *NotificationSettings `bson:"notification_settings,omitempty" json:"notification_settings,omitempty"`
    LastLoginAt         time.Time          `bson:"last_login_at,omitempty" json:"last_login_at,omitempty"`
    LastLoginIP         string             `bson:"last_login_ip,omitempty" json:"last_login_ip,omitempty"`
    CreatedAt           time.Time          `bson:"created_at" json:"created_at"`
    UpdatedAt           time.Time          `bson:"updated_at" json:"updated_at"`
}

type UserQuota struct {
    MaxDevices         int `bson:"max_devices" json:"max_devices"`
    MaxRunningDevices  int `bson:"max_running_devices" json:"max_running_devices"`
    MaxBackups         int `bson:"max_backups" json:"max_backups"`
    MaxStorageGB       int `bson:"max_backup_storage_gb" json:"max_backup_storage_gb"`
    MaxDailyBackups    int `bson:"max_daily_backups" json:"max_daily_backups"`
    MaxProxies         int `bson:"max_proxies" json:"max_proxies"`
    MaxScripts         int `bson:"max_scripts" json:"max_scripts"`
    MaxTeamMembers     int `bson:"max_team_members" json:"max_team_members"`
    MaxConcurrentTasks int `bson:"max_concurrent_tasks" json:"max_concurrent_tasks"`
}

type UserBalance struct {
    Minutes        int       `bson:"minutes" json:"minutes"`           // 剩余时长(分钟)
    TotalPurchased int       `bson:"total_purchased" json:"total_purchased"`
    TotalUsed      int       `bson:"total_used" json:"total_used"`
    TotalGifted    int       `bson:"total_gifted" json:"total_gifted"`
    TotalGiftedOut int       `bson:"total_gifted_out" json:"total_gifted_out"`
    LastDeductTime time.Time `bson:"last_deduct_time" json:"last_deduct_time"`
}

// 用户角色常量
const (
    RoleSuperAdmin = "super_admin"
    RoleAdmin      = "admin"
    RoleReseller   = "reseller"
    RoleEnterprise = "enterprise"
    RoleUser       = "user"
    RoleTrial      = "trial"
)

// 用户状态常量
const (
    UserStatusActive    = "active"
    UserStatusSuspended = "suspended"
    UserStatusDeleted   = "deleted"
)
```

### Device 设备模型

```go
type Device struct {
    ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
    DeviceID    string             `bson:"device_id" json:"device_id"`
    UserID      primitive.ObjectID `bson:"user_id" json:"user_id"`
    Name        string             `bson:"name" json:"name"`
    GroupID     primitive.ObjectID `bson:"group_id,omitempty" json:"group_id,omitempty"`
    TemplateID  string             `bson:"template_id,omitempty" json:"template_id,omitempty"`
    Tags        []string           `bson:"tags,omitempty" json:"tags,omitempty"`
    Status      string             `bson:"status" json:"status"`
    Config      *DeviceConfig      `bson:"config" json:"config"`
    Proxy       *DeviceProxy       `bson:"proxy,omitempty" json:"proxy,omitempty"`
    Automation  *DeviceAutomation  `bson:"automation,omitempty" json:"automation,omitempty"`
    AgentID     string             `bson:"agent_id" json:"agent_id"`
    AgentURL    string             `bson:"agent_url,omitempty" json:"agent_url,omitempty"`
    ContainerID string             `bson:"container_id,omitempty" json:"container_id,omitempty"`
    ADBPort     int                `bson:"adb_port,omitempty" json:"adb_port,omitempty"`
    StreamPort  int                `bson:"stream_port,omitempty" json:"stream_port,omitempty"`
    Notes       string             `bson:"notes,omitempty" json:"notes,omitempty"`
    StartedAt   *time.Time         `bson:"started_at,omitempty" json:"started_at,omitempty"`
    StoppedAt   *time.Time         `bson:"stopped_at,omitempty" json:"stopped_at,omitempty"`
    Metrics     *DeviceMetrics     `bson:"metrics,omitempty" json:"metrics,omitempty"`
    LastActive  time.Time          `bson:"last_active_at" json:"last_active_at"`
    CreatedAt   time.Time          `bson:"created_at" json:"created_at"`
    UpdatedAt   time.Time          `bson:"updated_at" json:"updated_at"`
}

type DeviceConfig struct {
    CPU            int    `bson:"cpu" json:"cpu"`                 // CPU 核心数
    Memory         int    `bson:"memory" json:"memory"`           // 内存 (MB)
    Storage        int    `bson:"storage" json:"storage"`         // 存储 (MB)
    Width          int    `bson:"width" json:"width"`             // 屏幕宽度
    Height         int    `bson:"height" json:"height"`           // 屏幕高度
    DPI            int    `bson:"dpi" json:"dpi"`                 // DPI
    FPS            int    `bson:"fps" json:"fps"`                 // 帧率
    AndroidVersion string `bson:"android_version" json:"android_version"`
    Locale         string `bson:"locale,omitempty" json:"locale,omitempty"`
    Timezone       string `bson:"timezone,omitempty" json:"timezone,omitempty"`
}

type DeviceMetrics struct {
    CPUPercent  float64   `bson:"cpu_percent" json:"cpu_percent"`
    MemoryUsage int64     `bson:"memory_usage" json:"memory_usage"`
    MemoryLimit int64     `bson:"memory_limit" json:"memory_limit"`
    NetworkRx   int64     `bson:"network_rx" json:"network_rx"`
    NetworkTx   int64     `bson:"network_tx" json:"network_tx"`
    UpdatedAt   time.Time `bson:"updated_at" json:"updated_at"`
}

type DeviceProxy struct {
    Enabled bool   `bson:"enabled" json:"enabled"`
    ProxyID string `bson:"proxy_id,omitempty" json:"proxy_id,omitempty"`
    Name    string `bson:"name,omitempty" json:"name,omitempty"`
    Type    string `bson:"type,omitempty" json:"type,omitempty"` // http, https, socks5
    Host    string `bson:"host,omitempty" json:"host,omitempty"`
    Port    int    `bson:"port,omitempty" json:"port,omitempty"`
    URL     string `bson:"url,omitempty" json:"url,omitempty"`     // 完整代理URL
    DNS     string `bson:"dns,omitempty" json:"dns,omitempty"`     // DNS 服务器
    Region  string `bson:"region,omitempty" json:"region,omitempty"`
}

// 设备状态常量
const (
    DeviceStatusCreating = "creating"
    DeviceStatusPending  = "pending"
    DeviceStatusStarting = "starting"
    DeviceStatusRunning  = "running"
    DeviceStatusStopping = "stopping"
    DeviceStatusStopped  = "stopped"
    DeviceStatusError    = "error"
    DeviceStatusDeleted  = "deleted"
)
```

### Session 会话模型

```go
type Session struct {
    ID           primitive.ObjectID `bson:"_id,omitempty" json:"id"`
    Token        string             `bson:"token" json:"-"`
    RefreshToken string             `bson:"refresh_token" json:"-"`
    DeviceName   string             `bson:"device_name" json:"device_name"`
    IPAddress    string             `bson:"ip_address" json:"ip_address"`
    UserAgent    string             `bson:"user_agent" json:"user_agent"`
    ExpiresAt    time.Time          `bson:"expires_at" json:"expires_at"`
    CreatedAt    time.Time          `bson:"created_at" json:"created_at"`
    LastUsedAt   time.Time          `bson:"last_used_at" json:"last_used_at"`
}
```

### EventLog 事件日志模型

```go
type EventLog struct {
    ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
    EventID     string             `bson:"event_id" json:"event_id"`
    EventType   string             `bson:"event_type" json:"event_type"` // device.created, device.started, etc.
    AggregateType string           `bson:"aggregate_type" json:"aggregate_type"` // device, agent, user
    AggregateID string             `bson:"aggregate_id" json:"aggregate_id"`
    Version     int64              `bson:"version" json:"version"`
    Timestamp   time.Time          `bson:"timestamp" json:"timestamp"`
    Actor       string             `bson:"actor" json:"actor"` // user_id or "system"
    Payload     map[string]interface{} `bson:"payload" json:"payload"`
    Metadata    EventMetadata      `bson:"metadata" json:"metadata"`
}

type EventMetadata struct {
    CorrelationID string            `bson:"correlation_id,omitempty" json:"correlation_id,omitempty"`
    CausationID   string            `bson:"causation_id,omitempty" json:"causation_id,omitempty"`
    Source        string            `bson:"source,omitempty" json:"source,omitempty"`
    SourceIP      string            `bson:"source_ip,omitempty" json:"source_ip,omitempty"`
    UserAgent     string            `bson:"user_agent,omitempty" json:"user_agent,omitempty"`
    Labels        map[string]string `bson:"labels,omitempty" json:"labels,omitempty"`
}
```

### Backup 备份模型

```go
type Backup struct {
    ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
    UserID      primitive.ObjectID `bson:"user_id" json:"user_id"`
    DeviceID    primitive.ObjectID `bson:"device_id" json:"device_id"`
    Name        string             `bson:"name" json:"name"`
    Description string             `bson:"description,omitempty" json:"description,omitempty"`
    Size        int64              `bson:"size" json:"size"`
    StoragePath string             `bson:"storage_path" json:"storage_path"`
    Status      string             `bson:"status" json:"status"` // creating, completed, failed
    CreatedAt   time.Time          `bson:"created_at" json:"created_at"`
    CompletedAt time.Time          `bson:"completed_at,omitempty" json:"completed_at,omitempty"`
}
```

### Agent 节点模型

```go
type Agent struct {
    ID            primitive.ObjectID `bson:"_id,omitempty" json:"id"`
    AgentID       string             `bson:"agent_id" json:"agent_id"`
    Name          string             `bson:"name" json:"name"`
    Host          string             `bson:"host" json:"host"`
    Port          int                `bson:"port" json:"port"`
    IPAddress     string             `bson:"ip_address,omitempty" json:"ip_address,omitempty"`
    Status        string             `bson:"status" json:"status"` // online, offline, error
    MaxDevices    int                `bson:"max_devices" json:"max_devices"`
    DeviceCount   int                `bson:"device_count" json:"device_count"`
    RunningCount  int                `bson:"running_count" json:"running_count"`
    Version       string             `bson:"version" json:"version"`
    LastHeartbeat time.Time          `bson:"last_heartbeat" json:"last_heartbeat"`
    Labels        map[string]string  `bson:"labels,omitempty" json:"labels,omitempty"`
    Resources     *AgentResources    `bson:"resources,omitempty" json:"resources,omitempty"`
    CreatedAt     time.Time          `bson:"created_at" json:"created_at"`
    UpdatedAt     time.Time          `bson:"updated_at" json:"updated_at"`
}

type AgentResources struct {
    CPUCores       int     `bson:"cpu_cores" json:"cpu_cores"`
    MemoryMB       int     `bson:"memory_mb" json:"memory_mb"`
    UsedCPU        int     `bson:"used_cpu" json:"used_cpu"`
    UsedMemory     int     `bson:"used_memory" json:"used_memory"`
    CPUPercent     float64 `bson:"cpu_percent,omitempty" json:"cpu_percent,omitempty"`
    MemoryPercent  float64 `bson:"memory_percent,omitempty" json:"memory_percent,omitempty"`
    DiskPercent    float64 `bson:"disk_percent,omitempty" json:"disk_percent,omitempty"`
}
```

### Transaction 交易记录模型

```go
type Transaction struct {
    ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
    UserID      primitive.ObjectID `bson:"user_id" json:"user_id"`
    Type        string             `bson:"type" json:"type"` // income, expense
    Amount      int64              `bson:"amount" json:"amount"` // 分钟数
    Balance     int64              `bson:"balance" json:"balance"` // 交易后余额
    Description string             `bson:"description" json:"description"`
    RelatedID   primitive.ObjectID `bson:"related_id,omitempty" json:"related_id,omitempty"`
    RelatedType string             `bson:"related_type,omitempty" json:"related_type,omitempty"` // device, gift, adjustment
    OperatorID  primitive.ObjectID `bson:"operator_id,omitempty" json:"operator_id,omitempty"`
    CreatedAt   time.Time          `bson:"created_at" json:"created_at"`
}
```

## 云机管理业务逻辑

### 设备创建流程

1. **配额检查**：验证用户是否已达到设备数量上限
2. **Agent 调度**：选择负载最低的可用 Agent 节点
3. **创建设备记录**：在 MongoDB 中创建设备文档，状态为 `creating`
4. **发送创建命令**：通过 NATS 向 Agent 发送创建设备命令
   ```go
   // command.{agent_id}.device.create
   subject := fmt.Sprintf("command.%s.device.create", agentID)
   nc.Publish(subject, deviceCreateCommand)
   ```
5. **Agent 处理**：Agent 接收命令，创建 Redroid 容器
6. **更新状态**：设备创建完成后，状态更新为 `stopped`
7. **事件发布**：发布 `device.created` 事件

### Agent 调度策略

```go
// 简单轮询调度
func (m *Manager) SelectAgent() (*AgentInfo, error) {
    m.mu.RLock()
    defer m.mu.RUnlock()

    // 过滤可用 Agent（状态在线且有剩余容量）
    var available []*AgentInfo
    for _, agent := range m.agents {
        if agent.Status == "online" && agent.RunningCount < agent.MaxDevices {
            available = append(available, agent)
        }
    }

    if len(available) == 0 {
        return nil, ErrAgentUnavailable
    }

    // 选择设备数量最少的 Agent
    selected := available[0]
    for _, agent := range available[1:] {
        if agent.RunningCount < selected.RunningCount {
            selected = agent
        }
    }

    return selected, nil
}
```

### 分布式设备锁（Redis）

使用 Redis 实现跨服务器的设备占用检查：

```go
// 设备锁
type DeviceLock struct {
    manager *LockManager
}

// 锁定设备
func (d *DeviceLock) LockDevice(ctx context.Context, deviceID, sessionID string, ttl time.Duration) error {
    key := "device:lock:" + deviceID
    lock := d.manager.NewLock(key, sessionID).SetTTL(ttl)
    return lock.Lock(ctx)
}

// 解锁设备（使用 Lua 脚本确保原子性）
func (d *DeviceLock) UnlockDevice(ctx context.Context, deviceID, sessionID string) error {
    key := "device:lock:" + deviceID
    lock := d.manager.NewLock(key, sessionID)
    return lock.Unlock(ctx)
}

// Lua 脚本：只有持有锁的客户端才能释放
script := `
    if redis.call("get", KEYS[1]) == ARGV[1] then
        return redis.call("del", KEYS[1])
    else
        return 0
    end
`
```

**锁格式**：
- 键：`device:lock:{deviceID}`
- 值：`{sessionID}`（锁持有者标识）
- TTL：与会话 TTL 一致，自动过期防止死锁

### 计费逻辑

1. **计费触发**：设备停止或会话结束时触发
2. **计算时长**：根据设备启动和停止时间计算使用时长
3. **余额扣除**：从用户余额中扣除相应时长
4. **交易记录**：创建交易记录文档

```go
func (s *BillingService) DeductUsage(ctx context.Context, userID primitive.ObjectID, minutes int64, deviceID primitive.ObjectID, description string) error {
    // 获取用户
    user, err := s.userRepo.FindByID(ctx, userID)
    if err != nil {
        return err
    }

    // 检查余额
    if user.Balance.Minutes < int(minutes) {
        return ErrInsufficientBalance
    }

    // 扣除余额
    if err := s.userRepo.UpdateBalance(ctx, userID, -minutes); err != nil {
        return err
    }

    // 创建交易记录
    transaction := &Transaction{
        UserID:      userID,
        Type:        TransactionTypeExpense,
        Amount:      minutes,
        Balance:     int64(user.Balance.Minutes) - minutes,
        Description: description,
        RelatedID:   deviceID,
        RelatedType: RelatedTypeDevice,
    }

    return s.transactionRepo.Create(ctx, transaction)
}
```

## 事件发布机制（NATS）

### 统一事件格式

```go
type Event struct {
    EventID       string                 `json:"event_id"`       // 事件 ID (UUID)
    EventType     string                 `json:"event_type"`     // 事件类型
    AggregateType string                 `json:"aggregate_type"` // 聚合类型
    AggregateID   string                 `json:"aggregate_id"`   // 聚合 ID
    Version       int64                  `json:"version"`        // 事件版本
    Timestamp     time.Time              `json:"timestamp"`      // 事件时间戳
    Actor         string                 `json:"actor"`          // 触发者
    Payload       map[string]interface{} `json:"payload"`        // 事件负载
    Metadata      Metadata               `json:"metadata"`       // 元数据
}

type Metadata struct {
    CorrelationID string            `json:"correlation_id,omitempty"` // 关联 ID
    CausationID   string            `json:"causation_id,omitempty"`   // 因果 ID
    Source        string            `json:"source,omitempty"`         // 来源服务
    SourceIP      string            `json:"source_ip,omitempty"`      // 来源 IP
    UserAgent     string            `json:"user_agent,omitempty"`     // User Agent
    Labels        map[string]string `json:"labels,omitempty"`         // 自定义标签
}
```

### 预定义事件类型

```go
const (
    // 设备事件
    EventTypeDeviceCreated   = "device.created"
    EventTypeDeviceStarted   = "device.started"
    EventTypeDeviceStopped   = "device.stopped"
    EventTypeDeviceRestarted = "device.restarted"
    EventTypeDeviceDeleted   = "device.deleted"
    EventTypeDeviceError     = "device.error"

    // Agent 事件
    EventTypeAgentRegistered   = "agent.registered"
    EventTypeAgentUnregistered = "agent.unregistered"
    EventTypeAgentHeartbeat    = "agent.heartbeat"

    // 流事件
    EventTypeStreamStarted = "stream.started"
    EventTypeStreamStopped = "stream.stopped"

    // 计费事件
    EventTypeBalanceChanged = "billing.balance_changed"
    EventTypeSessionBilled  = "billing.session_billed"
)
```

### 事件发布

```go
// 创建事件发布器
publisher, err := events.NewPublisher(nc, logger)
if err != nil {
    log.Fatal(err)
}

// 发布事件
event := events.NewEvent(
    events.EventTypeDeviceStarted,
    events.AggregateTypeDevice,
    deviceID,
    userID,
    map[string]interface{}{
        "agent_id": agentID,
        "container_id": containerID,
    },
    events.WithSource("api-gateway"),
    events.WithSourceIP(clientIP),
)

err = publisher.Publish(ctx, event)
```

### NATS 主题设计

```
# 事件主题（JetStream 持久化）
event.device.{event_type}
event.agent.{event_type}
event.stream.{event_type}
event.billing.{event_type}

# 命令主题（Request-Reply）
command.{agent_id}.device.create
command.{agent_id}.device.start
command.{agent_id}.device.stop
command.{agent_id}.device.delete
command.{agent_id}.input.tap
command.{agent_id}.input.swipe
command.{agent_id}.stream.start
command.{agent_id}.stream.stop
```

## JWT 认证与会话管理

### 访问 Token（Access Token）

```go
type AccessClaims struct {
    UserID string `json:"user_id"`
    Role   string `json:"role"`
    jwt.RegisteredClaims
}

// 生成访问 Token
func (j *JWTService) GenerateAccessToken(userID, role string) (string, error) {
    claims := AccessClaims{
        UserID: userID,
        Role:   role,
        RegisteredClaims: jwt.RegisteredClaims{
            ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
            IssuedAt:  jwt.NewNumericDate(time.Now()),
            Issuer:    "cloudphone",
        },
    }

    token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
    return token.SignedString([]byte(j.secret))
}
```

### 会话 Token（Session Key）

用于 Stream Server 和 WebSocket 连接验证：

```go
type SessionClaims struct {
    SessionID string   `json:"session_id"`
    DeviceID  string   `json:"device_id"`
    UserID    string   `json:"user_id"`
    Role      string   `json:"role"`       // user | agent
    Permissions []string `json:"permissions"` // view, control
    jwt.RegisteredClaims
}

// 生成用户会话 Token
func (m *SessionManager) GenerateUserSession(sessionID, deviceID, userID string, permissions []string, ttl time.Duration) (string, error) {
    claims := SessionClaims{
        SessionID:   sessionID,
        DeviceID:    deviceID,
        UserID:      userID,
        Role:        "user",
        Permissions: permissions,
        RegisteredClaims: jwt.RegisteredClaims{
            ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl)),
            IssuedAt:  jwt.NewNumericDate(time.Now()),
            Issuer:    "cloudphone-stream",
        },
    }

    token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
    return token.SignedString([]byte(m.secret))
}

// 生成 Agent 会话 Token
func (m *SessionManager) GenerateAgentSession(sessionID, deviceID, agentID, streamURL string, ttl time.Duration) (string, error) {
    claims := SessionClaims{
        SessionID: sessionID,
        DeviceID:  deviceID,
        UserID:    agentID,
        Role:      "agent",
        RegisteredClaims: jwt.RegisteredClaims{
            ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl)),
            IssuedAt:  jwt.NewNumericDate(time.Now()),
            Issuer:    "cloudphone-stream",
        },
    }

    token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
    return token.SignedString([]byte(m.secret))
}
```

## 中间件

### 认证中间件

```go
func AuthMiddleware(jwtService *jwt.JWTService) gin.HandlerFunc {
    return func(c *gin.Context) {
        // 从 Header 获取 Token
        authHeader := c.GetHeader("Authorization")
        if authHeader == "" {
            response.Unauthorized(c, "未登录")
            c.Abort()
            return
        }

        // 解析 Bearer Token
        parts := strings.SplitN(authHeader, " ", 2)
        if len(parts) != 2 || parts[0] != "Bearer" {
            response.Unauthorized(c, "Token 格式错误")
            c.Abort()
            return
        }

        // 验证 Token
        claims, err := jwtService.ValidateAccessToken(parts[1])
        if err != nil {
            response.Unauthorized(c, "Token 无效或已过期")
            c.Abort()
            return
        }

        // 将用户信息存入上下文
        c.Set("user_id", claims.UserID)
        c.Set("role", claims.Role)

        c.Next()
    }
}
```

### 权限中间件

```go
func RequireRoles(roles ...string) gin.HandlerFunc {
    return func(c *gin.Context) {
        userRole := c.GetString("role")

        for _, role := range roles {
            if userRole == role {
                c.Next()
                return
            }
        }

        response.Forbidden(c, "权限不足")
        c.Abort()
    }
}
```

### CORS 中间件

```go
func CORSMiddleware() gin.HandlerFunc {
    return func(c *gin.Context) {
        c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
        c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
        c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Request-ID")
        c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")

        if c.Request.Method == "OPTIONS" {
            c.AbortWithStatus(204)
            return
        }

        c.Next()
    }
}
```

## 错误处理

### 错误码定义

```go
const (
    ErrCodeBadRequest       = 40001
    ErrCodeUnauthorized     = 40101
    ErrCodeForbidden        = 40301
    ErrCodeNotFound         = 40401
    ErrCodeConflict         = 40901
    ErrCodeTooManyRequests  = 42901
    ErrCodeInternalError    = 50001
)

// 预定义错误
var (
    ErrUserNotFound        = errors.New("user not found")
    ErrDeviceNotFound      = errors.New("device not found")
    ErrInvalidCredentials  = errors.New("invalid credentials")
    ErrInsufficientBalance = errors.New("insufficient balance")
    ErrQuotaExceeded       = errors.New("quota exceeded")
    ErrDeviceAlreadyRunning = errors.New("device is already running")
    ErrAgentUnavailable    = errors.New("no available agent")
    ErrDeviceOccupied      = errors.New("device is occupied")
)
```

### 错误响应

```go
func Error(c *gin.Context, err error) {
    code := ErrCodeInternalError
    message := "服务器错误"

    // 根据错误类型设置响应码和消息
    switch {
    case errors.Is(err, ErrUserNotFound):
        code = ErrCodeNotFound
        message = "用户不存在"
    case errors.Is(err, ErrDeviceNotFound):
        code = ErrCodeNotFound
        message = "设备不存在"
    case errors.Is(err, ErrInvalidCredentials):
        code = ErrCodeUnauthorized
        message = "用户名或密码错误"
    // ... 更多错误类型
    }

    c.JSON(http.StatusOK, gin.H{
        "code":    code,
        "message": message,
    })
}
```

## 配置管理

### 配置结构

```go
type Config struct {
    Server   ServerConfig   `mapstructure:"server"`
    Database DatabaseConfig `mapstructure:"database"`
    Redis    RedisConfig    `mapstructure:"redis"`
    NATS     NATSConfig     `mapstructure:"nats"`
    JWT      JWTConfig      `mapstructure:"jwt"`
    Storage  StorageConfig  `mapstructure:"storage"`
}

type ServerConfig struct {
    Host         string `mapstructure:"host"`
    Port         int    `mapstructure:"port"`
    ReadTimeout  int    `mapstructure:"read_timeout"`
    WriteTimeout int    `mapstructure:"write_timeout"`
}

type DatabaseConfig struct {
    URI      string `mapstructure:"uri"`
    Database string `mapstructure:"database"`
    Timeout  int    `mapstructure:"timeout"`
}

type RedisConfig struct {
    Addr     string `mapstructure:"addr"`
    Password string `mapstructure:"password"`
    DB       int    `mapstructure:"db"`
}

type NATSConfig struct {
    URL     string `mapstructure:"url"`
    Subject string `mapstructure:"subject"`
}

type JWTConfig struct {
    Secret          string `mapstructure:"secret"`
    AccessTTL       int    `mapstructure:"access_ttl"`        // 访问 Token 过期时间（秒）
    RefreshTTL      int    `mapstructure:"refresh_ttl"`       // 刷新 Token 过期时间（秒）
    SessionSecret   string `mapstructure:"session_secret"`    // 会话 Token 密钥
    SessionTTL      int    `mapstructure:"session_ttl"`       // 会话 Token 过期时间（秒）
}
```

## Agent 客户端

### NATS 通信

```go
type AgentClient struct {
    nc *nats.Conn
}

// 创建设备
func (c *AgentClient) CreateDevice(ctx context.Context, agentID string, req *DeviceRequest) (*DeviceResponse, error) {
    subject := fmt.Sprintf("command.%s.device.create", agentID)

    // 使用 Request-Reply 模式
    msg, err := c.nc.RequestWithContext(ctx, subject, req.ToJSON())
    if err != nil {
        return nil, err
    }

    var resp DeviceResponse
    json.Unmarshal(msg.Data, &resp)
    return &resp, nil
}

// 启动设备
func (c *AgentClient) StartDevice(ctx context.Context, agentID, deviceID string) (*DeviceResponse, error) {
    subject := fmt.Sprintf("command.%s.device.start", agentID)
    payload := map[string]interface{}{"device_id": deviceID}

    msg, err := c.nc.RequestWithContext(ctx, subject, toJSON(payload))
    if err != nil {
        return nil, err
    }

    var resp DeviceResponse
    json.Unmarshal(msg.Data, &resp)
    return &resp, nil
}
```

## Stream Server 会话管理

### 无状态设计

Stream Server 采用无状态设计，使用 JWT session token 进行验证：

1. **本地生成 Token**：API Gateway 本地生成 JWT，无需调用 Stream Server
2. **Redis 分布式锁**：使用 Redis 确保跨服务器的设备占用检查
3. **Token 验证**：Stream Server 验证 JWT 签名和权限
4. **自动过期**：Token 自动过期，无需主动清理会话

### 会话生成流程

```go
func (c *StreamClient) GenerateSessionTokens(
    ctx context.Context,
    deviceID string,
    userID string,
    agentID string,
    ttl time.Duration,
) (*SessionTokens, error) {
    // 1. 生成会话 ID
    sessionID := GenerateSessionID()

    // 2. 使用 Redis 分布式锁锁定设备
    if c.deviceLock != nil {
        err := c.deviceLock.LockDevice(ctx, deviceID, sessionID, ttl)
        if err != nil {
            return nil, fmt.Errorf("device is occupied")
        }
    }

    // 3. 选择 Stream Server
    server, err := c.SelectServer()
    if err != nil {
        c.deviceLock.UnlockDevice(ctx, deviceID, sessionID)
        return nil, err
    }

    // 4. 生成 WebSocket URL
    userWSURL := fmt.Sprintf("ws://%s/ws/user?session_key=", server)
    agentWSURL := fmt.Sprintf("ws://%s/ws/agent?session_key=", server)

    // 5. 生成用户 Token
    userToken, err := c.sessionMgr.GenerateUserSession(
        sessionID, deviceID, userID,
        []string{"view", "control"},
        ttl,
    )

    // 6. 生成 Agent Token
    agentToken, err := c.sessionMgr.GenerateAgentSession(
        sessionID, deviceID, agentID, agentWSURL+agentToken, ttl,
    )

    // 7. 发送 stream.start 命令到 Agent
    // ...

    return &SessionTokens{
        SessionID:  sessionID,
        UserToken:  userToken,
        AgentToken: agentToken,
        StreamURL:  streamURL,
        UserWSURL:  userWSURL + userToken,
        AgentWSURL: agentWSURL + agentToken,
        ExpiresAt:  time.Now().Add(ttl).Unix(),
    }, nil
}
```

## 部署

### Docker 构建

```dockerfile
# Dockerfile
FROM golang:1.21-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o server ./cmd/server

FROM alpine:latest
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /root/
COPY --from=builder /app/server .
COPY --from=builder /app/configs ./configs
EXPOSE 8080
CMD ["./server"]
```

### 环境变量

```bash
# Server
SERVER_HOST=0.0.0.0
SERVER_PORT=8080

# Database
MONGODB_URI=mongodb://admin:password@localhost:27017
MONGODB_DATABASE=cloudphone

# Redis
REDIS_ADDR=localhost:6379
REDIS_PASSWORD=

# NATS
NATS_URL=nats://admin:cloudphone123@localhost:4222

# JWT
JWT_SECRET=your-jwt-secret
JWT_ACCESS_TTL=86400
JWT_SESSION_SECRET=your-session-secret
JWT_SESSION_TTL=300

# Storage
STORAGE_TYPE=minio
MINIO_ENDPOINT=localhost:9000
MINIO_ACCESS_KEY=minioadmin
MINIO_SECRET_KEY=minioadmin
MINIO_BUCKET=cloudphone
```
