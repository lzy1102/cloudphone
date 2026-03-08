# 云手机系统项目结构规范

本文档定义了云手机系统的代码组织结构、命名规范和最佳实践，确保代码清晰、可读、可复用。

---

## 1. 项目总览

```
cloudphone/
├── docs/                      # 文档
│   ├── ARCHITECTURE.md        # 架构设计
│   ├── API.md                 # API 文档
│   ├── DEPLOYMENT.md          # 部署文档
│   └── PROJECT_STRUCTURE.md   # 本文档
│
├── frontend/                  # Vue 3 前端
├── api-gateway/               # Golang API 网关
├── agent/                     # Python Agent
├── deploy/                    # 部署配置
├── scripts/                   # 脚本工具
└── proto/                     # gRPC 协议定义
```

---

## 2. API Gateway (Golang)

### 2.1 目录结构

```
api-gateway/
├── cmd/                       # 入口程序
│   └── server/
│       └── main.go            # 主入口
│
├── internal/                  # 私有代码（不可被外部导入）
│   ├── config/                # 配置管理
│   │   ├── config.go          # 配置结构体
│   │   └── loader.go          # 配置加载器
│   │
│   ├── handler/               # HTTP 处理器（按模块组织）
│   │   ├── auth.go            # 认证相关
│   │   ├── device.go          # 设备管理
│   │   ├── backup.go          # 备份管理
│   │   ├── billing.go         # 计费管理
│   │   └── admin.go           # 管理功能
│   │
│   ├── middleware/            # 中间件
│   │   ├── auth.go            # JWT 认证
│   │   ├── cors.go            # CORS 处理
│   │   ├── ratelimit.go       # 限流
│   │   ├── logger.go          # 日志
│   │   └── recovery.go        # 异常恢复
│   │
│   ├── service/               # 业务逻辑层
│   │   ├── auth_service.go
│   │   ├── device_service.go
│   │   ├── billing_service.go
│   │   └── notification_service.go
│   │
│   ├── repository/            # 数据访问层
│   │   ├── user_repo.go
│   │   ├── device_repo.go
│   │   └── billing_repo.go
│   │
│   ├── model/                 # 数据模型
│   │   ├── user.go
│   │   ├── device.go
│   │   ├── backup.go
│   │   └── billing.go
│   │
│   └── grpc/                  # gRPC 客户端
│       ├── agent_client.go
│       └── proto/             # 生成的 protobuf 代码
│
├── pkg/                       # 公共库（可被外部导入）
│   ├── errors/                # 错误处理
│   │   ├── errors.go          # 错误定义
│   │   └── codes.go           # 错误码
│   │
│   ├── response/              # 响应封装
│   │   └── response.go
│   │
│   ├── jwt/                   # JWT 工具
│   │   └── jwt.go
│   │
│   ├── logger/                # 日志工具
│   │   └── logger.go
│   │
│   └── utils/                 # 通用工具
│       ├── hash.go
│       ├── random.go
│       └── time.go
│
├── api/                       # API 定义
│   └── openapi.yaml           # OpenAPI 规范
│
├── configs/                   # 配置文件
│   ├── config.yaml
│   └── config.prod.yaml
│
├── migrations/                # 数据库迁移
│   └── 001_init_indexes.js
│
├── tests/                     # 测试
│   ├── integration/           # 集成测试
│   └── mocks/                 # Mock 对象
│
├── go.mod
├── go.sum
├── Makefile
└── Dockerfile
```

### 2.2 命名规范

```go
// 包名：小写单词，不使用下划线
package userservice

// 文件名：小写 + 下划线
// user_service.go

// 接口名：动词 + 名词，以 er/ior 结尾
type UserRepository interface {}
type DeviceService interface {}

// 结构体名：大驼峰
type UserService struct {}

// 函数/方法名：大驼峰（公开）或小驼峰（私有）
func (s *UserService) CreateUser() {}
func (s *UserService) validatePassword() {}

// 常量：全大写 + 下划线（或首字母大写）
const (
    MaxRetryCount     = 3
    DefaultTimeoutSec = 30
)

// 枚举常量：类型_描述
const (
    StatusPending   = "pending"
    StatusRunning   = "running"
    StatusCompleted = "completed"
)
```

### 2.3 分层架构

