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
from core.nats_client import nats_client
from container import (
    AndroidContainerManager,
    AndroidDeviceConfig,
    AndroidDeviceStatus,
    get_android_manager,
    PortType,
)


class DeviceStatus(str, Enum):
    """设备状态"""

    CREATING = "creating"
    PENDING = "pending"
    STARTING = "starting"
    RUNNING = "running"
    STOPPING = "stopping"
    STOPPED = "stopped"
    ERROR = "error"
    DELETED = "deleted"


class DeviceConfig(BaseModel):
    """设备配置"""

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
    # 代理配置
    proxy_enabled: bool = Field(default=False, description="是否启用代理")
    proxy_url: Optional[str] = Field(default=None, description="代理地址")
    proxy_dns: str = Field(default="8.8.8.8", description="代理 DNS 服务器")


class Device(BaseModel):
    """设备模型"""

    id: str = Field(default_factory=lambda: str(uuid.uuid4()))
    device_id: str = Field(default_factory=lambda: f"D{uuid.uuid4().hex[:8].upper()}")
    user_id: str
    name: str
    config: DeviceConfig = Field(default_factory=DeviceConfig)
    status: DeviceStatus = Field(default=DeviceStatus.PENDING)
    container_id: Optional[str] = None
    proxy_container_id: Optional[str] = None  # 代理容器 ID
    adb_port: Optional[int] = None
    stream_port: Optional[int] = None
    agent_id: str = Field(default_factory=lambda: get_settings().agent_id)
    created_at: datetime = Field(default_factory=datetime.utcnow)
    updated_at: datetime = Field(default_factory=datetime.utcnow)
    last_active_at: Optional[datetime] = None
    error_message: Optional[str] = None
    tags: List[str] = Field(default_factory=list)
    metadata: Dict[str, Any] = Field(default_factory=dict)


