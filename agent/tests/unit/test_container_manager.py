#!/usr/bin/env python3
"""
Android 容器管理器单元测试

运行: pytest tests/unit/test_container_manager.py -v
"""
import pytest
from unittest.mock import AsyncMock, MagicMock, patch
from datetime import datetime
from dataclasses import dataclass

import sys
sys.path.insert(0, '/app')

from container.android_manager import (
    AndroidContainerManager,
    AndroidDeviceConfig,
    AndroidDeviceInfo,
    AndroidDeviceStatus,
)


@pytest.fixture
def mock_runtime():
    """创建 mock 容器运行时"""
    runtime = MagicMock()
    runtime.is_available = AsyncMock(return_value=True)
    runtime.image_exists = AsyncMock(return_value=True)
    runtime.pull_image = AsyncMock(return_value=True)
    runtime.create_container = AsyncMock(return_value="container-id-123")
    runtime.start_container = AsyncMock(return_value=True)
    runtime.stop_container = AsyncMock(return_value=True)
    runtime.remove_container = AsyncMock(return_value=True)
    runtime.get_container_info = AsyncMock(return_value=None)
    runtime.get_container_stats = AsyncMock(return_value=None)
    runtime.list_containers = AsyncMock(return_value=[])
    return runtime


@pytest.fixture
def mock_port_manager():
    """创建 mock 端口管理器"""
    manager = MagicMock()
    manager.allocate = AsyncMock(return_value=5555)
    manager.get_device_ports = AsyncMock(return_value={})
    manager.release = AsyncMock(return_value=True)
    manager.restore_from_containers = AsyncMock(return_value=None)
    return manager


@pytest.fixture
def mock_adb_client():
    """创建 mock ADB 客户端"""
    client = MagicMock()
    client.is_available = AsyncMock(return_value=True)
    client.connect = AsyncMock(return_value=True)
    client.disconnect = AsyncMock(return_value=True)
    client.tap = AsyncMock(return_value=True)
    client.swipe = AsyncMock(return_value=True)
    client.input_text = AsyncMock(return_value=True)
    client.key_event = AsyncMock(return_value=True)
    client.screencap = AsyncMock(return_value=b"fake-screenshot")
    client.shell = AsyncMock(return_value=(0, "output"))
    client.backup_data_partition = AsyncMock(return_value=b"backup-data")
    client.restore_data_partition = AsyncMock(return_value=True)
    client.reboot = AsyncMock(return_value=True)
    return client


@pytest.fixture
def manager(mock_runtime, mock_port_manager, mock_adb_client):
    """创建容器管理器实例"""
    mgr = AndroidContainerManager(
        runtime=mock_runtime,
        port_manager=mock_port_manager,
        adb_client=mock_adb_client,
    )
    # 直接设置初始化标志，避免异步初始化
    mgr._initialized = True
    return mgr


class TestAndroidDeviceConfig:
    """测试 Android 设备配置"""

    def test_default_config(self):
        """测试默认配置"""
        config = AndroidDeviceConfig(name="test-device")
        assert config.name == "test-device"
        assert config.image == "budtmo/docker-android:emulator_11.0"
        assert config.cpu_cores == 2
        assert config.memory_mb == 4096
        assert config.storage_gb == 16
        assert config.resolution == "1080x1920"
        assert config.dpi == 320
        assert config.internal_network is True
        assert config.proxy_enabled is False

    def test_custom_config(self):
        """测试自定义配置"""
        config = AndroidDeviceConfig(
            name="custom-device",
            image="redroid/redroid:12.0.0_64only-latest",
            cpu_cores=4,
            memory_mb=8192,
            storage_gb=32,
            resolution="720x1280",
            dpi=240,
            internal_network=False,
            proxy_enabled=True,
            proxy_url="socks5://proxy.example.com:1080",
        )
        assert config.name == "custom-device"
        assert config.cpu_cores == 4
        assert config.memory_mb == 8192
        assert config.proxy_enabled is True


