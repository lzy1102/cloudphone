"""
容器运行时抽象层
支持 Docker 和 Podman
"""
import asyncio
import json
import shutil
from abc import ABC, abstractmethod
from typing import Any, Dict, List, Optional, Tuple
from dataclasses import dataclass, field
from enum import Enum
from datetime import datetime

from loguru import logger


class ContainerStatus(str, Enum):
    """容器状态"""
    CREATED = "created"
    RUNNING = "running"
    PAUSED = "paused"
    STOPPED = "exited"
    DEAD = "dead"
    UNKNOWN = "unknown"


@dataclass
class ContainerInfo:
    """容器信息"""
    id: str
    name: str
    status: ContainerStatus
    image: str
    created: datetime
    ports: Dict[str, int] = field(default_factory=dict)
    ip_address: Optional[str] = None
    labels: Dict[str, str] = field(default_factory=dict)
    stats: Dict[str, Any] = field(default_factory=dict)


@dataclass
class ContainerStats:
    """容器资源统计"""
    cpu_percent: float = 0.0
    memory_usage: int = 0
    memory_limit: int = 0
    memory_percent: float = 0.0
    network_rx: int = 0
    network_tx: int = 0
    block_read: int = 0
    block_write: int = 0


class ContainerRuntime(ABC):
    """容器运行时抽象基类"""

    @abstractmethod
    async def is_available(self) -> bool:
        """检查运行时是否可用"""
        pass

    @abstractmethod
    async def create_container(
        self,
        name: str,
        image: str,
        command: Optional[List[str]] = None,
        environment: Optional[Dict[str, str]] = None,
        ports: Optional[Dict[str, int]] = None,
        volumes: Optional[Dict[str, str]] = None,
        cpu_quota: Optional[int] = None,
        memory_limit: Optional[int] = None,
        labels: Optional[Dict[str, str]] = None,
        network: Optional[str] = None,
        privileged: bool = False,
        devices: Optional[List[str]] = None,
        cap_add: Optional[List[str]] = None,
    ) -> str:
        """创建容器，返回容器ID"""
        pass

    @abstractmethod
    async def start_container(self, container_id: str) -> bool:
        """启动容器"""
        pass

    @abstractmethod
    async def stop_container(self, container_id: str, timeout: int = 10) -> bool:
        """停止容器"""
        pass

    @abstractmethod
    async def remove_container(self, container_id: str, force: bool = False) -> bool:
        """删除容器"""
        pass

    @abstractmethod
    async def get_container_info(self, container_id: str) -> Optional[ContainerInfo]:
        """获取容器信息"""
        pass

    @abstractmethod
    async def get_container_stats(self, container_id: str) -> Optional[ContainerStats]:
        """获取容器资源统计"""
        pass

    @abstractmethod
    async def list_containers(
        self,
        all: bool = False,
        filters: Optional[Dict[str, str]] = None,
    ) -> List[ContainerInfo]:
        """列出容器"""
        pass

    @abstractmethod
    async def pull_image(self, image: str) -> bool:
        """拉取镜像"""
        pass

    @abstractmethod
    async def image_exists(self, image: str) -> bool:
        """检查镜像是否存在"""
        pass

    @abstractmethod
    async def execute_in_container(
        self,
        container_id: str,
        command: List[str],
        timeout: int = 30,
    ) -> Tuple[int, str, str]:
        """在容器中执行命令，返回 (exit_code, stdout, stderr)"""
        pass


