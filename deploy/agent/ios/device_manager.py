"""
iOS Device Manager

iOS 设备管理器，与 CloudPhone NATS 架构集成
"""

import asyncio
import logging
from dataclasses import dataclass, field
from datetime import datetime
from enum import Enum
from typing import Any, Optional

from .vm_client import iOSVMClient, VMInfo, VMStatus, Resolution

logger = logging.getLogger(__name__)


class DeviceStatus(str, Enum):
    """设备状态"""
    CREATING = "creating"
    RUNNING = "running"
    STOPPED = "stopped"
    ERROR = "error"
    STARTING = "starting"
    STOPPING = "stopping"


@dataclass
class iOSDevice:
    """iOS 设备信息"""
    device_id: str
    vm_id: str
    status: DeviceStatus
    resolution: Resolution
    created_at: datetime
    ipsw_path: Optional[str] = None
    name: Optional[str] = None
    android_version: str = "iOS"  # 兼容现有 API
    metadata: dict = field(default_factory=dict)

    @classmethod
    def from_vm_info(cls, vm_info: VMInfo, ipsw_path: Optional[str] = None) -> "iOSDevice":
        return cls(
            device_id=vm_info.id,
            vm_id=vm_info.id,
            status=DeviceStatus(vm_info.status.value),
            resolution=vm_info.resolution,
            created_at=datetime.fromisoformat(vm_info.created_at.replace("Z", "+00:00")),
            ipsw_path=ipsw_path,
        )