class TestAndroidDeviceInfo:
    """测试 Android 设备信息"""

    def test_device_info_creation(self):
        """测试设备信息创建"""
        config = AndroidDeviceConfig(name="test")
        device_info = AndroidDeviceInfo(
            id="device-001",
            name="Test Device",
            status=AndroidDeviceStatus.RUNNING,
            container_id="container-123",
            image="redroid/redroid:12.0.0_64only-latest",
            ports={"adb": 5555, "vnc": 6080},
            adb_serial="cloudphone-device-001:5555",
            created_at=datetime.now(),
            config=config,
        )
        assert device_info.id == "device-001"
        assert device_info.status == AndroidDeviceStatus.RUNNING
        assert device_info.container_id == "container-123"


class TestAndroidContainerManager:
    """测试 Android 容器管理器"""

    @pytest.mark.asyncio
    async def test_manager_initialization(self, mock_runtime, mock_port_manager, mock_adb_client):
        """测试管理器初始化"""
        manager = AndroidContainerManager(
            runtime=mock_runtime,
            port_manager=mock_port_manager,
            adb_client=mock_adb_client,
        )
        assert manager._initialized is False
        assert manager._devices == {}

        await manager.initialize()
        assert manager._initialized is True

    @pytest.mark.asyncio
    async def test_create_device_basic(self, manager, mock_port_manager, mock_runtime):
        """测试创建设备基本流程"""
        # 模拟端口分配
        async def mock_allocate(device_id, port_type):
            port_map = {
                "adb": 15555,
                "vnc": 16080,
                "stream": 15900,
            }
            return port_map.get(port_type.value if hasattr(port_type, 'value') else port_type, 5555)

        mock_port_manager.allocate = AsyncMock(side_effect=mock_allocate)
        mock_runtime.create_container = AsyncMock(return_value="container-id-abc123")

        config = AndroidDeviceConfig(
            name="test-device",
            image="redroid/redroid:12.0.0_64only-latest",
            internal_network=True,
        )

        device_info = await manager.create_device("device-001", config)

        assert device_info.id == "device-001"
        assert device_info.name == "test-device"
        assert device_info.status == AndroidDeviceStatus.CREATING
        assert device_info.container_id == "container-id-abc123"
        assert "device-001" in manager._devices
        assert manager._devices["device-001"].status == AndroidDeviceStatus.CREATING

    @pytest.mark.asyncio
    async def test_create_device_with_proxy(self, manager, mock_runtime, mock_port_manager):
        """测试创建带代理的设备"""
        async def mock_allocate(device_id, port_type):
            return {"adb": 15555, "vnc": 16080, "stream": 15900}.get(
                port_type.value if hasattr(port_type, 'value') else port_type, 5555
            )

        mock_port_manager.allocate = AsyncMock(side_effect=mock_allocate)
        mock_runtime.create_container = AsyncMock(return_value="proxy-container-id")
        mock_runtime.start_container = AsyncMock(return_value=True)

        config = AndroidDeviceConfig(
            name="proxy-device",
            proxy_enabled=True,
            proxy_url="socks5://proxy.example.com:1080",
            proxy_image="ghcr.io/xjasonlyu/tun2socks:latest",
        )

        # 这会尝试创建代理容器，可能失败，所以我们 mock 整个流程
        with patch.object(manager, '_create_proxy_container', AsyncMock(return_value="proxy-container-123")):
            with patch.object(manager, '_create_android_with_proxy', AsyncMock(return_value="android-container-123")):
                device_info = await manager.create_device("device-002", config)

        assert device_info.id == "device-002"
        assert device_info.proxy_container_id == "proxy-container-123"

    @pytest.mark.asyncio
    async def test_start_device(self, manager, mock_adb_client):
        """测试启动设备"""
        # 先在缓存中创建一个设备
        config = AndroidDeviceConfig(name="test", internal_network=True)
        device_info = AndroidDeviceInfo(
            id="device-003",
            name="Test Device",
            status=AndroidDeviceStatus.STOPPED,
            container_id="container-456",
            image="redroid/redroid:12.0.0_64only-latest",
            ports={},
            adb_serial="cloudphone-device-003:5555",
            created_at=datetime.now(),
            config=config,
        )
        manager._devices["device-003"] = device_info

        result = await manager.start_device("device-003")

        assert result is True
        assert manager._devices["device-003"].status == AndroidDeviceStatus.RUNNING

    @pytest.mark.asyncio
    async def test_start_device_not_found(self, manager):
        """测试启动不存在的设备"""
        with pytest.raises(ValueError, match="Device not found"):
            await manager.start_device("nonexistent-device")

    @pytest.mark.asyncio
    async def test_stop_device(self, manager, mock_adb_client):
        """测试停止设备"""
        config = AndroidDeviceConfig(name="test", internal_network=True)
        device_info = AndroidDeviceInfo(
            id="device-004",
            name="Test Device",
            status=AndroidDeviceStatus.RUNNING,
            container_id="container-789",
            image="redroid/redroid:12.0.0_64only-latest",
            ports={},
            adb_serial="cloudphone-device-004:5555",
            created_at=datetime.now(),
            config=config,
        )
        manager._devices["device-004"] = device_info

        result = await manager.stop_device("device-004")

        assert result is True
        assert manager._devices["device-004"].status == AndroidDeviceStatus.STOPPED

    @pytest.mark.asyncio
    async def test_remove_device(self, manager, mock_runtime, mock_port_manager):
        """测试删除设备"""
        config = AndroidDeviceConfig(name="test", internal_network=True)
        device_info = AndroidDeviceInfo(
            id="device-005",
            name="Test Device",
            status=AndroidDeviceStatus.STOPPED,
            container_id="container-remove",
            image="redroid/redroid:12.0.0_64only-latest",
            ports={},
            adb_serial="cloudphone-device-005:5555",
            created_at=datetime.now(),
            config=config,
        )
        manager._devices["device-005"] = device_info

        result = await manager.remove_device("device-005")

        assert result is True
        assert "device-005" not in manager._devices
        mock_runtime.remove_container.assert_called_once_with("container-remove", force=False)

    @pytest.mark.asyncio
    async def test_get_device(self, manager):
        """测试获取设备"""
        config = AndroidDeviceConfig(name="test", internal_network=True)
        device_info = AndroidDeviceInfo(
            id="device-006",
            name="Test Device",
            status=AndroidDeviceStatus.RUNNING,
            container_id="container-get",
            image="redroid/redroid:12.0.0_64only-latest",
            ports={},
            adb_serial="cloudphone-device-006:5555",
            created_at=datetime.now(),
            config=config,
        )
        manager._devices["device-006"] = device_info

        device = await manager.get_device("device-006")
        assert device is not None
        assert device.id == "device-006"

        device = await manager.get_device("nonexistent")
        assert device is None

    @pytest.mark.asyncio
    async def test_list_devices(self, manager):
        """测试列出设备"""
        config = AndroidDeviceConfig(name="test", internal_network=True)

        for i in range(3):
            device_info = AndroidDeviceInfo(
                id=f"device-{i:03d}",
                name=f"Device {i}",
                status=AndroidDeviceStatus.RUNNING,
                container_id=f"container-{i}",
                image="redroid/redroid:12.0.0_64only-latest",
                ports={},
                adb_serial=f"cloudphone-device-{i:03d}:5555",
                created_at=datetime.now(),
                config=config,
            )
            manager._devices[f"device-{i:03d}"] = device_info

        devices = await manager.list_devices()
        assert len(devices) == 3
        assert [d.id for d in devices] == ["device-000", "device-001", "device-002"]

    @pytest.mark.asyncio
    async def test_tap_device(self, manager, mock_adb_client):
        """测试点击设备屏幕"""
        config = AndroidDeviceConfig(name="test", internal_network=True)
        device_info = AndroidDeviceInfo(
            id="device-tap",
            name="Test Device",
            status=AndroidDeviceStatus.RUNNING,
            container_id="container-tap",
            image="redroid/redroid:12.0.0_64only-latest",
            ports={},
            adb_serial="cloudphone-device-tap:5555",
            created_at=datetime.now(),
            config=config,
        )
        manager._devices["device-tap"] = device_info

        result = await manager.tap("device-tap", 500, 800)
        assert result is True
        mock_adb_client.tap.assert_called_once_with("cloudphone-device-tap:5555", 500, 800)

    @pytest.mark.asyncio
    async def test_swipe_device(self, manager, mock_adb_client):
        """测试滑动设备屏幕"""
        config = AndroidDeviceConfig(name="test", internal_network=True)
        device_info = AndroidDeviceInfo(
            id="device-swipe",
            name="Test Device",
            status=AndroidDeviceStatus.RUNNING,
            container_id="container-swipe",
            image="redroid/redroid:12.0.0_64only-latest",
            ports={},
            adb_serial="cloudphone-device-swipe:5555",
            created_at=datetime.now(),
            config=config,
        )
        manager._devices["device-swipe"] = device_info

        result = await manager.swipe("device-swipe", 100, 500, 400, 500, 300)
        assert result is True
        mock_adb_client.swipe.assert_called_once()

    @pytest.mark.asyncio
    async def test_input_text_device(self, manager, mock_adb_client):
        """测试文本输入"""
        config = AndroidDeviceConfig(name="test", internal_network=True)
        device_info = AndroidDeviceInfo(
            id="device-text",
            name="Test Device",
            status=AndroidDeviceStatus.RUNNING,
            container_id="container-text",
            image="redroid/redroid:12.0.0_64only-latest",
            ports={},
            adb_serial="cloudphone-device-text:5555",
            created_at=datetime.now(),
            config=config,
        )
        manager._devices["device-text"] = device_info

        result = await manager.input_text("device-text", "Hello World")
        assert result is True
        mock_adb_client.input_text.assert_called_once_with("cloudphone-device-text:5555", "Hello World")

    @pytest.mark.asyncio
    async def test_key_event_device(self, manager, mock_adb_client):
        """测试按键事件"""
        config = AndroidDeviceConfig(name="test", internal_network=True)
        device_info = AndroidDeviceInfo(
            id="device-key",
            name="Test Device",
            status=AndroidDeviceStatus.RUNNING,
            container_id="container-key",
            image="redroid/redroid:12.0.0_64only-latest",
            ports={},
            adb_serial="cloudphone-device-key:5555",
            created_at=datetime.now(),
            config=config,
        )
        manager._devices["device-key"] = device_info

        result = await manager.key_event("device-key", 3)  # HOME key
        assert result is True
        mock_adb_client.key_event.assert_called_once()

    @pytest.mark.asyncio
    async def test_screencap_device(self, manager, mock_adb_client):
        """测试截屏"""
        config = AndroidDeviceConfig(name="test", internal_network=True)
        device_info = AndroidDeviceInfo(
            id="device-cap",
            name="Test Device",
            status=AndroidDeviceStatus.RUNNING,
            container_id="container-cap",
            image="redroid/redroid:12.0.0_64only-latest",
            ports={},
            adb_serial="cloudphone-device-cap:5555",
            created_at=datetime.now(),
            config=config,
        )
        manager._devices["device-cap"] = device_info
        mock_adb_client.screencap = AsyncMock(return_value=b"fake-screenshot-data")

        result = await manager.screencap("device-cap")
        assert result == b"fake-screenshot-data"
        mock_adb_client.screencap.assert_called_once()

    @pytest.mark.asyncio
    async def test_shell_command_device(self, manager, mock_adb_client):
        """测试 Shell 命令"""
        config = AndroidDeviceConfig(name="test", internal_network=True)
        device_info = AndroidDeviceInfo(
            id="device-shell",
            name="Test Device",
            status=AndroidDeviceStatus.RUNNING,
            container_id="container-shell",
            image="redroid/redroid:12.0.0_64only-latest",
            ports={},
            adb_serial="cloudphone-device-shell:5555",
            created_at=datetime.now(),
            config=config,
        )
        manager._devices["device-shell"] = device_info
        mock_adb_client.shell = AsyncMock(return_value=(0, "success"))

        return_code, output = await manager.shell("device-shell", "getprop ro.build.version.release")
        assert return_code == 0
        assert output == "success"
        mock_adb_client.shell.assert_called_once()