class DeviceManager:
    """设备管理器 - 通过 NATS 与外部通信"""

    def __init__(self):
        self._devices: Dict[str, Device] = {}
        self._lock = asyncio.Lock()
        self._android_manager: Optional[AndroidContainerManager] = None
        self._streams: Dict[str, dict] = {}  # 流会话

    async def initialize(self) -> None:
        """初始化，加载设备"""
        # 初始化 Android 容器管理器
        self._android_manager = get_android_manager()
        await self._android_manager.initialize()

        # 恢复现有容器的端口分配
        await self._restore_port_allocations()

        # 通过 NATS 请求加载设备列表
        await self._load_devices()
        # 注意：命令订阅由 main.py 通过 CommandHandler 处理，避免重复订阅
        logger.info("Device manager initialized")

    async def _restore_port_allocations(self) -> None:
        """从现有容器恢复端口分配"""
        try:
            # 获取所有 cloudphone 容器
            containers = await self._android_manager.runtime.list_containers()
            port_mapping = {}

            for container in containers:
                # container 是 ContainerInfo dataclass，不是 dict
                name = container.name
                if name.startswith("cloudphone-D"):
                    device_id = name.replace("cloudphone-", "")

                    # 获取端口绑定
                    ports = container.ports
                    device_ports = {}

                    # 解析端口映射
                    for container_port, host_port in ports.items():
                        if "5555/tcp" in container_port:
                            device_ports["adb"] = host_port
                        elif "6080/tcp" in container_port:
                            device_ports["vnc"] = host_port
                        elif "5900/tcp" in container_port:
                            device_ports["stream"] = host_port

                    if device_ports:
                        port_mapping[device_id] = device_ports

            # 恢复端口分配
            if port_mapping:
                from container.port_manager import get_port_manager
                port_manager = get_port_manager()
                await port_manager.restore_from_containers(port_mapping)
                logger.info(f"Restored port allocations for {len(port_mapping)} existing containers")

        except Exception as e:
            logger.error(f"Failed to restore port allocations: {e}")

    async def _load_devices(self) -> None:
        """通过 NATS 从 API Gateway 加载设备列表，并从本地容器恢复"""
        settings = get_settings()

        # 首先从本地 Docker 容器恢复设备
        await self._restore_devices_from_containers()

        # 然后尝试从 API Gateway 获取设备信息补充
        response = await nats_client.request(
            f"device.list.{settings.agent_id}",
            {"agent_id": settings.agent_id},
            timeout=5.0,
        )

        if response and response.get("success"):
            devices_data = response.get("devices", [])
            loaded_count = 0
            for doc in devices_data:
                device_id = doc.get("device_id")
                # 如果设备不在本地，创建一个条目
                if device_id and device_id not in self._devices:
                    device = Device(**doc)
                    self._devices[device.device_id] = device
                    loaded_count += 1
            logger.info(f"Loaded {loaded_count} additional devices from API Gateway")

            # 同步到 android_manager 的设备缓存
            await self._sync_android_manager_devices()
        else:
            logger.warning("Failed to load devices from API Gateway, using container-based devices only")

        logger.info(f"Total devices in memory: {len(self._devices)}")

    async def _restore_devices_from_containers(self) -> None:
        """从 Docker 容器恢复设备状态"""
        try:
            # 获取 android_manager 的设备列表（会从容器恢复）
            logger.info("[RESTORE] Calling android_manager.list_devices()...")
            android_devices = await self._android_manager.list_devices()
            logger.info(f"[RESTORE] Found {len(android_devices)} containers")

            for android_device in android_devices:
                device_id = android_device.id
                # ports 可能是 Dict[PortType, int] 或 Dict[str, int]
                # PortType 是 str Enum，所以 PortType.ADB 和 "adb" 都可能作为 key
                raw_ports = android_device.ports
                logger.debug(f"[RESTORE] Device {device_id}: raw_ports={raw_ports}, type={type(raw_ports)}")

                adb_port = None
                stream_port = None

                if isinstance(raw_ports, dict):
                    # 尝试多种 key 格式获取端口
                    # 1. PortType enum key (PortType.ADB)
                    # 2. String key ("adb")
                    # 3. PortType value key (PortType.ADB.value = "adb")
                    if PortType.ADB in raw_ports:
                        adb_port = raw_ports[PortType.ADB]
                    elif "adb" in raw_ports:
                        adb_port = raw_ports["adb"]
                    elif PortType.ADB.value in raw_ports:
                        adb_port = raw_ports[PortType.ADB.value]

                    if PortType.STREAM in raw_ports:
                        stream_port = raw_ports[PortType.STREAM]
                    elif "stream" in raw_ports:
                        stream_port = raw_ports["stream"]
                    elif PortType.STREAM.value in raw_ports:
                        stream_port = raw_ports[PortType.STREAM.value]

                    logger.debug(f"[RESTORE] Device {device_id}: adb_port={adb_port}, stream_port={stream_port}")
                else:
                    logger.warning(f"[RESTORE] Device {device_id} has invalid ports type: {type(raw_ports)}, value: {raw_ports}")

                if device_id in self._devices:
                    # 设备已存在，更新容器信息
                    device = self._devices[device_id]
                    device.container_id = android_device.container_id
                    device.adb_port = adb_port
                    device.stream_port = stream_port

                    # 同步状态
                    status_map = {
                        AndroidDeviceStatus.RUNNING: DeviceStatus.RUNNING,
                        AndroidDeviceStatus.STOPPED: DeviceStatus.STOPPED,
                        AndroidDeviceStatus.STARTING: DeviceStatus.STARTING,
                        AndroidDeviceStatus.STOPPING: DeviceStatus.STOPPING,
                        AndroidDeviceStatus.ERROR: DeviceStatus.ERROR,
                    }
                    device.status = status_map.get(android_device.status, DeviceStatus.STOPPED)
                    logger.info(f"Restored device {device_id} from container, status={device.status}")
                else:
                    # 设备不存在于内存，从容器创建
                    device = Device(
                        device_id=device_id,
                        user_id="restored",  # 临时值，需要从数据库获取
                        name=android_device.name,
                        container_id=android_device.container_id,
                        adb_port=adb_port,
                        stream_port=stream_port,
                        config=DeviceConfig(
                            android_image=android_device.image,
                        ),
                    )

                    # 同步状态
                    status_map = {
                        AndroidDeviceStatus.RUNNING: DeviceStatus.RUNNING,
                        AndroidDeviceStatus.STOPPED: DeviceStatus.STOPPED,
                        AndroidDeviceStatus.STARTING: DeviceStatus.STARTING,
                        AndroidDeviceStatus.STOPPING: DeviceStatus.STOPPING,
                        AndroidDeviceStatus.ERROR: DeviceStatus.ERROR,
                    }
                    device.status = status_map.get(android_device.status, DeviceStatus.STOPPED)

                    self._devices[device_id] = device
                    logger.info(f"Created device {device_id} from container, status={device.status}")

            logger.info(f"Restored {len(self._devices)} devices from containers")

        except Exception as e:
            import traceback
            import sys
            logger.error(f"Failed to restore devices from containers: {e}")
            logger.error(f"Traceback:\n{traceback.format_exc()}")
            # Also print to stderr for visibility
            print(f"[ERROR] Failed to restore devices: {e}", file=sys.stderr)
            traceback.print_exc()

    async def _sync_android_manager_devices(self) -> None:
        """同步设备到 android_manager 缓存"""
        # 调用 list_devices 会自动从现有容器恢复设备信息
        await self._android_manager.list_devices()
        logger.info(f"Synced devices to android_manager, cache size: {len(self._android_manager._devices)}")

    async def _try_restore_device_from_container(self, device_id: str) -> bool:
        """尝试从 Docker 容器恢复单个设备"""
        try:
            # 调用 android_manager 的 list_devices 会自动从容器恢复
            android_devices = await self._android_manager.list_devices()

            for android_device in android_devices:
                if android_device.id == device_id:
                    # 找到对应的容器，创建设备条目
                    status_map = {
                        AndroidDeviceStatus.RUNNING: DeviceStatus.RUNNING,
                        AndroidDeviceStatus.STOPPED: DeviceStatus.STOPPED,
                        AndroidDeviceStatus.STARTING: DeviceStatus.STARTING,
                        AndroidDeviceStatus.STOPPING: DeviceStatus.STOPPING,
                        AndroidDeviceStatus.ERROR: DeviceStatus.ERROR,
                    }

                    # 处理端口类型 (可能是 Dict[PortType, int] 或 Dict[str, int])
                    raw_ports = android_device.ports
                    if isinstance(raw_ports, dict):
                        adb_port = raw_ports.get(PortType.ADB) or raw_ports.get(PortType.ADB.value) or raw_ports.get("adb")
                        stream_port = raw_ports.get(PortType.STREAM) or raw_ports.get(PortType.STREAM.value) or raw_ports.get("stream")
                    else:
                        logger.warning(f"[RESTORE] Device {device_id} has invalid ports type: {type(raw_ports)}")
                        adb_port = None
                        stream_port = None

                    device = Device(
                        device_id=device_id,
                        user_id="restored",  # 临时值
                        name=android_device.name,
                        container_id=android_device.container_id,
                        adb_port=adb_port,
                        stream_port=stream_port,
                        config=DeviceConfig(
                            android_image=android_device.image,
                        ),
                        status=status_map.get(android_device.status, DeviceStatus.STOPPED),
                    )

                    self._devices[device_id] = device
                    logger.info(f"[RESTORE] Restored device {device_id} from container, status={device.status}")
                    return True

            logger.warning(f"[RESTORE] Device {device_id} not found in containers")
            return False

        except Exception as e:
            logger.error(f"[RESTORE] Failed to restore device {device_id} from container: {e}")
            return False

    async def _subscribe_commands(self) -> None:
        """订阅设备命令"""
        settings = get_settings()
        await nats_client.subscribe_commands(
            settings.agent_id,
            self._handle_command,
        )
        logger.info(f"Subscribed to commands for agent: {settings.agent_id}")

    async def _handle_command(self, msg) -> None:
        """处理命令"""
        try:
            data = json.loads(msg.data)
            command = msg.subject.split(".")[-1]
            device_id = data.get("device_id")

            logger.info(f"Received command: {command} for device: {device_id}")

            if command == "create":
                await self.create_device(data)
            elif command == "start":
                await self.start_device(device_id)
            elif command == "stop":
                await self.stop_device(device_id)
            elif command == "delete":
                await self.delete_device(device_id)
            elif command == "restart":
                await self.restart_device(device_id)

            await msg.ack()
        except Exception as e:
            logger.error(f"Failed to handle command: {e}")
            # 不确认消息，让其重试

    async def _report_status(
        self,
        device_id: str,
        status: str,
        container_id: Optional[str] = None,
        adb_port: Optional[int] = None,
        stream_port: Optional[int] = None,
        error: Optional[str] = None,
    ) -> None:
        """通过 NATS 上报设备状态到 API Gateway"""
        settings = get_settings()
        await nats_client.publish_jetstream(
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

    async def create_device(self, data: Dict[str, Any]) -> Device:
        """创建设备"""
        async with self._lock:
            # Use device_id from the request if provided, otherwise generate one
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

            # 设备记录由 API Gateway 创建，这里只管理本地状态
            self._devices[device.device_id] = device

            # 通过 NATS 上报状态
            await self._report_status(
                device.device_id,
                DeviceStatus.CREATING.value,
            )

            # 异步创建容器
            asyncio.create_task(self._create_container(device))

            logger.info(f"Device creating: {device.device_id}")
            return device

    async def _create_container(self, device: Device) -> None:
        """创建容器"""
        try:
            settings = get_settings()

            # 确定是否使用代理
            # 优先使用设备配置，其次使用全局配置
            proxy_enabled = device.config.proxy_enabled or settings.proxy.enabled
            proxy_url = device.config.proxy_url or settings.proxy.url
            proxy_dns = device.config.proxy_dns or settings.proxy.dns

            # 确定使用的镜像
            # 优先使用请求中的镜像，其次使用默认镜像
            image = device.config.android_image or AndroidContainerManager.DEFAULT_IMAGE

            # 构建 Android 设备配置
            # 如果 memory < 100，假设用户输入的是 GB，转换为 MB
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
                # 代理配置
                proxy_enabled=proxy_enabled,
                proxy_url=proxy_url,
                proxy_dns=proxy_dns,
                proxy_image=settings.proxy.image,
            )

            # 创建 Android 容器
            android_device = await self._android_manager.create_device(
                device.device_id,
                android_config,
            )

            # 更新设备信息
            device.container_id = android_device.container_id
            device.proxy_container_id = android_device.proxy_container_id
            device.adb_port = android_device.ports.get(PortType.ADB)
            device.stream_port = android_device.ports.get(PortType.STREAM)
            device.status = DeviceStatus.STOPPED
            device.updated_at = datetime.utcnow()

            # 通过 NATS 上报状态
            await self._report_status(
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

            # 上报错误状态
            await self._report_status(
                device.device_id,
                DeviceStatus.ERROR.value,
                error=str(e),
            )
            logger.error(f"Failed to create container: {e}")

    async def start_device(self, device_id: str) -> Device:
        """启动设备 - 同步等待设备完全启动"""
        logger.info(f"[START_DEVICE] ====== 开始启动设备 ======")
        logger.info(f"[START_DEVICE] device_id: {device_id}")
        logger.info(f"[START_DEVICE] 当前内存中的设备: {list(self._devices.keys())}")

        # 先等待设备创建完成（在锁外等待，避免阻塞其他操作）
        max_wait = 60
        for i in range(max_wait):
            device = self._devices.get(device_id)
            if device is None:
                # 尝试从 Docker 容器恢复设备
                logger.info(f"[START_DEVICE] 设备不在内存中，尝试从容器恢复... ({i+1}s)")
                restored = await self._try_restore_device_from_container(device_id)
                if restored:
                    device = self._devices.get(device_id)
                    logger.info(f"[START_DEVICE] ✓ 从容器恢复设备成功")
                    break
                await asyncio.sleep(1)
                continue

            if device.status == DeviceStatus.STOPPED:
                # 创建完成，可以启动
                break
            elif device.status == DeviceStatus.RUNNING:
                return device
            elif device.status == DeviceStatus.ERROR:
                raise ValueError(f"Device creation failed: {device.error_message}")
            elif device.status == DeviceStatus.CREATING:
                logger.info(f"Device {device_id} is still creating, waiting... ({i+1}s)")
                await asyncio.sleep(1)
            else:
                # STARTING or other status, wait a bit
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

            # 上报状态
            await self._report_status(
                device.device_id,
                DeviceStatus.STARTING.value,
            )

        # 在锁外同步启动容器（等待完成）
        await self._start_container(device)

        # 检查最终状态
        if device.status == DeviceStatus.RUNNING:
            logger.info(f"Device started successfully: {device_id}")
        else:
            logger.warning(f"Device start completed with status: {device.status}")

        return device

    async def _start_container(self, device: Device) -> None:
        """启动容器"""
        try:
            # 启动 Android 容器
            success = await self._android_manager.start_device(device.device_id)

            if success:
                device.status = DeviceStatus.RUNNING
                device.last_active_at = datetime.utcnow()
            else:
                device.status = DeviceStatus.ERROR
                device.error_message = "Failed to start container"

            device.updated_at = datetime.utcnow()

            # 通过 NATS 上报状态
            await self._report_status(
                device.device_id,
                device.status.value,
            )

            # 发布设备启动事件
            await nats_client.publish_event(
                "device.started",
                {
                    "device_id": device.device_id,
                    "status": device.status.value,
                    "agent_id": device.agent_id,
                },
            )

            logger.info(f"Container started: {device.device_id}")

        except Exception as e:
            device.status = DeviceStatus.ERROR
            device.error_message = str(e)
            device.updated_at = datetime.utcnow()

            await self._report_status(
                device.device_id,
                DeviceStatus.ERROR.value,
                error=str(e),
            )
            logger.error(f"Failed to start container: {e}")

    async def stop_device(self, device_id: str) -> Device:
        """停止设备"""
        async with self._lock:
            device = self._devices.get(device_id)
            if device is None:
                raise ValueError(f"Device not found: {device_id}")

            if device.status != DeviceStatus.RUNNING:
                return device

            device.status = DeviceStatus.STOPPING
            device.updated_at = datetime.utcnow()

            # 上报状态
            await self._report_status(
                device.device_id,
                DeviceStatus.STOPPING.value,
            )

            # 异步停止容器
            asyncio.create_task(self._stop_container(device))

            logger.info(f"Device stopping: {device_id}")
            return device

    async def _stop_container(self, device: Device) -> None:
        """停止容器"""
        try:
            # 停止 Android 容器
            success = await self._android_manager.stop_device(device.device_id)

            if success:
                device.status = DeviceStatus.STOPPED
            else:
                device.status = DeviceStatus.ERROR
                device.error_message = "Failed to stop container"

            device.updated_at = datetime.utcnow()

            # 通过 NATS 上报状态
            await self._report_status(
                device.device_id,
                device.status.value,
            )

            # 发布设备停止事件
            await nats_client.publish_event(
                "device.stopped",
                {
                    "device_id": device.device_id,
                    "status": device.status.value,
                    "agent_id": device.agent_id,
                },
            )

            logger.info(f"Container stopped: {device.device_id}")

        except Exception as e:
            device.status = DeviceStatus.ERROR
            device.error_message = str(e)
            device.updated_at = datetime.utcnow()

            await self._report_status(
                device.device_id,
                DeviceStatus.ERROR.value,
                error=str(e),
            )
            logger.error(f"Failed to stop container: {e}")

    async def delete_device(self, device_id: str) -> None:
        """删除设备"""
        async with self._lock:
            device = self._devices.get(device_id)
            if device is None:
                return

            # 先停止设备
            if device.status == DeviceStatus.RUNNING:
                await self.stop_device(device_id)
                # 等待停止完成
                for _ in range(30):
                    if device.status == DeviceStatus.STOPPED:
                        break
                    await asyncio.sleep(1)

            # 删除容器
            try:
                await self._android_manager.remove_device(device_id, force=True)
            except Exception as e:
                logger.warning(f"Failed to remove container: {e}")

            # 从内存删除
            del self._devices[device_id]

            # 通过 NATS 上报删除状态 (API Gateway 负责删除数据库记录)
            await self._report_status(
                device_id,
                DeviceStatus.DELETED.value,
            )

            logger.info(f"Device deleted: {device_id}")

    async def restart_device(self, device_id: str) -> Device:
        """重启设备"""
        await self.stop_device(device_id)

        # 等待停止
        device = self._devices.get(device_id)
        for _ in range(30):
            if device and device.status == DeviceStatus.STOPPED:
                break
            await asyncio.sleep(1)

        return await self.start_device(device_id)

    async def get_device(self, device_id: str) -> Optional[Device]:
        """获取设备"""
        return self._devices.get(device_id)

    async def list_devices(self, user_id: Optional[str] = None) -> List[Device]:
        """列出设备"""
        devices = list(self._devices.values())
        if user_id:
            devices = [d for d in devices if d.user_id == user_id]
        return devices

    async def get_running_count(self) -> int:
        """获取运行中的设备数"""
        return sum(1 for d in self._devices.values() if d.status == DeviceStatus.RUNNING)

    # ========== 输入控制 (通过 scrcpy 控制通道) ==========

    def _normalize_coords(self, device_id: str, x: int, y: int) -> tuple[int, int]:
        """
        将坐标转换为实际像素坐标。
        支持两种输入格式：
        1. 归一化坐标 (0-10000)：转换为实际像素
        2. 像素坐标 (>10000 或负数)：直接使用
        """
        from stream.scrcpy import get_scrcpy_manager
        scrcpy_manager = get_scrcpy_manager()
        client = scrcpy_manager.get_client(device_id)

        if client:
            vw, vh = client.screen_size
            # 如果坐标在 0-10000 范围内，认为是归一化坐标
            if 0 <= x <= 10000 and 0 <= y <= 10000 and vw > 0 and vh > 0:
                px = int(x * vw / 10000)
                py = int(y * vh / 10000)
                logger.debug(f"[COORDS] 归一化坐标转换: ({x},{y}) -> ({px},{py}) (屏幕: {vw}x{vh})")
                return px, py

        # 直接使用像素坐标
        return x, y

    async def tap(self, device_id: str, x: int, y: int) -> bool:
        """点击屏幕 - 通过 scrcpy 控制通道"""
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
        """滑动屏幕 - 通过 scrcpy 控制通道"""
        from stream.scrcpy import get_scrcpy_manager
        scrcpy_manager = get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        px1, py1 = self._normalize_coords(device_id, x1, y1)
        px2, py2 = self._normalize_coords(device_id, x2, y2)
        return await scrcpy_manager.send_swipe(device_id, px1, py1, px2, py2, duration_ms)

    async def input_text(self, device_id: str, text: str) -> bool:
        """输入文本 - 通过 scrcpy 控制通道"""
        from stream.scrcpy import get_scrcpy_manager
        scrcpy_manager = get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        return await scrcpy_manager.send_text(device_id, text)

    async def key_event(self, device_id: str, keycode: int) -> bool:
        """发送按键事件 - 通过 scrcpy 控制通道"""
        from stream.scrcpy import get_scrcpy_manager
        scrcpy_manager = get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        return await scrcpy_manager.send_key_press(device_id, keycode)

    async def long_press(self, device_id: str, x: int, y: int, duration_ms: int = 500) -> bool:
        """长按屏幕 - 通过 scrcpy 控制通道"""
        from stream.scrcpy import get_scrcpy_manager
        scrcpy_manager = get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        px, py = self._normalize_coords(device_id, x, y)
        return await scrcpy_manager.send_long_press(device_id, px, py, duration_ms)

    async def scroll(self, device_id: str, x: int, y: int, dx: float, dy: float) -> bool:
        """滚动 - 通过 scrcpy 控制通道"""
        from stream.scrcpy import get_scrcpy_manager
        scrcpy_manager = get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        px, py = self._normalize_coords(device_id, x, y)
        return await scrcpy_manager.send_scroll(device_id, px, py, dx, dy)

    async def pinch(
        self,
        device_id: str,
        center_x: int,
        center_y: int,
        start_distance: float,
        end_distance: float,
        duration_ms: int = 300,
    ) -> bool:
        """捏合缩放 - 通过 scrcpy 控制通道"""
        from stream.scrcpy import get_scrcpy_manager
        scrcpy_manager = get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        return await scrcpy_manager.send_pinch(
            device_id, center_x, center_y, start_distance, end_distance, duration_ms
        )

    async def screencap(self, device_id: str) -> Optional[bytes]:
        """截取屏幕 - 用于截图命令，仍使用 ADB screencap"""
        return await self._android_manager.screencap(device_id)

    async def shell(self, device_id: str, command: str, timeout: int = 30) -> tuple:
        """执行 Shell 命令"""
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
        """
        开始推流

        Args:
            device_id: 设备 ID
            stream_url: Stream Server WebSocket URL
            session_key: 会话密钥 (JWT)
            fps: 帧率
            bitrate: 比特率
        """
        from stream.stream_client import stream_client

        logger.info(f"[START_STREAM] ====== 开始推流流程 ======")
        logger.info(f"[START_STREAM] device_id: {device_id}")
        logger.info(f"[START_STREAM] stream_url: {stream_url}")
        logger.info(f"[START_STREAM] session_key (前50字符): {session_key[:50] if session_key else 'None'}...")
        logger.info(f"[START_STREAM] fps: {fps}, bitrate: {bitrate}")

        # 等待设备就绪 (最多等待 30 秒)
        max_wait = 30
        logger.info(f"[START_STREAM] 等待设备就绪 (最多 {max_wait} 秒)...")
        for i in range(max_wait):
            device = self._devices.get(device_id)
            if device is None:
                # 尝试从容器恢复设备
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

        # 连接到 Stream Server 并开始推流
        logger.info(f"[START_STREAM] 开始连接 Stream Server...")
        logger.info(f"[START_STREAM] stream_url: {stream_url}")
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

        # 存储会话信息
        self._streams[device_id] = {
            "stream_url": stream_url,
            "session_key": session_key,
            "fps": fps,
            "bitrate": bitrate,
        }

        logger.info(f"[START_STREAM] ✓ 推流启动成功，device_id: {device_id}")
        logger.info(f"[START_STREAM] ====== 推流流程完成 ======")

    async def stop_stream(self, device_id: str) -> None:
        """停止推流"""
        from stream.stream_client import stream_client

        # 断开与 Stream Server 的连接
        await stream_client.disconnect(device_id)

        if device_id in self._streams:
            del self._streams[device_id]

        logger.info(f"Stopped stream for device {device_id}")

    # ========== 备份恢复 (Docker commit + save 方案) ==========

    async def create_backup(
        self,
        device_id: str,
        output_dir: str,
        timeout: int = 600,
    ) -> Optional[Dict[str, Any]]:
        """
        创建设备备份 (Docker commit + save 方案)

        Args:
            device_id: 设备 ID
            output_dir: 输出目录
            timeout: 超时时间 (秒)

        Returns:
            备份信息字典或 None
        """
        return await self._android_manager.create_backup(device_id, output_dir, timeout)

    async def cleanup_after_backup(
        self,
        device_id: str,
        image_name: str,
        tar_path: Optional[str] = None,
    ) -> bool:
        """
        备份上传完成后清理本地资源

        Args:
            device_id: 设备 ID
            image_name: 备份镜像名称
            tar_path: tar 文件路径

        Returns:
            是否成功
        """
        return await self._android_manager.cleanup_after_backup(device_id, image_name, tar_path)

    async def restore_backup(
        self,
        device_id: str,
        tar_path: str,
        manifest: Dict[str, Any],
        timeout: int = 600,
    ) -> bool:
        """
        恢复设备备份 (Docker load + run 方案)

        Args:
            device_id: 设备 ID
            tar_path: 备份 tar 文件路径
            manifest: 备份 manifest 信息
            timeout: 超时时间 (秒)

        Returns:
            是否成功
        """
        return await self._android_manager.restore_backup(device_id, tar_path, manifest, timeout)


# 全局实例
device_manager = DeviceManager()


async def get_device_manager() -> DeviceManager:
    """获取设备管理器"""
    return device_manager
