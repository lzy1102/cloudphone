# 云手机系统 - 测试文档

> 本文档面向测试工程师，涵盖功能测试用例、性能测试方案、自动化测试框架和测试环境准备。

## 目录

1. [功能测试用例设计](#1-功能测试用例设计)
2. [性能测试方案](#2-性能测试方案)
3. [自动化测试框架](#3-自动化测试框架)
4. [测试环境与数据准备](#4-测试环境与数据准备)
5. [测试执行流程](#5-测试执行流程)
6. [缺陷管理](#6-缺陷管理)

---

## 1. 功能测试用例设计

### 1.1 用户认证测试

| 用例ID | 测试场景 | 前置条件 | 测试步骤 | 预期结果 | 优先级 |
|--------|----------|----------|----------|----------|--------|
| TC-AUTH-001 | 用户注册 | 无 | 1. 访问注册页面<br>2. 输入邮箱和密码<br>3. 点击注册 | 注册成功，返回用户信息 | P0 |
| TC-AUTH-002 | 用户登录 | 已注册用户 | 1. 访问登录页面<br>2. 输入正确凭据<br>3. 点击登录 | 登录成功，返回 JWT Token | P0 |
| TC-AUTH-003 | 错误密码登录 | 已注册用户 | 1. 输入正确邮箱<br>2. 输入错误密码<br>3. 点击登录 | 返回 401 错误 | P1 |
| TC-AUTH-004 | Token 刷新 | 有效 Token | 1. 使用接近过期的 Token<br>2. 调用刷新接口 | 返回新的 JWT Token | P1 |
| TC-AUTH-005 | Token 过期 | 过期 Token | 1. 使用过期 Token<br>2. 调用 API | 返回 401 错误 | P1 |
| TC-AUTH-006 | 登出 | 已登录 | 1. 调用登出接口<br>2. 使用原 Token 访问 | 返回 401 错误 | P1 |

### 1.2 设备管理测试

| 用例ID | 测试场景 | 前置条件 | 测试步骤 | 预期结果 | 优先级 |
|--------|----------|----------|----------|----------|--------|
| TC-DEV-001 | 创建设备 | 已登录 | 1. 调用创建设备 API<br>2. 指定 Agent ID | 设备创建成功，返回设备 ID | P0 |
| TC-DEV-002 | 启动设备 | 设备已创建 | 1. 调用启动设备 API<br>2. 等待状态更新 | 设备状态变为 running | P0 |
| TC-DEV-003 | 停止设备 | 设备运行中 | 1. 调用停止设备 API<br>2. 等待状态更新 | 设备状态变为 stopped | P0 |
| TC-DEV-004 | 删除设备 | 设备已停止 | 1. 调用删除设备 API<br>2. 查询设备列表 | 设备从列表中移除 | P1 |
| TC-DEV-005 | 获取设备列表 | 已登录 | 1. 调用设备列表 API | 返回用户所有设备 | P1 |
| TC-DEV-006 | 获取设备详情 | 设备已创建 | 1. 调用设备详情 API | 返回设备完整信息 | P1 |
| TC-DEV-007 | 设备重命名 | 设备已创建 | 1. 调用更新设备 API<br>2. 修改设备名称 | 设备名称更新成功 | P2 |
| TC-DEV-008 | 启动运行中的设备 | 设备运行中 | 1. 调用启动设备 API | 返回 409 冲突错误 | P2 |

### 1.3 实时控制测试

| 用例ID | 测试场景 | 前置条件 | 测试步骤 | 预期结果 | 优先级 |
|--------|----------|----------|----------|----------|--------|
| TC-CTRL-001 | 点击屏幕 | 设备运行中，已连接流 | 1. 发送点击命令<br>2. 观察设备响应 | 设备响应点击操作 | P0 |
| TC-CTRL-002 | 滑动屏幕 | 设备运行中，已连接流 | 1. 发送滑动命令<br>2. 观察设备响应 | 设备响应滑动操作 | P0 |
| TC-CTRL-003 | 输入文本 | 设备运行中，已连接流 | 1. 发送文本输入命令<br>2. 观察设备响应 | 文本正确输入 | P0 |
| TC-CTRL-004 | 按键操作 | 设备运行中，已连接流 | 1. 发送按键命令<br>2. 观察设备响应 | 设备响应按键 | P0 |
| TC-CTRL-005 | 长按操作 | 设备运行中，已连接流 | 1. 发送长按命令<br>2. 观察设备响应 | 设备响应长按 | P1 |
| TC-CTRL-006 | 多点触控 | 设备运行中，已连接流 | 1. 发送多点触控命令<br>2. 观察设备响应 | 设备响应缩放等操作 | P1 |
| TC-CTRL-007 | 滚动操作 | 设备运行中，已连接流 | 1. 发送滚动命令<br>2. 观察设备响应 | 屏幕滚动响应 | P1 |
| TC-CTRL-008 | Home 键 | 设备运行中，已连接流 | 1. 发送 Home 键命令 | 返回到主屏幕 | P1 |
| TC-CTRL-009 | Back 键 | 设备运行中，已连接流 | 1. 发送 Back 键命令 | 返回到上一级 | P1 |
| TC-CTRL-010 | 控制未启动设备 | 设备已停止 | 1. 发送控制命令 | 返回 400 错误 | P2 |

### 1.4 流媒体传输测试

| 用例ID | 测试场景 | 前置条件 | 测试步骤 | 预期结果 | 优先级 |
|--------|----------|----------|----------|----------|--------|
| TC-STREAM-001 | 建立 WebSocket 连接 | 设备运行中 | 1. 获取 session_key<br>2. 连接 WebSocket | 连接成功，收到认证成功消息 | P0 |
| TC-STREAM-002 | 接收视频帧 | WebSocket 已连接 | 1. 等待接收数据<br>2. 统计帧数 | 持续接收 H.264 视频帧 | P0 |
| TC-STREAM-003 | 视频帧类型 | WebSocket 已连接 | 1. 分析接收到的帧<br>2. 检查 NAL 类型 | 包含 I 帧、P 帧、SPS、PPS | P1 |
| TC-STREAM-004 | 控制消息传输 | WebSocket 已连接 | 1. 发送控制命令<br>2. 接收响应 | 控制命令执行成功 | P0 |
| TC-STREAM-005 | 断线重连 | WebSocket 已连接 | 1. 断开连接<br>2. 重新连接 | 重新连接成功，恢复流 | P1 |
| TC-STREAM-006 | 多用户连接 | 设备运行中 | 1. 用户 A 连接<br>2. 用户 B 连接 | 两个用户都能接收流 | P1 |
| TC-STREAM-007 | 权限验证 | 无权限用户 | 1. 尝试连接设备 | 返回 403 错误 | P1 |
| TC-STREAM-008 | 会话超时 | session_key 接近过期 | 1. 等待 session 过期<br>2. 尝试接收数据 | 连接被关闭 | P2 |
| TC-STREAM-009 | Agent 断开 | WebSocket 已连接 | 1. 停止 Agent<br>2. 观察连接状态 | 用户连接收到断开通知 | P1 |
| TC-STREAM-010 | 视频质量 | 设备运行中 | 1. 调整视频质量参数<br>2. 观察码率变化 | 码率按预期调整 | P2 |

### 1.5 备份恢复测试

| 用例ID | 测试场景 | 前置条件 | 测试步骤 | 预期结果 | 优先级 |
|--------|----------|----------|----------|----------|--------|
| TC-BACKUP-001 | 创建首次备份 | 设备已停止 | 1. 调用创建备份 API | 备份任务创建，状态为 creating | P0 |
| TC-BACKUP-002 | 备份完成 | 备份创建中 | 1. 等待备份完成<br>2. 查询备份状态 | 备份状态变为 completed | P0 |
| TC-BACKUP-003 | 创建增量备份 | 已有备份 | 1. 调用创建备份 API | 原备份变为 standby，新备份为 latest | P1 |
| TC-BACKUP-004 | 恢复备份 | 有已完成备份 | 1. 调用恢复备份 API | 设备恢复到备份时的状态 | P0 |
| TC-BACKUP-005 | 删除备份 | 有已完成备份 | 1. 调用删除备份 API | 备份记录和文件被删除 | P1 |
| TC-BACKUP-006 | 备份列表查询 | 有备份记录 | 1. 调用备份列表 API | 返回所有备份记录 | P1 |
| TC-BACKUP-007 | 运行中设备备份 | 设备运行中 | 1. 调用创建备份 API | 返回 400 错误 | P2 |

---

## 2. 性能测试方案

### 2.1 视频延迟测试

**测试目标**: 首帧延迟 < 50ms，端到端延迟 < 100ms

**测试方法**:

```python
# 使用 quick_stream_test.py 进行测试
python agent/tests/quick_stream_test.py \
    --ws-url "ws://111.231.192.204:8081/ws/user" \
    --session-key "eyJhbGci..." \
    --duration 30
```

**测试指标**:

| 指标 | 目标值 | 测试方法 |
|------|--------|----------|
| 首帧延迟 (TTF) | < 50ms | 从连接建立到收到第一帧的时间 |
| 端到端延迟 | < 100ms | 在屏幕上显示时间戳，计算拍摄到显示的延迟 |
| 帧率 | ≥ 30 FPS | 统计 1 秒内收到的帧数 |
| 码率 | 500-2000 kbps | 根据网络条件动态调整 |
| 丢帧率 | < 1% | 检查接收到的帧序号连续性 |

**测试工具**:

- `agent/tests/quick_stream_test.py` - 快速流测试
- `agent/tests/test_e2e_websocket.py` - E2E WebSocket 测试
- OBS Studio / ffmpeg - 录制延迟分析

### 2.2 并发用户测试

**测试场景**:

| 场景 | 并发用户数 | 设备数 | 预期结果 |
|------|-----------|--------|----------|
| 小规模 | 10 | 5 | 所有用户流畅观看 |
| 中规模 | 50 | 20 | 所有用户流畅观看 |
| 大规模 | 200 | 50 | 95% 用户流畅观看 |

**测试工具**:

```python
# 使用 asyncio 进行并发测试
import asyncio
import websockets

async def concurrent_user(user_id, device_id, session_key):
    """模拟并发用户"""
    uri = f"ws://111.231.192.204:8081/ws/user?session_key={session_key}"
    async with websockets.connect(uri) as ws:
        frame_count = 0
        while frame_count < 100:
            data = await ws.recv()
            if isinstance(data, bytes):
                frame_count += 1
        return frame_count

async def run_concurrent_test(num_users):
    """运行并发测试"""
    tasks = [concurrent_user(i, "device-001", session_key) 
             for i in range(num_users)]
    results = await asyncio.gather(*tasks)
    print(f"完成 {len(results)}/{num_users} 用户")

asyncio.run(run_concurrent_test(50))
```

### 2.3 压力测试场景

#### 场景 1: 高频控制命令

```python
async def stress_test_control_commands():
    """高频控制命令压力测试"""
    commands = [
        {"type": "touch", "action": "tap", "x": 360, "y": 640},
        {"type": "key", "keycode": 4, "action": "press"},  # Back
    ]
    
    uri = "ws://111.231.192.204:8081/ws/user?session_key=..."
    async with websockets.connect(uri) as ws:
        for i in range(1000):
            cmd = commands[i % len(commands)]
            await ws.send(json.dumps(cmd))
            await asyncio.sleep(0.01)  # 100 cmd/s
```

#### 场景 2: 快速连接断开

```python
async def stress_test_reconnect():
    """快速连接断开压力测试"""
    for i in range(100):
        uri = f"ws://111.231.192.204:8081/ws/user?session_key={session_key}"
        async with websockets.connect(uri) as ws:
            await asyncio.sleep(0.5)
```

#### 场景 3: 大量设备同时启动

```bash
# 使用 k6 进行压力测试
k6 run --vus 50 --duration 5m tests/performance/device-startup.js
```

### 2.4 性能指标汇总

| 类别 | 指标 | 目标值 | 监控方式 |
|------|------|--------|----------|
| 视频 | 首帧延迟 | < 50ms | 客户端时间戳 |
| 视频 | 帧率 | ≥ 30 FPS | 接收帧统计 |
| 视频 | 码率 | 500-2000 kbps | 流量统计 |
| 视频 | 丢帧率 | < 1% | 序号检查 |
| 控制 | 命令延迟 | < 50ms | 往返时间 (RTT) |
| 控制 | 吞吐量 | ≥ 100 cmd/s | 命令计数 |
| 系统 | API 响应时间 | P95 < 200ms | Prometheus |
| 系统 | CPU 使用率 | < 80% | 系统监控 |
| 系统 | 内存使用率 | < 80% | 系统监控 |
| 系统 | 网络带宽 | < 1Gbps | 流量监控 |

---

## 3. 自动化测试框架

### 3.1 Go 单元测试 (testing)

**测试文件位置**:

```
api-gateway/
├── internal/
│   ├── service/
│   │   ├── backup_service_test.go
│   │   ├── backup_integration_test.go
│   │   └── recycle_service_test.go
│   └── model/
│       └── models_test.go
├── pkg/
│   ├── mq/
│   │   └── nats_test.go
│   └── scheduler/
│       └── scheduler_test.go
└── internal/
    └── websocket/
        └── hub_test.go
```

**示例测试**:

```go
// api-gateway/internal/service/backup_service_test.go

func TestCreateBackup_FirstBackup(t *testing.T) {
    // 准备测试数据
    userID := primitive.NewObjectID()
    deviceID := primitive.NewObjectID()

    mockBackupRepo := NewMockBackupRepository()
    mockDeviceRepo := new(MockDeviceRepository)

    // 设置模拟行为
    device := &model.Device{
        ID:       deviceID,
        DeviceID: "device_001",
        Name:     "测试设备",
        UserID:   userID,
        Status:   model.DeviceStatusStopped,
    }
    mockDeviceRepo.On("FindByIDAndUserID", mock.Anything, deviceID, userID).Return(device, nil)
    mockBackupRepo.On("FindLatestByDeviceID", mock.Anything, deviceID).Return(nil, nil)
    mockBackupRepo.On("Create", mock.Anything, mock.Anything).Return(nil)

    // 创建服务
    service := &BackupService{
        backupRepo: mockBackupRepo,
        deviceRepo: mockDeviceRepo,
        config:     &model.DefaultBackupConfig,
    }

    // 执行测试
    req := &CreateBackupRequest{
        DeviceID:    deviceID,
        Name:        "首次备份",
        Description: "测试首次备份",
    }

    backup, err := service.CreateBackup(context.Background(), userID, req)

    // 验证结果
    assert.NoError(t, err)
    assert.NotNil(t, backup)
    assert.Equal(t, model.BackupTypeLatest, backup.Type)
}
```

**运行测试**:

```bash
# 运行所有测试
cd api-gateway
go test ./...

# 运行特定包的测试
go test ./internal/service/...

# 运行特定测试
go test -v -run TestCreateBackup_FirstBackup ./internal/service/

# 生成覆盖率报告
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out
```

### 3.2 Python 测试 (pytest)

**测试文件位置**:

```
agent/tests/
├── unit/
│   ├── test_input_controller.py
│   └── test_scrcpy_control.py
├── test_agent_functions.py
├── test_e2e_websocket.py
├── test_stream_flow.py
└── quick_stream_test.py
```

**示例测试**:

```python
# agent/tests/unit/test_input_controller.py

import pytest
from unittest.mock import AsyncMock, MagicMock

class TestInputController:
    """测试输入控制器"""

    @pytest.fixture
    def controller(self):
        return InputController("test-device-001")

    @pytest.fixture
    def mock_scrcpy(self):
        """创建 mock scrcpy 客户端"""
        client = MagicMock()
        client.has_control = True
        client.send_tap = AsyncMock(return_value=True)
        return client

    @pytest.mark.asyncio
    async def test_tap_with_scrcpy(self, controller, mock_scrcpy):
        """测试使用 scrcpy 点击"""
        controller.set_scrcpy_client(mock_scrcpy)
        result = await controller.tap(500, 800)
        assert result == True
        mock_scrcpy.send_tap.assert_called_once_with(500, 800)
```

**运行测试**:

```bash
# 运行所有测试
cd agent
pytest tests/

# 运行特定测试文件
pytest tests/unit/test_input_controller.py

# 运行特定测试
pytest tests/unit/test_input_controller.py::TestInputController::test_tap_with_scrcpy

# 生成覆盖率报告
pytest --cov=. --cov-report=html tests/
```

### 3.3 前端测试 (Vitest)

**配置文件** (`frontend/vitest.config.ts`):

```typescript
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  test: {
    globals: true,
    environment: 'jsdom',
    coverage: {
      provider: 'v8',
      reporter: ['text', 'html'],
    },
  },
})
```

**示例测试**:

```typescript
// frontend/src/stores/__tests__/device.test.ts

import { setActivePinia, createPinia } from 'pinia'
import { describe, it, expect, beforeEach } from 'vitest'
import { useDeviceStore } from '../device'

describe('Device Store', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  it('initializes with empty devices', () => {
    const store = useDeviceStore()
    expect(store.devices).toEqual([])
  })

  it('adds a device', () => {
    const store = useDeviceStore()
    const device = { id: '1', name: 'Test Device' }
    store.addDevice(device)
    expect(store.devices).toContain(device)
  })
})
```

**运行测试**:

```bash
# 添加 Vitest 依赖
cd frontend
npm install -D vitest @vitest/ui jsdom

# 运行测试
npm run test

# UI 模式
npx vitest --ui

# 生成覆盖率报告
npx vitest --coverage
```

### 3.4 E2E 测试 (Playwright)

**配置文件** (`frontend/playwright.config.ts`):

```typescript
import { defineConfig, devices } from '@playwright/test'

export default defineConfig({
  testDir: './e2e',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 2 : 0,
  workers: process.env.CI ? 1 : undefined,
  reporter: 'html',
  use: {
    baseURL: 'http://localhost:5173',
    trace: 'on-first-retry',
  },
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'] } },
    { name: 'firefox', use: { ...devices['Desktop Firefox'] } },
  ],
  webServer: {
    command: 'npm run dev',
    port: 5173,
    reuseExistingServer: !process.env.CI,
  },
})
```

**示例测试**:

```typescript
// frontend/e2e/device.spec.ts

import { test, expect } from '@playwright/test'

test.describe('Device Management', () => {
  test.beforeEach(async ({ page }) => {
    // 登录
    await page.goto('/login')
    await page.fill('[name=email]', 'test@example.com')
    await page.fill('[name=password]', 'password')
    await page.click('button[type=submit]')
    await page.waitForURL('/')
  })

  test('should display device list', async ({ page }) => {
    await page.goto('/devices')
    await expect(page.locator('h1')).toContainText('设备列表')
  })

  test('should create a new device', async ({ page }) => {
    await page.goto('/devices')
    await page.click('text=创建设备')
    await page.fill('[name=name]', 'Test Device')
    await page.selectOption('[name=agentId]', 'agent-001')
    await page.click('button[type=submit]')
    await expect(page.locator('.message-success')).toBeVisible()
  })
})
```

**运行测试**:

```bash
# 添加 Playwright 依赖
cd frontend
npm install -D @playwright/test

# 安装浏览器
npx playwright install

# 运行测试
npm run test:e2e

# UI 模式
npx playwright test --ui

# 调试模式
npx playwright test --debug
```

---

## 4. 测试环境与数据准备

### 4.1 环境配置

#### 本地开发环境

```bash
# 启动基础设施
cd deploy
docker-compose -f docker-compose.infra.yml up -d

# 启动应用服务
docker-compose -f docker-compose.api.yml up -d

# 启动 Agent (可选)
docker-compose -f docker-compose.agent.yml up -d
```

#### 测试环境变量

```bash
# tests/.env.test
API_BASE_URL=http://localhost:8080
STREAM_WS_URL=ws://localhost:8081
MONGO_URI=mongodb://admin:test123@localhost:27017/cloudphone?authSource=admin
REDIS_URL=redis://:test123@localhost:6379/1
NATS_URL=nats://admin:test123@localhost:4222
JWT_SECRET=test-jwt-secret-for-testing-only
```

### 4.2 测试数据准备

#### MongoDB 测试数据

```javascript
// tests/fixtures/devices.js
const devices = [
  {
    device_id: 'test-device-001',
    name: '测试设备 1',
    user_id: '507f1f77bcf86cd799439011',
    agent_id: 'agent-001',
    status: 'stopped',
    android_version: '11',
    screen_width: 1080,
    screen_height: 1920,
  },
  {
    device_id: 'test-device-002',
    name: '测试设备 2',
    user_id: '507f1f77bcf86cd799439011',
    agent_id: 'agent-001',
    status: 'running',
    android_version: '12',
    screen_width: 1080,
    screen_height: 2340,
  },
];
```

#### Redis 测试数据

```bash
# 清空测试数据库
redis-cli -a test123 -n 1 FLUSHDB

# 设置测试数据
redis-cli -a test123 -n 1 SET "device:lock:test-device-001" "session-test-001" EX 3600
```

### 4.3 Mock 服务

#### NATS Mock

```go
// pkg/mq/mock_nats.go
package mq

type MockNATS struct {
    PublishFunc func(subject string, data []byte) error
    SubscribeFunc func(subject string, handler func([]byte)) error
}

func (m *MockNATS) Publish(subject string, data []byte) error {
    if m.PublishFunc != nil {
        return m.PublishFunc(subject, data)
    }
    return nil
}

func (m *MockNATS) Subscribe(subject string, handler func([]byte)) error {
    if m.SubscribeFunc != nil {
        return m.SubscribeFunc(subject, handler)
    }
    return nil
}
```

#### scrcpy Mock

```python
# agent/tests/mocks/mock_scrcpy.py
from unittest.mock import AsyncMock, MagicMock

class MockScrcpyClient:
    """scrcpy 客户端 Mock"""
    
    def __init__(self):
        self.has_control = True
        self.send_tap = AsyncMock(return_value=True)
        self.send_swipe = AsyncMock(return_value=True)
        self.send_key_press = AsyncMock(return_value=True)
        self.send_text = AsyncMock(return_value=True)
        self.send_scroll = AsyncMock(return_value=True)
```

---

## 5. 测试执行流程

### 5.1 单元测试流程

```bash
# 1. Go 单元测试
cd api-gateway
go test -v -race -coverprofile=coverage.out ./...

# 2. Python 单元测试
cd agent
pytest tests/unit/ -v --cov=. --cov-report=html

# 3. 前端单元测试
cd frontend
npm run test
```

### 5.2 集成测试流程

```bash
# 1. 启动测试环境
cd deploy
docker-compose -f docker-compose.test.yml up -d

# 2. 运行集成测试
cd api-gateway
go test -v -tags=integration ./tests/integration/...

# 3. 清理测试环境
docker-compose -f docker-compose.test.yml down -v
```

### 5.3 E2E 测试流程

```bash
# 1. 启动完整环境
cd deploy
docker-compose up -d

# 2. 运行 E2E 测试
cd frontend
npx playwright test

# 3. 查看测试报告
npx playwright show-report
```

### 5.4 性能测试流程

```bash
# 1. 视频延迟测试
python agent/tests/quick_stream_test.py \
    --ws-url "ws://111.231.192.204:8081/ws/user" \
    --session-key "..." \
    --duration 60

# 2. 并发测试
k6 run --vus 50 --duration 5m tests/performance/concurrent-users.js

# 3. 压力测试
k6 run tests/performance/stress-test.js
```

---

## 6. 缺陷管理

### 6.1 缺陷严重级别

| 级别 | 定义 | 示例 |
|------|------|------|
| P0 - 致命 | 系统崩溃、数据丢失、无法使用 | 设备启动后立即崩溃 |
| P1 - 严重 | 主要功能不可用、影响核心流程 | 无法连接设备流 |
| P2 - 一般 | 次要功能不可用、有绕过方案 | 设备重命名失败 |
| P3 - 轻微 | UI 问题、文案错误、体验问题 | 按钮位置不合理 |

### 6.2 缺陷报告模板

```markdown
## 缺陷标题

**缺陷ID**: BUG-001
**严重级别**: P1
**影响版本**: v1.0.0
**测试环境**: 
- OS: Ubuntu 22.04
- Browser: Chrome 120
- Device: Xiaomi 12

### 重现步骤
1. 登录系统
2. 选择设备 test-device-001
3. 点击"启动设备"按钮
4. 等待设备启动

### 实际结果
设备状态一直显示 "starting"，超过 5 分钟仍未变化

### 预期结果
设备应该在 30 秒内启动完成，状态变为 "running"

### 附件
- [screenshot.png](screenshot.png)
- [logs.txt](logs.txt)
```

### 6.3 测试报告模板

```markdown
# 测试报告

**测试周期**: 2024-03-01 ~ 2024-03-15
**测试版本**: v1.0.0
**测试负责人**: 张三

## 测试概述

| 指标 | 数值 |
|------|------|
| 测试用例总数 | 150 |
| 执行用例数 | 145 |
| 通过用例数 | 138 |
| 失败用例数 | 5 |
| 阻塞用例数 | 2 |
| 通过率 | 95.2% |

## 功能测试

| 模块 | 用例数 | 通过 | 失败 | 阻塞 | 通过率 |
|------|--------|------|------|------|--------|
| 用户认证 | 6 | 6 | 0 | 0 | 100% |
| 设备管理 | 8 | 7 | 1 | 0 | 87.5% |
| 实时控制 | 10 | 9 | 1 | 0 | 90% |
| 流媒体传输 | 10 | 8 | 1 | 1 | 80% |
| 备份恢复 | 7 | 7 | 0 | 0 | 100% |

## 性能测试

| 指标 | 目标 | 实际 | 结果 |
|------|------|------|------|
| 首帧延迟 | < 50ms | 45ms | 通过 |
| 端到端延迟 | < 100ms | 85ms | 通过 |
| 并发用户 (50) | 流畅 | 流畅 | 通过 |
| 并发用户 (200) | 95% 流畅 | 92% 流畅 | 不通过 |

## 缺陷统计

| 严重级别 | 新增 | 已修复 | 遗留 |
|----------|------|--------|------|
| P0 | 1 | 1 | 0 |
| P1 | 3 | 2 | 1 |
| P2 | 8 | 6 | 2 |
| P3 | 12 | 8 | 4 |

## 风险与建议

1. 流媒体在 200 并发时存在性能瓶颈，建议优化 Stream Server
2. 部分设备启动超时，需要增加超时处理机制
3. 建议增加自动化测试覆盖率到 80% 以上
```

---

## 附录 A: 快速测试命令

```bash
# Go 单元测试
make test-go

# Python 单元测试
make test-python

# 前端测试
make test-frontend

# E2E 测试
make test-e2e

# 性能测试
make test-performance

# 全量测试
make test-all
```

---

## 附录 B: 测试资源链接

- Go Testing: https://golang.org/pkg/testing/
- pytest: https://docs.pytest.org/
- Vitest: https://vitest.dev/
- Playwright: https://playwright.dev/
- k6: https://k6.io/docs/
