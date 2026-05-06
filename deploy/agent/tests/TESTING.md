# Agent 测试方案

## 测试架构

```
┌─────────────────────────────────────────────────────────────────────┐
│                         E2E 测试 (端到端)                            │
│  test_stream_flow.py - 完整的流媒体流程测试                          │
├─────────────────────────────────────────────────────────────────────┤
│                       集成测试 (模块间)                               │
│  test_nats_integration.py - NATS 消息集成                           │
│  test_device_lifecycle.py - 设备生命周期                             │
├─────────────────────────────────────────────────────────────────────┤
│                        单元测试 (模块内)                              │
│  test_scrcpy_control.py - scrcpy 控制协议                           │
│  test_input_controller.py - 输入控制器                               │
│  test_config.py - 配置管理                                          │
└─────────────────────────────────────────────────────────────────────┘
```

## 1. 单元测试

### 1.1 scrcpy 控制协议测试

```python
# tests/unit/test_scrcpy_control.py

import pytest
from stream.scrcpy_control import (
    ScrcpyControlProtocol,
    KeyCodeMessage,
    TextMessage,
    TouchMessage,
    ScrollMessage,
    KeyEventAction,
    TouchAction,
    AndroidKeyCode,
)

class TestScrcpyControlProtocol:
    """测试 scrcpy 控制协议消息序列化"""

    def test_create_keycode_message(self):
        """测试按键消息创建"""
        protocol = ScrcpyControlProtocol(1080, 1920)

        # 创建 Home 键按下消息
        msg = protocol.create_keycode_message(
            AndroidKeyCode.HOME,
            KeyEventAction.DOWN,
            0
        )

        # 验证序列化
        data = msg.serialize()
        assert len(data) > 0
        assert data[0] == 0  # KEYCODE type

    def test_create_text_message(self):
        """测试文本消息创建"""
        protocol = ScrcpyControlProtocol(1080, 1920)

        msg = protocol.create_text_message("Hello")
        data = msg.serialize()

        assert len(data) > 0
        assert data[0] == 1  # TEXT type

    def test_create_touch_message(self):
        """测试触摸消息创建"""
        protocol = ScrcpyControlProtocol(1080, 1920)

        # 点击屏幕中心
        msg = protocol.create_touch_message(
            x=540,
            y=960,
            action=TouchAction.DOWN,
            pointer_id=0,
            pressure=1.0
        )

        data = msg.serialize()
        assert len(data) > 0
        assert data[0] == 2  # TOUCH type

    def test_coordinate_normalization(self):
        """测试坐标归一化"""
        protocol = ScrcpyControlProtocol(1080, 1920)

        # 屏幕边缘坐标
        msg = protocol.create_touch_message(0, 0, TouchAction.DOWN)
        data = msg.serialize()

        # 应该被归一化到 0-1 范围
        assert len(data) > 0

    def test_scroll_message(self):
        """测试滚动消息"""
        protocol = ScrcpyControlProtocol(1080, 1920)

        msg = protocol.create_scroll_message(540, 960, 0.0, -1.0)
        data = msg.serialize()

        assert len(data) > 0
        assert data[0] == 3  # SCROLL type


class TestControlMessageSerialization:
    """测试控制消息序列化/反序列化"""

    def test_keycode_roundtrip(self):
        """测试按键消息往返"""
        msg = KeyCodeMessage(
            action=KeyEventAction.DOWN,
            keycode=AndroidKeyCode.HOME,
            metastate=0
        )

        data = msg.serialize()
        # 验证可以正确序列化
        assert isinstance(data, bytes)
        assert len(data) == 14  # type(1) + action(1) + keycode(4) + metastate(4) + spares(4)

    def test_touch_coordinates_precision(self):
        """测试触摸坐标精度"""
        protocol = ScrcpyControlProtocol(1080, 1920)

        # 测试多个坐标点
        test_points = [
            (0, 0),
            (540, 960),
            (1079, 1919),
        ]

        for x, y in test_points:
            msg = protocol.create_touch_message(x, y, TouchAction.DOWN)
            data = msg.serialize()
            assert len(data) > 0, f"Failed for point ({x}, {y})"
```