class DockerRuntime(ContainerRuntime):
    """Docker 运行时实现"""

    def __init__(self, binary: str = "docker"):
        self.binary = binary
        self._available: Optional[bool] = None

    async def _run_command(
        self,
        args: List[str],
        timeout: int = 60,
        input_data: Optional[str] = None,
    ) -> Tuple[int, str, str]:
        """运行命令"""
        cmd = [self.binary] + args
        logger.debug(f"Running command: {' '.join(cmd)}")

        try:
            process = await asyncio.create_subprocess_exec(
                *cmd,
                stdin=asyncio.subprocess.PIPE if input_data else None,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )

            stdout, stderr = await asyncio.wait_for(
                process.communicate(input=input_data.encode() if input_data else None),
                timeout=timeout
            )

            return (
                process.returncode or 0,
                stdout.decode('utf-8', errors='replace'),
                stderr.decode('utf-8', errors='replace')
            )
        except asyncio.TimeoutError:
            process.kill()
            raise TimeoutError(f"Command timed out: {' '.join(cmd)}")
        except FileNotFoundError:
            raise RuntimeError(f"Binary not found: {self.binary}")

    async def is_available(self) -> bool:
        """检查 Docker 是否可用"""
        if self._available is not None:
            return self._available

        try:
            exit_code, _, _ = await self._run_command(["--version"], timeout=5)
            self._available = exit_code == 0
        except Exception as e:
            logger.warning(f"Docker not available: {e}")
            self._available = False

        return self._available

    async def create_container(
        self,
        name: str,
        image: str,
        command: Optional[List[str]] = None,
        environment: Optional[Dict[str, str]] = None,
        ports: Optional[Dict[str, int]] = None,
        volumes: Optional[Dict[str, str]] = None,
        cpu_quota: Optional[int] = None,
        memory_limit: Optional[int] = None,
        labels: Optional[Dict[str, str]] = None,
        network: Optional[str] = None,
        privileged: bool = False,
        devices: Optional[List[str]] = None,
        cap_add: Optional[List[str]] = None,
    ) -> str:
        """创建容器"""
        args = ["create"]

        # 名称
        args.extend(["--name", name])

        # 环境变量
        if environment:
            for key, value in environment.items():
                args.extend(["-e", f"{key}={value}"])

        # 端口映射
        if ports:
            for container_port, host_port in ports.items():
                args.extend(["-p", f"{host_port}:{container_port}"])

        # 卷挂载
        if volumes:
            for host_path, container_path in volumes.items():
                args.extend(["-v", f"{host_path}:{container_path}"])

        # CPU 限制 (微秒/100ms)
        if cpu_quota:
            args.extend(["--cpu-quota", str(cpu_quota)])
            args.extend(["--cpu-period", "100000"])

        # 内存限制
        if memory_limit:
            args.extend(["-m", f"{memory_limit}m"])

        # 标签
        if labels:
            for key, value in labels.items():
                args.extend(["--label", f"{key}={value}"])

        # 网络
        if network:
            args.extend(["--network", network])

        # 特权模式
        if privileged:
            args.append("--privileged")

        # 设备
        if devices:
            for device in devices:
                args.extend(["--device", device])

        # 添加 Linux capabilities
        if cap_add:
            for cap in cap_add:
                args.extend(["--cap-add", cap])

        # 镜像
        args.append(image)

        # 命令
        if command:
            args.extend(command)

        exit_code, stdout, stderr = await self._run_command(args, timeout=120)

        if exit_code != 0:
            raise RuntimeError(f"Failed to create container: {stderr}")

        container_id = stdout.strip()
        logger.info(f"Container created: {container_id[:12]}")
        return container_id

    async def start_container(self, container_id: str) -> bool:
        """启动容器"""
        exit_code, _, stderr = await self._run_command(
            ["start", container_id],
            timeout=30
        )

        if exit_code != 0:
            raise RuntimeError(f"Failed to start container: {stderr}")

        logger.info(f"Container started: {container_id[:12]}")
        return True

    async def stop_container(self, container_id: str, timeout: int = 10) -> bool:
        """停止容器"""
        exit_code, _, stderr = await self._run_command(
            ["stop", "-t", str(timeout), container_id],
            timeout=timeout + 10
        )

        if exit_code != 0:
            logger.warning(f"Failed to stop container: {stderr}")
            return False

        logger.info(f"Container stopped: {container_id[:12]}")
        return True

    async def remove_container(self, container_id: str, force: bool = False) -> bool:
        """删除容器"""
        args = ["rm"]
        if force:
            args.append("-f")
        args.append(container_id)

        exit_code, _, stderr = await self._run_command(args, timeout=30)

        if exit_code != 0:
            logger.warning(f"Failed to remove container: {stderr}")
            return False

        logger.info(f"Container removed: {container_id[:12]}")
        return True

    async def get_container_info(self, container_id: str) -> Optional[ContainerInfo]:
        """获取容器信息"""
        exit_code, stdout, stderr = await self._run_command(
            ["inspect", "--format", "json", container_id],
            timeout=10
        )

        if exit_code != 0:
            return None

        try:
            data = json.loads(stdout)[0]
            state = data.get("State", {})

            status_map = {
                "created": ContainerStatus.CREATED,
                "running": ContainerStatus.RUNNING,
                "paused": ContainerStatus.PAUSED,
                "exited": ContainerStatus.STOPPED,
                "dead": ContainerStatus.DEAD,
            }

            status_str = state.get("Status", "unknown")
            status = status_map.get(status_str, ContainerStatus.UNKNOWN)

            # 解析端口映射
            ports = {}
            network_settings = data.get("NetworkSettings", {})
            port_bindings = network_settings.get("Ports", {})
            for container_port, bindings in port_bindings.items():
                if bindings:
                    ports[container_port] = int(bindings[0].get("HostPort", 0))

            return ContainerInfo(
                id=data["Id"],
                name=data["Name"].lstrip("/"),
                status=status,
                image=data.get("Config", {}).get("Image", ""),
                created=datetime.fromisoformat(data["Created"].replace("Z", "+00:00")),
                ports=ports,
                ip_address=network_settings.get("IPAddress"),
                labels=data.get("Config", {}).get("Labels", {}),
            )
        except Exception as e:
            logger.error(f"Failed to parse container info: {e}")
            return None

    async def get_container_stats(self, container_id: str) -> Optional[ContainerStats]:
        """获取容器资源统计"""
        exit_code, stdout, stderr = await self._run_command(
            ["stats", "--no-stream", "--format", "json", container_id],
            timeout=10
        )

        if exit_code != 0:
            return None

        try:
            data = json.loads(stdout)

            # 解析内存
            def parse_size(size_str: str) -> int:
                size_str = size_str.strip().upper()
                multipliers = {"B": 1, "K": 1024, "M": 1024**2, "G": 1024**3}
                for suffix, mult in multipliers.items():
                    if size_str.endswith(suffix):
                        return int(float(size_str[:-1]) * mult)
                return int(float(size_str))

            memory_usage = parse_size(data.get("MemUsage", "0B").split("/")[0].strip())

            # 解析 CPU 百分比
            cpu_str = data.get("CPUPerc", "0%").strip("%")
            cpu_percent = float(cpu_str)

            return ContainerStats(
                cpu_percent=cpu_percent,
                memory_usage=memory_usage,
                memory_percent=0.0,
                network_rx=0,
                network_tx=0,
            )
        except Exception as e:
            logger.error(f"Failed to parse container stats: {e}")
            return None

    async def list_containers(
        self,
        all: bool = False,
        filters: Optional[Dict[str, str]] = None,
    ) -> List[ContainerInfo]:
        """列出容器"""
        args = ["ps", "--format", "json"]
        if all:
            args.append("-a")

        if filters:
            for key, value in filters.items():
                args.extend(["--filter", f"{key}={value}"])

        exit_code, stdout, stderr = await self._run_command(args, timeout=30)

        if exit_code != 0:
            return []

        containers = []
        try:
            for line in stdout.strip().split("\n"):
                if not line:
                    continue
                data = json.loads(line)

                status_map = {
                    "created": ContainerStatus.CREATED,
                    "running": ContainerStatus.RUNNING,
                    "paused": ContainerStatus.PAUSED,
                    "exited": ContainerStatus.STOPPED,
                }
                status_str = data.get("State", "unknown")
                status = status_map.get(status_str, ContainerStatus.UNKNOWN)

                containers.append(ContainerInfo(
                    id=data["ID"],
                    name=data["Names"],
                    status=status,
                    image=data.get("Image", ""),
                    created=datetime.now(),  # 简化处理
                    labels=data.get("Labels", {}),
                ))
        except Exception as e:
            logger.error(f"Failed to parse container list: {e}")

        return containers

    async def pull_image(self, image: str) -> bool:
        """拉取镜像"""
        logger.info(f"Pulling image: {image}")

        exit_code, _, stderr = await self._run_command(
            ["pull", image],
            timeout=600  # 10分钟超时
        )

        if exit_code != 0:
            logger.error(f"Failed to pull image: {stderr}")
            return False

        logger.info(f"Image pulled: {image}")
        return True

    async def image_exists(self, image: str) -> bool:
        """检查镜像是否存在"""
        exit_code, _, _ = await self._run_command(
            ["image", "inspect", image],
            timeout=10
        )
        return exit_code == 0

    async def execute_in_container(
        self,
        container_id: str,
        command: List[str],
        timeout: int = 30,
    ) -> Tuple[int, str, str]:
        """在容器中执行命令"""
        args = ["exec", container_id] + command

        return await self._run_command(args, timeout=timeout)


class PodmanRuntime(DockerRuntime):
    """Podman 运行时实现 (与 Docker 兼容)"""

    def __init__(self):
        super().__init__(binary="podman")


def get_container_runtime() -> ContainerRuntime:
    """获取可用的容器运行时"""
    import asyncio

    # 优先使用 Docker
    docker = DockerRuntime()

    try:
        # 检查是否在事件循环中
        try:
            loop = asyncio.get_running_loop()
            # 在事件循环中，无法使用 run_until_complete，直接返回 docker
            logger.info("Using Docker runtime (default in async context)")
            return docker
        except RuntimeError:
            # 没有运行中的事件循环，可以创建新的
            loop = asyncio.new_event_loop()
            try:
                if loop.run_until_complete(docker.is_available()):
                    logger.info("Using Docker runtime")
                    return docker
            finally:
                loop.close()

        # 尝试 Podman
        podman = PodmanRuntime()
        loop = asyncio.new_event_loop()
        try:
            if loop.run_until_complete(podman.is_available()):
                logger.info("Using Podman runtime")
                return podman
        finally:
            loop.close()
    except Exception as e:
        logger.warning(f"Error detecting container runtime: {e}")

    logger.info("Using Docker runtime (default)")
    return docker  # 返回默认
