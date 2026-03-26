"""
iOS Agent Module

iOS 设备管理模块，在 Apple Silicon Mac 上运行
"""

from .vm_client import iOSVMClient, VMInfo, VMStatus, Resolution, TouchEvent, KeyEvent, KeyCode
from .device_manager import iOSDeviceManager, iOSDevice, DeviceStatus
from .stream import iOSStreamManager, iOSStreamSource, StreamConfig
from .nats_handler import iOSAgentNATSHandler

__all__ = [
    # VM Client
    "iOSVMClient",
    "VMInfo",
    "VMStatus",
    "Resolution",
    "TouchEvent",
    "KeyEvent",
    "KeyCode",
    # Device Manager
    "iOSDeviceManager",
    "iOSDevice",
    "DeviceStatus",
    # Stream
    "iOSStreamManager",
    "iOSStreamSource",
    "StreamConfig",
    # NATS Handler
    "iOSAgentNATSHandler",
]