```
┌─────────────────────────────────────────────────────────────────┐
│                         Handler 层                               │
│  - 接收 HTTP 请求                                                │
│  - 参数校验                                                      │
│  - 调用 Service                                                  │
│  - 返回响应                                                      │
└───────────────────────────────┬─────────────────────────────────┘
                                │
┌───────────────────────────────▼─────────────────────────────────┐
│                         Service 层                               │
│  - 业务逻辑                                                      │
│  - 事务管理                                                      │
│  - 调用 Repository                                               │
│  - 调用外部服务                                                   │
└───────────────────────────────┬─────────────────────────────────┘
                                │
┌───────────────────────────────▼─────────────────────────────────┐
│                        Repository 层                             │
│  - 数据库操作                                                    │
│  - 缓存操作                                                      │
│  - 数据访问抽象                                                   │
└─────────────────────────────────────────────────────────────────┘
```

### 2.4 错误处理

```go
// pkg/errors/errors.go
package errors

import (
    "fmt"
    "net/http"
)

// AppError 应用错误
type AppError struct {
    Code       int    `json:"code"`
    Message    string `json:"message"`
    HTTPStatus int    `json:"-"`
    Err        error  `json:"-"`
}

func (e *AppError) Error() string {
    if e.Err != nil {
        return fmt.Sprintf("[%d] %s: %v", e.Code, e.Message, e.Err)
    }
    return fmt.Sprintf("[%d] %s", e.Code, e.Message)
}

// 预定义错误
var (
    ErrUnauthorized     = &AppError{Code: 1001, Message: "未授权", HTTPStatus: http.StatusUnauthorized}
    ErrForbidden        = &AppError{Code: 1002, Message: "无权限", HTTPStatus: http.StatusForbidden}
    ErrNotFound         = &AppError{Code: 1003, Message: "资源不存在", HTTPStatus: http.StatusNotFound}
    ErrBadRequest       = &AppError{Code: 1004, Message: "请求参数错误", HTTPStatus: http.StatusBadRequest}
    ErrInternal         = &AppError{Code: 1005, Message: "服务器内部错误", HTTPStatus: http.StatusInternalServerError}
    ErrDeviceNotFound   = &AppError{Code: 2001, Message: "设备不存在", HTTPStatus: http.StatusNotFound}
    ErrInsufficientBalance = &AppError{Code: 4001, Message: "余额不足", HTTPStatus: http.StatusBadRequest}
)

// Wrap 包装错误
func Wrap(err error, appErr *AppError) *AppError {
    return &AppError{
        Code:       appErr.Code,
        Message:    appErr.Message,
        HTTPStatus: appErr.HTTPStatus,
        Err:        err,
    }
}
```

### 2.5 响应封装

```go
// pkg/response/response.go
package response

import (
    "github.com/gin-gonic/gin"
)

type Response struct {
    Code    int         `json:"code"`
    Message string      `json:"message"`
    Data    interface{} `json:"data,omitempty"`
}

type PageData struct {
    Total int64       `json:"total"`
    Items interface{} `json:"items"`
}

func Success(c *gin.Context, data interface{}) {
    c.JSON(200, Response{
        Code:    0,
        Message: "success",
        Data:    data,
    })
}

func SuccessWithPage(c *gin.Context, items interface{}, total int64) {
    c.JSON(200, Response{
        Code:    0,
        Message: "success",
        Data: PageData{
            Total: total,
            Items: items,
        },
    })
}

func Error(c *gin.Context, err error) {
    if appErr, ok := err.(*errors.AppError); ok {
        c.JSON(appErr.HTTPStatus, Response{
            Code:    appErr.Code,
            Message: appErr.Message,
        })
        return
    }
    c.JSON(500, Response{
        Code:    1005,
        Message: "服务器内部错误",
    })
}
```

### 2.6 依赖注入

```go
// internal/container/container.go
package container

import (
    "go.uber.org/dig"
)

// Container 依赖注入容器
type Container struct {
    *dig.Container
}

func NewContainer() *Container {
    c := &Container{dig.New()}
    c.provideDefaults()
    return c
}

func (c *Container) provideDefaults() {
    // 基础设施
    c.Provide(NewDatabase)
    c.Provide(NewRedisClient)
    c.Provide(NewMinIOClient)
    c.Provide(NewNATSClient)

    // Repository
    c.Provide(repository.NewUserRepository)
    c.Provide(repository.NewDeviceRepository)
    c.Provide(repository.NewBillingRepository)

    // Service
    c.Provide(service.NewAuthService)
    c.Provide(service.NewDeviceService)
    c.Provide(service.NewBillingService)
}

// 使用示例
func main() {
    c := container.NewContainer()

    var handler *handler.DeviceHandler
    c.Invoke(func(h *handler.DeviceHandler) {
        handler = h
    })

    // 启动服务器...
}
```