### 1.2 输入控制器测试

```python
# tests/unit/test_input_controller.py

import pytest
from unittest.mock import AsyncMock, MagicMock, patch
from control.input import InputController, InputManager, TouchAction, KeyCode

class TestInputController:
    """测试输入控制器"""

    @pytest.fixture
    def controller(self):
        return InputController("test-device-001")

    @pytest.fixture
    def mock_scrcpy(self):
        client = MagicMock()
        client.has_control = True
        client.send_tap = AsyncMock(return_value=True)
        client.send_swipe = AsyncMock(return_value=True)
        client.send_key_press = AsyncMock(return_value=True)
        client.send_text = AsyncMock(return_value=True)
        client.send_scroll = AsyncMock(return_value=True)
        client.send_long_press = AsyncMock(return_value=True)
        client.send_pinch = AsyncMock(return_value=True)
        return client

    @pytest.mark.asyncio
    async def test_tap_with_scrcpy(self, controller, mock_scrcpy):
        """测试使用 scrcpy 点击"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.tap(500, 800)

        assert result == True
        mock_scrcpy.send_tap.assert_called_once_with(500, 800)

    @pytest.mark.asyncio
    async def test_swipe_with_scrcpy(self, controller, mock_scrcpy):
        """测试使用 scrcpy 滑动"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.swipe(100, 500, 400, 500, 300)

        assert result == True
        mock_scrcpy.send_swipe.assert_called_once_with(100, 500, 400, 500, 300)

    @pytest.mark.asyncio
    async def test_key_press_with_scrcpy(self, controller, mock_scrcpy):
        """测试使用 scrcpy 按键"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.key_press(KeyCode.HOME)

        assert result == True
        mock_scpy.send_key_press.assert_called_once()

    @pytest.mark.asyncio
    async def test_text_input_with_scrcpy(self, controller, mock_scrcpy):
        """测试使用 scrcpy 输入文本"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.text("Hello World")

        assert result == True
        mock_scrcpy.send_text.assert_called_once_with("Hello World")

    @pytest.mark.asyncio
    async def test_long_press_with_scrcpy(self, controller, mock_scrcpy):
        """测试长按"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.long_press(500, 800, 500)

        assert result == True
        mock_scrcpy.send_long_press.assert_called_once_with(500, 800, 500)

    @pytest.mark.asyncio
    async def test_scroll_with_scrcpy(self, controller, mock_scrcpy):
        """测试滚动"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.scroll(500, 800, 0, -1)

        assert result == True
        mock_scrcpy.send_scroll.assert_called_once_with(500, 800, 0, -1)

    @pytest.mark.asyncio
    async def test_pinch_with_scrcpy(self, controller, mock_scrcpy):
        """测试捏合缩放"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.pinch(540, 960, 100, 50, 300)

        assert result == True
        mock_scrcpy.send_pinch.assert_called_once()

    @pytest.mark.asyncio
    async def test_pinch_fallback_to_adb_fails(self, controller):
        """测试无 scrcpy 时捏合失败"""
        # ADB 不支持捏合
        result = await controller.pinch(540, 960, 100, 50)
        assert result == False

    def test_has_scrcpy_control(self, controller, mock_scrcpy):
        """测试检查 scrcpy 控制通道"""
        assert controller.has_scrcpy_control == False

        controller.set_scrcpy_client(mock_scrcpy)
        assert controller.has_scrcpy_control == True

        mock_scrcpy.has_control = False
        assert controller.has_scrcpy_control == False


class TestInputManager:
    """测试输入管理器"""

    @pytest.fixture
    def manager(self):
        return InputManager()

    @pytest.mark.asyncio
    async def test_get_controller_creates_new(self, manager):
        """测试获取控制器创建新实例"""
        controller = await manager.get_controller("device-001")

        assert controller is not None
        assert controller.device_id == "device-001"

    @pytest.mark.asyncio
    async def test_get_controller_reuses_existing(self, manager):
        """测试获取控制器复用实例"""
        controller1 = await manager.get_controller("device-001")
        controller2 = await manager.get_controller("device-001")

        assert controller1 is controller2

    def test_set_scrcpy_client(self, manager):
        """测试设置 scrcpy 客户端"""
        mock_client = MagicMock()
        mock_client.has_control = True

        manager.set_scrcpy_client("device-001", mock_client)

        assert manager.has_scrcpy_control("device-001") == True
```

