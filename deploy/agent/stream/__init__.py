"""
Stream 模块
支持 WebSocket 和 WebRTC 两种视频传输方式
自动选择最佳方案
"""
from stream.video import StreamManager, VideoStream, get_stream_manager, stream_manager
from stream.scrcpy import (
    ScrcpyClient,
    ScrcpyConfig,
    ScrcpyManager,
    ScrcpyCodec,
    VideoFrame,
    get_scrcpy_manager,
)
from stream.scrcpy_control import (
    ScrcpyControlProtocol,
    ControlMessage,
    KeyCodeMessage,
    TextMessage,
    TouchMessage,
    ScrollMessage,
    KeyEventAction,
    TouchAction,
    AndroidKeyCode,
    MetaState,
)

# WebRTC 支持
try:
    from stream.webrtc_handler import (
        WebRTCStreamManager,
        WebRTCConfig,
        webrtc_manager,
        WEBRTC_AVAILABLE,
    )
except ImportError:
    WEBRTC_AVAILABLE = False

# 统一流管理器
from stream.unified_stream import (
    UnifiedStreamManager,
    UnifiedStreamConfig,
    StreamProtocol,
    unified_manager,
)

# Stream Server 客户端
from stream.stream_client import (
    StreamServerClient,
    StreamConnection,
    stream_client,
)

__all__ = [
    "VideoStream",
    "StreamManager",
    "stream_manager",
    "get_stream_manager",
    "ScrcpyClient",
    "ScrcpyConfig",
    "ScrcpyManager",
    "ScrcpyCodec",
    "VideoFrame",
    "get_scrcpy_manager",
    # Control protocol
    "ScrcpyControlProtocol",
    "ControlMessage",
    "KeyCodeMessage",
    "TextMessage",
    "TouchMessage",
    "ScrollMessage",
    "KeyEventAction",
    "TouchAction",
    "AndroidKeyCode",
    "MetaState",
    # WebRTC
    "WebRTCStreamManager",
    "WebRTCConfig",
    "webrtc_manager",
    "WEBRTC_AVAILABLE",
    # Unified stream
    "UnifiedStreamManager",
    "UnifiedStreamConfig",
    "StreamProtocol",
    "unified_manager",
    # Stream Server client
    "StreamServerClient",
    "StreamConnection",
    "stream_client",
]