---

## 3. Agent (Python)

### 3.1 目录结构

```
agent/
├── main.py                    # 入口程序
├── config.py                  # 配置管理
│
├── core/                      # 核心模块
│   ├── __init__.py
│   ├── container_manager.py   # 容器管理
│   ├── device_pool.py         # 设备池管理
│   └── resource_monitor.py    # 资源监控
│
├── stream/                    # 视频推流
│   ├── __init__.py
│   ├── server.py              # WebSocket 服务器
│   ├── encoder.py             # 视频编码器
│   └── screen_capture.py      # 屏幕捕获
│
├── control/                   # 控制模块
│   ├── __init__.py
│   ├── touch.py               # 触摸控制
│   ├── keyboard.py            # 键盘输入
│   └── clipboard.py           # 剪贴板同步
│
├── automation/                # 自动化模块
│   ├── __init__.py
│   ├── executor.py            # 脚本执行器
│   ├── sandbox.py             # 安全沙箱
│   └── actions/               # 动作库
│       ├── __init__.py
│       ├── base.py            # 基类
│       ├── touch_actions.py   # 触摸动作
│       ├── image_actions.py   # 图像识别
│       └── ocr_actions.py     # 文字识别
│
├── backup/                    # 备份模块
│   ├── __init__.py
│   ├── manager.py             # 备份管理
│   ├── storage.py             # 存储后端
│   └── compressor.py          # 压缩处理
│
├── grpc/                      # gRPC 服务
│   ├── __init__.py
│   ├── server.py              # gRPC 服务器
│   └── handlers/              # 处理器
│       ├── device_handler.py
│       └── backup_handler.py
│
├── utils/                     # 工具模块
│   ├── __init__.py
│   ├── logger.py              # 日志工具
│   ├── retry.py               # 重试装饰器
│   ├── async_helpers.py       # 异步工具
│   └── docker_client.py       # Docker 客户端封装
│
├── models/                    # 数据模型
│   ├── __init__.py
│   ├── device.py
│   ├── backup.py
│   └── task.py
│
├── tests/                     # 测试
│   ├── __init__.py
│   ├── conftest.py            # pytest 配置
│   ├── test_container.py
│   └── test_automation.py
│
├── requirements.txt
├── requirements-dev.txt
├── pyproject.toml
├── Makefile
└── Dockerfile
```

### 3.2 命名规范

```python
# 模块名：小写 + 下划线
# container_manager.py

# 类名：大驼峰
class ContainerManager:
    pass

# 函数名：小写 + 下划线
async def start_container(device_id: str) -> bool:
    pass

# 私有方法：单下划线前缀
def _validate_config(config: dict) -> bool:
    pass

# 常量：全大写 + 下划线
MAX_RETRY_COUNT = 3
DEFAULT_TIMEOUT_SECONDS = 30

# 枚举：类名大驼峰，成员全大写
class DeviceStatus(Enum):
    PENDING = "pending"
    RUNNING = "running"
    STOPPED = "stopped"
```

### 3.3 异步编程规范

```python
# utils/async_helpers.py
import asyncio
from functools import wraps
from typing import Callable, TypeVar, ParamSpec

P = ParamSpec('P')
T = TypeVar('T')

def async_retry(
    max_attempts: int = 3,
    delay: float = 1.0,
    backoff: float = 2.0,
    exceptions: tuple = (Exception,)
):
    """异步重试装饰器"""
    def decorator(func: Callable[P, T]) -> Callable[P, T]:
        @wraps(func)
        async def wrapper(*args: P.args, **kwargs: P.kwargs) -> T:
            last_exception = None
            current_delay = delay

            for attempt in range(max_attempts):
                try:
                    return await func(*args, **kwargs)
                except exceptions as e:
                    last_exception = e
                    if attempt < max_attempts - 1:
                        await asyncio.sleep(current_delay)
                        current_delay *= backoff

            raise last_exception
        return wrapper
    return decorator

# 使用示例
@async_retry(max_attempts=3, delay=1.0)
async def start_container(device_id: str) -> bool:
    # 启动容器逻辑
    pass
```