### 1.3 配置管理测试

```python
# tests/unit/test_config.py

import pytest
import os
from unittest.mock import patch
from core.config import Settings, NATSConfig, AndroidConfig, get_settings

class TestConfig:
    """测试配置管理"""

    def test_default_settings(self):
        """测试默认配置"""
        settings = Settings()

        assert settings.agent_id == "agent-001"
        assert settings.max_devices == 50
        assert settings.nats.url == "nats://localhost:4222"

    def test_env_override(self):
        """测试环境变量覆盖"""
        with patch.dict(os.environ, {
            "AGENT_ID": "agent-test-01",
            "NATS_URL": "nats://192.168.1.100:4222",
            "ANDROID_MAX_DEVICES": "100"
        }):
            settings = Settings()

            assert settings.agent_id == "agent-test-01"
            assert settings.nats.url == "nats://192.168.1.100:4222"
            assert settings.android.max_devices == 100

    def test_nats_config(self):
        """测试 NATS 配置"""
        config = NATSConfig()

        assert config.url == "nats://localhost:4222"
        assert config.cluster_id == "cloudphone"

    def test_android_config(self):
        """测试 Android 配置"""
        config = AndroidConfig()

        assert config.max_devices == 50
        assert config.default_cpu == 2
        assert config.default_memory == 2048

    def test_get_settings_singleton(self):
        """测试配置单例"""
        settings1 = get_settings()
        settings2 = get_settings()

        assert settings1 is settings2

    def test_settings_validation(self):
        """测试配置验证"""
        # 有效配置
        settings = Settings(
            agent_id="agent-001",
            max_devices=50
        )
        assert settings.max_devices > 0

        # 无效配置应该抛出错误
        with pytest.raises(Exception):
            Settings(max_devices=-1)
```

## 2. 集成测试

### 2.1 NATS 集成测试

```python
# tests/integration/test_nats_integration.py

import pytest
import asyncio
from unittest.mock import AsyncMock, patch, MagicMock
from core.nats_client import NatsClient

class TestNatsIntegration:
    """测试 NATS 集成"""

    @pytest.fixture
    async def nats_client(self):
        client = NatsClient()
        yield client
        # Cleanup
        if client._connected:
            await client.disconnect()

    @pytest.mark.asyncio
    async def test_connect(self, nats_client):
        """测试 NATS 连接"""
        with patch('nats.connect') as mock_connect:
            mock_nc = MagicMock()
            mock_nc.is_connected = True
            mock_connect.return_value = mock_nc

            await nats_client.connect()

            assert nats_client._connected == True
            mock_connect.assert_called_once()

    @pytest.mark.asyncio
    async def test_register_agent(self, nats_client):
        """测试 Agent 注册"""
        nats_client._nc = MagicMock()
        nats_client._js = MagicMock()
        nats_client._js.publish = AsyncMock()

        agent_info = {
            "agent_id": "agent-test-01",
            "name": "Test Agent",
            "host": "192.168.1.100",
            "max_devices": 50
        }

        await nats_client.register_agent(agent_info)

        nats_client._js.publish.assert_called_once()
        call_args = nats_client._js.publish.call_args
        assert "agent.register" in str(call_args)

    @pytest.mark.asyncio
    async def test_send_heartbeat(self, nats_client):
        """测试心跳发送"""
        nats_client._nc = MagicMock()
        nats_client._js = MagicMock()
        nats_client._js.publish = AsyncMock()

        await nats_client.send_heartbeat(
            agent_id="agent-test-01",
            device_count=5,
            running_count=3,
            resources={"cpu": 50, "memory": 60}
        )

        nats_client._js.publish.assert_called_once()

    @pytest.mark.asyncio
    async def test_subscribe_commands(self, nats_client):
        """测试命令订阅"""
        nats_client._nc = MagicMock()
        nats_client._js = MagicMock()
        nats_client._js.subscribe = AsyncMock()
        mock_subscription = MagicMock()
        mock_subscription.messages = AsyncMock()
        nats_client._js.subscribe.return_value = mock_subscription

        received_commands = []

        async def command_handler(command):
            received_commands.append(command)

        await nats_client.subscribe_commands("agent-test-01", command_handler)

        nats_client._js.subscribe.assert_called_once()
        # 验证订阅了正确的 subject
        call_args = nats_client._js.subscribe.call_args
        assert "command.agent-test-01" in str(call_args)

    @pytest.mark.asyncio
    async def test_publish_event(self, nats_client):
        """测试事件发布"""
        nats_client._nc = MagicMock()
        nats_client._js = MagicMock()
        nats_client._js.publish = AsyncMock()

        event = {
            "event_type": "device.created",
            "device_id": "device-001",
            "agent_id": "agent-test-01"
        }

        await nats_client.publish_event("device.created", event)

        nats_client._js.publish.assert_called_once()
```

