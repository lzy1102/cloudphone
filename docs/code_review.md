# 代码规范文档

本文档定义了云手机项目的编码规范、代码审查流程和质量要求。

## 目录

- [Go 编码规范](#go-编码规范)
- [Python 编码规范](#python-编码规范)
- [TypeScript/Vue 编码规范](#typescriptvue-编码规范)
- [代码审查流程](#代码审查流程)
- [质量要求](#质量要求)
- [静态分析工具](#静态分析工具)

---

## Go 编码规范

### 命名规范

#### 包名
- 全小写，不使用下划线或驼峰
- 简短、有意义，通常为单个单词
- 包名应与目录名一致

```go
// 好的包名
package handler
package service
package repository
package errors

// 不好的包名
package handlers
package Handler
package my_service
```

#### 文件名
- 全小写，使用下划线分隔
- 与文件中主要类型或功能相关

```go
// 好的文件名
device_service.go
user_repository.go
device_handler.go

// 不好的文件名
deviceService.go
DeviceService.go
service.go
```

#### 接口命名
- 接口名通常以 `-er` 结尾，表示行为
- 单方法接口通常以方法名+er 命名

```go
// 好的接口命名
type Reader interface {
    Read(p []byte) (n int, err error)
}

type DeviceRepository interface {
    Create(ctx context.Context, device *Device) error
    FindByID(ctx context.Context, id string) (*Device, error)
}

// 不好的接口命名
type IDeviceRepository interface {}
type DeviceRepositoryInterface interface {}
```

#### 结构体命名
- 使用驼峰命名法
- 导出类型首字母大写
- 非导出类型首字母小写

```go
// 好的结构体命名
type Device struct {
    ID       string
    Name     string
    Status   DeviceStatus
    Config   *DeviceConfig
}

type deviceCache struct {
    devices map[string]*Device
}

// 不好的结构体命名
type device struct {}
type Device_Struct struct {}
type DEVICE struct {}
```

#### 常量命名
- 导出常量使用驼峰命名法或全大写+下划线
- 非导出常量使用驼峰命名法

```go
// 好的常量命名
const (
    DeviceStatusCreating = "creating"
    DeviceStatusRunning  = "running"
    DeviceStatusStopped  = "stopped"
)

const defaultTimeout = 30 * time.Second

// 不好的常量命名
const (
    device_status_creating = "creating"
    DEVICE_STATUS_RUNNING  = "running"
)
```

#### 变量命名
- 使用驼峰命名法
- 缩写词保持一致（如 ID, URL, HTTP）

```go
// 好的变量命名
userID := "123"
deviceURL := "http://example.com"
httpClient := &http.Client{}

// 不好的变量命名
user_id := "123"
deviceUrl := "http://example.com"
HTTPClient := &http.Client{}
```

### 错误处理

#### 错误定义
使用统一的 `AppError` 类型，定义在 `pkg/errors/errors.go`

```go
// 好的错误定义
var (
    ErrDeviceNotFound = &AppError{
        Code: 3001,
        Message: "设备不存在",
        HTTPStatus: http.StatusNotFound,
    }
    ErrUnauthorized = &AppError{
        Code: 2001,
        Message: "未授权访问",
        HTTPStatus: http.StatusUnauthorized,
    }
)

// 不好的错误定义
var (
    DeviceNotFound = errors.New("device not found")
    errUnauthorized = errors.New("unauthorized")
)
```

#### 错误处理模式
- 总是检查错误
- 使用 `errors.Wrap` 保留错误上下文
- 避免吞没错误

```go
// 好的错误处理
func (s *DeviceService) GetDevice(ctx context.Context, id string) (*Device, error) {
    device, err := s.repo.FindByID(ctx, id)
    if err != nil {
        if errors.Is(err, mongo.ErrNoDocuments) {
            return nil, ErrDeviceNotFound
        }
        return nil, fmt.Errorf("failed to find device: %w", err)
    }
    return device, nil
}

// 不好的错误处理
func (s *DeviceService) GetDevice(ctx context.Context, id string) (*Device, error) {
    device, _ := s.repo.FindByID(ctx, id)  // 不要忽略错误
    return device, nil
}
```

#### 错误返回
- 错误作为最后一个返回值
- 成功时返回 nil

```go
// 好的错误返回
func CreateDevice(ctx context.Context, req *CreateRequest) (*Device, error) {
    if req.Name == "" {
        return nil, ErrBadRequest
    }
    device := &Device{Name: req.Name}
    return device, nil
}

// 不好的错误返回
func CreateDevice(ctx context.Context, req *CreateRequest) (error, *Device) {}
func CreateDevice(ctx context.Context, req *CreateRequest) (*Device, error, error) {}
```

### 注释规范

#### 包注释
- 每个包都应有包注释
- 放在包声明之前

```go
// Package service 提供业务逻辑层实现
// 包含设备、用户、计费等核心业务服务
package service
```

#### 导出类型/函数注释
- 所有导出的类型、函数、常量都应有注释
- 注释以名称开头

```go
// DeviceService 设备服务
// 负责设备的创建、启动、停止等核心操作
type DeviceService struct {
    deviceRepo *repository.DeviceRepository
}

// CreateDevice 创建新设备
// 如果用户配额不足，返回 ErrQuotaExceeded 错误
func (s *DeviceService) CreateDevice(ctx context.Context, userID string, req *CreateRequest) (*Device, error) {
    // ...
}
```

#### 行内注释
- 解释"为什么"而不是"是什么"
- 代码本身已经很清晰的不需要注释

```go
// 好的行内注释
// 使用加权轮询选择 Agent，考虑当前负载和地理位置
agent := s.selectAgent(req.Region, req.PreferredAgentID)

// 不好的行内注释
// 获取 Agent
agent := s.getAgent()
```

### 代码组织

#### 文件结构
```go
// 标准文件结构
package handler

import (
    // 标准库
    "context"
    "fmt"

    // 第三方库
    "github.com/gin-gonic/gin"
    "go.mongodb.org/mongo-driver/bson/primitive"

    // 内部包
    "github.com/cloudphone/api-gateway/internal/model"
    "github.com/cloudphone/api-gateway/internal/service"
)

// 类型定义
type DeviceHandler struct {}

// 构造函数
func NewDeviceHandler() *DeviceHandler {}

// 方法实现
func (h *DeviceHandler) Create(c *gin.Context) {}
```

#### 依赖注入
- 使用构造函数注入依赖
- 依赖作为接口类型接收

```go
// 好的依赖注入
func NewDeviceService(
    deviceRepo repository.DeviceRepository,
    userRepo repository.UserRepository,
    agentMgr *agent.Manager,
) *DeviceService {
    return &DeviceService{
        deviceRepo: deviceRepo,
        userRepo:   userRepo,
        agentMgr:   agentMgr,
    }
}

// 不好的依赖注入
func NewDeviceService() *DeviceService {
    return &DeviceService{
        deviceRepo: repository.NewDeviceRepository(),  // 硬编码依赖
    }
}
```

### Context 使用
- 第一个参数始终是 `context.Context`
- 传递请求级别的超时和取消信号

```go
// 好的 Context 使用
func (s *DeviceService) CreateDevice(ctx context.Context, req *CreateRequest) (*Device, error) {
    // 使用 ctx 传递到所有子调用
    device, err := s.repo.Create(ctx, req)
    if err != nil {
        return nil, err
    }
    return device, nil
}

// 不好的 Context 使用
func (s *DeviceService) CreateDevice(req *CreateRequest) (*Device, error) {}
func (s *DeviceService) CreateDevice(ctx context.Context, req *CreateRequest) (*Device, error) {
    // 不要创建新的 context，除非有特殊需求
    newCtx := context.Background()
    return s.repo.Create(newCtx, req)
}
```

---

## Python 编码规范

### PEP 8 规范
项目遵循 [PEP 8](https://peps.python.org/pep-0008/) 规范，使用以下工具自动检查：
- **Black**: 代码格式化（行长度 100）
- **Ruff**: 快速 Linter
- **MyPy**: 类型检查

### 命名规范

#### 模块和包名
- 全小写，使用下划线

```python
# 好的模块名
# nats_client.py
# device_manager.py
# stream_handler.py

# 不好的模块名
# NatsClient.py
# deviceManager.py
```

#### 类名
- 使用驼峰命名法 (CapWords)

```python
# 好的类名
class NatsClient:
    pass

class DeviceManager:
    pass

# 不好的类名
class nats_client:
    pass

class device_manager:
    pass
```

#### 函数和变量名
- 全小写，使用下划线分隔

```python
# 好的函数和变量名
def get_device(device_id: str) -> Device:
    pass

device_count = 10
is_running = True

# 不好的函数和变量名
def GetDevice(deviceId: str) -> Device:
    pass

deviceCount = 10
isRunning = True
```

#### 常量
- 全大写，使用下划线分隔

```python
# 好的常量命名
MAX_DEVICES = 50
DEFAULT_TIMEOUT = 30
NATS_URL = "nats://localhost:4222"

# 不好的常量命名
max_devices = 50
default_timeout = 30
```

#### 私有成员
- 单下划线前缀表示"内部使用"
- 双下划线前缀触发名称修饰（谨慎使用）

```python
class DeviceManager:
    def __init__(self):
        self._devices: Dict[str, Device] = {}  # 内部使用
        self.__private_var: int = 0  # 名称修饰

    def _internal_method(self):  # 内部方法
        pass

    def public_method(self):  # 公共方法
        pass
```

### 类型注解
所有公共 API 必须有类型注解

```python
# 好的类型注解
from typing import Dict, List, Optional, Any, Callable
from nats.aio.msg import Msg

async def publish(
    self,
    subject: str,
    data: Dict[str, Any],
) -> None:
    """发布消息到 NATS"""
    payload = json.dumps(data, default=str).encode()
    await self._nc.publish(subject, payload)

async def subscribe(
    self,
    subject: str,
    handler: Callable[[Msg], Any],
    queue: Optional[str] = None,
) -> Any:
    """订阅消息"""
    sub = await self._nc.subscribe(subject, cb=handler, queue=queue)
    return sub

# 不好的类型注解
async def publish(subject, data):  # 缺少类型注解
    pass

async def publish(subject: str, data: dict) -> None:  # 应使用 Dict[str, Any]
    pass
```

### asyncio 最佳实践

#### 异步函数命名
- 异步函数使用 `async/await` 语法
- 函数名保持与同步函数一致的命名风格

```python
# 好的异步函数
async def connect_to_nats() -> None:
    """连接 NATS"""
    self._nc = await nats.connect(servers=[self.url])

async def publish_message(subject: str, data: dict) -> None:
    """发布消息"""
    await self._nc.publish(subject, json.dumps(data).encode())

# 不好的异步函数
async def connectToNats():  # 应使用 snake_case
    pass

def publish_message(subject: str, data: dict):  # 异步操作应使用 async def
    await self._nc.publish(subject, json.dumps(data).encode())
```

#### 异步上下文管理器
资源清理使用异步上下文管理器

```python
# 好的异步上下文管理
class AsyncResource:
    async def __aenter__(self):
        await self.connect()
        return self

    async def __aexit__(self, exc_type, exc_val, exc_tb):
        await self.close()

# 使用
async with AsyncResource() as resource:
    await resource.do_something()
```

#### 并发控制
使用 `asyncio.TaskGroup` (Python 3.11+) 或 `asyncio.gather`

```python
# 好的并发控制
async def start_devices(device_ids: List[str]) -> None:
    tasks = [self._start_device(device_id) for device_id in device_ids]
    results = await asyncio.gather(*tasks, return_exceptions=True)
    for result in results:
        if isinstance(result, Exception):
            logger.error(f"Failed to start device: {result}")

# 不好的并发控制
async def start_devices(device_ids: List[str]) -> None:
    for device_id in device_ids:  # 顺序执行，没有并发
        await self._start_device(device_id)
```

### 配置管理
使用 Pydantic 进行配置管理

```python
# 好的配置管理
from pydantic import Field
from pydantic_settings import BaseSettings, SettingsConfigDict

class Settings(BaseSettings):
    """全局配置"""
    model_config = SettingsConfigDict(
        env_file=".env",
        env_file_encoding="utf-8",
        extra="ignore"
    )

    agent_id: str = Field(default="agent-001", description="Agent ID")
    max_devices: int = Field(default=50, description="最大设备数")
    nats_url: str = Field(default="nats://localhost:4222", description="NATS URL")

@lru_cache
def get_settings() -> Settings:
    """获取配置单例"""
    return Settings()

# 使用
settings = get_settings()
logger.info(f"Agent {settings.agent_id} starting...")
```

### 日志规范
使用 `loguru` 作为日志库

```python
from loguru import logger

# 配置日志
logger.remove()
logger.add(
    sys.stdout,
    format="<green>{time:YYYY-MM-DD HH:mm:ss}</green> | <level>{level: <8}</level> | <cyan>{name}</cyan>:<cyan>{function}</cyan>:<cyan>{line}</cyan> - <level>{message}</level>",
    level="INFO"
)

# 使用日志
logger.info("Agent starting...")
logger.debug(f"Device created: {device_id}")
logger.warning("High memory usage: {}%", memory_percent)
logger.error(f"Failed to connect: {e}")
logger.exception("Exception occurred")
```

---

## TypeScript/Vue 编码规范

### TypeScript 规范

#### 类型定义
使用 TypeScript 严格模式，所有变量和函数必须有类型

```typescript
// 好的类型定义
interface Device {
  id: string
  name: string
  status: DeviceStatus
  config?: DeviceConfig
  tags: string[]
  created_at: string
}

type DeviceStatus = 'creating' | 'running' | 'stopped' | 'error'

async function fetchDevices(params: ListDevicesRequest): Promise<ApiResponse<Device[]>> {
  const response = await request.get<Device[]>('/devices', { params })
  return response.data
}

// 不好的类型定义
interface Device {
  id: any  // 应避免使用 any
  name: string
  status: string  // 应使用联合类型
}

async function fetchDevices(params): Promise {  // 缺少类型注解
  // ...
}
```

#### 命名规范
- 接口：驼峰命名，以 `I` 开头（可选，本项目不使用）
- 类型：驼峰命名
- 常量：全大写+下划线
- 函数/变量：驼峰命名

```typescript
// 好的命名
interface User {
  userId: string
  userName: string
}

type ApiResponse<T> = {
  data: T
  code: number
  message: string
}

const API_BASE_URL = 'https://api.example.com'
const MAX_RETRY_COUNT = 3

async function fetchUserData(): Promise<User> {
  const response = await fetch(`${API_BASE_URL}/users`)
  return response.json()
}

// 不好的命名
interface user {}  // 接口名应大写开头
interface IUser {}  // 不需要 I 前缀
const apiBaseUrl = ''  // 常量应全大写
function fetch_user_data() {}  // 应使用驼峰命名
```

### Vue 3 规范

#### 组件命名
- 组件文件使用 PascalCase
- 单文件组件组件名使用 PascalCase

```vue
<!-- 好的组件命名 -->
<!-- DeviceList.vue -->
<script setup lang="ts">
import { defineComponent } from 'vue'

export default defineComponent({
  name: 'DeviceList'
})
</script>

<!-- 不好的组件命名 -->
<!-- deviceList.vue -->
<!-- device-list.vue -->
```

#### Composition API
优先使用 `<script setup>` 语法

```vue
<!-- 好的 Composition API 使用 -->
<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'

interface Device {
  id: string
  name: string
  status: string
}

const router = useRouter()
const devices = ref<Device[]>([])
const loading = ref(false)

const runningDevices = computed(() =>
  devices.value.filter(d => d.status === 'running')
)

async function fetchDevices() {
  loading.value = true
  try {
    const response = await deviceApi.list()
    devices.value = response.data
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  fetchDevices()
})
</script>

<!-- 不好的 Composition API 使用 -->
<script>
export default {
  data() {
    return {
      devices: [],
      loading: false
    }
  },
  methods: {
    async fetchDevices() {
      this.loading = true
      // ...
    }
  }
}
</script>
```

#### Props 定义
使用 TypeScript 类型定义 Props

```vue
<!-- 好的 Props 定义 -->
<script setup lang="ts">
interface Props {
  deviceId: string
  title?: string
  readonly?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  title: 'Default Title',
  readonly: false
})

// 使用
console.log(props.deviceId)
</script>

<!-- 不好的 Props 定义 -->
<script setup lang="ts">
const props = defineProps({
  deviceId: String,
  title: {
    type: String,
    default: 'Default Title'
  }
})
</script>
```

#### Emits 定义
明确定义组件触发的事件

```vue
<!-- 好的 Emits 定义 -->
<script setup lang="ts">
interface Emits {
  (e: 'update', value: string): void
  (e: 'delete', id: string): void
  (e: 'change', payload: { id: string; value: number }): void
}

const emit = defineEmits<Emits>()

function handleUpdate(value: string) {
  emit('update', value)
}
</script>

<!-- 不好的 Emits 定义 -->
<script setup lang="ts">
const emit = defineEmits(['update', 'delete', 'change'])
</script>
```

#### 模板规范
- 使用 `v-bind` 缩写 `:`
- 使用 `v-on` 缩写 `@`
- 属性顺序：`v-if` > `v-for` > `v-show` > `v-model` > `@事件` > `:属性`

```vue
<!-- 好的模板写法 -->
<template>
  <div class="device-list">
    <el-button
      v-if="hasPermission"
      type="primary"
      :loading="loading"
      @click="handleCreate"
    >
      创建设备
    </el-button>

    <el-table
      v-for="device in devices"
      :key="device.id"
      :data="device"
      @selection-change="handleSelection"
    >
      <el-table-column prop="name" label="设备名称" />
    </el-table>
  </div>
</template>

<!-- 不好的模板写法 -->
<template>
  <div class="device-list">
    <el-button
      v-bind:type="buttonType"
      v-on:click="handleCreate"
      v-show="hasPermission"
    >
      创建设备
    </el-button>
  </div>
</template>
```

---

## 代码审查流程

### PR 提交规范

#### 分支命名
```
feature/功能描述      # 新功能
fix/问题描述          # Bug 修复
refactor/重构描述     # 代码重构
docs/文档描述         # 文档更新
test/测试描述         # 测试相关
```

#### Commit 消息格式
```
<type>(<scope>): <subject>

<body>

<footer>
```

**Type 类型:**
- `feat`: 新功能
- `fix`: Bug 修复
- `docs`: 文档更新
- `style`: 代码格式（不影响代码运行）
- `refactor`: 重构
- `perf`: 性能优化
- `test`: 测试
- `chore`: 构建/工具链相关

**示例:**
```
feat(device): add batch delete functionality

Add batch delete API for devices with confirmation dialog.
Users can now delete multiple devices at once from the list view.

Closes #123
```

#### PR 标题格式
```
[模块] 简短描述

详细描述（可选）

相关 Issue: #123
```

**示例:**
```
[Device] 添加批量删除功能

- 新增批量删除 API
- 添加确认对话框
- 更新前端批量操作按钮

相关 Issue: #123
```

### Review 检查清单

#### 功能检查
- [ ] PR 描述清楚，说明目的和变更内容
- [ ] 代码实现了预期功能
- [ ] 边界情况已处理
- [ ] 错误处理完善
- [ ] 没有引入新的 Bug

#### 代码质量
- [ ] 代码符合项目编码规范
- [ ] 命名清晰，易于理解
- [ ] 逻辑简洁，没有冗余代码
- [ ] 没有硬编码的配置值
- [ ] 适当的代码注释

#### 测试
- [ ] 包含单元测试
- [ ] 测试覆盖核心逻辑
- [ ] 测试通过
- [ ] 手动测试验证

#### 性能与安全
- [ ] 没有性能问题
- [ ] 没有安全漏洞
- [ ] 敏感信息不泄露
- [ ] 资源正确释放

#### 文档
- [ ] API 文档已更新
- [ ] README 已更新（如需要）
- [ ] 变更日志已更新

### Review 流程
1. **提交 PR**: 创建 Pull Request，填写模板
2. **自动检查**: CI 运行测试、Lint 检查
3. **人工审查**: 至少一名 Reviewer 审查代码
4. **修改反馈**: 根据 Review 意见修改
5. **批准合并**: Reviewer 批准后合并

---

## 质量要求

### 测试覆盖率

| 模块 | 最低覆盖率 | 推荐覆盖率 |
|------|-----------|-----------|
| 核心业务逻辑 | 70% | 85% |
| API 处理层 | 60% | 75% |
| 工具函数 | 80% | 90% |
| 前端组件 | 50% | 70% |

### 代码复杂度

#### 圈复杂度 (Cyclomatic Complexity)
- 函数圈复杂度不超过 10
- 推荐: 5 以下

```go
// 好的低复杂度代码
func getStatusType(status string) string {
    statusMap := map[string]string{
        "running": "success",
        "stopped": "info",
        "creating": "warning",
        "error": "danger",
    }
    return statusMap[status]
}

// 不好的高复杂度代码
func getStatusType(status string) string {
    if status == "running" {
        return "success"
    } else if status == "stopped" {
        return "info"
    } else if status == "creating" {
        return "warning"
    } else if status == "error" {
        return "danger"
    } else {
        return "info"
    }
}
```

#### 函数长度
- 函数不超过 50 行
- 推荐: 30 行以下

#### 文件长度
- 文件不超过 500 行
- 推荐: 300 行以下

### 性能要求
- API 响应时间: < 200ms (P95)
- 数据库查询: 单次查询 < 100ms
- 前端首屏加载: < 2s
- WebSocket 延迟: < 50ms

---

## 静态分析工具

### Go 工具
```bash
# 格式化
go fmt ./...

# Lint
golangci-lint run

# 检查
go vet ./...

# 测试覆盖率
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out
```

### Python 工具
```bash
# 格式化
black agent/

# Lint
ruff check agent/

# 类型检查
mypy agent/

# 测试
pytest agent/ --cov=agent --cov-report=html
```

### TypeScript/Vue 工具
```bash
# Lint
npm run lint

# 格式化
npm run format

# 类型检查
npx vue-tsc --noEmit

# 测试
npm run test
```

### CI/CD 集成
项目使用 GitHub Actions 进行持续集成，每次 PR 会自动运行:
- 代码格式检查
- Lint 检查
- 单元测试
- 类型检查
- 构建验证

---

## 附录

### 相关文档
- [Go Code Review Comments](https://github.com/golang/go/wiki/CodeReviewComments)
- [PEP 8 -- Style Guide for Python Code](https://peps.python.org/pep-0008/)
- [Vue 3 Style Guide](https://vuejs.org/style-guide/)
- [TypeScript Handbook](https://www.typescriptlang.org/docs/handbook/intro.html)

### 工具配置
- **Go**: `.golangci.yml`
- **Python**: `agent/pyproject.toml`
- **TypeScript/Vue**: `frontend/package.json`
