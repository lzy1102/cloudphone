#!/usr/bin/env python3
"""
Agent 集成测试

测试模块间的协作和完整流程

运行: pytest tests/integration/test_integration.py -v
"""
import pytest
import asyncio
from unittest.mock import AsyncMock, MagicMock, patch
from datetime import datetime

import sys
sys.path.insert(0, '/app')


class TestContainerIntegration:
    """容器管理集成测试"""

    @pytest.mark.asyncio
    async def test_device_lifecycle(self):
        """测试设备完整生命周期"""
        from container import AndroidContainerManager, AndroidDeviceConfig

        # Mock 所有依赖
        with patch("container.runtime.get_container_runtime") as mock_runtime_getter:
            mock_runtime = MagicMock()
            mock_runtime.is_available = AsyncMock(return_value=True)
            mock_runtime.image_exists = AsyncMock(return_value=True)
            mock_runtime.pull_image = AsyncMock(return_value=True)
            mock_runtime.create_container = AsyncMock(return_value="test-container-id")
            mock_runtime.start_container = AsyncMock(return_value=True)
            mock_runtime.stop_container = AsyncMock(return_value=True)
            mock_runtime.remove_container = AsyncMock(return_value=True)
            mock_runtime.get_container_info = AsyncMock(return_value=MagicMock(
                id="test-container-id",
                status="running",
            ))
            mock_runtime_getter.return_value = mock_runtime

            with patch(".container.port_manager.get_port_manager") as mock_port_getter:
                mock_port = MagicMock()
                mock_port.allocate = AsyncMock(return_value=15555)
                mock_port.get_device_ports = AsyncMock(return_value={})
                mock_port.release = AsyncMock(return_value=True)
                mock_port_getter.return_value = mock_port

                with patch(".container.adb_client.get_adb_client") as mock_adb_getter:
                    mock_adb = MagicMock()
                    mock_adb.is_available = AsyncMock(return_value=True)
                    mock_adb.connect = AsyncMock(return_value=True)
                    mock_adb.disconnect = AsyncMock(return_value=True)
                    mock_adb_getter.return_value = mock_adb

                    # 创建管理器
                    manager = AndroidContainerManager()
                    await manager.initialize()

                    # 1. 创建设备
                    config = AndroidDeviceConfig(
                        name="integration-test-device",
                        image="redroid/redroid:12.0.0_64only-latest",
                        internal_network=True,
                    )

                    device = await manager.create_device("device-integration-001", config)
                    assert device.id == "device-integration-001"
                    assert device.status.value == "creating"

                    # 2. 启动设备
                    success = await manager.start_device("device-integration-001")
                    assert success is True
                    assert manager._devices["device-integration-001"].status.value == "running"

                    # 3. 获取设备
                    device = await manager.get_device("device-integration-001")
                    assert device is not None
                    assert device.id == "device-integration-001"

                    # 4. 停止设备
                    success = await manager.stop_device("device-integration-001")
                    assert success is True

                    # 5. 删除设备
                    success = await manager.remove_device("device-integration-001")
                    assert success is True
                    assert "device-integration-001" not in manager._devices


class TestDeviceManagerIntegration:
    """设备管理器集成测试"""

    @pytest.mark.asyncio
    async def test_device_creation_flow(self):
        """测试设备创建流程"""
        from core.device_manager import DeviceManager, DeviceConfig

        manager = DeviceManager()

        # Mock Android 管理器
        with patch("core.device_manager.get_android_manager") as mock_getter:
            mock_android = MagicMock()
            mock_android.initialize = AsyncMock()
            mock_android.list_devices = AsyncMock(return_value=[])

            # Mock 设备创建
            from container import AndroidDeviceInfo, AndroidDeviceStatus
            mock_device = AndroidDeviceInfo(
                id="D00123456",
                name="Test Device",
                status=AndroidDeviceStatus.STOPPED,
                container_id="container-123",
                image="redroid/redroid:12.0.0_64only-latest",
                ports={},
                adb_serial="cloudphone-D00123456:5555",
                created_at=datetime.now(),
                config=MagicMock(internal_network=True),
            )
            mock_android.create_device = AsyncMock(return_value=mock_device)
            mock_getter.return_value = mock_android

            # Mock NATS 客户端
            with patch("core.device_manager.nats_client") as mock_nats:
                mock_nats.publish_jetstream = AsyncMock()
                mock_nats.request = AsyncMock(return_value={"success": True, "devices": []})

                # Mock 端口管理器
                with patch("container.port_manager.get_port_manager") as mock_port_getter:
                    mock_port = MagicMock()
                    mock_port.restore_from_containers = AsyncMock()
                    mock_port_getter.return_value = mock_port

                    # 初始化
                    await manager.initialize()

                    # 创建设备
                    data = {
                        "user_id": "user-001",
                        "name": "Integration Test Device",
                        "config": {
                            "cpu": 2,
                            "memory": 2048,
                            "android_image": "redroid/redroid:12.0.0_64only-latest",
                        },
                    }

                    with patch.object(manager, "_create_container", AsyncMock()):
                        device = await manager.create_device(data)

                    assert device.device_id is not None
                    assert device.user_id == "user-001"
                    assert device.name == "Integration Test Device"