### 3.4 配置管理

```python
# config.py
from pydantic import BaseSettings, Field
from typing import Optional

class Settings(BaseSettings):
    # 服务配置
    service_name: str = "cloudphone-agent"
    service_version: str = "1.0.0"
    debug: bool = False

    # Agent 配置
    agent_id: str = Field(..., env="AGENT_ID")
    agent_region: str = Field(default="cn-east-1", env="AGENT_REGION")

    # 数据库
    mongodb_uri: str = Field(..., env="MONGODB_URI")

    # MinIO
    minio_endpoint: str = Field(..., env="MINIO_ENDPOINT")
    minio_access_key: str = Field(..., env="MINIO_ACCESS_KEY")
    minio_secret_key: str = Field(..., env="MINIO_SECRET_KEY")

    # 资源限制
    max_devices: int = 20
    max_concurrent_tasks: int = 5

    class Config:
        env_file = ".env"
        env_file_encoding = "utf-8"

# 全局配置实例
settings = Settings()
```

### 3.5 日志规范

```python
# utils/logger.py
import logging
import sys
from pathlib import Path
from loguru import logger

def setup_logger(
    log_level: str = "INFO",
    log_file: str = "logs/agent.log",
    rotation: str = "100 MB",
    retention: str = "7 days"
):
    """配置日志"""

    # 移除默认处理器
    logger.remove()

    # 控制台输出
    logger.add(
        sys.stdout,
        level=log_level,
        format="<green>{time:YYYY-MM-DD HH:mm:ss}</green> | "
               "<level>{level: <8}</level> | "
               "<cyan>{name}</cyan>:<cyan>{function}</cyan>:<cyan>{line}</cyan> | "
               "<level>{message}</level>",
        colorize=True
    )

    # 文件输出
    logger.add(
        log_file,
        level=log_level,
        format="{time:YYYY-MM-DD HH:mm:ss} | {level: <8} | {name}:{function}:{line} | {message}",
        rotation=rotation,
        retention=retention,
        compression="gz"
    )

    return logger

# 使用示例
log = logger.bind(module="container_manager")

async def start_device(device_id: str):
    log.info(f"Starting device {device_id}")
    try:
        # ...
        log.success(f"Device {device_id} started successfully")
    except Exception as e:
        log.error(f"Failed to start device {device_id}: {e}")
        raise
```

### 3.6 依赖注入

```python
# core/container.py
from dependency_injector import containers, providers
from dependency_injector.wiring import inject, Provide

class Container(containers.DeclarativeContainer):
    """依赖注入容器"""

    config = providers.Configuration()

    # 基础设施
    database = providers.Singleton(
        Database,
        uri=config.mongodb_uri
    )

    minio_client = providers.Singleton(
        MinIOClient,
        endpoint=config.minio_endpoint,
        access_key=config.minio_access_key,
        secret_key=config.minio_secret_key
    )

    # 服务
    container_manager = providers.Factory(
        ContainerManager,
        database=database,
        config=config
    )

    backup_manager = providers.Factory(
        BackupManager,
        minio_client=minio_client,
        database=database
    )

# 使用示例
@inject
async def start_device(
    device_id: str,
    container_manager: ContainerManager = Provide[Container.container_manager]
):
    await container_manager.start(device_id)
```

---

## 4. Frontend (Vue 3 + TypeScript)

### 4.1 目录结构

