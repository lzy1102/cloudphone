"""
统一流管理器
支持 WebSocket 和 WebRTC 两种传输方式
自动选择最佳方案
"""
import asyncio
import json
import time
from dataclasses import dataclass, field
from typing import Dict, Optional, Any
from enum import Enum

from loguru import logger

from stream.websocket_handler import (
    VideoStreamManager as WSVideoStreamManager,
    InputEventHandler as WSInputEventHandler,
    FrameType,
)
from stream.webrtc_handler import (
    WebRTCStreamManager,
    WEBRTC_AVAILABLE,
)


class StreamProtocol(Enum):
    """流协议"""
    WEBSOCKET = "websocket"
    WEBRTC = "webrtc"
    AUTO = "auto"  # 自动选择
    HYBRID = "hybrid"  # 混合模式


@dataclass
class UnifiedStreamConfig:
    """统一流配置"""
    width: int = 720
    height: int = 1280
    fps: int = 30
    bitrate: int = 2000000
    codec: str = "h264"

    # WebRTC 专用配置 - 优先使用中国服务器
    ice_servers: list = field(default_factory=lambda: [
        # === 中国 STUN 服务器 ===
        {"urls": ["stun:stun.miwifi.com:3478"]},  # 小米/阿里云
        {"urls": ["stun:stun.messenger.mia.com:3478"]},  # 网易
        {"urls": ["stun:stun.callwithus.com:3478"]},  # 中国电信
        # === 全球 STUN 服务器 (回退) ===
        {"urls": ["stun:stun.l.google.com:19302"]},
        {"urls": ["stun:stun1.l.google.com:19302"]},
        {"urls": ["stun:stun2.l.google.com:19302"]},
        {"urls": ["stun:stun.cloudflare.com:3478"]},
        {"urls": ["stun:global.stun.twilio.com:3478"]},
    ])

    # 回退配置
    fallback_enabled: bool = True
    fallback_timeout: float = 5.0  # WebRTC 连接超时后自动切换到 WebSocket


