"""
Android 容器管理器
整合容器运行时、ADB 客户端和端口管理器
"""
import asyncio
import os
from typing import Any, Dict, List, Optional
from dataclasses import dataclass
from datetime import datetime
from enum import Enum

from loguru import logger

from .runtime import (
    ContainerRuntime,
    ContainerInfo,
    ContainerStatus,
    DockerRuntime,
    get_container_runtime,
)
from .port_manager import PortManager, PortType, get_port_manager
from .adb_client import ADBClient, DeviceState, get_adb_client


class AndroidDeviceStatus(str, Enum):
    """Android 设备状态"""
    CREATING = "creating"       # 创建中
    STARTING = "starting"       # 启动中
    RUNNING = "running"         # 运行中
    STOPPING = "stopping"       # 停止中
    STOPPED = "stopped"         # 已停止
    ERROR = "error"             # 错误
    UNKNOWN = "unknown"         # 未知


@dataclass
class AndroidDeviceConfig:
    """Android 设备配置"""
    name: str
    image: str = "budtmo/docker-android:emulator_11.0"
    cpu_cores: int = 2
    memory_mb: int = 4096
    storage_gb: int = 16
    resolution: str = "1080x1920"
    dpi: int = 320
    network: str = "cloudphone_cloudphone-network"
    # 内部网络模式 - 不映射端口到宿主机，Agent和Android容器通过Docker内部网络通信
    internal_network: bool = True
    # 代理配置
    proxy_enabled: bool = False
    proxy_url: str = ""
    proxy_dns: str = "8.8.8.8"
    proxy_image: str = "ghcr.io/xjasonlyu/tun2socks:latest"


@dataclass
class AndroidDeviceInfo:
    """Android 设备信息"""
    id: str
    name: str
    status: AndroidDeviceStatus
    container_id: str
    image: str
    ports: Dict[str, int]
    adb_serial: str
    created_at: datetime
    config: AndroidDeviceConfig
    proxy_container_id: Optional[str] = None  # 代理容器 ID
    stats: Optional[Dict[str, Any]] = None
    error_message: Optional[str] = None


