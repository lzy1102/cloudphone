"""
容器管理模块测试
"""
import pytest
import asyncio
from unittest.mock import AsyncMock, MagicMock, patch

from container import (
    PortManager,
    PortType,
    ADBClient,
    DeviceState,
    AndroidContainerManager,
    AndroidDeviceConfig,
    AndroidDeviceStatus,
)
from container.runtime import DockerRuntime, ContainerStatus, ContainerInfo


class TestPortManager:
    """端口管理器测试"""

    @pytest.fixture
    def port_manager(self):
        return PortManager()

    @pytest.mark.asyncio
    async def test_allocate_port(self, port_manager):
        """测试端口分配"""
        port = await port_manager.allocate("device-1", PortType.ADB)
        assert 5555 <= port <= 5999

    @pytest.mark.asyncio
    async def test_allocate_same_device_same_type(self, port_manager):
        """测试同一设备分配相同类型端口返回相同端口"""
        port1 = await port_manager.allocate("device-2", PortType.ADB)
        port2 = await port_manager.allocate("device-2", PortType.ADB)
        assert port1 == port2

    @pytest.mark.asyncio
    async def test_allocate_different_devices(self, port_manager):
        """测试不同设备分配不同端口"""
        port1 = await port_manager.allocate("device-3", PortType.ADB)
        port2 = await port_manager.allocate("device-4", PortType.ADB)
        assert port1 != port2

    @pytest.mark.asyncio
    async def test_release_port(self, port_manager):
        """测试端口释放"""
        port = await port_manager.allocate("device-5", PortType.ADB)
        await port_manager.release("device-5", PortType.ADB)

        # 再次分配应该可以分配到相同端口
        port2 = await port_manager.allocate("device-6", PortType.ADB, preferred_port=port)
        assert port2 == port

    @pytest.mark.asyncio
    async def test_allocate_batch(self, port_manager):
        """测试批量分配"""
        ports = await port_manager.allocate_batch(
            "device-7",
            [PortType.ADB, PortType.VNC, PortType.STREAM],
        )
        assert PortType.ADB in ports
        assert PortType.VNC in ports
        assert PortType.STREAM in ports

    @pytest.mark.asyncio
    async def test_get_stats(self, port_manager):
        """测试统计信息"""
        await port_manager.allocate("device-8", PortType.ADB)
        stats = await port_manager.get_stats()
        assert "adb" in stats
        assert stats["adb"]["used"] == 1


class TestADBClient:
    """ADB 客户端测试"""

    @pytest.fixture
    def adb_client(self):
        return ADBClient(adb_path="adb")

    @pytest.mark.asyncio
    async def test_is_available_with_mock(self, adb_client):
        """测试 ADB 可用性检查（模拟）"""
        # 由于没有真实 ADB，跳过实际测试
        # 这里只测试方法存在
        assert hasattr(adb_client, 'is_available')
        assert hasattr(adb_client, 'connect')
        assert hasattr(adb_client, 'tap')
        assert hasattr(adb_client, 'swipe')


class TestDockerRuntime:
    """Docker 运行时测试"""

    @pytest.fixture
    def docker_runtime(self):
        return DockerRuntime()

    @pytest.mark.asyncio
    async def test_is_available(self, docker_runtime):
        """测试 Docker 可用性"""
        # 重置状态
        docker_runtime._available = None
        # 测试方法存在
        assert hasattr(docker_runtime, 'is_available')
        assert hasattr(docker_runtime, 'create_container')
        assert hasattr(docker_runtime, 'start_container')
        assert hasattr(docker_runtime, 'stop_container')


