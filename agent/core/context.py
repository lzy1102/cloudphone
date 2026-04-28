from typing import Optional, TYPE_CHECKING

if TYPE_CHECKING:
    from core.nats_client import NatsClient
    from core.device_manager import DeviceManager
    from control.input import InputManager
    from stream.stream_client import StreamServerClient


class AgentContext:
    def __init__(
        self,
        message_bus: "NatsClient",
        device_manager: "DeviceManager",
        input_manager: Optional["InputManager"] = None,
        stream_client: Optional["StreamServerClient"] = None,
    ):
        self.message_bus = message_bus
        self.device_manager = device_manager
        self.input_manager = input_manager
        self.stream_client = stream_client


_context: Optional[AgentContext] = None


def init_context(
    message_bus: "NatsClient",
    device_manager: "DeviceManager",
    input_manager: Optional["InputManager"] = None,
    stream_client: Optional["StreamServerClient"] = None,
) -> AgentContext:
    global _context
    _context = AgentContext(
        message_bus=message_bus,
        device_manager=device_manager,
        input_manager=input_manager,
        stream_client=stream_client,
    )
    return _context


def get_context() -> AgentContext:
    if _context is None:
        raise RuntimeError("AgentContext not initialized. Call init_context() first.")
    return _context