class AndroidContainerManager:
    """Android 容器管理器"""

    # 默认 Android 镜像
    DEFAULT_IMAGE = "redroid/redroid:12.0.0_64only-latest"

    # 设备标签
    LABEL_PREFIX = "cloudphone"
    LABEL_DEVICE_ID = f"{LABEL_PREFIX}.device-id"
    LABEL_DEVICE_NAME = f"{LABEL_PREFIX}.device-name"
    LABEL_TYPE = f"{LABEL_PREFIX}.type"

    def __init__(
        self,
        runtime: Optional[ContainerRuntime] = None,
        port_manager: Optional[PortManager] = None,
        adb_client: Optional[ADBClient] = None,
    ):
        """
        初始化 Android 容器管理器

        Args:
            runtime: 容器运行时
            port_manager: 端口管理器
            adb_client: ADB 客户端
        """
        self.runtime = runtime
        self.port_manager = port_manager
        self.adb_client = adb_client

        # 设备缓存
        self._devices: Dict[str, AndroidDeviceInfo] = {}

        # 初始化标志
        self._initialized = False

    async def initialize(self):
        """初始化管理器"""
        if self._initialized:
            return

        # 获取运行时
        if self.runtime is None:
            self.runtime = get_container_runtime()

        # 检查运行时是否可用
        if not await self.runtime.is_available():
            raise RuntimeError("Container runtime is not available")

        # 获取端口管理器
        if self.port_manager is None:
            self.port_manager = get_port_manager()

        # 获取 ADB 客户端
        if self.adb_client is None:
            self.adb_client = get_adb_client()

        # 检查 ADB 是否可用（不强制要求）
        if not await self.adb_client.is_available():
            logger.warning("ADB is not available, some features will be limited")

        self._initialized = True
        logger.info("Android container manager initialized")

    async def create_device(
        self,
        device_id: str,
        config: AndroidDeviceConfig,
    ) -> AndroidDeviceInfo:
        """
        创建 Android 设备容器

        Args:
            device_id: 设备ID
            config: 设备配置

        Returns:
            设备信息
        """
        await self.initialize()

        logger.info(f"Creating Android device: {device_id}, proxy_enabled={config.proxy_enabled}")

        # 分配端口 - 为每个服务单独分配端口
        adb_port = await self.port_manager.allocate(device_id, PortType.ADB)
        novnc_port = await self.port_manager.allocate(device_id, PortType.VNC)
        vnc_port = await self.port_manager.allocate(device_id, PortType.STREAM)  # 使用 STREAM 范围作为 VNC 端口
        ports = {
            PortType.ADB: adb_port,
            PortType.VNC: novnc_port,
            PortType.STREAM: vnc_port,
        }

        proxy_container_id = None

        try:
            # 如果启用代理，先创建代理容器
            if config.proxy_enabled and config.proxy_url:
                proxy_container_id = await self._create_proxy_container(
                    device_id, config
                )
                logger.info(f"Proxy container created: {proxy_container_id}")

            # 检查镜像
            if not await self.runtime.image_exists(config.image):
                logger.info(f"Pulling image: {config.image}")
                if not await self.runtime.pull_image(config.image):
                    raise RuntimeError(f"Failed to pull image: {config.image}")

            # 构建环境变量
            environment = {
                "DEVICE": config.name,
                "EMULATOR_RESOLUTION": config.resolution,
                "EMULATOR_DPI": str(config.dpi),
                # 禁用 VNC 认证
                "VNC_PASSWORD": "",
            }

            # 端口映射 - 仅在非内部网络模式下映射到宿主机
            port_mappings = None
            if config.internal_network:
                # 内部网络模式 - 不映射端口到宿主机
                # ADB 连接将使用容器名:端口
                logger.info(f"Using internal network mode for device {device_id}")
            else:
                # 传统模式 - 映射端口到宿主机
                port_mappings = {
                    "5555/tcp": ports[PortType.ADB],       # ADB
                    "6080/tcp": ports[PortType.VNC],       # noVNC/Web
                    "5900/tcp": ports[PortType.STREAM],    # VNC (使用 STREAM 范围)
                }

            # 标签
            labels = {
                self.LABEL_TYPE: "android",
                self.LABEL_DEVICE_ID: device_id,
                self.LABEL_DEVICE_NAME: config.name,
            }

            # 创建容器
            # 如果有代理容器，使用 network_mode: service:proxy_container
            if proxy_container_id:
                # 使用代理容器的网络命名空间
                container_id = await self._create_android_with_proxy(
                    device_id=device_id,
                    config=config,
                    environment=environment,
                    labels=labels,
                    proxy_container_id=proxy_container_id,
                )
            else:
                # 无代理，直接创建
                container_id = await self.runtime.create_container(
                    name=f"cloudphone-{device_id}",
                    image=config.image,
                    environment=environment,
                    ports=port_mappings,
                    cpu_quota=config.cpu_cores * 100000,
                    memory_limit=config.memory_mb,
                    labels=labels,
                    network=config.network,
                    privileged=True,  # Android 模拟器需要特权模式
                )

            # 确定 ADB 连接地址
            # 内部网络模式使用容器名，传统模式使用 host.docker.internal
            if config.internal_network:
                adb_host = f"cloudphone-{device_id}"
                adb_port = 5555  # 内部网络使用容器内部端口
            else:
                adb_host = os.environ.get('ADB_HOST', 'host.docker.internal')
                adb_port = ports[PortType.ADB]  # 传统模式使用宿主机映射端口

            # 创建设备信息
            device_info = AndroidDeviceInfo(
                id=device_id,
                name=config.name,
                status=AndroidDeviceStatus.CREATING,
                container_id=container_id,
                image=config.image,
                ports=ports,
                adb_serial=f"{adb_host}:{adb_port}",
                created_at=datetime.now(),
                config=config,
                proxy_container_id=proxy_container_id,
            )

            self._devices[device_id] = device_info
            logger.info(f"Android device created: {device_id}, ports={ports}, stored in _devices")

            return device_info

        except Exception as e:
            # 清理代理容器
            if proxy_container_id:
                try:
                    await self.runtime.remove_container(proxy_container_id, force=True)
                except Exception:
                    pass
            # 释放端口
            await self.port_manager.release(device_id)
            logger.error(f"Failed to create device: {e}")
            raise

    async def _create_proxy_container(
        self,
        device_id: str,
        config: AndroidDeviceConfig,
    ) -> str:
        """
        创建代理容器 (tun2socks)

        Args:
            device_id: 设备ID
            config: 设备配置

        Returns:
            代理容器ID
        """
        # 检查代理镜像
        if not await self.runtime.image_exists(config.proxy_image):
            logger.info(f"Pulling proxy image: {config.proxy_image}")
            if not await self.runtime.pull_image(config.proxy_image):
                raise RuntimeError(f"Failed to pull proxy image: {config.proxy_image}")

        # 代理容器配置
        proxy_name = f"cloudphone-proxy-{device_id}"
        proxy_labels = {
            self.LABEL_TYPE: "proxy",
            self.LABEL_DEVICE_ID: device_id,
            self.LABEL_DEVICE_NAME: f"proxy-{config.name}",
        }

        # 分配端口给代理容器 (用于 ADB 等端口映射)
        ports = await self.port_manager.get_device_ports(device_id)
        port_mappings = {
            "5555/tcp": ports.get(PortType.ADB, 5555),
        }

        # 创建代理容器
        proxy_container_id = await self.runtime.create_container(
            name=proxy_name,
            image=config.proxy_image,
            environment={
                "PROXY": config.proxy_url,
                "DNS": config.proxy_dns,
            },
            ports=port_mappings,
            labels=proxy_labels,
            privileged=True,
            devices=["/dev/net/tun:/dev/net/tun"],
            cap_add=["NET_ADMIN"],  # 代理需要 NET_ADMIN 权限
        )

        # 启动代理容器
        await self.runtime.start_container(proxy_container_id)
        logger.info(f"Proxy container started: {proxy_container_id}")

        return proxy_container_id

    async def _create_android_with_proxy(
        self,
        device_id: str,
        config: AndroidDeviceConfig,
        environment: Dict[str, str],
        labels: Dict[str, str],
        proxy_container_id: str,
    ) -> str:
        """
        创建使用代理的 Android 容器

        Args:
            device_id: 设备ID
            config: 设备配置
            environment: 环境变量
            labels: 标签
            proxy_container_id: 代理容器ID

        Returns:
            Android 容器ID
        """
        # 获取代理容器名称
        proxy_info = await self.runtime.get_container_info(proxy_container_id)
        if not proxy_info:
            raise RuntimeError(f"Proxy container not found: {proxy_container_id}")

        # 使用 Docker 的 network_mode: service:proxy_container
        # 这需要直接调用 docker 命令，因为当前运行时抽象不完整支持
        import asyncio

        cmd = [
            "docker", "create",
            "--name", f"cloudphone-{device_id}",
            "--network", f"container:{proxy_info.name}",
            "--privileged",
            "--label", f"{self.LABEL_TYPE}=android",
            "--label", f"{self.LABEL_DEVICE_ID}={device_id}",
            "--label", f"{self.LABEL_DEVICE_NAME}={config.name}",
        ]

        # CPU 限制
        cmd.extend(["--cpu-quota", str(config.cpu_cores * 100000)])
        cmd.extend(["--cpu-period", "100000"])

        # 内存限制
        cmd.extend(["-m", f"{config.memory_mb}m"])

        # 环境变量
        for key, value in environment.items():
            cmd.extend(["-e", f"{key}={value}"])

        # 镜像
        cmd.append(config.image)

        logger.debug(f"Creating Android container with proxy: {' '.join(cmd)}")

        process = await asyncio.create_subprocess_exec(
            *cmd,
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )

        stdout, stderr = await process.communicate()

        if process.returncode != 0:
            raise RuntimeError(f"Failed to create Android container: {stderr.decode()}")

        container_id = stdout.decode().strip()
        logger.info(f"Android container created with proxy: {container_id[:12]}")

        return container_id

    async def start_device(self, device_id: str) -> bool:
        """
        启动 Android 设备

        Args:
            device_id: 设备ID

        Returns:
            是否成功
        """
        await self.initialize()

        logger.info(f"Looking for device {device_id} in cache, available devices: {list(self._devices.keys())}")
        device = self._devices.get(device_id)
        if not device:
            raise ValueError(f"Device not found: {device_id}")

        logger.info(f"Starting Android device: {device_id}")
        device.status = AndroidDeviceStatus.STARTING

        try:
            # 启动容器
            await self.runtime.start_container(device.container_id)

            # 等待 ADB 就绪
            await asyncio.sleep(5)  # 等待容器启动

            # 连接 ADB - 根据网络模式使用不同的连接方式
            # 内部网络模式: 使用容器名 (cloudphone-{device_id}:5555)
            # 传统模式: 使用 host.docker.internal:{mapped_port}
            if device.config.internal_network:
                host = f"cloudphone-{device_id}"
                port = 5555
            else:
                host = os.environ.get("ADB_HOST", "host.docker.internal")
                port = device.ports.get(PortType.ADB, 5555)
            logger.info(f"Device ports: {device.ports}, connecting to {host}:{port}")

            for attempt in range(10):
                if await self.adb_client.connect(host, port):
                    logger.info(f"ADB connected: {host}:{port}")
                    break
                await asyncio.sleep(3)
            else:
                logger.warning(f"ADB connection timeout, but container is running")

            device.status = AndroidDeviceStatus.RUNNING
            logger.info(f"Android device started: {device_id}")
            return True

        except Exception as e:
            device.status = AndroidDeviceStatus.ERROR
            device.error_message = str(e)
            logger.error(f"Failed to start device: {e}")
            return False

    async def stop_device(self, device_id: str, timeout: int = 30) -> bool:
        """
        停止 Android 设备

        Args:
            device_id: 设备ID
            timeout: 超时时间

        Returns:
            是否成功
        """
        await self.initialize()

        device = self._devices.get(device_id)
        if not device:
            raise ValueError(f"Device not found: {device_id}")

        logger.info(f"Stopping Android device: {device_id}")
        device.status = AndroidDeviceStatus.STOPPING

        try:
            # 断开 ADB - 根据网络模式使用不同的连接方式
            if device.config.internal_network:
                host = f"cloudphone-{device_id}"
                port = 5555
            else:
                host = os.environ.get("ADB_HOST", "host.docker.internal")
                port = device.ports.get(PortType.ADB, 5555)
            await self.adb_client.disconnect(host, port)

            # 停止容器
            await self.runtime.stop_container(device.container_id, timeout)

            device.status = AndroidDeviceStatus.STOPPED
            logger.info(f"Android device stopped: {device_id}")
            return True

        except Exception as e:
            device.status = AndroidDeviceStatus.ERROR
            device.error_message = str(e)
            logger.error(f"Failed to stop device: {e}")
            return False

    async def remove_device(self, device_id: str, force: bool = False) -> bool:
        """
        删除 Android 设备

        Args:
            device_id: 设备ID
            force: 是否强制删除

        Returns:
            是否成功
        """
        await self.initialize()

        device = self._devices.get(device_id)
        if not device:
            raise ValueError(f"Device not found: {device_id}")

        logger.info(f"Removing Android device: {device_id}")

        try:
            # 先停止
            if device.status == AndroidDeviceStatus.RUNNING:
                await self.stop_device(device_id)

            # 删除 Android 容器
            await self.runtime.remove_container(device.container_id, force)

            # 删除代理容器 (如果存在)
            if device.proxy_container_id:
                try:
                    await self.runtime.remove_container(device.proxy_container_id, force)
                    logger.info(f"Proxy container removed: {device.proxy_container_id[:12]}")
                except Exception as e:
                    logger.warning(f"Failed to remove proxy container: {e}")

            # 释放端口
            await self.port_manager.release(device_id)

            # 移除缓存
            del self._devices[device_id]

            logger.info(f"Android device removed: {device_id}")
            return True

        except Exception as e:
            logger.error(f"Failed to remove device: {e}")
            return False

    async def get_device(self, device_id: str) -> Optional[AndroidDeviceInfo]:
        """
        获取设备信息

        Args:
            device_id: 设备ID

        Returns:
            设备信息
        """
        await self.initialize()

        device = self._devices.get(device_id)
        if not device:
            return None

        # 更新容器状态
        container_info = await self.runtime.get_container_info(device.container_id)
        if container_info:
            status_map = {
                ContainerStatus.RUNNING: AndroidDeviceStatus.RUNNING,
                ContainerStatus.STOPPED: AndroidDeviceStatus.STOPPED,
                ContainerStatus.PAUSED: AndroidDeviceStatus.STOPPED,
                ContainerStatus.CREATED: AndroidDeviceStatus.STOPPED,
            }
            device.status = status_map.get(
                container_info.status,
                AndroidDeviceStatus.UNKNOWN
            )

            # 获取资源统计
            stats = await self.runtime.get_container_stats(device.container_id)
            if stats:
                device.stats = {
                    "cpu_percent": stats.cpu_percent,
                    "memory_usage": stats.memory_usage,
                    "memory_limit": stats.memory_limit,
                    "memory_percent": stats.memory_percent,
                }

        return device

    async def list_devices(self) -> List[AndroidDeviceInfo]:
        """
        列出所有设备

        Returns:
            设备列表
        """
        await self.initialize()

        # 从容器列表同步设备
        containers = await self.runtime.list_containers(
            all=True,
            filters={"label": f"{self.LABEL_TYPE}=android"},
        )

        # 更新缓存
        container_map = {c.id: c for c in containers}
        for container in containers:
            device_id = container.labels.get(self.LABEL_DEVICE_ID)
            if not device_id:
                continue

            if device_id not in self._devices:
                # 重建设备信息
                try:
                    ports = await self.port_manager.get_device_ports(device_id)
                    logger.debug(f"[LIST_DEVICES] Device {device_id}: ports from manager = {ports} (type: {type(ports)})")
                except Exception as e:
                    logger.warning(f"[LIST_DEVICES] Failed to get ports for {device_id}: {e}")
                    ports = {}

                if not ports:
                    # 尝试从容器端口推断
                    ports = {}
                    logger.debug(f"[LIST_DEVICES] Container ports for {device_id}: {container.ports} (type: {type(container.ports)})")
                    if isinstance(container.ports, dict):
                        for port_spec, host_port in container.ports.items():
                            if "5555" in port_spec:
                                ports[PortType.ADB] = host_port
                            elif "6080" in port_spec:
                                ports[PortType.VNC] = host_port

                    else:
                        logger.warning(f"[LIST_DEVICES] Container ports is not dict for {device_id}: {container.ports}")

                # 安全获取 labels - 处理多种格式
                raw_labels = container.labels
                if isinstance(raw_labels, dict):
                    labels = raw_labels
                elif isinstance(raw_labels, str):
                    # 解析逗号分隔的 key=value 格式
                    labels = {}
                    if raw_labels:
                        for pair in raw_labels.split(","):
                            if "=" in pair:
                                key, value = pair.split("=", 1)
                                labels[key.strip()] = value.strip()
                else:
                    labels = {}
                    logger.warning(f"[LIST_DEVICES] Unknown labels type: {type(raw_labels)}, using empty dict")

                config = AndroidDeviceConfig(
                    name=labels.get(self.LABEL_DEVICE_NAME, container.name),
                    image=container.image,
                )

                # 判断是否为内部网络模式: 如果没有端口映射到宿主机，则使用内部网络
                is_internal_network = not ports or not isinstance(ports, dict) or len(ports) == 0
                config.internal_network = is_internal_network

                # 安全地获取 ADB 端口和主机
                if is_internal_network:
                    # 内部网络模式: 使用容器名和默认端口
                    adb_host = f"cloudphone-{device_id}"
                    adb_port = 5555
                else:
                    # 传统模式: 使用 host.docker.internal 和映射端口
                    try:
                        adb_port = ports.get(PortType.ADB, 5555) if isinstance(ports, dict) else 5555
                    except Exception as e:
                        logger.warning(f"[LIST_DEVICES] Failed to get ADB port for {device_id}: {e}, using default 5555")
                        adb_port = 5555
                    adb_host = os.environ.get('ADB_HOST', 'host.docker.internal')

                self._devices[device_id] = AndroidDeviceInfo(
                    id=device_id,
                    name=config.name,
                    status=AndroidDeviceStatus.UNKNOWN,
                    container_id=container.id,
                    image=container.image,
                    ports=ports if isinstance(ports, dict) else {},
                    adb_serial=f"{adb_host}:{adb_port}",
                    created_at=container.created,
                    config=config,
                )

        # 更新状态
        for device_id, device in self._devices.items():
            if device.container_id in container_map:
                container = container_map[device.container_id]
                status_map = {
                    ContainerStatus.RUNNING: AndroidDeviceStatus.RUNNING,
                    ContainerStatus.STOPPED: AndroidDeviceStatus.STOPPED,
                    ContainerStatus.PAUSED: AndroidDeviceStatus.STOPPED,
                }
                device.status = status_map.get(
                    container.status,
                    AndroidDeviceStatus.UNKNOWN
                )

        return list(self._devices.values())

    # ========== 设备操作 ==========

    async def tap(self, device_id: str, x: int, y: int) -> bool:
        """点击屏幕"""
        device = await self.get_device(device_id)
        if not device or device.status != AndroidDeviceStatus.RUNNING:
            return False

        return await self.adb_client.tap(device.adb_serial, x, y)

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
        device = await self.get_device(device_id)
        if not device or device.status != AndroidDeviceStatus.RUNNING:
            return False

        return await self.adb_client.swipe(
            device.adb_serial, x1, y1, x2, y2, duration_ms
        )

    async def input_text(self, device_id: str, text: str) -> bool:
        """输入文本"""
        device = await self.get_device(device_id)
        if not device or device.status != AndroidDeviceStatus.RUNNING:
            return False

        return await self.adb_client.input_text(device.adb_serial, text)

    async def key_event(self, device_id: str, keycode: int) -> bool:
        """发送按键事件"""
        device = await self.get_device(device_id)
        if not device or device.status != AndroidDeviceStatus.RUNNING:
            return False

        return await self.adb_client.key_event(device.adb_serial, keycode)

    async def screencap(self, device_id: str) -> Optional[bytes]:
        """截取屏幕"""
        device = await self.get_device(device_id)
        if not device or device.status != AndroidDeviceStatus.RUNNING:
            return None

        return await self.adb_client.screencap(device.adb_serial)

    async def shell(
        self,
        device_id: str,
        command: str,
        timeout: int = 30,
    ) -> tuple[int, str]:
        """执行 Shell 命令"""
        device = await self.get_device(device_id)
        if not device or device.status != AndroidDeviceStatus.RUNNING:
            return -1, "Device not running"

        return await self.adb_client.shell(device.adb_serial, command, timeout)

    # ========== 备份恢复 ==========

    async def create_backup(
        self,
        device_id: str,
        timeout: int = 600,
    ) -> Optional[bytes]:
        """
        创建设备备份

        对于 redroid 容器，使用数据分区备份方式
        返回 tar.gz 格式的备份数据

        Args:
            device_id: 设备 ID
            timeout: 超时时间 (秒)

        Returns:
            备份数据 (bytes) 或 None
        """
        device = await self.get_device(device_id)
        if not device:
            logger.error(f"Device not found: {device_id}")
            return None

        if device.status != AndroidDeviceStatus.RUNNING:
            logger.error(f"Device not running: {device_id}, status: {device.status}")
            return None

        logger.info(f"Creating backup for device {device_id}")

        try:
            # 使用数据分区备份方式 (适用于 redroid 容器)
            backup_data = await self.adb_client.backup_data_partition(
                device.adb_serial,
                timeout=timeout,
            )

            if backup_data:
                logger.info(f"Backup created for device {device_id}, size: {len(backup_data)} bytes")
            else:
                logger.warning(f"Backup returned empty data for device {device_id}")

            return backup_data

        except Exception as e:
            logger.error(f"Failed to create backup for device {device_id}: {e}")
            return None

    async def restore_backup(
        self,
        device_id: str,
        backup_data: bytes,
        timeout: int = 600,
    ) -> bool:
        """
        恢复设备备份

        对于 redroid 容器，使用数据分区恢复方式
        接受 tar.gz 格式的备份数据

        Args:
            device_id: 设备 ID
            backup_data: 备份数据 (tar.gz 格式)
            timeout: 超时时间 (秒)

        Returns:
            是否成功
        """
        device = await self.get_device(device_id)
        if not device:
            logger.error(f"Device not found: {device_id}")
            return False

        if device.status != AndroidDeviceStatus.RUNNING:
            logger.error(f"Device not running: {device_id}, status: {device.status}")
            return False

        if not backup_data:
            logger.error(f"Empty backup data for device {device_id}")
            return False

        logger.info(f"Restoring backup for device {device_id}, size: {len(backup_data)} bytes")

        try:
            # 使用数据分区恢复方式 (适用于 redroid 容器)
            success = await self.adb_client.restore_data_partition(
                device.adb_serial,
                backup_data,
                timeout=timeout,
            )

            if success:
                logger.info(f"Backup restored successfully for device {device_id}")

                # 重启设备以应用更改
                logger.info(f"Rebooting device {device_id} to apply restore...")
                await self.adb_client.reboot(device.adb_serial)

                # 等待设备重启
                await asyncio.sleep(10)

                # 重新连接 ADB
                for attempt in range(30):
                    if await self.adb_client.connect(
                        device.adb_serial.split(":")[0],
                        int(device.adb_serial.split(":")[1]) if ":" in device.adb_serial else 5555
                    ):
                        logger.info(f"Device {device_id} reconnected after restore")
                        break
                    await asyncio.sleep(2)
                else:
                    logger.warning(f"Device {device_id} did not reconnect after restore")
            else:
                logger.error(f"Failed to restore backup for device {device_id}")

            return success

        except Exception as e:
            logger.error(f"Failed to restore backup for device {device_id}: {e}")
            return False


# 单例实例
_android_manager: Optional[AndroidContainerManager] = None


def get_android_manager() -> AndroidContainerManager:
    """获取 Android 容器管理器单例"""
    global _android_manager
    if _android_manager is None:
        _android_manager = AndroidContainerManager()
    return _android_manager
