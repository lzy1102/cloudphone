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
        security_opt: Optional[List[str]] = None,
        entrypoint: Optional[str] = None,
        stdin_open: bool = False,
        tty: bool = False,
        gpus: Optional[str] = None,
        pids_limit: Optional[int] = None,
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
    async def pause_container(self, container_id: str) -> bool:
        """暂停容器（冻结进程）"""
        pass

    @abstractmethod
    async def unpause_container(self, container_id: str) -> bool:
        """恢复暂停的容器"""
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

    @abstractmethod
    async def export_container(
        self,
        container_id: str,
        timeout: int = 600,
    ) -> Optional[bytes]:
        """导出容器文件系统为 tar.gz 格式

        Args:
            container_id: 容器ID
            timeout: 超时时间 (秒)

        Returns:
            tar 格式的文件系统数据或 None
        """
        pass

    @abstractmethod
    async def import_container(
        self,
        container_id: str,
        data: bytes,
        timeout: int = 600,
    ) -> bool:
        """导入 tar 格式的文件系统到容器

        注意：容器必须是停止状态

        Args:
            container_id: 目标容器ID
            data: tar 格式的文件系统数据
            timeout: 超时时间 (秒)

        Returns:
            是否成功
        """
        pass

    @abstractmethod
    async def commit_container(
        self,
        container_id: str,
        image_name: str,
        message: str = "",
        timeout: int = 300,
    ) -> bool:
        """将容器提交为镜像

        Args:
            container_id: 容器ID
            image_name: 目标镜像名称
            message: 提交信息
            timeout: 超时时间 (秒)

        Returns:
            是否成功
        """
        pass

    @abstractmethod
    async def save_image(
        self,
        image_name: str,
        output_path: str,
        timeout: int = 600,
    ) -> bool:
        """将镜像保存为 tar 文件

        Args:
            image_name: 镜像名称
            output_path: 输出文件路径
            timeout: 超时时间 (秒)

        Returns:
            是否成功
        """
        pass

    @abstractmethod
    async def load_image(
        self,
        input_path: str,
        timeout: int = 600,
    ) -> Optional[str]:
        """从 tar 文件加载镜像

        Args:
            input_path: 输入文件路径
            timeout: 超时时间 (秒)

        Returns:
            加载的镜像名称，失败返回 None
        """
        pass

    @abstractmethod
    async def remove_image(
        self,
        image_name: str,
        force: bool = False,
        timeout: int = 60,
    ) -> bool:
        """删除镜像

        Args:
            image_name: 镜像名称
            force: 是否强制删除
            timeout: 超时时间 (秒)

        Returns:
            是否成功
        """
        pass

    @abstractmethod
    async def get_image_size(
        self,
        image_name: str,
        timeout: int = 30,
    ) -> Optional[int]:
        """获取镜像大小

        Args:
            image_name: 镜像名称
            timeout: 超时时间 (秒)

        Returns:
            镜像大小 (字节)，失败返回 None
        """
        pass

    @abstractmethod
    async def copy_to_container(
        self,
        container_id: str,
        src_path: str,
        dest_path: str,
        timeout: int = 60,
    ) -> bool:
        """复制文件到容器

        Args:
            container_id: 容器ID
            src_path: 源文件路径 (宿主机)
            dest_path: 目标路径 (容器内)

        Returns:
            是否成功
        """
        pass

    @abstractmethod
    async def copy_from_container(
        self,
        container_id: str,
        src_path: str,
        dest_path: str,
        timeout: int = 60,
    ) -> bool:
        """从容器复制文件

        Args:
            container_id: 容器ID
            src_path: 源路径 (容器内)
            dest_path: 目标路径 (宿主机)

        Returns:
            是否成功
        """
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
        security_opt: Optional[List[str]] = None,
        entrypoint: Optional[str] = None,
        stdin_open: bool = False,
        tty: bool = False,
        gpus: Optional[str] = None,
        pids_limit: Optional[int] = None,
    ) -> str:
        """创建容器"""
        args = ["create"]

        # 名称
        args.extend(["--name", name])

        # Entrypoint 覆盖
        if entrypoint:
            args.extend(["--entrypoint", entrypoint])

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
            logger.info(f"Creating container with network: {network}")

        # 特权模式
        if privileged:
            args.append("--privileged")

        # 交互模式
        if stdin_open:
            args.append("-i")
        if tty:
            args.append("-t")

        # 安全选项
        if security_opt:
            for opt in security_opt:
                args.extend(["--security-opt", opt])

        # 设备
        if devices:
            for device in devices:
                args.extend(["--device", device])

        # GPU 支持 (nvidia-container-toolkit)
        if gpus:
            args.extend(["--gpus", gpus])

        # 添加 Linux capabilities
        if cap_add:
            for cap in cap_add:
                args.extend(["--cap-add", cap])

        # pids 上限：防止单设备 fork 炸弹拖垮宿主机
        if pids_limit:
            args.extend(["--pids-limit", str(pids_limit)])

        # 镜像
        args.append(image)

        # 命令
        if command:
            args.extend(command)

        logger.info(f"[DOCKER] docker {' '.join(args)}")

        exit_code, stdout, stderr = await self._run_command(args, timeout=120)

        if exit_code != 0:
            raise RuntimeError(f"Failed to create container: {stderr}")

        container_id = stdout.strip()
        logger.info(f"Container created: {container_id[:12]}")

        # 记录容器网络信息
        networks = await self.get_container_networks(container_id)
        if networks:
            logger.info(f"Container {container_id[:12]} connected to networks: {networks}")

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

    async def pause_container(self, container_id: str) -> bool:
        """暂停容器（冻结进程，用于备份等操作）

        Args:
            container_id: 容器ID

        Returns:
            是否成功
        """
        exit_code, _, stderr = await self._run_command(
            ["pause", container_id],
            timeout=30
        )

        if exit_code != 0:
            logger.warning(f"Failed to pause container: {stderr}")
            return False

        logger.info(f"Container paused: {container_id[:12]}")
        return True

    async def unpause_container(self, container_id: str) -> bool:
        """恢复暂停的容器

        Args:
            container_id: 容器ID

        Returns:
            是否成功
        """
        exit_code, _, stderr = await self._run_command(
            ["unpause", container_id],
            timeout=30
        )

        if exit_code != 0:
            logger.warning(f"Failed to unpause container: {stderr}")
            return False

        logger.info(f"Container unpaused: {container_id[:12]}")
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

            # 解析内存 — 支持 Docker 二进制单位 (B, KiB, MiB, GiB, TiB) 和十进制单位 (KB, MB, GB)
            def parse_size(size_str: str) -> int:
                size_str = size_str.strip()
                # 移除可能的空格和尾部字符
                upper = size_str.upper()
                # Docker 使用二进制后缀：Ki, Mi, Gi, Ti
                if upper.endswith("KIB"):
                    return int(float(size_str[:-3]) * 1024)
                elif upper.endswith("MIB"):
                    return int(float(size_str[:-3]) * 1024**2)
                elif upper.endswith("GIB"):
                    return int(float(size_str[:-3]) * 1024**3)
                elif upper.endswith("TIB"):
                    return int(float(size_str[:-3]) * 1024**4)
                # 兼容旧格式：K, M, G, T
                multipliers = {"B": 1, "K": 1024, "M": 1024**2, "G": 1024**3, "T": 1024**4}
                for suffix, mult in multipliers.items():
                    if size_str.upper().endswith(suffix):
                        return int(float(size_str[:-1]) * mult)
                # 纯数字（字节）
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

    async def get_container_networks(self, container_id: str) -> Dict[str, str]:
        """获取容器连接的网络及其 IP 地址

        Args:
            container_id: 容器 ID 或名称

        Returns:
            Dict[network_name, ip_address]
        """
        exit_code, stdout, stderr = await self._run_command(
            ["inspect", "--format", "{{json .NetworkSettings.Networks}}", container_id],
            timeout=10
        )

        if exit_code != 0:
            logger.warning(f"Failed to get container networks: {stderr}")
            return {}

        try:
            networks = json.loads(stdout.strip())
            result = {}
            for network_name, network_data in networks.items():
                ip = network_data.get("IPAddress", "")
                if ip:
                    result[network_name] = ip
            logger.debug(f"Container {container_id[:12]} networks: {result}")
            return result
        except Exception as e:
            logger.error(f"Failed to parse container networks: {e}")
            return {}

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

                # 安全处理 labels - 可能是 dict, str, 或 None
                # Docker ps --format json 返回 Labels 为逗号分隔的字符串
                # 格式: "key1=value1,key2=value2"
                raw_labels = data.get("Labels", {})
                if isinstance(raw_labels, dict):
                    labels = raw_labels
                elif isinstance(raw_labels, str):
                    # 尝试解析 JSON 字符串
                    try:
                        parsed = json.loads(raw_labels)
                        if isinstance(parsed, dict):
                            labels = parsed
                        else:
                            # 不是 JSON，尝试逗号分隔格式
                            labels = {}
                    except json.JSONDecodeError:
                        # 解析逗号分隔的 key=value 格式
                        labels = {}
                        if raw_labels:
                            for pair in raw_labels.split(","):
                                if "=" in pair:
                                    key, value = pair.split("=", 1)
                                    labels[key.strip()] = value.strip()
                else:
                    labels = {}

                # 解析端口映射
                # 格式: "0.0.0.0:5556->5555/tcp, [::]:5556->5555/tcp"
                ports = {}
                raw_ports = data.get("Ports", "")
                if raw_ports:
                    for mapping in raw_ports.split(", "):
                        if "->" in mapping:
                            # 只取 IPv4 映射，跳过 [::] IPv6 重复项
                            if mapping.startswith("["):
                                continue
                            try:
                                host_part, container_part = mapping.split("->")
                                host_port = int(host_part.split(":")[-1])
                                # container_part 格式: "5555/tcp"
                                ports[container_part] = host_port
                            except (ValueError, IndexError):
                                pass

                containers.append(ContainerInfo(
                    id=data["ID"],
                    name=data["Names"],
                    status=status,
                    image=data.get("Image", ""),
                    created=datetime.now(),  # 简化处理
                    labels=labels,
                    ports=ports,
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

    async def export_container(
        self,
        container_id: str,
        timeout: int = 600,
    ) -> Optional[bytes]:
        """导出容器文件系统为 tar 格式

        Args:
            container_id: 容器ID
            timeout: 超时时间 (秒)

        Returns:
            tar 格式的文件系统数据或 None
        """
        logger.info(f"Exporting container: {container_id}")

        try:
            # 使用 docker export 命令导出容器文件系统
            process = await asyncio.create_subprocess_exec(
                self.binary, "export", container_id,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )

            stdout, stderr = await asyncio.wait_for(
                process.communicate(),
                timeout=timeout
            )

            if process.returncode == 0 and stdout:
                logger.info(f"Container exported, size: {len(stdout)} bytes")
                return stdout
            else:
                err_msg = stderr.decode() if stderr else "Unknown error"
                logger.error(f"Failed to export container: {err_msg}")
                return None

        except asyncio.TimeoutError:
            logger.error(f"Container export timed out after {timeout}s")
            return None
        except Exception as e:
            logger.error(f"Container export error: {e}")
            return None

    async def import_container(
        self,
        container_id: str,
        data: bytes,
        timeout: int = 600,
    ) -> bool:
        """导入 tar 格式的文件系统到容器

        注意：docker import 会创建新镜像，不会直接修改运行中的容器
        对于还原，建议使用 cp 方式或重建容器

        Args:
            container_id: 目标容器ID (未使用，保留接口兼容)
            data: tar 格式的文件系统数据
            timeout: 超时时间 (秒)

        Returns:
            是否成功
        """
        logger.info(f"Importing container data, size: {len(data)} bytes")

        try:
            # 使用 docker import 从 tar 创建新镜像
            process = await asyncio.create_subprocess_exec(
                self.binary, "import", "-", f"cloudphone-backup:{container_id}",
                stdin=asyncio.subprocess.PIPE,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )

            stdout, stderr = await asyncio.wait_for(
                process.communicate(input=data),
                timeout=timeout
            )

            if process.returncode == 0:
                logger.info(f"Container data imported as image: cloudphone-backup:{container_id}")
                return True
            else:
                err_msg = stderr.decode() if stderr else "Unknown error"
                logger.error(f"Failed to import container: {err_msg}")
                return False

        except asyncio.TimeoutError:
            logger.error(f"Container import timed out after {timeout}s")
            return False
        except Exception as e:
            logger.error(f"Container import error: {e}")
            return False

    async def commit_container(
        self,
        container_id: str,
        image_name: str,
        message: str = "",
        timeout: int = 300,
    ) -> bool:
        """将容器提交为镜像

        docker commit 会自动 pause 容器，保证数据一致性

        Args:
            container_id: 容器ID
            image_name: 目标镜像名称 (如 cloudphone-backup:device_xxx)
            message: 提交信息
            timeout: 超时时间 (秒)

        Returns:
            是否成功
        """
        logger.info(f"Committing container {container_id[:12]} to image {image_name}")

        args = ["commit"]
        if message:
            args.extend(["-m", message])
        args.extend([container_id, image_name])

        exit_code, stdout, stderr = await self._run_command(args, timeout=timeout)

        if exit_code == 0:
            image_id = stdout.strip() if stdout else ""
            logger.info(f"Container committed, image ID: {image_id[:12] if image_id else 'unknown'}")
            return True
        else:
            logger.error(f"Failed to commit container: {stderr}")
            return False

    async def save_image(
        self,
        image_name: str,
        output_path: str,
        timeout: int = 600,
    ) -> bool:
        """将镜像保存为 tar 文件

        Args:
            image_name: 镜像名称
            output_path: 输出文件路径
            timeout: 超时时间 (秒)

        Returns:
            是否成功
        """
        logger.info(f"Saving image {image_name} to {output_path}")

        args = ["save", "-o", output_path, image_name]

        exit_code, stdout, stderr = await self._run_command(args, timeout=timeout)

        if exit_code == 0:
            import os
            if os.path.exists(output_path):
                size = os.path.getsize(output_path)
                logger.info(f"Image saved, size: {size / (1024*1024):.2f} MB")
                return True
            else:
                logger.error(f"Image save succeeded but file not found: {output_path}")
                return False
        else:
            logger.error(f"Failed to save image: {stderr}")
            return False

    async def load_image(
        self,
        input_path: str,
        timeout: int = 600,
    ) -> Optional[str]:
        """从 tar 文件加载镜像

        Args:
            input_path: 输入文件路径
            timeout: 超时时间 (秒)

        Returns:
            加载的镜像名称，失败返回 None
        """
        logger.info(f"Loading image from {input_path}")

        args = ["load", "-i", input_path]

        exit_code, stdout, stderr = await self._run_command(args, timeout=timeout)

        if exit_code == 0:
            output = stdout.strip() if stdout else ""
            logger.info(f"Image loaded: {output}")

            if "Loaded image:" in output:
                image_name = output.split("Loaded image:")[-1].strip()
                return image_name
            elif "Loaded image ID:" in output:
                image_id = output.split("Loaded image ID:")[-1].strip()
                return image_id
            return output
        else:
            logger.error(f"Failed to load image: {stderr}")
            return None

    async def remove_image(
        self,
        image_name: str,
        force: bool = False,
        timeout: int = 60,
    ) -> bool:
        """删除镜像

        Args:
            image_name: 镜像名称
            force: 是否强制删除
            timeout: 超时时间 (秒)

        Returns:
            是否成功
        """
        logger.info(f"Removing image {image_name}")

        args = ["rmi"]
        if force:
            args.append("-f")
        args.append(image_name)

        exit_code, stdout, stderr = await self._run_command(args, timeout=timeout)

        if exit_code == 0:
            logger.info(f"Image removed: {image_name}")
            return True
        else:
            logger.warning(f"Failed to remove image {image_name}: {stderr}")
            return False

    async def get_image_size(
        self,
        image_name: str,
        timeout: int = 30,
    ) -> Optional[int]:
        """获取镜像大小

        Args:
            image_name: 镜像名称
            timeout: 超时时间 (秒)

        Returns:
            镜像大小 (字节)，失败返回 None
        """
        args = ["image", "inspect", "--format", "{{.Size}}", image_name]

        exit_code, stdout, stderr = await self._run_command(args, timeout=timeout)

        if exit_code == 0 and stdout:
            try:
                return int(stdout.strip())
            except ValueError:
                return None
        return None

    async def copy_to_container(
        self,
        container_id: str,
        src_path: str,
        dest_path: str,
        timeout: int = 60,
    ) -> bool:
        """复制文件到容器

        Args:
            container_id: 容器ID
            src_path: 源文件路径 (宿主机)
            dest_path: 目标路径 (容器内，格式: container:path)

        Returns:
            是否成功
        """
        logger.info(f"Copying {src_path} to {container_id}:{dest_path}")

        exit_code, _, stderr = await self._run_command(
            ["cp", src_path, f"{container_id}:{dest_path}"],
            timeout=timeout
        )

        if exit_code != 0:
            logger.error(f"Failed to copy to container: {stderr}")
            return False

        return True

    async def copy_from_container(
        self,
        container_id: str,
        src_path: str,
        dest_path: str,
        timeout: int = 60,
    ) -> bool:
        """从容器复制文件

        Args:
            container_id: 容器ID
            src_path: 源路径 (容器内)
            dest_path: 目标路径 (宿主机)

        Returns:
            是否成功
        """
        logger.info(f"Copying {container_id}:{src_path} to {dest_path}")

        exit_code, _, stderr = await self._run_command(
            ["cp", f"{container_id}:{src_path}", dest_path],
            timeout=timeout
        )

        if exit_code != 0:
            logger.error(f"Failed to copy from container: {stderr}")
            return False

        return True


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
