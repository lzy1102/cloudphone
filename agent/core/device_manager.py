"""
设备管理器
集成 Android 容器管理
注意: Agent 不直接连接数据库，通过 NATS 与 API Gateway 通信
"""
import asyncio
import json
import uuid
from datetime import datetime
from enum import Enum
from typing import Any, Dict, List, Optional

from pydantic import BaseModel, Field
from loguru import logger

from core.config import get_settings
from container import (
    AndroidContainerManager,
    AndroidDeviceConfig,
    AndroidDeviceStatus,
    get_android_manager,
    PortType,
)


class DeviceStatus(str, Enum):
    CREATING = "creating"
    PENDING = "pending"
    STARTING = "starting"
    RUNNING = "running"
    STOPPING = "stopping"
    STOPPED = "stopped"
    ERROR = "error"
    DELETED = "deleted"


_ANDROID_TO_DEVICE_STATUS = {
    AndroidDeviceStatus.RUNNING: DeviceStatus.RUNNING,
    AndroidDeviceStatus.STOPPED: DeviceStatus.STOPPED,
    AndroidDeviceStatus.STARTING: DeviceStatus.STARTING,
    AndroidDeviceStatus.STOPPING: DeviceStatus.STOPPING,
    AndroidDeviceStatus.ERROR: DeviceStatus.ERROR,
}


def _map_android_status(status: AndroidDeviceStatus) -> DeviceStatus:
    return _ANDROID_TO_DEVICE_STATUS.get(status, DeviceStatus.STOPPED)


class DeviceConfig(BaseModel):
    cpu: int = Field(default=2, description="CPU 核心数")
    memory: int = Field(default=2048, description="内存 MB")
    storage: int = Field(default=8192, description="存储 MB")
    width: int = Field(default=1080, description="屏幕宽度")
    height: int = Field(default=2340, description="屏幕高度")
    dpi: int = Field(default=443, description="屏幕 DPI")
    fps: int = Field(default=30, description="帧率")
    android_version: str = Field(default="13", description="Android 版本")
    android_image: str = Field(default="", description="Android 镜像")
    locale: str = Field(default="zh_CN", description="语言区域")
    timezone: str = Field(default="Asia/Shanghai", description="时区")
    proxy_enabled: bool = Field(default=False, description="是否启用代理")
    proxy_url: Optional[str] = Field(default=None, description="代理地址")
    proxy_dns: str = Field(default="8.8.8.8", description="代理 DNS 服务器")


class Device(BaseModel):
    id: str = Field(default_factory=lambda: str(uuid.uuid4()))
    device_id: str = Field(default_factory=lambda: f"D{uuid.uuid4().hex[:8].upper()}")
    user_id: str
    name: str
    config: DeviceConfig = Field(default_factory=DeviceConfig)
    status: DeviceStatus = Field(default=DeviceStatus.PENDING)
    container_id: Optional[str] = None
    proxy_container_id: Optional[str] = None
    adb_port: Optional[int] = None
    stream_port: Optional[int] = None
    agent_id: str = Field(default_factory=lambda: get_settings().agent_id)
    created_at: datetime = Field(default_factory=datetime.utcnow)
    updated_at: datetime = Field(default_factory=datetime.utcnow)
    last_active_at: Optional[datetime] = None
    error_message: Optional[str] = None
    tags: List[str] = Field(default_factory=list)
    metadata: Dict[str, Any] = Field(default_factory=dict)


class StatusReporter:
    """设备状态上报器 - 通过 NATS 上报设备状态到 API Gateway"""

    def __init__(self, message_bus):
        self._bus = message_bus

    async def report_status(
        self,
        device_id: str,
        status: str,
        container_id: Optional[str] = None,
        adb_port: Optional[int] = None,
        stream_port: Optional[int] = None,
        error: Optional[str] = None,
    ) -> None:
        settings = get_settings()
        await self._bus.publish_jetstream(
            f"device.{device_id}.status",
            {
                "device_id": device_id,
                "agent_id": settings.agent_id,
                "status": status,
                "container_id": container_id,
                "adb_port": adb_port,
                "stream_port": stream_port,
                "error": error,
                "timestamp": datetime.utcnow().isoformat(),
            },
        )

    async def publish_device_event(self, event_type: str, device_id: str, data: Optional[Dict] = None) -> None:
        settings = get_settings()
        payload = {
            "device_id": device_id,
            "agent_id": settings.agent_id,
        }
        if data:
            payload.update(data)
        await self._bus.publish_event(event_type, payload)


