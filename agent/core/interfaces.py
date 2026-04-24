"""
核心接口定义

使用 Python Protocol 定义抽象接口，实现面向接口编程。
所有核心组件应依赖这些接口而非具体实现，便于：
- 单元测试时注入 mock
- 替换具体实现（如 iOS Agent）
- 解耦模块间依赖
"""
from typing import Any, Callable, Dict, List, Optional, Protocol, runtime_checkable

from core.device_manager import Device, DeviceConfig, DeviceStatus


@runtime_checkable
class MessageBus(Protocol):
    """消息总线接口 - Agent 的唯一通信通道"""

    async def connect(self) -> None: ...

    async def disconnect(self) -> None: ...

    async def publish_jetstream(self, subject: str, data: Dict[str, Any]) -> None: ...

    async def publish_event(self, event_type: str, data: Dict[str, Any]) -> None: ...

    async def request(
        self, subject: str, data: Dict[str, Any], timeout: float = 5.0
    ) -> Optional[Dict[str, Any]]: ...

    async def subscribe_commands(
        self, agent_id: str, handler: Callable
    ) -> None: ...

    async def register_agent(self, info: Dict[str, Any]) -> None: ...

    async def unregister_agent(self, agent_id: str) -> None: ...

    async def send_heartbeat(
        self,
        agent_id: str,
        device_count: int,
        running_count: int,
        resources: Optional[Dict[str, Any]] = None,
    ) -> None: ...


@runtime_checkable
class DeviceLifecycleManager(Protocol):
    """设备生命周期管理接口 - 设备的创建/启动/停止/删除"""

    async def create_device(self, data: Dict[str, Any]) -> Device: ...

    async def start_device(self, device_id: str) -> Device: ...

    async def stop_device(self, device_id: str) -> Device: ...

    async def delete_device(self, device_id: str) -> None: ...

    async def restart_device(self, device_id: str) -> Device: ...


@runtime_checkable
class InputController(Protocol):
    """输入控制接口 - 触摸/按键/文本输入"""

    async def tap(self, device_id: str, x: int, y: int) -> bool: ...

    async def swipe(
        self,
        device_id: str,
        x1: int,
        y1: int,
        x2: int,
        y2: int,
        duration_ms: int = 300,
    ) -> bool: ...

    async def key_event(self, device_id: str, keycode: int) -> bool: ...

    async def input_text(self, device_id: str, text: str) -> bool: ...

    async def long_press(
        self, device_id: str, x: int, y: int, duration_ms: int = 500
    ) -> bool: ...

    async def scroll(
        self, device_id: str, x: int, y: int, dx: float, dy: float
    ) -> bool: ...

    async def pinch(
        self,
        device_id: str,
        center_x: int,
        center_y: int,
        start_distance: float,
        end_distance: float,
        duration_ms: int = 300,
    ) -> bool: ...


@runtime_checkable
class StreamProvider(Protocol):
    """流媒体提供者接口 - 视频推流"""

    async def start_stream(
        self,
        device_id: str,
        stream_url: str,
        session_key: str,
        fps: int = 30,
        bitrate: int = 4000000,
    ) -> None: ...

    async def stop_stream(self, device_id: str) -> None: ...


@runtime_checkable
class DeviceRepository(Protocol):
    """设备仓库接口 - 设备状态存储和查询"""

    async def get_device(self, device_id: str) -> Optional[Device]: ...

    async def list_devices(self, user_id: Optional[str] = None) -> List[Device]: ...

    async def get_running_count(self) -> int: ...