class TestBackupRestore:
    """测试备份恢复功能"""

    @pytest.mark.asyncio
    async def test_create_backup(self, manager, mock_adb_client):
        """测试创建备份"""
        config = AndroidDeviceConfig(name="test", internal_network=True)
        device_info = AndroidDeviceInfo(
            id="device-backup",
            name="Test Device",
            status=AndroidDeviceStatus.RUNNING,
            container_id="container-backup",
            image="redroid/redroid:12.0.0_64only-latest",
            ports={},
            adb_serial="cloudphone-device-backup:5555",
            created_at=datetime.now(),
            config=config,
        )
        manager._devices["device-backup"] = device_info
        mock_adb_client.backup_data_partition = AsyncMock(return_value=b"backup-tar-gz-data")

        backup = await manager.create_backup("device-backup")
        assert backup == b"backup-tar-gz-data"
        mock_adb_client.backup_data_partition.assert_called_once()

    @pytest.mark.asyncio
    async def test_create_backup_device_not_found(self, manager):
        """测试备份不存在的设备"""
        backup = await manager.create_backup("nonexistent-device")
        assert backup is None

    @pytest.mark.asyncio
    async def test_create_backup_device_not_running(self, manager):
        """测试备份未运行的设备"""
        config = AndroidDeviceConfig(name="test", internal_network=True)
        device_info = AndroidDeviceInfo(
            id="device-stopped",
            name="Test Device",
            status=AndroidDeviceStatus.STOPPED,
            container_id="container-stopped",
            image="redroid/redroid:12.0.0_64only-latest",
            ports={},
            adb_serial="cloudphone-device-stopped:5555",
            created_at=datetime.now(),
            config=config,
        )
        manager._devices["device-stopped"] = device_info

        backup = await manager.create_backup("device-stopped")
        assert backup is None

    @pytest.mark.asyncio
    async def test_restore_backup(self, manager, mock_adb_client):
        """测试恢复备份"""
        config = AndroidDeviceConfig(name="test", internal_network=True)
        device_info = AndroidDeviceInfo(
            id="device-restore",
            name="Test Device",
            status=AndroidDeviceStatus.RUNNING,
            container_id="container-restore",
            image="redroid/redroid:12.0.0_64only-latest",
            ports={},
            adb_serial="cloudphone-device-restore:5555",
            created_at=datetime.now(),
            config=config,
        )
        manager._devices["device-restore"] = device_info
        mock_adb_client.restore_data_partition = AsyncMock(return_value=True)

        backup_data = b"backup-tar-gz-data"
        result = await manager.restore_backup("device-restore", backup_data)
        assert result is True
        mock_adb_client.restore_data_partition.assert_called_once_with(
            "cloudphone-device-restore:5555", backup_data, timeout=600
        )

    @pytest.mark.asyncio
    async def test_restore_backup_device_not_found(self, manager):
        """测试恢复到不存在的设备"""
        result = await manager.restore_backup("nonexistent", b"data")
        assert result is False

    @pytest.mark.asyncio
    async def test_restore_backup_empty_data(self, manager):
        """测试恢复空备份"""
        config = AndroidDeviceConfig(name="test", internal_network=True)
        device_info = AndroidDeviceInfo(
            id="device-empty",
            name="Test Device",
            status=AndroidDeviceStatus.RUNNING,
            container_id="container-empty",
            image="redroid/redroid:12.0.0_64only-latest",
            ports={},
            adb_serial="cloudphone-device-empty:5555",
            created_at=datetime.now(),
            config=config,
        )
        manager._devices["device-empty"] = device_info

        result = await manager.restore_backup("device-empty", b"")
        assert result is False