```
frontend/
├── src/
│   ├── main.ts                 # 入口文件
│   ├── App.vue                 # 根组件
│   │
│   ├── api/                    # API 调用
│   │   ├── index.ts            # API 导出
│   │   ├── request.ts          # Axios 封装
│   │   ├── auth.ts             # 认证 API
│   │   ├── device.ts           # 设备 API
│   │   └── billing.ts          # 计费 API
│   │
│   ├── assets/                 # 静态资源
│   │   ├── images/
│   │   ├── styles/
│   │   │   ├── variables.scss  # SCSS 变量
│   │   │   ├── mixins.scss     # SCSS 混入
│   │   │   └── global.scss     # 全局样式
│   │   └── fonts/
│   │
│   ├── components/             # 组件
│   │   ├── common/             # 通用组件
│   │   │   ├── Button.vue
│   │   │   ├── Modal.vue
│   │   │   ├── Table.vue
│   │   │   └── Pagination.vue
│   │   │
│   │   ├── device/             # 设备相关组件
│   │   │   ├── DeviceCard.vue
│   │   │   ├── DeviceList.vue
│   │   │   └── DeviceForm.vue
│   │   │
│   │   └── billing/            # 计费相关组件
│   │       ├── BalanceCard.vue
│   │       └── UsageChart.vue
│   │
│   ├── composables/            # 组合式函数
│   │   ├── useAuth.ts          # 认证逻辑
│   │   ├── useDevice.ts        # 设备逻辑
│   │   ├── useWebSocket.ts     # WebSocket 连接
│   │   └── useNotification.ts  # 通知逻辑
│   │
│   ├── layouts/                # 布局组件
│   │   ├── DefaultLayout.vue
│   │   ├── AuthLayout.vue
│   │   └── AdminLayout.vue
│   │
│   ├── router/                 # 路由
│   │   ├── index.ts
│   │   └── guards.ts           # 路由守卫
│   │
│   ├── stores/                 # Pinia 状态管理
│   │   ├── index.ts
│   │   ├── auth.ts             # 认证状态
│   │   ├── device.ts           # 设备状态
│   │   └── billing.ts          # 计费状态
│   │
│   ├── types/                  # TypeScript 类型
│   │   ├── index.ts
│   │   ├── user.ts
│   │   ├── device.ts
│   │   └── api.ts              # API 响应类型
│   │
│   ├── utils/                  # 工具函数
│   │   ├── format.ts           # 格式化工具
│   │   ├── validate.ts         # 验证工具
│   │   ├── storage.ts          # 本地存储
│   │   └── constants.ts        # 常量定义
│   │
│   ├── views/                  # 页面视图
│   │   ├── auth/
│   │   │   ├── Login.vue
│   │   │   ├── Register.vue
│   │   │   └── ForgotPassword.vue
│   │   │
│   │   ├── dashboard/
│   │   │   └── Dashboard.vue
│   │   │
│   │   ├── device/
│   │   │   ├── DeviceList.vue
│   │   │   ├── DeviceDetail.vue
│   │   │   └── DeviceControl.vue
│   │   │
│   │   └── billing/
│   │       ├── Balance.vue
│   │       └── UsageHistory.vue
│   │
│   └── plugins/                # 插件
│       ├── index.ts
│       └── i18n.ts             # 国际化
│
├── public/                     # 公共资源
│   └── favicon.ico
│
├── tests/                      # 测试
│   ├── unit/
│   └── e2e/
│
├── index.html
├── vite.config.ts
├── tsconfig.json
├── package.json
└── Dockerfile
```

### 4.2 命名规范

```typescript
// 文件名：小驼峰（.ts/.vue）
// deviceList.vue
// useDevice.ts

// 组件名：大驼峰
// DeviceList.vue

// 组合式函数：use 前缀
export function useDevice() {}

// Store：use 前缀 + Store 后缀
export const useDeviceStore = defineStore('device', () => {})

// 接口/类型：大驼峰，I 前缀（可选）
interface User {}
type DeviceStatus = {}

// 常量：全大写 + 下划线
const API_BASE_URL = '/api/v1'
const MAX_RETRY_COUNT = 3

// 枚举：大驼峰
enum DeviceStatus {
  Pending = 'pending',
  Running = 'running',
  Stopped = 'stopped'
}
```

### 4.3 API 封装