class UnifiedStreamManager:
    """
    统一流管理器
    支持 WebSocket 和 WebRTC，自动选择最佳方案
    """

    def __init__(self, config: UnifiedStreamConfig = None):
        self.config = config or UnifiedStreamConfig()

        # 子管理器
        self.ws_manager = WSVideoStreamManager()
        self.webrtc_manager: Optional[WebRTCStreamManager] = None

        # 当前使用的协议
        self._active_protocol: Dict[str, StreamProtocol] = {}

        # 设备状态
        self._devices: Dict[str, dict] = {}

        # 输入处理器
        self._input_handler = WSInputEventHandler()

        # 初始化 WebRTC
        if WEBRTC_AVAILABLE:
            from stream.webrtc_handler import WebRTCConfig
            webrtc_config = WebRTCConfig(
                width=self.config.width,
                height=self.config.height,
                fps=self.config.fps,
                bitrate=self.config.bitrate,
                codec=self.config.codec,
                ice_servers=self.config.ice_servers,
            )
            self.webrtc_manager = WebRTCStreamManager(webrtc_config)
            self.webrtc_manager.set_input_handler(self._input_handler)

    async def start_stream(self, device_id: str, protocol: StreamProtocol = StreamProtocol.AUTO) -> StreamProtocol:
        """
        开始流

        Args:
            device_id: 设备 ID
            protocol: 流协议

        Returns:
            是否成功
        """
        if device_id in self._active_protocol:
            logger.warning(f"Stream already active for device {device_id}")
            return True

        # 自动选择协议
        if protocol == StreamProtocol.AUTO:
            protocol = await self._select_best_protocol(device_id)

        self._active_protocol[device_id] = protocol

        if protocol == StreamProtocol.WEBRTC and self.webrtc_manager:
            # 尝试 WebRTC
            try:
                await self.webrtc_manager.start_streaming(device_id)
                logger.info(f"Started WebRTC stream for device {device_id}")
                return True
            except Exception as e:
                logger.warning(f"WebRTC failed, falling back to WebSocket: {e}")
                if self.config.fallback_enabled:
                    protocol = StreamProtocol.WEBSOCKET
                    self._active_protocol[device_id] = protocol
                else:
                    return False

        # WebSocket
        if protocol == StreamProtocol.WEBSOCKET:
            await self.ws_manager.start_streaming(device_id)
            logger.info(f"Started WebSocket stream for device {device_id}")
            return True

        return False

    async def stop_stream(self, device_id: str):
        """停止流"""
        if device_id in self._active_protocol:
            protocol = self._active_protocol.pop(device_id)

            if protocol == StreamProtocol.WEBRTC and self.webrtc_manager:
                await self.webrtc_manager.stop_streaming(device_id)
            elif protocol == StreamProtocol.WEBSOCKET:
                await self.ws_manager.stop_streaming(device_id)

            logger.info(f"Stopped stream for device {device_id}")

    async def _select_best_protocol(self, device_id: str) -> StreamProtocol:
        """
        自动选择最佳协议

        优先级:
        1. WebRTC (如果可用) - 更低延迟
        2. WebSocket - 回退方案
        """
        if not WEBRTC_AVAILABLE or not self.webrtc_manager:
            return StreamProtocol.WEBSOCKET

        # 检查网络条件
        # 简化处理：优先使用 WebRTC
        return StreamProtocol.WEBRTC

    def get_active_protocol(self, device_id: str) -> Optional[StreamProtocol]:
        """获取设备当前使用的协议"""
        return self._active_protocol.get(device_id)

    async def add_viewer(self, device_id: str, viewer_id: str, user_id: str,
                          websocket = None) -> bool:
        """
        添加查看者

        Args:
            device_id: 设备 ID
            viewer_id: 查看者 ID
            user_id: 用户 ID
            websocket: WebSocket 连接 (可选)

        Returns:
            是否成功
        """
        protocol = self._active_protocol.get(device_id)

        if protocol == StreamProtocol.WEBRTC and self.webrtc_manager:
            # WebRTC 模式
            try:
                offer = await self.webrtc_manager.create_offer(device_id, user_id)
                return {"type": "webrtc", "offer": offer}
            except Exception as e:
                logger.error(f"Failed to create WebRTC offer: {e}")
                return {"type": "error", "message": str(e)}

        elif websocket:
            # WebSocket 模式
            from stream.websocket_handler import ViewerConnection
            viewer = ViewerConnection(
                viewer_id=viewer_id,
                user_id=user_id,
                websocket=websocket,
            )
            await self.ws_manager.add_viewer(device_id, viewer)
            return {"type": "websocket", "success": True}

        return {"type": "error", "message": "No available protocol"}

    async def handle_webrtc_answer(self, peer_id: str, sdp: str, sdp_type: str = "answer") -> bool:
        """处理 WebRTC Answer"""
        if not self.webrtc_manager:
            return False
        return await self.webrtc_manager.handle_answer(peer_id, sdp, sdp_type)

    async def handle_webrtc_ice(self, peer_id: str, candidate: dict) -> bool:
        """处理 WebRTC ICE Candidate"""
        if not self.webrtc_manager:
            return False
        return await self.webrtc_manager.add_ice_candidate(peer_id, candidate)

    async def push_frame(self, device_id: str, frame_data: bytes):
        """推送帧"""
        protocol = self._active_protocol.get(device_id)

        if protocol == StreamProtocol.WEBRTC and self.webrtc_manager:
            await self.webrtc_manager.push_frame(device_id, frame_data)
        elif protocol == StreamProtocol.WEBSOCKET:
            # WebSocket 需要编码
            encoded = await self.ws_manager._encode_frame(frame_data, FrameType.DELTA)
            self.ws_manager.device_screens[device_id] = encoded
            await self.ws_manager._broadcast_frame(device_id, encoded, FrameType.DELTA)

    async def handle_input(self, device_id: str, message: dict):
        """
        处理输入消息

        支持 WebSocket 和 WebRTC DataChannel
        """
        await self._input_handler.handle_touch_event(device_id, message)

    def get_stats(self, device_id: str = None) -> dict:
        """获取统计信息"""
        stats = {
            "websocket": self.ws_manager.get_stats(device_id) if device_id else {
                "total_devices": len(self.ws_manager.is_streaming),
            },
            "webrtc_available": WEBRTC_AVAILABLE,
        }

        if WEBRTC_AVAILABLE and self.webrtc_manager:
            stats["webrtc"] = self.webrtc_manager.get_stats(device_id)

        if device_id:
            stats["active_protocol"] = self._active_protocol.get(device_id, {}).value

        return stats


# 全局实例
unified_manager = UnifiedStreamManager()
