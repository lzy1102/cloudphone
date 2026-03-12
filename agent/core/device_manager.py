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

    async def initialize(self) -> None:
        """初始化，加载设备"""
        # 初始化 Android 容器管理器
        self._android_manager = get_android_manager()
        await self._android_manager.initialize()

        # 恢复现有容器的端口分配
        await self._restore_port_allocations()

        # 通过 NATS 请求加载设备列表
        await self._load_devices()
        await self._subscribe_commands()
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
        """通过 NATS 从 API Gateway 加载设备列表"""
        settings = get_settings()

        # 发送请求获取设备列表
        response = await nats_client.request(
            f"device.list.{settings.agent_id}",
            {"agent_id": settings.agent_id},
            timeout=10.0,
        )

        if response and response.get("success"):
            devices_data = response.get("devices", [])
            for doc in devices_data:
                device = Device(**doc)
                self._devices[device.device_id] = device
            logger.info(f"Loaded {len(self._devices)} devices from API Gateway")
        else:
            logger.warning("Failed to load devices, starting with empty list")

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
        """启动设备"""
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

            # 异步启动容器
            asyncio.create_task(self._start_container(device))

            logger.info(f"Device starting: {device_id}")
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

    # ========== 输入控制 ==========

    async def tap(self, device_id: str, x: int, y: int) -> bool:
        """点击屏幕"""
        return await self._android_manager.tap(device_id, x, y)

    async def swipe(
        self,
        device_id: str,
        x1: int,
        y1: int,
        x2: int,
        y2: int,
        duration_ms: int = 300,
    ) -> bool:
        """滑动屏幕"""
        return await self._android_manager.swipe(device_id, x1, y1, x2, y2, duration_ms)

    async def input_text(self, device_id: str, text: str) -> bool:
        """输入文本"""
        return await self._android_manager.input_text(device_id, text)

    async def key_event(self, device_id: str, keycode: int) -> bool:
        """发送按键事件"""
        return await self._android_manager.key_event(device_id, keycode)

    async def screencap(self, device_id: str) -> Optional[bytes]:
        """截取屏幕"""
        return await self._android_manager.screencap(device_id)

    async def shell(self, device_id: str, command: str, timeout: int = 30) -> tuple:
        """执行 Shell 命令"""
        return await self._android_manager.shell(device_id, command, timeout)


# 全局实例
device_manager = DeviceManager()


async def get_device_manager() -> DeviceManager:
    """获取设备管理器"""
    return device_manager