class TestDeviceSpoof:
    """测试设备伪装功能"""

    @pytest.mark.asyncio
    async def test_build_spoof_params_no_profile(self, manager):
        """测试无 profile 时返回空列表"""
        result = manager._build_spoof_params(None)
        assert result == []

        result = manager._build_spoof_params("nonexistent")
        assert result == []

    def test_build_spoof_params_has_serial(self, manager):
        """测试 spoof 参数包含真机风格 serial（12位大写字母数字，无固定前缀）"""
        result = manager._build_spoof_params("xiaomi_10")
        serials = [p for p in result if p.startswith("ro.serialno=")]
        assert len(serials) == 1
        serial = serials[0].split("=", 1)[1]
        assert len(serial) == 12
        assert serial[0].isalpha() and serial[0].isupper()
        assert serial.isalnum() and serial.isupper()

    def test_build_spoof_params_random_serial(self, manager):
        """测试无device_id时每次调用生成不同的 serial；同device_id复用同一serial"""
        result1 = manager._build_spoof_params("xiaomi_10")
        result2 = manager._build_spoof_params("xiaomi_10")
        s1 = [p for p in result1 if p.startswith("ro.serialno=")][0]
        s2 = [p for p in result2 if p.startswith("ro.serialno=")][0]
        assert s1 != s2, "无device_id时 serial 应该每次不同"

        r1 = manager._build_spoof_params("xiaomi_10", "dev-001")
        r2 = manager._build_spoof_params("xiaomi_10", "dev-001")
        v1 = [p for p in r1 if p.startswith("ro.serialno=")][0]
        v2 = [p for p in r2 if p.startswith("ro.serialno=")][0]
        assert v1 == v2, "同device_id serial 必须一致（boot与开机后setprop共用）"

        r3 = manager._build_spoof_params("xiaomi_10", "dev-002")
        v3 = [p for p in r3 if p.startswith("ro.serialno=")][0]
        assert v1 != v3, "不同device_id serial 应该不同"

    def test_build_spoof_params_different_profiles(self, manager):
        """测试不同 profile 参数不同"""
        r1 = manager._build_spoof_params("xiaomi_10")
        r2 = manager._build_spoof_params("samsung_s21")
        assert r1 != r2

    @pytest.mark.asyncio
    async def test_apply_spoof_random_serial_and_android_id(self, manager, mock_adb_client):
        """测试启动后伪装使用与boot参数一致的 serial 和 android_id（同设备复用）"""
        config = AndroidDeviceConfig(name="test", internal_network=True)
        device_info = AndroidDeviceInfo(
            id="device-spoof",
            name="Spoof Device",
            status=AndroidDeviceStatus.RUNNING,
            container_id="container-spoof",
            image="redroid/redroid:12.0.0_64only-latest",
            ports={},
            adb_serial="cloudphone-spoof:5555",
            created_at=datetime.now(),
            config=config,
        )
        manager._devices["device-spoof"] = device_info
        mock_adb_client.shell.reset_mock()

        await manager._apply_spoof_after_boot("device-spoof", "pixel_6")

        serial_calls = [
            c for c in mock_adb_client.shell.call_args_list
            if "setprop ro.serialno" in str(c)
        ]
        assert len(serial_calls) == 1
        serial_cmd = serial_calls[0][0][1]
        serial_val = serial_cmd.split()[-1]
        assert len(serial_val) == 12

        # boot参数中的serial必须与开机后setprop一致
        boot_params = manager._build_spoof_params("pixel_6", "device-spoof")
        boot_serial = [p for p in boot_params if p.startswith("ro.serialno=")][0].split("=", 1)[1]
        assert serial_val == boot_serial, "boot与post-boot serial必须一致"

        id_calls = [
            c for c in mock_adb_client.shell.call_args_list
            if "settings put secure android_id" in str(c)
        ]
        assert len(id_calls) == 1
        id_cmd = id_calls[0][0][1]
        android_id_val = id_cmd.split()[-1]
        assert len(android_id_val) == 16

        mock_adb_client.shell.reset_mock()
        await manager._apply_spoof_after_boot("device-spoof", "pixel_6")

        serial_calls2 = [
            c for c in mock_adb_client.shell.call_args_list
            if "setprop ro.serialno" in str(c)
        ]
        serial_val2 = serial_calls2[0][0][1].split()[-1]
        assert serial_val == serial_val2, "同设备 serial 应复用，不能每次随机"


if __name__ == "__main__":
    pytest.main([__file__, "-v"])
