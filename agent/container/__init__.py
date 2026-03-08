"""
容器管理模块
提供 Docker/Podman 容器运行时抽象和 Android 设备管理
"""
from .runtime import (
    ContainerRuntime,
    ContainerInfo,
    ContainerStats,
    ContainerStatus,
    DockerRuntime,
    PodmanRuntime,
    get_container_runtime,
)
from .port_manager import (
    PortManager,
    PortType,
    PortAllocation,
    get_port_manager,
)
from .adb_client import (
    ADBClient,
    DeviceInfo,
    DeviceState,
    ScreenInfo,
    get_adb_client,
)
from .android_manager import (
    AndroidContainerManager,
    AndroidDeviceConfig,
    AndroidDeviceInfo,
    AndroidDeviceStatus,
    get_android_manager,
)

__all__ = [
    # Runtime
    "ContainerRuntime",
    "ContainerInfo",
    "ContainerStats",
    "ContainerStatus",
    "DockerRuntime",
    "PodmanRuntime",
    "get_container_runtime",
    # Port Manager
    "PortManager",
    "PortType",
    "PortAllocation",
    "get_port_manager",
    # ADB Client
    "ADBClient",
    "DeviceInfo",
    "DeviceState",
    "ScreenInfo",
    "get_adb_client",
    # Android Manager
    "AndroidContainerManager",
    "AndroidDeviceConfig",
    "AndroidDeviceInfo",
    "AndroidDeviceStatus",
    "get_android_manager",
]