class TestNatsIntegration:
    """NATS 集成测试"""

    @pytest.mark.asyncio
    async def test_nates_command_handling(self):
        """测试 NATS 命令处理"""
        from core.nats_client import NatsClient
        from core.device_manager import DeviceManager

        # 创建 mock NATS 消息
        mock_msg = MagicMock()
        mock_msg.subject = "command.agent-001.device.create"
        mock_msg.data = b'{"device_id": "D00123456", "user_id": "user-001", "name": "NATS Device", "config": {}}'
        mock_msg.ack = AsyncMock()

        nats_client = NatsClient()
        nats_client._nc = MagicMock()
        nats_client._nc.publish = AsyncMock()
        nats_client._js = MagicMock()
        nats_client._js.publish = AsyncMock()

        device_manager = DeviceManager()
        device_manager._initialized = True

        with patch.object(device_manager, "create_device", AsyncMock()) as mock_create:
            mock_create.return_value = MagicMock(device_id="D00123456")

            # 模拟命令处理
            data = {"device_id": "D00123456", "user_id": "user-001", "name": "NATS Device", "config": {}}
            await device_manager._handle_command(mock_msg)

            # 验证命令被处理
            mock_create.assert_called_once()


class TestStreamIntegration:
    """流集成测试"""

    @pytest.mark.asyncio
    async def test_stream_start_with_device_ready(self):
        """测试设备就绪后开始推流"""
        from core.device_manager import DeviceManager, DeviceStatus

        manager = DeviceManager()
        manager._initialized = True

        # 创建运行中的设备
        from core.device_manager import Device
        device = Device(
            device_id="D00123456",
            user_id="user-001",
            name="Stream Test Device",
            status=DeviceStatus.RUNNING,
        )
        manager._devices[device.device_id] = device

        # Mock stream client
        with patch("core.device_manager.stream_client") as mock_stream:
            mock_stream.connect = AsyncMock(return_value=True)

            # 开始推流
            await manager.start_stream(
                "D00123456",
                "ws://stream-server:8081/stream",
                "jwt-session-key-123",
                fps=30,
                bitrate=4000000,
            )

            # 验证
            assert "D00123456" in manager._streams
            mock_stream.connect.assert_called_once()


class TestBackupRestoreIntegration:
    """备份恢复集成测试"""

    @pytest.mark.asyncio
    async def test_backup_restore_cycle(self):
        """测试完整备份恢复流程"""
        from container import AndroidContainerManager, AndroidDeviceConfig, AndroidDeviceStatus, AndroidDeviceInfo
        from datetime import datetime

        # Mock ADB 客户端
        with patch(".container.adb_client.get_adb_client") as mock_adb_getter:
            mock_adb = MagicMock()
            mock_adb.is_available = AsyncMock(return_value=True)
            mock_adb.connect = AsyncMock(return_value=True)
            mock_adb.backup_data_partition = AsyncMock(return_value=b"backup-data-tar-gz")
            mock_adb.restore_data_partition = AsyncMock(return_value=True)
            mock_adb.reboot = AsyncMock(return_value=True)
            mock_adb_getter.return_value = mock_adb

            # Mock 容器运行时
            with patch("container.runtime.get_container_runtime") as mock_runtime_getter:
                mock_runtime = MagicMock()
                mock_runtime.is_available = AsyncMock(return_value=True)
                mock_runtime_getter.return_value = mock_runtime

                # Mock 端口管理器
                with patch("container.port_manager.get_port_manager") as mock_port_getter:
                    mock_port = MagicMock()
                    mock_port_getter.return_value = mock_port

                    manager = AndroidContainerManager()
                    await manager.initialize()

                    # 创建设备信息
                    config = MagicMock(internal_network=True)
                    device_info = AndroidDeviceInfo(
                        id="device-backup-001",
                        name="Backup Test Device",
                        status=AndroidDeviceStatus.RUNNING,
                        container_id="container-backup",
                        image="redroid/redroid:12.0.0_64only-latest",
                        ports={},
                        adb_serial="cloudphone-device-backup-001:5555",
                        created_at=datetime.now(),
                        config=config,
                    )
                    manager._devices["device-backup-001"] = device_info

                    # 创建备份
                    backup = await manager.create_backup("device-backup-001")
                    assert backup == b"backup-data-tar-gz"

                    # 恢复备份
                    success = await manager.restore_backup("device-backup-001", backup)
                    assert success is True


if __name__ == "__main__":
    pytest.main([__file__, "-v"])