class iOSDeviceManager:
    """
    iOS 设备管理器

    管理 iOS 虚拟机的生命周期，与 CloudPhone NATS 架构集成

    用法:
        manager = iOSDeviceManager(
            vm_client_url="http://localhost:8090",
            default_ipsw="/path/to/iOS.ipsw"
        )

        # 创建设备
        device = await manager.create_device(
            device_id="ios-001",
            resolution=Resolution(1170, 2532)
        )

        # 获取设备
        device = await manager.get_device("ios-001")

        # 发送输入
        await manager.send_tap("ios-001", 100, 200)
    """

    def __init__(
        self,
        vm_client_url: str = "http://localhost:8090",
        default_ipsw: Optional[str] = None,
    ):
        self.vm_client = iOSVMClient(vm_client_url)
        self.default_ipsw = default_ipsw
        self._devices: dict[str, iOSDevice] = {}
        self._lock = asyncio.Lock()

    async def __aenter__(self) -> "iOSDeviceManager":
        await self.connect()
        return self

    async def __aexit__(self, exc_type, exc_val, exc_tb):
        await self.close()

    async def connect(self) -> None:
        """连接到 VM Manager"""
        await self.vm_client.connect()

        # 检查健康状态
        if not await self.vm_client.health_check():
            raise ConnectionError("Cannot connect to iOS VM Manager")

        logger.info("Connected to iOS VM Manager")

    async def close(self) -> None:
        """关闭连接"""
        await self.vm_client.close()
        logger.info("Disconnected from iOS VM Manager")

    # ==================== 设备生命周期 ====================

    async def create_device(
        self,
        device_id: str,
        resolution: Optional[Resolution] = None,
        ipsw_path: Optional[str] = None,
        cpu_count: Optional[int] = None,
        memory_mb: Optional[int] = None,
        name: Optional[str] = None,
    ) -> iOSDevice:
        """
        创建 iOS 设备

        Args:
            device_id: 设备 ID
            resolution: 分辨率 (默认 1170x2532 iPhone 12)
            ipsw_path: iOS IPSW 文件路径
            cpu_count: CPU 核心数
            memory_mb: 内存大小 (MB)
            name: 设备名称

        Returns:
            iOSDevice: 设备信息
        """
        async with self._lock:
            if device_id in self._devices:
                raise ValueError(f"Device already exists: {device_id}")

            resolution = resolution or Resolution(1170, 2532)
            ipsw_path = ipsw_path or self.default_ipsw

            logger.info(f"Creating iOS device: {device_id}")

            # 创建虚拟机
            vm_info = await self.vm_client.create_vm(
                vm_id=device_id,
                ipsw_path=ipsw_path,
                resolution=resolution,
                cpu_count=cpu_count,
                memory_mb=memory_mb,
            )

            device = iOSDevice.from_vm_info(vm_info, ipsw_path)
            device.name = name or f"iPhone {device_id}"

            self._devices[device_id] = device

            logger.info(f"iOS device created: {device_id}")
            return device

    async def get_device(self, device_id: str) -> Optional[iOSDevice]:
        """获取设备信息"""
        # 先检查本地缓存
        if device_id in self._devices:
            return self._devices[device_id]

        # 从 VM Manager 获取
        try:
            vm_info = await self.vm_client.get_vm(device_id)
            device = iOSDevice.from_vm_info(vm_info)
            self._devices[device_id] = device
            return device
        except Exception:
            return None

    async def list_devices(self) -> list[iOSDevice]:
        """列出所有设备"""
        vm_infos = await self.vm_client.list_vms()

        devices = []
        for vm_info in vm_infos:
            if vm_info.id in self._devices:
                devices.append(self._devices[vm_info.id])
            else:
                device = iOSDevice.from_vm_info(vm_info)
                self._devices[vm_info.id] = device
                devices.append(device)

        return devices

    async def start_device(self, device_id: str) -> iOSDevice:
        """启动设备 (如果已停止)"""
        device = await self.get_device(device_id)
        if not device:
            raise ValueError(f"Device not found: {device_id}")

        if device.status == DeviceStatus.RUNNING:
            return device

        logger.info(f"Starting iOS device: {device_id}")

        # 重启虚拟机
        vm_info = await self.vm_client.restart_vm(device_id)
        device = iOSDevice.from_vm_info(vm_info, device.ipsw_path)
        device.name = self._devices[device_id].name
        self._devices[device_id] = device

        logger.info(f"iOS device started: {device_id}")
        return device

    async def stop_device(self, device_id: str) -> None:
        """停止设备"""
        device = await self.get_device(device_id)
        if not device:
            raise ValueError(f"Device not found: {device_id}")

        logger.info(f"Stopping iOS device: {device_id}")

        # 删除虚拟机 (iOS VM Manager 目前没有单独的 stop)
        await self.vm_client.delete_vm(device_id)

        if device_id in self._devices:
            self._devices[device_id].status = DeviceStatus.STOPPED

        logger.info(f"iOS device stopped: {device_id}")

    async def delete_device(self, device_id: str) -> None:
        """删除设备"""
        logger.info(f"Deleting iOS device: {device_id}")

        try:
            await self.vm_client.delete_vm(device_id)
        except Exception as e:
            logger.warning(f"Failed to delete VM: {e}")

        self._devices.pop(device_id, None)

        logger.info(f"iOS device deleted: {device_id}")

    async def restart_device(self, device_id: str) -> iOSDevice:
        """重启设备"""
        logger.info(f"Restarting iOS device: {device_id}")

        vm_info = await self.vm_client.restart_vm(device_id)

        if device_id in self._devices:
            device = iOSDevice.from_vm_info(vm_info, self._devices[device_id].ipsw_path)
            device.name = self._devices[device_id].name
            self._devices[device_id] = device
            return device

        return iOSDevice.from_vm_info(vm_info)

    # ==================== 输入控制 ====================

    async def send_tap(self, device_id: str, x: float, y: float) -> None:
        """发送点击事件"""
        await self.vm_client.send_tap(device_id, x, y)

    async def send_swipe(
        self,
        device_id: str,
        start_x: float,
        start_y: float,
        end_x: float,
        end_y: float,
        duration_ms: int = 300,
    ) -> None:
        """发送滑动事件"""
        await self.vm_client.send_swipe(
            device_id, start_x, start_y, end_x, end_y, duration_ms
        )

    async def send_key(self, device_id: str, key_code: int, is_down: bool = True) -> None:
        """发送键盘事件"""
        await self.vm_client.send_key(device_id, key_code, is_down)

    async def send_text(self, device_id: str, text: str) -> None:
        """发送文本输入"""
        await self.vm_client.send_text(device_id, text)

    async def press_home(self, device_id: str) -> None:
        """按 Home 键"""
        # iOS Home 键通常通过特定手势或命令实现
        # 这里使用底部向上滑动模拟
        device = await self.get_device(device_id)
        if device:
            height = device.resolution.height
            width = device.resolution.width
            await self.send_swipe(
                device_id,
                width / 2, height - 10,
                width / 2, height - 100,
                duration_ms=200
            )

    # ==================== 屏幕采集 ====================

    async def capture_screen(self, device_id: str) -> bytes:
        """
        获取屏幕截图

        Returns:
            bytes: JPEG 图像数据
        """
        return await self.vm_client.capture_screen(device_id)

    # ==================== 设备信息 ====================

    async def get_device_info(self, device_id: str) -> dict[str, Any]:
        """获取设备详细信息"""
        device = await self.get_device(device_id)
        if not device:
            return {}

        return {
            "device_id": device.device_id,
            "vm_id": device.vm_id,
            "status": device.status.value,
            "resolution": {
                "width": device.resolution.width,
                "height": device.resolution.height,
            },
            "created_at": device.created_at.isoformat(),
            "name": device.name,
            "android_version": device.android_version,  # 兼容字段
            "metadata": device.metadata,
        }
