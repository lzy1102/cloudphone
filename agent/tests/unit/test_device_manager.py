#!/usr/bin/env python3
"""
设备管理器单元测试

运行: pytest tests/unit/test_device_manager.py -v
"""
import pytest
from unittest.mock import AsyncMock, MagicMock, patch
from datetime import datetime
from enum import Enum

import sys
sys.path.insert(0, '/app')

from core.device_manager import (
    DeviceManager,
    Device,
    DeviceConfig,
    DeviceStatus,
)


@pytest.fixture
def mock_android_manager():
    """创建 mock Android 管理器"""
    manager = MagicMock()
    manager.initialize = AsyncMock()
    manager.list_devices = AsyncMock(return_value=[])
    manager.create_device = AsyncMock()
    manager.start_device = AsyncMock(return_value=True)
    manager.stop_device = AsyncMock(return_value=True)
    manager.remove_device = AsyncMock(return_value=True)
    manager.get_device = AsyncMock(return_value=None)
    manager.tap = AsyncMock(return_value=True)
    manager.swipe = AsyncMock(return_value=True)
    manager.input_text = AsyncMock(return_value=True)
    manager.key_event = AsyncMock(return_value=True)
    manager.screencap = AsyncMock(return_value=b"screenshot")
    manager.shell = AsyncMock(return_value=(0, "output"))
    manager.create_backup = AsyncMock(return_value=b"backup-data")
    manager.restore_backup = AsyncMock(return_value=True)
    return manager


@pytest.fixture
def manager(mock_android_manager):
    """创建设备管理器实例"""
    mgr = DeviceManager()
    mgr._android_manager = mock_android_manager
    mgr._initialized = True
    return mgr


@pytest.fixture
def sample_device():
    """创建示例设备"""
    return Device(
        device_id="D00123456",
        user_id="user-001",
        name="Test Device",
        config=DeviceConfig(cpu=2, memory=2048),
        status=DeviceStatus.STOPPED,
    )


class TestDeviceConfig:
    """测试设备配置"""

    def test_default_config(self):
        """测试默认配置"""
        config = DeviceConfig()
        assert config.cpu == 2
        assert config.memory == 2048
        assert config.storage == 8192
        assert config.width == 1080
        assert config.height == 2340
        assert config.dpi == 443
        assert config.fps == 30
        assert config.android_version == "13"
        assert config.locale == "zh_CN"
        assert config.timezone == "Asia/Shanghai"
        assert config.proxy_enabled is False

    def test_custom_config(self):
        """测试自定义配置"""
        config = DeviceConfig(
            cpu=4,
            memory=4096,
            storage=16384,
            width=720,
            height=1280,
            dpi=320,
            fps=60,
            android_version="12",
            locale="en_US",
            timezone="America/New_York",
            proxy_enabled=True,
            proxy_url="socks5://proxy.example.com:1080",
        )
        assert config.cpu == 4
        assert config.memory == 4096
        assert config.fps == 60
        assert config.proxy_enabled is True


class TestDevice:
    """测试设备模型"""

    def test_device_creation(self):
        """测试设备创建"""
        device = Device(
            device_id="D00123456",
            user_id="user-001",
            name="Test Device",
            config=DeviceConfig(),
        )
        assert device.device_id == "D00123456"
        assert device.user_id == "user-001"
        assert device.name == "Test Device"
        assert device.status == DeviceStatus.PENDING
        assert device.container_id is None
        assert device.agent_id is not None

    def test_device_with_custom_fields(self):
        """测试带自定义字段的设备"""
        config = DeviceConfig(cpu=4, memory=4096)
        device = Device(
            device_id="D00ABCDEF",
            user_id="user-002",
            name="Custom Device",
            config=config,
            status=DeviceStatus.RUNNING,
            container_id="container-123",
            adb_port=15555,
            stream_port=15900,
            tags=["test", "development"],
            metadata={"key": "value"},
        )
        assert device.config.cpu == 4
        assert device.status == DeviceStatus.RUNNING
        assert device.container_id == "container-123"
        assert device.adb_port == 15555
        assert device.tags == ["test", "development"]
        assert device.metadata == {"key": "value"}


class TestDeviceStatus:
    """测试设备状态枚举"""

    def test_status_values(self):
        """测试状态值"""
        assert DeviceStatus.CREATING == "creating"
        assert DeviceStatus.PENDING == "pending"
        assert DeviceStatus.STARTING == "starting"
        assert DeviceStatus.RUNNING == "running"
        assert DeviceStatus.STOPPING == "stopping"
        assert DeviceStatus.STOPPED == "stopped"
        assert DeviceStatus.ERROR == "error"
        assert DeviceStatus.DELETED == "deleted"