class TestAndroidContainerManager:
    """Android 容器管理器测试"""

    @pytest.fixture
    def mock_runtime(self):
        """模拟容器运行时"""
        runtime = MagicMock(spec=DockerRuntime)
        runtime.is_available = AsyncMock(return_value=True)
        runtime.image_exists = AsyncMock(return_value=True)
        runtime.create_container = AsyncMock(return_value="container-123")
        runtime.start_container = AsyncMock(return_value=True)
        runtime.stop_container = AsyncMock(return_value=True)
        runtime.remove_container = AsyncMock(return_value=True)
        runtime.get_container_info = AsyncMock(return_value=None)
        return runtime

    @pytest.fixture
    def mock_port_manager(self):
        """模拟端口管理器"""
        pm = MagicMock(spec=PortManager)
        pm.allocate_batch = AsyncMock(return_value={
            PortType.ADB: 5555,
            PortType.VNC: 5900,
            PortType.STREAM: 9000,
        })
        pm.release = AsyncMock()
        pm.get_device_ports = AsyncMock(return_value={})
        return pm

    @pytest.fixture
    def mock_adb_client(self):
        """模拟 ADB 客户端"""
        adb = MagicMock(spec=ADBClient)
        adb.is_available = AsyncMock(return_value=True)
        adb.connect = AsyncMock(return_value=True)
        adb.disconnect = AsyncMock(return_value=True)
        adb.tap = AsyncMock(return_value=True)
        adb.swipe = AsyncMock(return_value=True)
        adb.input_text = AsyncMock(return_value=True)
        adb.key_event = AsyncMock(return_value=True)
        adb.screencap = AsyncMock(return_value=b"fake-image")
        return adb

    @pytest.fixture
    def manager(self, mock_runtime, mock_port_manager, mock_adb_client):
        """创建带模拟的管理器"""
        return AndroidContainerManager(
            runtime=mock_runtime,
            port_manager=mock_port_manager,
            adb_client=mock_adb_client,
        )

    @pytest.mark.asyncio
    async def test_create_device(self, manager):
        """测试创建设备"""
        config = AndroidDeviceConfig(
            name="test-device",
            cpu_cores=2,
            memory_mb=4096,
        )

        device = await manager.create_device("device-test-1", config)

        assert device.id == "device-test-1"
        assert device.name == "test-device"
        assert device.status == AndroidDeviceStatus.CREATING
        assert device.container_id == "container-123"

    @pytest.mark.asyncio
    async def test_start_device(self, manager):
        """测试启动设备"""
        # 先创建设备
        config = AndroidDeviceConfig(name="test-device")
        await manager.create_device("device-test-2", config)

        # 启动设备
        success = await manager.start_device("device-test-2")
        assert success is True

    @pytest.mark.asyncio
    async def test_stop_device(self, manager):
        """测试停止设备"""
        # 先创建并启动设备
        config = AndroidDeviceConfig(name="test-device")
        await manager.create_device("device-test-3", config)
        await manager.start_device("device-test-3")

        # 停止设备
        success = await manager.stop_device("device-test-3")
        assert success is True

    @pytest.mark.asyncio
    async def test_remove_device(self, manager):
        """测试删除设备"""
        # 先创建设备
        config = AndroidDeviceConfig(name="test-device")
        await manager.create_device("device-test-4", config)

        # 删除设备
        success = await manager.remove_device("device-test-4")
        assert success is True

    @pytest.mark.asyncio
    async def test_tap(self, manager):
        """测试点击"""
        # 先创建并启动设备
        config = AndroidDeviceConfig(name="test-device")
        await manager.create_device("device-test-5", config)
        await manager.start_device("device-test-5")

        # 测试点击
        success = await manager.tap("device-test-5", 100, 200)
        assert success is True

    @pytest.mark.asyncio
    async def test_swipe(self, manager):
        """测试滑动"""
        # 先创建并启动设备
        config = AndroidDeviceConfig(name="test-device")
        await manager.create_device("device-test-6", config)
        await manager.start_device("device-test-6")

        # 测试滑动
        success = await manager.swipe("device-test-6", 100, 200, 300, 400)
        assert success is True


if __name__ == "__main__":
    pytest.main([__file__, "-v"])