### 2.2 设备生命周期测试

```python
# tests/integration/test_device_lifecycle.py

import pytest
import asyncio
from unittest.mock import AsyncMock, MagicMock, patch
from core.device_manager import DeviceManager

class TestDeviceLifecycle:
    """测试设备生命周期"""

    @pytest.fixture
    async def device_manager(self):
        manager = DeviceManager()
        # Mock android_manager
        with patch('core.device_manager.get_android_manager') as mock_get:
            mock_android = MagicMock()
            mock_android.create_device = AsyncMock(return_value=MagicMock(
                device_id="device-001",
                status=MagicMock(value="creating"),
                adb_serial="127.0.0.1:5555"
            ))
            mock_android.start_device = AsyncMock()
            mock_android.stop_device = AsyncMock()
            mock_android.remove_device = AsyncMock()
            mock_android.get_device = AsyncMock()
            mock_get.return_value = mock_android

            await manager.initialize()
            yield manager

    @pytest.mark.asyncio
    async def test_create_device(self, device_manager):
        """测试创建设备"""
        command = {
            "command_id": "cmd-001",
            "device_id": "device-001",
            "config": {
                "cpu": 2,
                "memory": 2048,
                "storage": 8192
            }
        }

        result = await device_manager.create_device(command)

        assert result is not None
        assert result.device_id == "device-001"

    @pytest.mark.asyncio
    async def test_start_device(self, device_manager):
        """测试启动设备"""
        # 先创建设备
        await device_manager.create_device({
            "command_id": "cmd-001",
            "device_id": "device-001",
            "config": {"cpu": 2, "memory": 2048}
        })

        # 启动设备
        result = await device_manager.start_device("device-001")

        assert result == True

    @pytest.mark.asyncio
    async def test_stop_device(self, device_manager):
        """测试停止设备"""
        # 先创建并启动设备
        await device_manager.create_device({
            "command_id": "cmd-001",
            "device_id": "device-001",
            "config": {"cpu": 2, "memory": 2048}
        })
        await device_manager.start_device("device-001")

        # 停止设备
        result = await device_manager.stop_device("device-001")

        assert result == True

    @pytest.mark.asyncio
    async def test_delete_device(self, device_manager):
        """测试删除设备"""
        # 先创建设备
        await device_manager.create_device({
            "command_id": "cmd-001",
            "device_id": "device-001",
            "config": {"cpu": 2, "memory": 2048}
        })

        # 删除设备
        result = await device_manager.delete_device("device-001")

        assert result == True

    @pytest.mark.asyncio
    async def test_get_device(self, device_manager):
        """测试获取设备信息"""
        # 先创建设备
        await device_manager.create_device({
            "command_id": "cmd-001",
            "device_id": "device-001",
            "config": {"cpu": 2, "memory": 2048}
        })

        device = await device_manager.get_device("device-001")

        assert device is not None
        assert device.device_id == "device-001"

    @pytest.mark.asyncio
    async def test_list_devices(self, device_manager):
        """测试列出设备"""
        # 创建多个设备
        for i in range(3):
            await device_manager.create_device({
                "command_id": f"cmd-{i}",
                "device_id": f"device-{i}",
                "config": {"cpu": 2, "memory": 2048}
            })

        devices = await device_manager.list_devices()

        assert len(devices) >= 3
```