```typescript
// api/request.ts
import axios, { AxiosInstance, AxiosRequestConfig, AxiosResponse } from 'axios'
import { useAuthStore } from '@/stores/auth'
import { ElMessage } from 'element-plus'

// 响应类型
interface ApiResponse<T = any> {
  code: number
  message: string
  data: T
}

// 创建实例
const request: AxiosInstance = axios.create({
  baseURL: import.meta.env.VITE_API_URL,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json'
  }
})

// 请求拦截器
request.interceptors.request.use(
  (config) => {
    const authStore = useAuthStore()
    if (authStore.token) {
      config.headers.Authorization = `Bearer ${authStore.token}`
    }
    return config
  },
  (error) => Promise.reject(error)
)

// 响应拦截器
request.interceptors.response.use(
  (response: AxiosResponse<ApiResponse>) => {
    const { data } = response

    if (data.code === 0) {
      return data.data
    }

    // 业务错误
    ElMessage.error(data.message || '请求失败')
    return Promise.reject(new Error(data.message))
  },
  (error) => {
    // HTTP 错误
    if (error.response?.status === 401) {
      const authStore = useAuthStore()
      authStore.logout()
    }
    ElMessage.error(error.message || '网络错误')
    return Promise.reject(error)
  }
)

export default request

// api/device.ts
import request from './request'
import type { Device, DeviceCreateParams, PaginatedResponse } from '@/types'

export const deviceApi = {
  list(params?: { page?: number; page_size?: number }): Promise<PaginatedResponse<Device>> {
    return request.get('/devices', { params })
  },

  get(deviceId: string): Promise<Device> {
    return request.get(`/devices/${deviceId}`)
  },

  create(data: DeviceCreateParams): Promise<Device> {
    return request.post('/devices', data)
  },

  start(deviceId: string): Promise<{ device_id: string; status: string }> {
    return request.post(`/devices/${deviceId}/start`)
  },

  stop(deviceId: string): Promise<{ device_id: string; status: string }> {
    return request.post(`/devices/${deviceId}/stop`)
  },

  delete(deviceId: string): Promise<void> {
    return request.delete(`/devices/${deviceId}`)
  }
}
```

### 4.4 组合式函数

```typescript
// composables/useDevice.ts
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { deviceApi } from '@/api/device'
import type { Device } from '@/types'

export function useDevice(deviceId: string) {
  const device = ref<Device | null>(null)
  const loading = ref(false)
  const error = ref<Error | null>(null)

  // 获取设备信息
  const fetchDevice = async () => {
    loading.value = true
    error.value = null
    try {
      device.value = await deviceApi.get(deviceId)
    } catch (e) {
      error.value = e as Error
    } finally {
      loading.value = false
    }
  }

  // 启动设备
  const startDevice = async () => {
    if (!device.value) return
    loading.value = true
    try {
      await deviceApi.start(deviceId)
      await fetchDevice()
    } catch (e) {
      error.value = e as Error
    } finally {
      loading.value = false
    }
  }

  // 停止设备
  const stopDevice = async () => {
    if (!device.value) return
    loading.value = true
    try {
      await deviceApi.stop(deviceId)
      await fetchDevice()
    } catch (e) {
      error.value = e as Error
    } finally {
      loading.value = false
    }
  }

  // 计算属性
  const isRunning = computed(() => device.value?.status === 'running')
  const canStart = computed(() => device.value?.status === 'stopped')

  // 生命周期
  onMounted(fetchDevice)

  return {
    device,
    loading,
    error,
    isRunning,
    canStart,
    fetchDevice,
    startDevice,
    stopDevice
  }
}
```

### 4.5 Store 规范

```typescript
// stores/device.ts
import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { deviceApi } from '@/api/device'
import type { Device } from '@/types'

export const useDeviceStore = defineStore('device', () => {
  // 状态
  const devices = ref<Device[]>([])
  const currentDevice = ref<Device | null>(null)
  const loading = ref(false)

  // 计算属性
  const runningDevices = computed(() =>
    devices.value.filter(d => d.status === 'running')
  )

  const deviceCount = computed(() => devices.value.length)

  // 方法
  async function fetchDevices() {
    loading.value = true
    try {
      const { items } = await deviceApi.list()
      devices.value = items
    } finally {
      loading.value = false
    }
  }

  async function startDevice(deviceId: string) {
    await deviceApi.start(deviceId)
    const index = devices.value.findIndex(d => d.device_id === deviceId)
    if (index !== -1) {
      devices.value[index].status = 'starting'
    }
  }

  async function createDevice(params: DeviceCreateParams) {
    const device = await deviceApi.create(params)
    devices.value.push(device)
    return device
  }

  function setCurrentDevice(device: Device | null) {
    currentDevice.value = device
  }

  return {
    // 状态
    devices,
    currentDevice,
    loading,
    // 计算属性
    runningDevices,
    deviceCount,
    // 方法
    fetchDevices,
    startDevice,
    createDevice,
    setCurrentDevice
  }
})
```

---

## 5. 共享模块

### 5.1 Proto 定义

```
proto/
├── device.proto               # 设备服务
├── backup.proto               # 备份服务
├── automation.proto           # 自动化服务
└── common.proto               # 公共类型
```