class TestDeviceManager:
    """测试设备管理器"""

    def test_manager_initialization(self):
        """测试管理器初始化"""
        manager = DeviceManager()
        assert manager._devices == {}
        assert manager._android_manager is None
        assert manager._streams == {}

    @pytest.mark.asyncio
    async def test_initialize(self, manager, mock_android_manager):
        """测试初始化"""
        manager._initialized = False
        manager._android_manager = None

        with patch("core.device_manager.get_android_manager", return_value=mock_android_manager):
            await manager.initialize()

        assert manager._initialized is True
        mock_android_manager.initialize.assert_called_once()

    @pytest.mark.asyncio
    async def test_create_device(self, manager):
        """测试创建设备"""
        data = {
            "user_id": "user-001",
            "name": "New Device",
            "config": {"cpu": 2, "memory": 2048},
            "tags": ["test"],
        }

        with patch.object(manager, "_report_status", AsyncMock()):
            with patch.object(manager, "_create_container", AsyncMock()):
                device = await manager.create_device(data)

        assert device.device_id is not None
        assert device.user_id == "user-001"
        assert device.name == "New Device"
        assert device.status == DeviceStatus.CREATING
        assert device.device_id in manager._devices

    @pytest.mark.asyncio
    async def test_create_device_with_device_id(self, manager):
        """测试使用指定 device_id 创建设备"""
        data = {
            "device_id": "D99887766",
            "user_id": "user-002",
            "name": "Specific ID Device",
            "config": {},
        }

        with patch.object(manager, "_report_status", AsyncMock()):
            with patch.object(manager, "_create_container", AsyncMock()):
                device = await manager.create_device(data)

        assert device.device_id == "D99887766"

    @pytest.mark.asyncio
    async def test_start_device(self, manager, sample_device):
        """测试启动设备"""
        manager._devices[sample_device.device_id] = sample_device
        sample_device.status = DeviceStatus.STOPPED

        with patch.object(manager, "_report_status", AsyncMock()):
            with patch.object(manager, "_start_container", AsyncMock()) as mock_start:
                mock_start.side_effect = lambda d: setattr(d, 'status', DeviceStatus.RUNNING)
                result = await manager.start_device(sample_device.device_id)

        assert result.status == DeviceStatus.RUNNING

    @pytest.mark.asyncio
    async def test_start_device_not_found(self, manager):
        """测试启动不存在的设备"""
        with pytest.raises(ValueError, match="Device not found"):
            await manager.start_device("nonexistent-device")

    @pytest.mark.asyncio
    async def test_stop_device(self, manager, sample_device):
        """测试停止设备"""
        sample_device.status = DeviceStatus.RUNNING
        manager._devices[sample_device.device_id] = sample_device

        with patch.object(manager, "_report_status", AsyncMock()):
            with patch.object(manager, "_stop_container", AsyncMock()):
                result = await manager.stop_device(sample_device.device_id)

        assert result.status == DeviceStatus.STOPPING

    @pytest.mark.asyncio
    async def test_delete_device(self, manager, sample_device):
        """测试删除设备"""
        sample_device.status = DeviceStatus.STOPPED
        manager._devices[sample_device.device_id] = sample_device

        with patch.object(manager, "_report_status", AsyncMock()):
            with patch.object(manager, "stop_device", AsyncMock()):
                await manager.delete_device(sample_device.device_id)

        assert sample_device.device_id not in manager._devices

    @pytest.mark.asyncio
    async def test_delete_device_not_found(self, manager):
        """测试删除不存在的设备（不应报错）"""
        with patch.object(manager, "_report_status", AsyncMock()):
            await manager.delete_device("nonexistent-device")
        # 应该静默处理

    @pytest.mark.asyncio
    async def test_restart_device(self, manager, sample_device):
        """测试重启设备"""
        sample_device.status = DeviceStatus.RUNNING
        manager._devices[sample_device.device_id] = sample_device

        with patch.object(manager, "stop_device", AsyncMock()) as mock_stop:
            with patch.object(manager, "start_device", AsyncMock()) as mock_start:
                # 模拟状态变化
                async def side_effect_stop(device_id):
                    manager._devices[device_id].status = DeviceStatus.STOPPED
                    return manager._devices[device_id]

                async def side_effect_start(device_id):
                    manager._devices[device_id].status = DeviceStatus.RUNNING
                    return manager._devices[device_id]

                mock_stop.side_effect = side_effect_stop
                mock_start.side_effect = side_effect_start

                result = await manager.restart_device(sample_device.device_id)

        assert result.status == DeviceStatus.RUNNING

    @pytest.mark.asyncio
    async def test_get_device(self, manager, sample_device):
        """测试获取设备"""
        manager._devices[sample_device.device_id] = sample_device

        result = await manager.get_device(sample_device.device_id)
        assert result is not None
        assert result.device_id == sample_device.device_id

        result = await manager.get_device("nonexistent")
        assert result is None

    @pytest.mark.asyncio
    async def test_list_devices(self, manager):
        """测试列出设备"""
        devices = [
            Device(device_id=f"D{i:08d}", user_id=f"user-{i}", name=f"Device {i}")
            for i in range(5)
        ]
        for device in devices:
            manager._devices[device.device_id] = device

        # 列出所有设备
        result = await manager.list_devices()
        assert len(result) == 5

        # 按用户筛选
        result = await manager.list_devices(user_id="user-1")
        assert len(result) == 1
        assert result[0].device_id == "D00000001"

    @pytest.mark.asyncio
    async def test_get_running_count(self, manager):
        """测试获取运行中设备数"""
        for i in range(10):
            device = Device(
                device_id=f"D{i:08d}",
                user_id="user-0",
                name=f"Device {i}",
                status=DeviceStatus.RUNNING if i < 3 else DeviceStatus.STOPPED,
            )
            manager._devices[device.device_id] = device

        count = await manager.get_running_count()
        assert count == 3