def _extract_ports(raw_ports) -> tuple[Optional[int], Optional[int]]:
    """从容器端口映射中提取 ADB 和 Stream 端口"""
    if not isinstance(raw_ports, dict):
        return None, None

    adb_port = raw_ports.get(PortType.ADB) or raw_ports.get(PortType.ADB.value) or raw_ports.get("adb")
    stream_port = raw_ports.get(PortType.STREAM) or raw_ports.get(PortType.STREAM.value) or raw_ports.get("stream")
    return adb_port, stream_port


class DeviceManager:
    """设备管理器 - 通过 NATS 与外部通信"""

    def __init__(self, message_bus=None):
        self._devices: Dict[str, Device] = {}
        self._lock = asyncio.Lock()
        self._android_manager: Optional[AndroidContainerManager] = None
        self._streams: Dict[str, dict] = {}
        self._status_reporter: Optional[StatusReporter] = None
        self._bus = message_bus
        self._initialized = False

    async def initialize(self) -> None:
        if self._initialized:
            return
        self._android_manager = get_android_manager()
        await self._android_manager.initialize()

        if self._bus is None:
            from core.nats_client import nats_client
            self._bus = nats_client

        self._status_reporter = StatusReporter(self._bus)

        await self._restore_port_allocations()
        await self._load_devices()
        self._initialized = True
        logger.info("Device manager initialized")

    async def _restore_port_allocations(self) -> None:
        try:
            containers = await self._android_manager.runtime.list_containers()
            port_mapping = {}

            for container in containers:
                name = container.name
                if name.startswith("cloudphone-D"):
                    device_id = name.replace("cloudphone-", "")
                    ports = container.ports
                    device_ports = {}

                    for container_port, host_port in ports.items():
                        if "5555/tcp" in container_port:
                            device_ports["adb"] = host_port
                        elif "6080/tcp" in container_port:
                            device_ports["vnc"] = host_port
                        elif "5900/tcp" in container_port:
                            device_ports["stream"] = host_port

                    if device_ports:
                        port_mapping[device_id] = device_ports

            if port_mapping:
                from container.port_manager import get_port_manager
                port_manager = get_port_manager()
                await port_manager.restore_from_containers(port_mapping)
                logger.info(f"Restored port allocations for {len(port_mapping)} existing containers")

        except Exception as e:
            logger.error(f"Failed to restore port allocations: {e}")

    async def _load_devices(self) -> None:
        settings = get_settings()
        await self._restore_devices_from_containers()

        response = await self._bus.request(
            f"device.list.{settings.agent_id}",
            {"agent_id": settings.agent_id},
            timeout=5.0,
        )

        if response and response.get("success"):
            devices_data = response.get("devices", [])
            loaded_count = 0
            for doc in devices_data:
                device_id = doc.get("device_id")
                if device_id and device_id not in self._devices:
                    device = Device(**doc)
                    self._devices[device.device_id] = device
                    loaded_count += 1
            logger.info(f"Loaded {loaded_count} additional devices from API Gateway")
            await self._sync_android_manager_devices()
        else:
            logger.warning("Failed to load devices from API Gateway, using container-based devices only")

        logger.info(f"Total devices in memory: {len(self._devices)}")

    async def _restore_devices_from_containers(self) -> None:
        try:
            logger.info("[RESTORE] Calling android_manager.list_devices()...")
            android_devices = await self._android_manager.list_devices()
            logger.info(f"[RESTORE] Found {len(android_devices)} containers")

            for android_device in android_devices:
                device_id = android_device.id
                adb_port, stream_port = _extract_ports(android_device.ports)
                logger.debug(f"[RESTORE] Device {device_id}: adb_port={adb_port}, stream_port={stream_port}")

                mapped_status = _map_android_status(android_device.status)

                if device_id in self._devices:
                    device = self._devices[device_id]
                    device.container_id = android_device.container_id
                    device.adb_port = adb_port
                    device.stream_port = stream_port
                    device.status = mapped_status
                    logger.info(f"Restored device {device_id} from container, status={device.status}")
                else:
                    device = Device(
                        device_id=device_id,
                        user_id="restored",
                        name=android_device.name,
                        container_id=android_device.container_id,
                        adb_port=adb_port,
                        stream_port=stream_port,
                        config=DeviceConfig(android_image=android_device.image),
                        status=mapped_status,
                    )
                    self._devices[device_id] = device
                    logger.info(f"Created device {device_id} from container, status={device.status}")

            logger.info(f"Restored {len(self._devices)} devices from containers")

        except Exception as e:
            import traceback
            import sys
            logger.error(f"Failed to restore devices from containers: {e}")
            logger.error(f"Traceback:\n{traceback.format_exc()}")
            print(f"[ERROR] Failed to restore devices: {e}", file=sys.stderr)
            traceback.print_exc()

    async def _sync_android_manager_devices(self) -> None:
        await self._android_manager.list_devices()
        logger.info(f"Synced devices to android_manager, cache size: {len(self._android_manager._devices)}")

    async def _try_restore_device_from_container(self, device_id: str) -> bool:
        try:
            android_devices = await self._android_manager.list_devices()

            for android_device in android_devices:
                if android_device.id == device_id:
                    adb_port, stream_port = _extract_ports(android_device.ports)
                    mapped_status = _map_android_status(android_device.status)

                    device = Device(
                        device_id=device_id,
                        user_id="restored",
                        name=android_device.name,
                        container_id=android_device.container_id,
                        adb_port=adb_port,
                        stream_port=stream_port,
                        config=DeviceConfig(android_image=android_device.image),
                        status=mapped_status,
                    )

                    self._devices[device_id] = device
                    logger.info(f"[RESTORE] Restored device {device_id} from container, status={device.status}")
                    return True

            logger.warning(f"[RESTORE] Device {device_id} not found in containers")
            return False

        except Exception as e:
            logger.error(f"[RESTORE] Failed to restore device {device_id} from container: {e}")
            return False

    async def create_device(self, data: Dict[str, Any]) -> Device:
        await self.initialize()
        async with self._lock:
            device_id = data.get("device_id")
            if not device_id:
                device_id = f"D{uuid.uuid4().hex[:8].upper()}"

            device = Device(
                device_id=device_id,
                user_id=data["user_id"],
                name=data["name"],
                config=DeviceConfig(**data.get("config", {})),
                status=DeviceStatus.CREATING,
                tags=data.get("tags", []),
                metadata=data.get("metadata", {}),
            )

            self._devices[device.device_id] = device

            await self._status_reporter.report_status(
                device.device_id,
                DeviceStatus.CREATING.value,
            )

            asyncio.create_task(self._create_container(device))

            logger.info(f"Device creating: {device.device_id}")
            return device

    async def _create_container(self, device: Device) -> None:
        try:
            settings = get_settings()

            proxy_enabled = device.config.proxy_enabled or settings.proxy.enabled
            proxy_url = device.config.proxy_url or settings.proxy.url
            proxy_dns = device.config.proxy_dns or settings.proxy.dns

            image = device.config.android_image or AndroidContainerManager.DEFAULT_IMAGE

            memory_mb = device.config.memory
            if memory_mb > 0 and memory_mb < 100:
                memory_mb = memory_mb * 1024
                logger.info(f"Converting memory from GB to MB: {device.config.memory}GB -> {memory_mb}MB")

            android_config = AndroidDeviceConfig(
                name=device.name,
                image=image,
                cpu_cores=device.config.cpu,
                memory_mb=memory_mb,
                storage_gb=device.config.storage // 1024,
                resolution=f"{device.config.width}x{device.config.height}",
                dpi=device.config.dpi,
                network=settings.android.network,
                internal_network=settings.android.internal_network,
                proxy_enabled=proxy_enabled,
                proxy_url=proxy_url,
                proxy_dns=proxy_dns,
                proxy_image=settings.proxy.image,
            )

            android_device = await self._android_manager.create_device(
                device.device_id,
                android_config,
            )

            device.container_id = android_device.container_id
            device.proxy_container_id = android_device.proxy_container_id
            device.adb_port = android_device.ports.get(PortType.ADB)
            device.stream_port = android_device.ports.get(PortType.STREAM)
            device.status = DeviceStatus.STOPPED
            device.updated_at = datetime.utcnow()

            await self._status_reporter.report_status(
                device.device_id,
                DeviceStatus.STOPPED.value,
                container_id=device.container_id,
                adb_port=device.adb_port,
                stream_port=device.stream_port,
            )

            logger.info(f"Container created for device: {device.device_id}")

        except Exception as e:
            device.status = DeviceStatus.ERROR
            device.error_message = str(e)
            device.updated_at = datetime.utcnow()

            await self._status_reporter.report_status(
                device.device_id,
                DeviceStatus.ERROR.value,
                error=str(e),
            )
            logger.error(f"Failed to create container: {e}")

    async def start_device(self, device_id: str) -> Device:
        logger.info(f"[START_DEVICE] ====== 开始启动设备 ======")
        logger.info(f"[START_DEVICE] device_id: {device_id}")
        logger.info(f"[START_DEVICE] 当前内存中的设备: {list(self._devices.keys())}")

        max_wait = 60
        for i in range(max_wait):
            device = self._devices.get(device_id)
            if device is None:
                logger.info(f"[START_DEVICE] 设备不在内存中，尝试从容器恢复... ({i+1}s)")
                restored = await self._try_restore_device_from_container(device_id)
                if restored:
                    device = self._devices.get(device_id)
                    logger.info(f"[START_DEVICE] ✓ 从容器恢复设备成功")
                    break
                await asyncio.sleep(1)
                continue

            if device.status == DeviceStatus.STOPPED:
                break
            elif device.status == DeviceStatus.RUNNING:
                return device
            elif device.status == DeviceStatus.ERROR:
                raise ValueError(f"Device creation failed: {device.error_message}")
            elif device.status == DeviceStatus.CREATING:
                logger.info(f"Device {device_id} is still creating, waiting... ({i+1}s)")
                await asyncio.sleep(1)
            else:
                await asyncio.sleep(1)
        else:
            raise ValueError(f"Device {device_id} not ready after {max_wait} seconds")

        async with self._lock:
            device = self._devices.get(device_id)
            if device is None:
                raise ValueError(f"Device not found: {device_id}")

            if device.status == DeviceStatus.RUNNING:
                return device

            device.status = DeviceStatus.STARTING
            device.updated_at = datetime.utcnow()

            await self._status_reporter.report_status(
                device.device_id,
                DeviceStatus.STARTING.value,
            )

        await self._start_container(device)

        if device.status == DeviceStatus.RUNNING:
            logger.info(f"Device started successfully: {device_id}")
        else:
            logger.warning(f"Device start completed with status: {device.status}")

        return device

    async def _start_container(self, device: Device) -> None:
        try:
            success = await self._android_manager.start_device(device.device_id)

            if success:
                device.status = DeviceStatus.RUNNING
                device.last_active_at = datetime.utcnow()
            else:
                device.status = DeviceStatus.ERROR
                device.error_message = "Failed to start container"

            device.updated_at = datetime.utcnow()

            await self._status_reporter.report_status(
                device.device_id,
                device.status.value,
            )

            await self._status_reporter.publish_device_event(
                "device.started", device.device_id,
                {"status": device.status.value},
            )

            logger.info(f"Container started: {device.device_id}")

        except Exception as e:
            device.status = DeviceStatus.ERROR
            device.error_message = str(e)
            device.updated_at = datetime.utcnow()

            await self._status_reporter.report_status(
                device.device_id,
                DeviceStatus.ERROR.value,
                error=str(e),
            )
            logger.error(f"Failed to start container: {e}")

    async def stop_device(self, device_id: str) -> Device:
        async with self._lock:
            device = self._devices.get(device_id)
            if device is None:
                raise ValueError(f"Device not found: {device_id}")

            if device.status != DeviceStatus.RUNNING:
                return device

            device.status = DeviceStatus.STOPPING
            device.updated_at = datetime.utcnow()

            await self._status_reporter.report_status(
                device.device_id,
                DeviceStatus.STOPPING.value,
            )

            asyncio.create_task(self._stop_container(device))

            logger.info(f"Device stopping: {device_id}")
            return device

    async def _stop_container(self, device: Device) -> None:
        try:
            success = await self._android_manager.stop_device(device.device_id)

            if success:
                device.status = DeviceStatus.STOPPED
            else:
                device.status = DeviceStatus.ERROR
                device.error_message = "Failed to stop container"

            device.updated_at = datetime.utcnow()

            await self._status_reporter.report_status(
                device.device_id,
                device.status.value,
            )

            await self._status_reporter.publish_device_event(
                "device.stopped", device.device_id,
                {"status": device.status.value},
            )

            logger.info(f"Container stopped: {device.device_id}")

        except Exception as e:
            device.status = DeviceStatus.ERROR
            device.error_message = str(e)
            device.updated_at = datetime.utcnow()

            await self._status_reporter.report_status(
                device.device_id,
                DeviceStatus.ERROR.value,
                error=str(e),
            )
            logger.error(f"Failed to stop container: {e}")

    async def delete_device(self, device_id: str) -> None:
        async with self._lock:
            device = self._devices.get(device_id)
            if device is None:
                return

            if device.status == DeviceStatus.RUNNING:
                await self.stop_device(device_id)
                for _ in range(30):
                    if device.status == DeviceStatus.STOPPED:
                        break
                    await asyncio.sleep(1)

            try:
                await self._android_manager.remove_device(device_id, force=True)
            except Exception as e:
                logger.warning(f"Failed to remove container: {e}")

            del self._devices[device_id]

            await self._status_reporter.report_status(
                device_id,
                DeviceStatus.DELETED.value,
            )

            logger.info(f"Device deleted: {device_id}")

    async def restart_device(self, device_id: str) -> Device:
        await self.stop_device(device_id)

        device = self._devices.get(device_id)
        for _ in range(30):
            if device and device.status == DeviceStatus.STOPPED:
                break
            await asyncio.sleep(1)

        return await self.start_device(device_id)

    async def get_device(self, device_id: str) -> Optional[Device]:
        return self._devices.get(device_id)

    async def list_devices(self, user_id: Optional[str] = None) -> List[Device]:
        devices = list(self._devices.values())
        if user_id:
            devices = [d for d in devices if d.user_id == user_id]
        return devices

    async def get_running_count(self) -> int:
        return sum(1 for d in self._devices.values() if d.status == DeviceStatus.RUNNING)

    # ========== 输入控制 (通过 scrcpy 控制通道) ==========

    def _normalize_coords(self, device_id: str, x: int, y: int) -> tuple[int, int]:
        from stream.scrcpy import get_scrcpy_manager
        scrcpy_manager = get_scrcpy_manager()
        client = scrcpy_manager.get_client(device_id)

        if client:
            vw, vh = client.screen_size
            if 0 <= x <= 10000 and 0 <= y <= 10000 and vw > 0 and vh > 0:
                px = int(x * vw / 10000)
                py = int(y * vh / 10000)
                logger.debug(f"[COORDS] 归一化坐标转换: ({x},{y}) -> ({px},{py}) (屏幕: {vw}x{vh})")
                return px, py

        return x, y

    async def tap(self, device_id: str, x: int, y: int) -> bool:
        from stream.scrcpy import get_scrcpy_manager
        scrcpy_manager = get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        px, py = self._normalize_coords(device_id, x, y)
        return await scrcpy_manager.send_tap(device_id, px, py)

    async def swipe(
        self,
        device_id: str,
        x1: int,
        y1: int,
        x2: int,
        y2: int,
        duration_ms: int = 300,
    ) -> bool:
        from stream.scrcpy import get_scrcpy_manager
        scrcpy_manager = get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        px1, py1 = self._normalize_coords(device_id, x1, y1)
        px2, py2 = self._normalize_coords(device_id, x2, y2)
        return await scrcpy_manager.send_swipe(device_id, px1, py1, px2, py2, duration_ms)

    async def input_text(self, device_id: str, text: str) -> bool:
        from stream.scrcpy import get_scrcpy_manager
        scrcpy_manager = get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        return await scrcpy_manager.send_text(device_id, text)

    async def key_event(self, device_id: str, keycode: int) -> bool:
        from stream.scrcpy import get_scrcpy_manager
        scrcpy_manager = get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        return await scrcpy_manager.send_key_press(device_id, keycode)

    async def long_press(self, device_id: str, x: int, y: int, duration_ms: int = 500) -> bool:
        from stream.scrcpy import get_scrcpy_manager
        scrcpy_manager = get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        px, py = self._normalize_coords(device_id, x, y)
        return await scrcpy_manager.send_long_press(device_id, px, py, duration_ms)

    async def scroll(self, device_id: str, x: int, y: int, dx: float, dy: float) -> bool:
        from stream.scrcpy import get_scrcpy_manager
        scrcpy_manager = get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        px, py = self._normalize_coords(device_id, x, y)
        return await scrcpy_manager.send_scroll(device_id, px, py, dx, dy)

    async def set_clipboard(self, device_id: str, text: str, paste: bool = False) -> bool:
        from stream.scrcpy import get_scrcpy_manager
        scrcpy_manager = get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        return await scrcpy_manager.send_set_clipboard(device_id, text, paste)

    async def get_clipboard(self, device_id: str) -> bool:
        from stream.scrcpy import get_scrcpy_manager
        scrcpy_manager = get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        return await scrcpy_manager.send_get_clipboard(device_id)

    async def rotate_device(self, device_id: str) -> bool:
        from stream.scrcpy import get_scrcpy_manager
        scrcpy_manager = get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        return await scrcpy_manager.send_rotate(device_id)

    async def pinch(
        self,
        device_id: str,
        center_x: int,
        center_y: int,
        start_distance: float,
        end_distance: float,
        duration_ms: int = 300,
    ) -> bool:
        from stream.scrcpy import get_scrcpy_manager
        scrcpy_manager = get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        return await scrcpy_manager.send_pinch(
            device_id, center_x, center_y, start_distance, end_distance, duration_ms
        )

    async def screencap(self, device_id: str) -> Optional[bytes]:
        return await self._android_manager.screencap(device_id)

    async def shell(self, device_id: str, command: str, timeout: int = 30) -> tuple:
        return await self._android_manager.shell(device_id, command, timeout)

    # ========== 流管理 ==========

    async def start_stream(
        self,
        device_id: str,
        stream_url: str,
        session_key: str,
        fps: int = 30,
        bitrate: int = 4000000,
    ) -> None:
        from stream.stream_client import stream_client

        logger.info(f"[START_STREAM] ====== 开始推流流程 ======")
        logger.info(f"[START_STREAM] device_id: {device_id}")
        logger.info(f"[START_STREAM] stream_url: {stream_url}")
        logger.info(f"[START_STREAM] session_key (前50字符): {session_key[:50] if session_key else 'None'}...")
        logger.info(f"[START_STREAM] fps: {fps}, bitrate: {bitrate}")

        max_wait = 30
        logger.info(f"[START_STREAM] 等待设备就绪 (最多 {max_wait} 秒)...")
        for i in range(max_wait):
            device = self._devices.get(device_id)
            if device is None:
                logger.info(f"[START_STREAM] 设备 {device_id} 未找到，尝试从容器恢复... ({i+1}s)")
                restored = await self._try_restore_device_from_container(device_id)
                if restored:
                    device = self._devices.get(device_id)
                    logger.info(f"[START_STREAM] ✓ 从容器恢复设备成功")
                else:
                    await asyncio.sleep(1)
                continue

            logger.info(f"[START_STREAM] 设备状态: {device.status}")
            if device.status == DeviceStatus.RUNNING:
                logger.info(f"[START_STREAM] ✓ 设备已就绪，状态: RUNNING")
                break
            elif device.status in [DeviceStatus.ERROR, DeviceStatus.DELETED]:
                logger.error(f"[START_STREAM] ✗ 设备处于错误状态: {device.status}")
                raise ValueError(f"Device {device_id} is in error state: {device.status}")
            else:
                logger.info(f"[START_STREAM] 设备未就绪，当前状态: {device.status} ({i+1}s)")
                await asyncio.sleep(1)
        else:
            logger.error(f"[START_STREAM] ✗ 设备 {max_wait} 秒后仍未就绪")
            raise ValueError(f"Device {device_id} not ready after {max_wait} seconds")

        logger.info(f"[START_STREAM] 开始连接 Stream Server...")
        success = await stream_client.connect(
            device_id=device_id,
            stream_url=stream_url,
            session_key=session_key,
            fps=fps,
            bitrate=bitrate,
        )

        if not success:
            logger.error(f"[START_STREAM] ✗ 连接 Stream Server 失败")
            raise RuntimeError(f"Failed to connect to Stream Server for device {device_id}")

        self._streams[device_id] = {
            "stream_url": stream_url,
            "session_key": session_key,
            "fps": fps,
            "bitrate": bitrate,
        }

        logger.info(f"[START_STREAM] ✓ 推流启动成功，device_id: {device_id}")
        logger.info(f"[START_STREAM] ====== 推流流程完成 ======")

    async def stop_stream(self, device_id: str) -> None:
        from stream.stream_client import stream_client
        await stream_client.disconnect(device_id)

        if device_id in self._streams:
            del self._streams[device_id]

        logger.info(f"Stopped stream for device {device_id}")

    # ========== 文件推送 ==========

    async def push_file(self, device_id: str, local_path: str, remote_path: str) -> bool:
        device = self._devices.get(device_id)
        if not device:
            logger.error(f"Device {device_id} not found")
            return False

        from container.adb_client import get_adb_client
        adb_client = get_adb_client()

        try:
            host = "host.docker.internal"
            port = device.adb_port
            if not port:
                logger.error(f"Device {device_id} has no ADB port")
                return False
            connected = await adb_client.connect(host, port)
            if not connected:
                host = "localhost"
                connected = await adb_client.connect(host, port)
                if not connected:
                    logger.error(f"Cannot connect to ADB for device {device_id}")
                    return False
            serial = f"{host}:{port}"

            result = await adb_client.push(serial, local_path, remote_path)
            if result:
                logger.info(f"Pushed {local_path} -> {remote_path} on device {device_id}")
            else:
                logger.error(f"Push failed for device {device_id}")
            return result
        except Exception as e:
            logger.error(f"push_file error: {e}", exc_info=True)
            return False

    async def scan_media(self, device_id: str, file_path: str) -> bool:
        from container.adb_client import get_adb_client
        adb_client = get_adb_client()

        device = self._devices.get(device_id)
        if not device:
            return False

        host = "host.docker.internal"
        port = device.adb_port
        if not port:
            return False
        serial = f"{host}:{port}"

        try:
            connected = await adb_client.connect(host, port)
            if not connected:
                host = "localhost"
                connected = await adb_client.connect(host, port)
                if not connected:
                    return False
            serial = f"{host}:{port}"

            exit_code, _ = await adb_client.shell(
                serial,
                f"am broadcast -a android.intent.action.MEDIA_SCANNER_SCAN_FILE -d file://{file_path}",
            )
            if exit_code != 0:
                exit_code, _ = await adb_client.shell(
                    serial,
                    f"content call --uri content://media --method scan_volume --arg external",
                )
            return exit_code == 0
        except Exception as e:
            logger.warning(f"scan_media error (non-fatal): {e}")
            return False

    async def mock_location(self, device_id: str, latitude: float, longitude: float) -> bool:
        from container.adb_client import get_adb_client
        adb_client = get_adb_client()

        device = self._devices.get(device_id)
        if not device:
            return False

        host = "host.docker.internal"
        port = device.adb_port
        if not port:
            return False
        serial = f"{host}:{port}"

        try:
            connected = await adb_client.connect(host, port)
            if not connected:
                host = "localhost"
                connected = await adb_client.connect(host, port)
                if not connected:
                    return False
            serial = f"{host}:{port}"

            exit_code, _ = await adb_client.shell(
                serial,
                "settings put secure mock_location 1",
            )
            if exit_code != 0:
                logger.warning(f"Failed to enable mock_location on {device_id}")

            exit_code, output = await adb_client.shell(
                serial,
                f"emu geo fix {longitude} {latitude}",
            )
            if exit_code == 0:
                logger.info(f"Mock location set for {device_id}: {latitude},{longitude}")
                return True

            exit_code, _ = await adb_client.shell(
                serial,
                f"am broadcast -a com.android.intent.action.SET_LOCATION "
                f"--es latitude '{latitude}' --es longitude '{longitude}'",
            )

            exit_code, _ = await adb_client.shell(
                serial,
                f"settings put global location_previous_latitude {latitude}",
            )
            await adb_client.shell(
                serial,
                f"settings put global location_previous_longitude {longitude}",
            )

            logger.info(f"Mock location applied for {device_id}: {latitude},{longitude}")
            return True
        except Exception as e:
            logger.error(f"mock_location error: {e}")
            return False

    async def list_files(self, device_id: str, remote_path: str) -> Dict[str, Any]:
        from container.adb_client import get_adb_client
        adb_client = get_adb_client()

        device = self._devices.get(device_id)
        if not device:
            return {"success": False, "error": f"Device {device_id} not found"}

        host = "host.docker.internal"
        port = device.adb_port
        if not port:
            return {"success": False, "error": f"Device {device_id} has no ADB port"}
        serial = f"{host}:{port}"

        try:
            connected = await adb_client.connect(host, port)
            if not connected:
                host = "localhost"
                connected = await adb_client.connect(host, port)
                if not connected:
                    return {"success": False, "error": f"Cannot connect to ADB for device {device_id}"}
            serial = f"{host}:{port}"

            if not remote_path.endswith("/"):
                remote_path += "/"

            exit_code, output = await adb_client.shell(
                serial,
                f"ls -l {remote_path}",
                timeout=30,
            )
            if exit_code != 0:
                return {"success": False, "error": f"ls failed: {output}"}

            files = []
            for line in output.strip().split("\n"):
                line = line.strip()
                if not line or line.startswith("total"):
                    continue
                parts = line.split(None, 7)
                if len(parts) < 7:
                    continue
                perms = parts[0]
                is_dir = perms.startswith("d")
                if len(parts) >= 8:
                    name = parts[7]
                else:
                    name = parts[6]
                if name in (".", ".."):
                    continue
                try:
                    size = int(parts[4])
                except ValueError:
                    size = 0
                file_path = remote_path + name
                files.append({
                    "name": name,
                    "path": file_path,
                    "is_dir": is_dir,
                    "size": size,
                    "permissions": perms,
                    "mod_time": f"{parts[5]} {parts[6] if len(parts) > 6 else ''}",
                })

            return {"success": True, "files": files, "path": remote_path}
        except Exception as e:
            logger.error(f"list_files error: {e}", exc_info=True)
            return {"success": False, "error": str(e)}

    async def delete_file(self, device_id: str, file_path: str) -> Dict[str, Any]:
        from container.adb_client import get_adb_client
        adb_client = get_adb_client()

        device = self._devices.get(device_id)
        if not device:
            return {"success": False, "error": f"Device {device_id} not found"}

        host = "host.docker.internal"
        port = device.adb_port
        if not port:
            return {"success": False, "error": f"Device {device_id} has no ADB port"}
        serial = f"{host}:{port}"

        try:
            connected = await adb_client.connect(host, port)
            if not connected:
                host = "localhost"
                connected = await adb_client.connect(host, port)
                if not connected:
                    return {"success": False, "error": f"Cannot connect to ADB for device {device_id}"}
            serial = f"{host}:{port}"

            exit_code, output = await adb_client.shell(
                serial,
                f"rm -rf '{file_path}'",
                timeout=30,
            )
            if exit_code != 0:
                return {"success": False, "error": f"rm failed: {output}"}

            logger.info(f"Deleted {file_path} on device {device_id}")
            return {"success": True, "path": file_path}
        except Exception as e:
            logger.error(f"delete_file error: {e}", exc_info=True)
            return {"success": False, "error": str(e)}

    # ========== 备份恢复 ==========

    async def create_backup(
        self,
        device_id: str,
        output_dir: str,
        timeout: int = 600,
    ) -> Optional[Dict[str, Any]]:
        return await self._android_manager.create_backup(device_id, output_dir, timeout)

    async def cleanup_after_backup(
        self,
        device_id: str,
        image_name: str,
        tar_path: Optional[str] = None,
    ) -> bool:
        return await self._android_manager.cleanup_after_backup(device_id, image_name, tar_path)

    async def restore_backup(
        self,
        device_id: str,
        tar_path: str,
        manifest: Dict[str, Any],
        timeout: int = 600,
    ) -> bool:
        return await self._android_manager.restore_backup(device_id, tar_path, manifest, timeout)


device_manager = DeviceManager()


async def get_device_manager() -> DeviceManager:
    return device_manager