```protobuf
// proto/device.proto
syntax = "proto3";

package cloudphone;

option go_package = "github.com/cloudphone/api-gateway/internal/grpc/proto;proto";

// 设备服务
service DeviceService {
  rpc CreateDevice(CreateDeviceRequest) returns (CreateDeviceResponse);
  rpc StartDevice(StartDeviceRequest) returns (StartDeviceResponse);
  rpc StopDevice(StopDeviceRequest) returns (StopDeviceResponse);
  rpc GetDeviceStatus(GetDeviceStatusRequest) returns (GetDeviceStatusResponse);
  rpc StreamScreen(StreamScreenRequest) returns (stream ScreenFrame);
}

message CreateDeviceRequest {
  string device_id = 1;
  string name = 2;
  DeviceConfig config = 3;
}

message DeviceConfig {
  int32 width = 1;
  int32 height = 2;
  int32 dpi = 3;
  int32 fps = 4;
  string android_version = 5;
}

// ... 其他消息定义
```

### 5.2 常量定义

```go
// api-gateway/pkg/constants/constants.go
package constants

const (
    // 服务名称
    ServiceName = "cloudphone-api-gateway"
    Version     = "1.0.0"

    // 设备状态
    DeviceStatusCreating = "creating"
    DeviceStatusRunning  = "running"
    DeviceStatusStopped  = "stopped"
    DeviceStatusError    = "error"

    // 用户角色
    RoleSuperAdmin = "super_admin"
    RoleAdmin      = "admin"
    RoleUser       = "user"
    RoleReseller   = "reseller"

    // 默认值
    DefaultPageSize    = 20
    MaxPageSize        = 100
    DefaultTokenExpiry = 24 // hours
)
```

```python
# agent/utils/constants.py
from enum import Enum

class DeviceStatus(str, Enum):
    CREATING = "creating"
    RUNNING = "running"
    STOPPED = "stopped"
    ERROR = "error"

class BackupStatus(str, Enum):
    PENDING = "pending"
    IN_PROGRESS = "in_progress"
    COMPLETED = "completed"
    FAILED = "failed"

# 默认配置
DEFAULT_DEVICE_CONFIG = {
    "width": 1080,
    "height": 2340,
    "dpi": 443,
    "fps": 60,
    "android_version": "12"
}

MAX_RETRY_COUNT = 3
DEFAULT_TIMEOUT = 30
```

```typescript
// frontend/src/utils/constants.ts
export const DEVICE_STATUS = {
  CREATING: 'creating',
  RUNNING: 'running',
  STOPPED: 'stopped',
  ERROR: 'error'
} as const

export const USER_ROLES = {
  SUPER_ADMIN: 'super_admin',
  ADMIN: 'admin',
  USER: 'user',
  RESELLER: 'reseller'
} as const

export const DEFAULT_PAGE_SIZE = 20
export const MAX_PAGE_SIZE = 100
```

---

## 6. 测试规范

### 6.1 Golang 测试

```go
// tests/integration/device_test.go
package integration

import (
    "context"
    "testing"
    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/suite"
)

type DeviceTestSuite struct {
    suite.Suite
    client *TestClient
}

func (s *DeviceTestSuite) SetupSuite() {
    s.client = NewTestClient()
}

func (s *DeviceTestSuite) TestCreateDevice() {
    ctx := context.Background()

    device, err := s.client.CreateDevice(ctx, &CreateDeviceRequest{
        Name:  "Test Device",
        Config: &DeviceConfig{
            Width:  1080,
            Height: 2340,
        },
    })

    s.NoError(err)
    s.NotNil(device)
    s.Equal("Test Device", device.Name)
}

func TestDeviceSuite(t *testing.T) {
    suite.Run(t, new(DeviceTestSuite))
}
```

### 6.2 Python 测试

```python
# tests/test_container.py
import pytest
from unittest.mock import AsyncMock, patch

from core.container_manager import ContainerManager

@pytest.fixture
def container_manager():
    return ContainerManager()

@pytest.mark.asyncio
async def test_start_container(container_manager):
    """测试启动容器"""
    device_id = "test-device-001"

    with patch.object(container_manager, '_create_container', new_callable=AsyncMock) as mock:
        mock.return_value = True

        result = await container_manager.start(device_id)

        assert result is True
        mock.assert_called_once_with(device_id)

@pytest.mark.asyncio
async def test_start_container_failure(container_manager):
    """测试启动容器失败"""
    device_id = "test-device-001"

    with patch.object(container_manager, '_create_container', new_callable=AsyncMock) as mock:
        mock.side_effect = Exception("Docker error")

        with pytest.raises(Exception, match="Docker error"):
            await container_manager.start(device_id)
```