class TestDeviceInputControl:
    """测试设备输入控制"""

    @pytest.mark.asyncio
    async def test_tap(self, manager):
        """测试点击"""
        device = Device(device_id="D00000001", user_id="user-0", name="Test")
        device.status = DeviceStatus.RUNNING
        manager._devices[device.device_id] = device

        with patch("core.device_manager.get_scrcpy_manager") as mock_scrcpy:
            mock_scrcpy.return_value.has_control = MagicMock(return_value=True)
            mock_scrcpy.return_value.send_tap = AsyncMock(return_value=True)

            result = await manager.tap("D00000001", 500, 800)
            assert result is True

    @pytest.mark.asyncio
    async def test_tap_no_control(self, manager):
        """测试无控制通道时点击"""
        device = Device(device_id="D00000001", user_id="user-0", name="Test")
        device.status = DeviceStatus.RUNNING
        manager._devices[device.device_id] = device

        with patch("core.device_manager.get_scrcpy_manager") as mock_scrcpy:
            mock_scrcpy.return_value.has_control = MagicMock(return_value=False)

            result = await manager.tap("D00000001", 500, 800)
            assert result is False

    @pytest.mark.asyncio
    async def test_swipe(self, manager):
        """测试滑动"""
        device = Device(device_id="D00000001", user_id="user-0", name="Test")
        device.status = DeviceStatus.RUNNING
        manager._devices[device.device_id] = device

        with patch("core.device_manager.get_scrcpy_manager") as mock_scrcpy:
            mock_scrcpy.return_value.has_control = MagicMock(return_value=True)
            mock_scrcpy.return_value.send_swipe = AsyncMock(return_value=True)

            result = await manager.swipe("D00000001", 100, 500, 400, 500)
            assert result is True

    @pytest.mark.asyncio
    async def test_input_text(self, manager):
        """测试文本输入"""
        device = Device(device_id="D00000001", user_id="user-0", name="Test")
        device.status = DeviceStatus.RUNNING
        manager._devices[device.device_id] = device

        with patch("core.device_manager.get_scrcpy_manager") as mock_scrcpy:
            mock_scrcpy.return_value.has_control = MagicMock(return_value=True)
            mock_scrcpy.return_value.send_text = AsyncMock(return_value=True)

            result = await manager.input_text("D00000001", "Hello World")
            assert result is True

    @pytest.mark.asyncio
    async def test_key_event(self, manager):
        """测试按键事件"""
        device = Device(device_id="D00000001", user_id="user-0", name="Test")
        device.status = DeviceStatus.RUNNING
        manager._devices[device.device_id] = device

        with patch("core.device_manager.get_scrcpy_manager") as mock_scrcpy:
            mock_scrcpy.return_value.has_control = MagicMock(return_value=True)
            mock_scrcpy.return_value.send_key_press = AsyncMock(return_value=True)

            result = await manager.key_event("D00000001", 3)  # HOME key
            assert result is True

    @pytest.mark.asyncio
    async def test_long_press(self, manager):
        """测试长按"""
        device = Device(device_id="D00000001", user_id="user-0", name="Test")
        device.status = DeviceStatus.RUNNING
        manager._devices[device.device_id] = device

        with patch("core.device_manager.get_scrcpy_manager") as mock_scrcpy:
            mock_scrcpy.return_value.has_control = MagicMock(return_value=True)
            mock_scrcpy.return_value.send_long_press = AsyncMock(return_value=True)

            result = await manager.long_press("D00000001", 500, 800, 500)
            assert result is True

    @pytest.mark.asyncio
    async def test_scroll(self, manager):
        """测试滚动"""
        device = Device(device_id="D00000001", user_id="user-0", name="Test")
        device.status = DeviceStatus.RUNNING
        manager._devices[device.device_id] = device

        with patch("core.device_manager.get_scrcpy_manager") as mock_scrcpy:
            mock_scrcpy.return_value.has_control = MagicMock(return_value=True)
            mock_scrcpy.return_value.send_scroll = AsyncMock(return_value=True)

            result = await manager.scroll("D00000001", 540, 960, 0, -1.0)
            assert result is True

    @pytest.mark.asyncio
    async def test_pinch(self, manager):
        """测试捏合缩放"""
        device = Device(device_id="D00000001", user_id="user-0", name="Test")
        device.status = DeviceStatus.RUNNING
        manager._devices[device.device_id] = device

        with patch("core.device_manager.get_scrcpy_manager") as mock_scrcpy:
            mock_scrcpy.return_value.has_control = MagicMock(return_value=True)
            mock_scrcpy.return_value.send_pinch = AsyncMock(return_value=True)

            result = await manager.pinch("D00000001", 540, 960, 100, 50)
            assert result is True

    @pytest.mark.asyncio
    async def test_screencap(self, manager, mock_android_manager):
        """测试截屏"""
        device = Device(device_id="D00000001", user_id="user-0", name="Test")
        device.status = DeviceStatus.RUNNING
        manager._devices[device.device_id] = device

        mock_android_manager.screencap = AsyncMock(return_value=b"screenshot-data")

        result = await manager.screencap("D00000001")
        assert result == b"screenshot-data"

    @pytest.mark.asyncio
    async def test_shell(self, manager, mock_android_manager):
        """测试 Shell 命令"""
        device = Device(device_id="D00000001", user_id="user-0", name="Test")
        device.status = DeviceStatus.RUNNING
        manager._devices[device.device_id] = device

        mock_android_manager.shell = AsyncMock(return_value=(0, "Android 13"))

        return_code, output = await manager.shell("D00000001", "getprop ro.build.version.release")
        assert return_code == 0
        assert output == "Android 13"


