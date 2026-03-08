"""
端口分配管理器
管理设备所需的各类端口分配
"""
import asyncio
from typing import Dict, Optional, Set
from dataclasses import dataclass
from enum import Enum

from loguru import logger


class PortType(str, Enum):
    """端口类型"""
    ADB = "adb"           # ADB 调试端口
    VNC = "vnc"           # VNC 远程桌面端口
    WEBRTC = "webrtc"     # WebRTC 信令端口
    API = "api"           # API 服务端口
    STREAM = "stream"     # 视频流端口


@dataclass
class PortAllocation:
    """端口分配信息"""
    device_id: str
    port_type: PortType
    port: int
    allocated_at: float


class PortManager:
    """端口分配管理器"""

    # 各类型端口的默认范围
    DEFAULT_RANGES = {
        PortType.ADB: (5555, 5999),      # ADB 端口
        PortType.VNC: (5900, 5999),      # VNC 端口
        PortType.WEBRTC: (10000, 10999), # WebRTC 端口
        PortType.API: (8000, 8999),      # API 端口
        PortType.STREAM: (9002, 9999),   # 流媒体端口 (避开 MinIO 9000-9001)
    }

    def __init__(
        self,
        port_ranges: Optional[Dict[PortType, tuple]] = None,
    ):
        """
        初始化端口管理器

        Args:
            port_ranges: 自定义端口范围，格式为 {PortType: (start, end)}
        """
        self.port_ranges = port_ranges or self.DEFAULT_RANGES

        # 已分配的端口 {port_type: {port: allocation}}
        self._allocated: Dict[PortType, Dict[int, PortAllocation]] = {
            pt: {} for pt in PortType
        }

        # 设备端口映射 {device_id: {port_type: port}}
        self._device_ports: Dict[str, Dict[PortType, int]] = {}

        # 锁
        self._lock = asyncio.Lock()

    async def allocate(
        self,
        device_id: str,
        port_type: PortType,
        preferred_port: Optional[int] = None,
    ) -> int:
        """
        为设备分配端口

        Args:
            device_id: 设备ID
            port_type: 端口类型
            preferred_port: 首选端口（可选）

        Returns:
            分配的端口号

        Raises:
            RuntimeError: 无可用端口
        """
        async with self._lock:
            # 检查设备是否已有该类型端口
            if device_id in self._device_ports:
                if port_type in self._device_ports[device_id]:
                    return self._device_ports[device_id][port_type]

            start, end = self.port_ranges.get(port_type, (10000, 19999))
            allocated = self._allocated[port_type]

            # 如果有首选端口且可用
            if preferred_port and start <= preferred_port <= end:
                if preferred_port not in allocated:
                    port = preferred_port
                else:
                    port = None
            else:
                port = None

            # 查找可用端口
            if port is None:
                for p in range(start, end + 1):
                    if p not in allocated:
                        port = p
                        break

            if port is None:
                raise RuntimeError(f"No available port for {port_type.value}")

            # 记录分配
            import time
            allocation = PortAllocation(
                device_id=device_id,
                port_type=port_type,
                port=port,
                allocated_at=time.time(),
            )
            allocated[port] = allocation

            if device_id not in self._device_ports:
                self._device_ports[device_id] = {}
            self._device_ports[device_id][port_type] = port

            logger.debug(f"Allocated port {port} ({port_type.value}) for device {device_id}")
            return port

    async def allocate_batch(
        self,
        device_id: str,
        port_types: list[PortType],
    ) -> Dict[PortType, int]:
        """
        批量分配多种类型的端口

        Args:
            device_id: 设备ID
            port_types: 端口类型列表

        Returns:
            {PortType: port} 映射
        """
        result = {}
        for port_type in port_types:
            result[port_type] = await self.allocate(device_id, port_type)
        return result

    async def release(self, device_id: str, port_type: Optional[PortType] = None):
        """
        释放设备的端口

        Args:
            device_id: 设备ID
            port_type: 端口类型，如果为None则释放所有端口
        """
        async with self._lock:
            if device_id not in self._device_ports:
                return

            if port_type:
                # 释放特定类型端口
                if port_type in self._device_ports[device_id]:
                    port = self._device_ports[device_id].pop(port_type)
                    if port in self._allocated[port_type]:
                        del self._allocated[port_type][port]
                    logger.debug(f"Released port {port} ({port_type.value}) for device {device_id}")
            else:
                # 释放所有端口
                for pt, port in self._device_ports[device_id].items():
                    if port in self._allocated[pt]:
                        del self._allocated[pt][port]
                    logger.debug(f"Released port {port} ({pt.value}) for device {device_id}")
                del self._device_ports[device_id]

    async def get_device_ports(self, device_id: str) -> Dict[PortType, int]:
        """
        获取设备的所有端口分配

        Args:
            device_id: 设备ID

        Returns:
            {PortType: port} 映射
        """
        return self._device_ports.get(device_id, {}).copy()

    async def get_port_allocation(self, port_type: PortType, port: int) -> Optional[PortAllocation]:
        """
        获取端口分配信息

        Args:
            port_type: 端口类型
            port: 端口号

        Returns:
            端口分配信息，如果未分配则返回None
        """
        return self._allocated[port_type].get(port)

    async def is_port_available(self, port_type: PortType, port: int) -> bool:
        """
        检查端口是否可用

        Args:
            port_type: 端口类型
            port: 端口号

        Returns:
            是否可用
        """
        start, end = self.port_ranges.get(port_type, (10000, 19999))
        if not (start <= port <= end):
            return False
        return port not in self._allocated[port_type]

    async def get_stats(self) -> Dict:
        """
        获取端口分配统计

        Returns:
            统计信息
        """
        stats = {}
        for port_type in PortType:
            start, end = self.port_ranges.get(port_type, (10000, 19999))
            total = end - start + 1
            used = len(self._allocated[port_type])
            stats[port_type.value] = {
                "range": f"{start}-{end}",
                "total": total,
                "used": used,
                "available": total - used,
            }
        return stats

    async def cleanup_stale(self, max_age_seconds: float = 3600):
        """
        清理长时间未使用的端口分配

        Args:
            max_age_seconds: 最大年龄（秒）
        """
        import time
        current_time = time.time()

        async with self._lock:
            stale_devices = []

            for device_id, ports in self._device_ports.items():
                # 检查该设备的端口分配时间
                for port_type, port in ports.items():
                    allocation = self._allocated[port_type].get(port)
                    if allocation:
                        age = current_time - allocation.allocated_at
                        if age > max_age_seconds:
                            stale_devices.append(device_id)
                            break

            for device_id in stale_devices:
                logger.warning(f"Cleaning up stale port allocation for device {device_id}")
                await self.release(device_id)

            return len(stale_devices)

    async def restore_from_containers(self, containers: Dict[str, Dict[str, int]]):
        """
        从现有容器恢复端口分配状态

        Args:
            containers: 容器端口映射 {device_id: {port_type_name: port}}
        """
        import time
        current_time = time.time()

        async with self._lock:
            for device_id, port_mapping in containers.items():
                for port_type_name, port in port_mapping.items():
                    try:
                        port_type = PortType(port_type_name)
                        if port_type in self._allocated and port not in self._allocated[port_type]:
                            # 恢复端口分配
                            allocation = PortAllocation(
                                device_id=device_id,
                                port_type=port_type,
                                port=port,
                                allocated_at=current_time,
                            )
                            self._allocated[port_type][port] = allocation

                            if device_id not in self._device_ports:
                                self._device_ports[device_id] = {}
                            self._device_ports[device_id][port_type] = port

                            logger.debug(f"Restored port allocation: {port} ({port_type_name}) for device {device_id}")
                    except ValueError:
                        logger.warning(f"Unknown port type: {port_type_name}")

            logger.info(f"Restored port allocations for {len(containers)} devices")


# 单例实例
_port_manager: Optional[PortManager] = None


def get_port_manager() -> PortManager:
    """获取端口管理器单例"""
    global _port_manager
    if _port_manager is None:
        _port_manager = PortManager()
    return _port_manager