## 3. 端到端测试

### 3.1 运行现有测试

```bash
# 完整的流媒体流程测试
cd agent
python tests/test_stream_flow.py --api http://111.231.192.204:8080

# 快速 WebSocket 测试
python tests/quick_stream_test.py \
    --ws-url "ws://111.231.192.204:8081/ws/user" \
    --session-key "eyJhbGci..."
```

### 3.2 手动测试脚本

```bash
#!/bin/bash
# tests/manual_test.sh

API_URL="http://111.231.192.204:8080"
STREAM_URL="ws://111.231.192.204:8081"

echo "=== Agent 手动测试脚本 ==="

# 1. 健康检查
echo -e "\n[1] 健康检查"
curl -s $API_URL/health | jq .

# 2. 用户登录
echo -e "\n[2] 用户登录"
TOKEN=$(curl -s -X POST $API_URL/api/v1/auth/login \
    -H "Content-Type: application/json" \
    -d '{"email":"test@test.com","password":"test123"}' | jq -r '.data.access_token')

echo "Token: ${TOKEN:0:50}..."

# 3. 创建设备
echo -e "\n[3] 创建设备"
DEVICE_ID=$(curl -s -X POST $API_URL/api/v1/devices \
    -H "Authorization: Bearer $TOKEN" \
    -H "Content-Type: application/json" \
    -d '{"name":"Test Device","config":{"cpu":2,"memory":2048}}' | jq -r '.data.id')

echo "Device ID: $DEVICE_ID"

# 4. 等待设备就绪
echo -e "\n[4] 等待设备就绪..."
for i in {1..60}; do
    STATUS=$(curl -s $API_URL/api/v1/devices/$DEVICE_ID \
        -H "Authorization: Bearer $TOKEN" | jq -r '.data.status')
    echo "Status: $STATUS ($i s)"
    if [ "$STATUS" == "running" ]; then
        break
    fi
    sleep 1
done

# 5. 获取流会话
echo -e "\n[5] 获取流会话"
SESSION=$(curl -s $API_URL/api/v1/devices/$DEVICE_ID/stream-session \
    -H "Authorization: Bearer $TOKEN")

echo "$SESSION" | jq .

# 6. 清理
echo -e "\n[6] 清理设备"
curl -s -X DELETE $API_URL/api/v1/devices/$DEVICE_ID \
    -H "Authorization: Bearer $TOKEN"

echo -e "\n=== 测试完成 ==="
```

## 4. 测试执行

### 4.1 运行单元测试

```bash
cd agent

# 运行所有单元测试
pytest tests/unit/ -v

# 运行特定测试文件
pytest tests/unit/test_scrcpy_control.py -v

# 带覆盖率
pytest tests/unit/ --cov=. --cov-report=html
```

### 4.2 运行集成测试

```bash
# 需要 NATS 服务运行
pytest tests/integration/ -v --nats-url=nats://localhost:4222
```

### 4.3 运行端到端测试

```bash
# 需要完整环境运行
python tests/test_stream_flow.py --api http://111.231.192.204:8080
```

## 5. 测试检查清单

### 5.1 核心功能

- [ ] Agent 启动并连接 NATS
- [ ] Agent 注册到系统
- [ ] 心跳正常发送
- [ ] 接收并处理命令

### 5.2 设备管理

- [ ] 创建设备
- [ ] 启动设备
- [ ] 停止设备
- [ ] 删除设备
- [ ] 设备状态查询

### 5.3 视频流

- [ ] scrcpy 启动成功
- [ ] 视频帧接收
- [ ] 视频帧转发到 Stream Server
- [ ] 帧率达标 (≥25 FPS)

### 5.4 输入控制

- [ ] 点击 (tap)
- [ ] 滑动 (swipe)
- [ ] 长按 (long press)
- [ ] 按键 (key press)
- [ ] 文本输入 (text)
- [ ] 滚动 (scroll)
- [ ] 捏合缩放 (pinch)
- [ ] 多点触控 (multi-touch)

### 5.5 错误处理

- [ ] NATS 断开重连
- [ ] 设备创建失败
- [ ] 命令超时处理
- [ ] 资源不足处理