class TestDeviceStream:
    """测试设备流管理"""

    @pytest.mark.asyncio
    async def test_start_stream(self, manager):
        """测试开始推流"""
        device = Device(device_id="D00000001", user_id="user-0", name="Test")
        device.status = DeviceStatus.RUNNING
        manager._devices[device.device_id] = device

        with patch("core.device_manager.stream_client") as mock_stream:
            mock_stream.connect = AsyncMock(return_value=True)

            await manager.start_stream(
                "D00000001",
                "ws://stream-server:8081/stream",
                "jwt-session-key",
                fps=30,
                bitrate=4000000,
            )

            assert "D00000001" in manager._streams
            mock_stream.connect.assert_called_once()

    @pytest.mark.asyncio
    async def test_start_stream_device_not_ready(self, manager):
        """测试设备未就绪时开始推流"""
        device = Device(device_id="D00000001", user_id="user-0", name="Test")
        device.status = DeviceStatus.STOPPED
        manager._devices[device.device_id] = device

        with pytest.raises(ValueError):
            await manager.start_stream(
                "D00000001",
                "ws://stream-server:8081/stream",
                "jwt-session-key",
            )

    @pytest.mark.asyncio
    async def test_stop_stream(self, manager):
        """测试停止推流"""
        manager._streams["D00000001"] = {
            "stream_url": "ws://stream-server:8081/stream",
            "session_key": "jwt-key",
        }

        with patch("core.device_manager.stream_client") as mock_stream:
            mock_stream.disconnect = AsyncMock()

            await manager.stop_stream("D00000001")

            assert "D00000001" not in manager._streams
            mock_stream.disconnect.assert_called_once_with("D00000001")


class TestDeviceBackupRestore:
    """测试设备备份恢复"""

    @pytest.mark.asyncio
    async def test_create_backup(self, manager, mock_android_manager):
        """测试创建备份"""
        device = Device(device_id="D00000001", user_id="user-0", name="Test")
        device.status = DeviceStatus.RUNNING
        manager._devices[device.device_id] = device

        mock_android_manager.create_backup = AsyncMock(return_value=b"backup-tar-gz-data")

        backup = await manager.create_backup("D00000001")
        assert backup == b"backup-tar-gz-data"
        mock_android_manager.create_backup.assert_called_once_with("D00000001", 600)

    @pytest.mark.asyncio
    async def test_restore_backup(self, manager, mock_android_manager):
        """测试恢复备份"""
        device = Device(device_id="D00000001", user_id="user-0", name="Test")
        device.status = DeviceStatus.RUNNING
        manager._devices[device.device_id] = device

        mock_android_manager.restore_backup = AsyncMock(return_value=True)

        backup_data = b"backup-tar-gz-data"
        result = await manager.restore_backup("D00000001", backup_data)

        assert result is True
        mock_android_manager.restore_backup.assert_called_once_with("D00000001", backup_data, 600)


if __name__ == "__main__":
    pytest.main([__file__, "-v"])
