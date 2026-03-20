# Agent 测试文档

## 测试结构

```
tests/
├── conftest.py                 # Pytest 配置和共享 fixtures
├── run_tests.py                # 测试运行脚本
├── unit/                       # 单元测试
│   ├── test_container_manager.py    # 容器管理测试
│   ├── test_nats_client.py          # NATS 客户端测试
│   ├── test_device_manager.py       # 设备管理器测试
│   ├── test_scrcpy_control.py       # scrcpy 控制协议测试
│   └── test_input_controller.py     # 输入控制器测试
└── integration/                # 集成测试
    └── test_integration.py          # 模块集成测试
```

## 运行测试

### 使用 pytest 直接运行

```bash
# 运行所有测试
pytest tests/ -v

# 只运行单元测试
pytest tests/unit/ -v

# 只运行集成测试
pytest tests/integration/ -v

# 运行特定测试文件
pytest tests/unit/test_container_manager.py -v

# 运行特定测试用例
pytest tests/unit/test_container_manager.py::TestAndroidContainerManager::test_create_device_basic -v

# 生成覆盖率报告
pytest tests/ --cov=. --cov-report=term-missing --cov-report=html

# 慢速测试标记
pytest tests/ -m "not slow"
```

### 使用测试运行脚本

```bash
# 运行所有测试
python tests/run_tests.py

# 只运行单元测试
python tests/run_tests.py unit

# 只运行集成测试
python tests/run_tests.py integration

# 生成覆盖率报告
python tests/run_tests.py --cov

# 详细输出
python tests/run_tests.py --verbose

# 传递额外的 pytest 参数
python tests/run_tests.py -- -k "test_create"
```

## 测试覆盖

### 容器管理测试 (test_container_manager.py)

- ✅ AndroidDeviceConfig 默认配置
- ✅ AndroidDeviceConfig 自定义配置
- ✅ AndroidDeviceInfo 创建
- ✅ AndroidContainerManager 初始化
- ✅ 创建设备基本流程
- ✅ 创建带代理的设备
- ✅ 启动设备
- ✅ 启动不存在的设备 (错误处理)
- ✅ 停止设备
- ✅ 删除设备
- ✅ 获取设备
- ✅ 列出设备
- ✅ 点击屏幕 (tap)
- ✅ 滑动屏幕 (swipe)
- ✅ 文本输入 (input_text)
- ✅ 按键事件 (key_event)
- ✅ 截屏 (screencap)
- ✅ Shell 命令 (shell)
- ✅ 创建备份 (create_backup)
- ✅ 恢复备份 (restore_backup)
- ✅ 备份错误处理 (设备不存在、未运行、空数据)

### NATS 客户端测试 (test_nats_client.py)

- ✅ 客户端初始化
- ✅ 连接 NATS
- ✅ 断开连接
- ✅ 发布消息
- ✅ 发布 JetStream 消息
- ✅ 请求-响应模式
- ✅ 请求超时处理
- ✅ 订阅消息
- ✅ 注册 Agent
- ✅ 注销 Agent
- ✅ 发送心跳
- ✅ 发布事件
- ✅ 获取上传 URL
- ✅ 获取下载 URL
- ✅ 订阅命令
- ✅ 消息序列化
- ✅ 日期时间序列化

### 设备管理器测试 (test_device_manager.py)

- ✅ DeviceConfig 默认配置
- ✅ DeviceConfig 自定义配置
- ✅ Device 创建
- ✅ Device 带自定义字段
- ✅ DeviceStatus 枚举值
- ✅ DeviceManager 初始化
- ✅ DeviceManager 初始化流程
- ✅ 创建设备
- ✅ 使用指定 device_id 创建设备
- ✅ 启动设备
- ✅ 启动不存在的设备 (错误处理)
- ✅ 停止设备
- ✅ 删除设备
- ✅ 删除不存在的设备
- ✅ 重启设备
- ✅ 获取设备
- ✅ 列出设备
- ✅ 获取运行中设备数
- ✅ 输入控制: tap, swipe, input_text, key_event
- ✅ 输入控制: long_press, scroll, pinch
- ✅ 截屏和 Shell 命令
- ✅ 开始推流
- ✅ 设备未就绪时推流 (错误处理)
- ✅ 停止推流
- ✅ 创建备份
- ✅ 恢复备份

### scrcpy 控制协议测试 (test_scrcpy_control.py)

- ✅ 协议创建
- ✅ 按键消息 (按下/抬起)
- ✅ 文本消息
- ✅ 触摸消息 (按下/抬起/移动)
- ✅ 滚动消息
- ✅ 更新屏幕尺寸
- ✅ 按键消息序列化
- ✅ 文本消息序列化 (简单/Unicode/空)
- ✅ 触摸消息序列化
- ✅ 滚动消息序列化
- ✅ Android 按键码常量
- ✅ 组合键状态

### 输入控制器测试 (test_input_controller.py)

- ✅ 控制器创建
- ✅ 设置 scrcpy 客户端
- ✅ 检查 scrcpy 控制状态
- ✅ 所有输入方法: tap, double_tap, long_press, swipe
- ✅ 按键控制: key_press, key_down, key_up
- ✅ 文本输入
- ✅ 滚动
- ✅ 捏合缩放
- ✅ 触摸事件: touch_down, touch_up, touch_move
- ✅ 快捷方式: back, home, recent
- ✅ InputManager 功能
- ✅ 触摸点和按键事件数据类

### 集成测试 (test_integration.py)

- ✅ 设备完整生命周期 (创建→启动→获取→停止→删除)
- ✅ 设备创建流程
- ✅ NATS 命令处理
- ✅ 推流启动
- ✅ 备份恢复完整流程

## 测试要求

### 依赖安装

```bash
# 进入 agent 目录
cd agent

# 安装开发依赖
pip install -e ".[dev]"

# 或单独安装
pip install pytest pytest-asyncio pytest-cov
```

### 环境变量

测试会使用 mock，不需要真实的 NATS/Docker 连接。但如需运行集成测试：

```bash
export NATS_URL="nats://localhost:4222"
export AGENT_ID="test-agent-001"
```

## 添加新测试

### 单元测试模板

```python
#!/usr/bin/env python3
"""模块名称测试"""
import pytest
from unittest.mock import AsyncMock, MagicMock, patch

import sys
sys.path.insert(0, '/app')

from your_module import YourClass


class TestYourClass:
    """测试 YourClass"""

    @pytest.fixture
    def instance(self):
        """创建测试实例"""
        return YourClass()

    @pytest.mark.asyncio
    async def test_something_async(self, instance):
        """测试异步方法"""
        # Arrange
        mock_dependency = MagicMock()
        mock_dependency.method = AsyncMock(return_value="result")

        # Act
        result = await instance.async_method(mock_dependency)

        # Assert
        assert result == "result"
        mock_dependency.method.assert_called_once()
```

### 集成测试模板

```python
class TestIntegration:
    """集成测试"""

    @pytest.mark.asyncio
    async def test_full_workflow(self):
        """测试完整工作流"""
        # 1. 初始化组件
        # 2. 执行操作
        # 3. 验证结果
        pass
```

## CI/CD 集成

在 CI 管道中运行测试：

```yaml
# .github/workflows/test.yml
- name: Run Agent Tests
  run: |
    cd agent
    pip install -e ".[dev]"
    pytest tests/ -v --cov=. --cov-report=xml
```

## 测试目标

- 单元测试覆盖率: 目标 > 80%
- 集成测试: 覆盖关键业务流程
- 所有测试必须通过才能合并代码