### 6.3 Vue 测试

```typescript
// tests/unit/components/DeviceCard.spec.ts
import { describe, it, expect, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import DeviceCard from '@/components/device/DeviceCard.vue'
import { createTestingPinia } from '@pinia/testing'

describe('DeviceCard', () => {
  it('renders device name', () => {
    const device = {
      device_id: 'dev-001',
      name: 'Test Device',
      status: 'running'
    }

    const wrapper = mount(DeviceCard, {
      props: { device },
      global: {
        plugins: [createTestingPinia()]
      }
    })

    expect(wrapper.text()).toContain('Test Device')
  })

  it('emits start event when button clicked', async () => {
    const device = {
      device_id: 'dev-001',
      name: 'Test Device',
      status: 'stopped'
    }

    const wrapper = mount(DeviceCard, {
      props: { device },
      global: {
        plugins: [createTestingPinia()]
      }
    })

    await wrapper.find('.start-button').trigger('click')

    expect(wrapper.emitted('start')).toBeTruthy()
    expect(wrapper.emitted('start')[0]).toEqual(['dev-001'])
  })
})
```

---

## 7. Makefile

```makefile
# api-gateway/Makefile
.PHONY: all build run test clean

APP_NAME = api-gateway
VERSION = $(shell git describe --tags --always --dirty)
BUILD_TIME = $(shell date -u '+%Y-%m-%d_%H:%M:%S')
LDFLAGS = -ldflags "-X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME)"

all: build

build:
	go build $(LDFLAGS) -o bin/$(APP_NAME) ./cmd/server

run:
	go run ./cmd/server

test:
	go test -v -race -coverprofile=coverage.out ./...

test-coverage:
	go tool cover -html=coverage.out -o coverage.html

lint:
	golangci-lint run ./...

clean:
	rm -rf bin/
	rm -f coverage.out coverage.html

docker-build:
	docker build -t cloudphone/$(APP_NAME):$(VERSION) .

docker-run:
	docker run -p 8080:8080 cloudphone/$(APP_NAME):$(VERSION)

# 生成 protobuf
proto:
	protoc --go_out=. --go-grpc_out=. proto/*.proto
```

```makefile
# agent/Makefile
.PHONY: all install run test lint clean

all: install

install:
	pip install -r requirements.txt

install-dev:
	pip install -r requirements-dev.txt

run:
	python main.py

test:
	pytest tests/ -v --cov=. --cov-report=html

lint:
	ruff check .
	mypy .

format:
	black .
	isort .

clean:
	rm -rf .pytest_cache/
	rm -rf .mypy_cache/
	rm -rf htmlcov/
	rm -f .coverage

docker-build:
	docker build -t cloudphone/agent:latest .
```

```makefile
# frontend/Makefile
.PHONY: all install dev build test lint clean

all: install

install:
	npm install

dev:
	npm run dev

build:
	npm run build

test:
	npm run test

test-e2e:
	npm run test:e2e

lint:
	npm run lint

format:
	npm run format

clean:
	rm -rf node_modules/
	rm -rf dist/
```

---

## 8. 总结

### 8.1 核心原则

1. **单一职责**：每个模块只做一件事
2. **依赖注入**：通过容器管理依赖，方便测试
3. **接口抽象**：面向接口编程，而非实现
4. **错误处理**：统一的错误处理机制
5. **日志规范**：结构化日志，便于排查问题
6. **测试覆盖**：核心功能必须有测试

### 8.2 代码复用策略

| 策略 | 说明 |
|-----|------|
| 公共库 | `pkg/` (Go)、`utils/` (Python)、`composables/` (Vue) |
| 接口定义 | `proto/` gRPC 定义，各语言生成 |
| 常量共享 | 各语言定义相同常量，通过文档同步 |
| 配置共享 | `.env` 文件 + 环境变量 |

### 8.3 开发流程

1. 编写接口定义 (`proto/`)
2. 实现后端逻辑 (api-gateway, agent)
3. 编写单元测试
4. 实现前端界面
5. 集成测试
6. 代码审查
7. 部署上线
