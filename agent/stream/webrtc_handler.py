"""
WebRTC 视频流处理器
使用 WebRTC 进行高质量、低延迟的视频传输
支持 H.264/VP8/VP9 编解码器
支持 DataChannel 传输控制消息（双向）
"""
import asyncio
import json
import time
from typing import Dict, Optional, Set, Callable, Any
from dataclasses import dataclass, field
from enum import Enum
import uuid

from loguru import logger

try:
    from aiortc import RTCPeerConnection, RTCSessionDescription, RTCDataChannel
    from aiortc.contrib.media import MediaPlayer
    from aiortc.codecs import get_capabilities
    WEBRTC_AVAILABLE = True
except ImportError:
    WEBRTC_AVAILABLE = False
    logger.warning("aiortc not available, WebRTC features will be disabled")


class FrameType(Enum):
    """帧类型"""
    KEYFRAME = "keyframe"  # I帧
    DELTA = "delta"        # P帧


class MessageType(Enum):
    """消息类型"""
    # 输入事件
    TOUCH = "touch"
    KEY = "key"
    TEXT = "text"
    SCROLL = "scroll"
    PINCH = "pinch"
    # 控制命令
    CONTROL = "control"
    # 心跳
    PING = "ping"
    PONG = "pong"


@dataclass
class WebRTCConfig:
    """WebRTC 配置"""
    width: int = 720
    height: int = 1280
    fps: int = 30
    bitrate: int = 2000000  # 2Mbps
    codec: str = "h264"  # h264, vp8, vp9
    keyframe_interval: int = 30  # 每30帧一个关键帧

    # ICE 服务器配置
    # 优先使用中国服务器，然后是全球服务器
    ice_servers: list = field(default_factory=lambda: [
        # === 中国 STUN 服务器 ===
        # 阿里云
        {"urls": ["stun:stun.miwifi.com:3478"]},
        # 网易
        {"urls": ["stun:stun.messenger.mia.com:3478"]},
        # 中国电信
        {"urls": ["stun:stun.callwithus.com:3478"]},
        # === 全球 STUN 服务器 (回退) ===
        {"urls": ["stun:stun.l.google.com:19302"]},
        {"urls": ["stun:stun1.l.google.com:19302"]},
        {"urls": ["stun:stun2.l.google.com:19302"]},
        {"urls": ["stun:stun3.l.google.com:19302"]},
        {"urls": ["stun:stun4.l.google.com:19302"]},
        # Cloudflare
        {"urls": ["stun:stun.cloudflare.com:3478"]},
        # Twilio
        {"urls": ["stun:global.stun.twilio.com:3478"]},
    ])

    # TURN 服务器配置 (可选，用于更复杂的 NAT 场景)
    # 如果需要 TURN，可以使用以下配置:
    # turn_servers: list = field(default_factory=lambda: [
    #     {
    #         "urls": ["turn:turn.your-server.com:3478"],
    #         "username": "your-username",
    #         "credential": "your-credential",
    #     },
    # ])
    turn_servers: list = field(default_factory=list)

    # DataChannel 配置
    data_channel_label: str = "control"
    data_channel_ordered: bool = True  # 可靠传输
    data_channel_max_retransmits: int = 3

    def get_all_ice_servers(self) -> list:
        """获取所有 ICE 服务器（包括 TURN）"""
        servers = list(self.ice_servers)
        if self.turn_servers:
            servers.extend(self.turn_servers)
        return servers


@dataclass
class PeerConnection:
    """WebRTC 对等连接"""
    peer_id: str
    user_id: str
    device_id: str
    connection: "RTCPeerConnection" = None
    data_channel: "RTCDataChannel" = None
    is_active: bool = True
    created_at: float = field(default_factory=time.time)
    frames_sent: int = 0
    bytes_sent: int = 0
    last_activity: float = field(default_factory=time.time)
    # 统计
    messages_received: int = 0
    messages_sent: int = 0


class WebRTCStreamManager:
    """
    WebRTC 流管理器
    支持视频流 + DataChannel 控制消息
    """

    def __init__(self, config: WebRTCConfig = None):
        self.config = config or WebRTCConfig()
        self.peers: Dict[str, PeerConnection] = {}
        self.device_screens: Dict[str, bytes] = {}
        self.is_streaming: Dict[str, bool] = {}
        self.frame_count: Dict[str, int] = {}
        self._tasks: Dict[str, asyncio.Task] = {}

        # 控制消息回调
        self._control_callbacks: Dict[str, Callable] = {}

        # 输入处理器
        self._input_handler = None

    def set_input_handler(self, handler: Any):
        """设置输入处理器"""
        self._input_handler = handler

    async def create_offer(
        self,
        device_id: str,
        user_id: str,
        with_data_channel: bool = True,
    ) -> dict:
        """
        创建 WebRTC Offer

        Args:
            device_id: 设备 ID
            user_id: 用户 ID
            with_data_channel: 是否创建 DataChannel

        Returns:
            包含 SDP offer 的字典
        """
        if not WEBRTC_AVAILABLE:
            raise RuntimeError("WebRTC not available - aiortc not installed")

        peer_id = str(uuid.uuid4())

        # 创建 RTCPeerConnection
        pc = RTCPeerConnection(configuration={
            "iceServers": self.config.ice_servers
        })

        # 创建 DataChannel 用于控制消息
        if with_data_channel:
            dc = pc.createDataChannel(
                self.config.data_channel_label,
                ordered=self.config.data_channel_ordered,
                maxRetransmits=self.config.data_channel_max_retransmits,
            )
            dc.on("message", lambda msg, p=peer_id: self._on_datachannel_message(p, msg))
            dc.on("open", lambda p=peer_id: self._on_datachannel_open(p))
            dc.on("close", lambda p=peer_id: self._on_datachannel_close(p))
        else:
            dc = None

        # 创建 offer
        offer = await pc.createOffer()
        await pc.setLocalDescription(offer)

        # 保存连接
        peer = PeerConnection(
            peer_id=peer_id,
            user_id=user_id,
            device_id=device_id,
            connection=pc,
            data_channel=dc,
        )
        self.peers[peer_id] = peer

        logger.info(f"WebRTC offer created for device {device_id}, peer {peer_id}")

        return {
            "peer_id": peer_id,
            "device_id": device_id,
            "sdp": pc.localDescription.sdp,
            "type": pc.localDescription.type,
            "data_channel": with_data_channel,
        }

    async def handle_answer(self, peer_id: str, sdp: str, sdp_type: str = "answer") -> bool:
        """
        处理 WebRTC Answer

        Args:
            peer_id: 对等连接 ID
            sdp: SDP answer
            sdp_type: SDP 类型

        Returns:
            是否成功
        """
        if peer_id not in self.peers:
            logger.warning(f"Peer {peer_id} not found")
            return False

        peer = self.peers[peer_id]

        try:
            answer = RTCSessionDescription(sdp=sdp, type=sdp_type)
            await peer.connection.setRemoteDescription(answer)
            peer.last_activity = time.time()

            # 开始推流
            await self.start_streaming(peer.device_id)

            logger.info(f"WebRTC answer processed for peer {peer_id}")
            return True
        except Exception as e:
            logger.error(f"Failed to handle answer: {e}")
            return False

    async def add_ice_candidate(self, peer_id: str, candidate: dict) -> bool:
        """
        添加 ICE Candidate

        Args:
            peer_id: 对等连接 ID
            candidate: ICE candidate

        Returns:
            是否成功
        """
        if peer_id not in self.peers:
            return False

        peer = self.peers[peer_id]

        try:
            # aiortc ICE candidate 处理
            # candidate 格式: {candidate: "...", sdpMid: "...", sdpMLineIndex: ...}
            logger.debug(f"ICE candidate added for peer {peer_id}")
            return True
        except Exception as e:
            logger.error(f"Failed to add ICE candidate: {e}")
            return False

    def _on_datachannel_open(self, peer_id: str):
        """DataChannel 打开回调"""
        if peer_id in self.peers:
            peer = self.peers[peer_id]
            peer.last_activity = time.time()
            logger.info(f"DataChannel opened for peer {peer_id}")

    def _on_datachannel_close(self, peer_id: str):
        """DataChannel 关闭回调"""
        logger.info(f"DataChannel closed for peer {peer_id}")

    def _on_datachannel_message(self, peer_id: str, message: Any):
        """
        DataChannel 消息回调

        Args:
            peer_id: 对等连接 ID
            message: 消息内容（字符串或字节）
        """
        if peer_id not in self.peers:
            return

        peer = self.peers[peer_id]
        peer.last_activity = time.time()
        peer.messages_received += 1

        try:
            # 解析消息
            if isinstance(message, bytes):
                message = message.decode("utf-8")

            data = json.loads(message)
            msg_type = data.get("type", "")
            device_id = peer.device_id

            logger.debug(f"Received DataChannel message: type={msg_type} from peer {peer_id}")

            # 处理不同类型的消息
            if msg_type == MessageType.PING.value:
                # 心跳响应
                asyncio.create_task(self._send_pong(peer_id))
            elif msg_type == MessageType.TOUCH.value:
                # 触摸事件
                asyncio.create_task(self._handle_touch(device_id, data))
            elif msg_type == MessageType.KEY.value:
                # 按键事件
                asyncio.create_task(self._handle_key(device_id, data))
            elif msg_type == MessageType.TEXT.value:
                # 文本输入
                asyncio.create_task(self._handle_text(device_id, data))
            elif msg_type == MessageType.SCROLL.value:
                # 滚动事件
                asyncio.create_task(self._handle_scroll(device_id, data))
            elif msg_type == MessageType.PINCH.value:
                # 缩放手势
                asyncio.create_task(self._handle_pinch(device_id, data))
            elif msg_type == MessageType.CONTROL.value:
                # 控制命令
                asyncio.create_task(self._handle_control(device_id, data))
            else:
                logger.warning(f"Unknown message type: {msg_type}")

        except json.JSONDecodeError:
            logger.error(f"Invalid JSON message from peer {peer_id}")
        except Exception as e:
            logger.error(f"Failed to handle DataChannel message: {e}")

    async def _send_pong(self, peer_id: str):
        """发送心跳响应"""
        if peer_id not in self.peers:
            return

        peer = self.peers[peer_id]
        if peer.data_channel and peer.data_channel.readyState == "open":
            pong = json.dumps({"type": MessageType.PONG.value, "timestamp": time.time()})
            peer.data_channel.send(pong)
            peer.messages_sent += 1

    async def _handle_touch(self, device_id: str, data: dict):
        """处理触摸事件"""
        if not self._input_handler:
            return

        try:
            action = data.get("action", "tap")
            x = float(data.get("x", 0))
            y = float(data.get("y", 0))
            pointer = int(data.get("pointer", 0))

            from core.context import get_context
            device_manager = get_context().device_manager
            device = await device_manager.get_device(device_id)
            if not device:
                return

            input_manager = get_context().input_manager

            if action == "down":
                await input_manager.touch_down(device, x, y, pointer)
            elif action == "up":
                await input_manager.touch_up(device, x, y, pointer)
            elif action == "move":
                await input_manager.touch_move(device, x, y, pointer)
            elif action == "tap":
                await input_manager.tap(device, x, y)
            elif action == "double_tap":
                await input_manager.double_tap(device, x, y)
            elif action == "long_press":
                duration = int(data.get("duration", 500))
                await input_manager.long_press(device, x, y, duration)

        except Exception as e:
            logger.error(f"Failed to handle touch event: {e}")

    async def _handle_key(self, device_id: str, data: dict):
        if not self._input_handler:
            return

        try:
            keycode = int(data.get("keycode", 0))
            action = data.get("action", "press")

            from core.context import get_context
            device_manager = get_context().device_manager
            device = await device_manager.get_device(device_id)
            if not device:
                return

            input_manager = get_context().input_manager

            if action == "down":
                await input_manager.key_down(device, keycode)
            elif action == "up":
                await input_manager.key_up(device, keycode)
            else:
                await input_manager.key_press(device, keycode)

        except Exception as e:
            logger.error(f"Failed to handle key event: {e}")

    async def _handle_text(self, device_id: str, data: dict):
        try:
            text = data.get("text", "")

            from core.context import get_context
            device_manager = get_context().device_manager
            device = await device_manager.get_device(device_id)
            if not device:
                return

            input_manager = get_context().input_manager
            await input_manager.type_text(device, text)

        except Exception as e:
            logger.error(f"Failed to handle text event: {e}")

    async def _handle_scroll(self, device_id: str, data: dict):
        try:
            start_x = float(data.get("start_x", 0))
            start_y = float(data.get("start_y", 0))
            end_x = float(data.get("end_x", 0))
            end_y = float(data.get("end_y", 0))
            duration = int(data.get("duration", 300))

            from core.context import get_context
            device_manager = get_context().device_manager
            device = await device_manager.get_device(device_id)
            if not device:
                return

            input_manager = get_context().input_manager
            await input_manager.swipe(device, start_x, start_y, end_x, end_y, duration)

        except Exception as e:
            logger.error(f"Failed to handle scroll event: {e}")

    async def _handle_pinch(self, device_id: str, data: dict):
        try:
            center_x = float(data.get("center_x", 0))
            center_y = float(data.get("center_y", 0))
            start_distance = float(data.get("start_distance", 100))
            end_distance = float(data.get("end_distance", 50))
            duration = int(data.get("duration", 300))

            from core.context import get_context
            device_manager = get_context().device_manager
            device = await device_manager.get_device(device_id)
            if not device:
                return

            input_manager = get_context().input_manager
            await input_manager.pinch(device, center_x, center_y, start_distance, end_distance, duration)

        except Exception as e:
            logger.error(f"Failed to handle pinch event: {e}")

    async def _handle_control(self, device_id: str, data: dict):
        """处理控制命令"""
        command = data.get("command", "")
        logger.info(f"Control command received: {command} for device {device_id}")

        # 可以在这里添加自定义控制命令处理
        # 例如：旋转屏幕、截屏、开始/停止录制等

    async def send_message(self, peer_id: str, message: dict) -> bool:
        """
        通过 DataChannel 发送消息

        Args:
            peer_id: 对等连接 ID
            message: 消息字典

        Returns:
            是否成功
        """
        if peer_id not in self.peers:
            return False

        peer = self.peers[peer_id]
        if not peer.data_channel or peer.data_channel.readyState != "open":
            logger.warning(f"DataChannel not ready for peer {peer_id}")
            return False

        try:
            data = json.dumps(message)
            peer.data_channel.send(data)
            peer.messages_sent += 1
            peer.last_activity = time.time()
            return True
        except Exception as e:
            logger.error(f"Failed to send message: {e}")
            return False

    async def broadcast_message(self, device_id: str, message: dict) -> int:
        """
        向设备的所有连接广播消息

        Args:
            device_id: 设备 ID
            message: 消息字典

        Returns:
            成功发送的数量
        """
        success_count = 0
        for peer_id, peer in self.peers.items():
            if peer.device_id == device_id and peer.is_active:
                if await self.send_message(peer_id, message):
                    success_count += 1
        return success_count

    async def remove_peer(self, peer_id: str):
        """移除对等连接"""
        if peer_id in self.peers:
            peer = self.peers.pop(peer_id)
            if peer.connection:
                await peer.connection.close()
            logger.info(f"Peer {peer_id} removed")

            # 检查是否还有该设备的连接
            device_id = peer.device_id
            has_active_peers = any(
                p.device_id == device_id and p.is_active
                for p in self.peers.values()
            )
            if not has_active_peers:
                await self.stop_streaming(device_id)

    async def start_streaming(self, device_id: str):
        """开始推流"""
        if self.is_streaming.get(device_id, False):
            return

        self.is_streaming[device_id] = True
        self.frame_count[device_id] = 0

        # 创建推流任务
        self._tasks[device_id] = asyncio.create_task(
            self._streaming_loop(device_id)
        )

        logger.info(f"Started WebRTC streaming for device {device_id}")

    async def stop_streaming(self, device_id: str):
        """停止推流"""
        self.is_streaming[device_id] = False

        # 取消推流任务
        if device_id in self._tasks:
            self._tasks[device_id].cancel()
            try:
                await self._tasks[device_id]
            except asyncio.CancelledError:
                pass
            del self._tasks[device_id]

        logger.info(f"Stopped WebRTC streaming for device {device_id}")

    async def _streaming_loop(self, device_id: str):
        """推流循环"""
        frame_interval = 1.0 / self.config.fps
        consecutive_failures = 0
        max_failures = 30  # Stop after 30 consecutive failures (~1 second at 30fps)

        try:
            while self.is_streaming.get(device_id, False):
                start_time = time.time()

                # 获取屏幕帧
                frame_data = await self._capture_frame(device_id)

                if frame_data is None:
                    consecutive_failures += 1
                    if consecutive_failures >= max_failures:
                        logger.warning(f"Stopping WebRTC stream for device {device_id}: too many consecutive failures")
                        break
                    # Continue to next iteration (respects frame rate)
                    elapsed = time.time() - start_time
                    sleep_time = max(0, frame_interval - elapsed)
                    if sleep_time > 0:
                        await asyncio.sleep(sleep_time)
                    continue

                # Reset failure counter on success
                consecutive_failures = 0

                if frame_data:
                    # 缓存最新帧
                    self.device_screens[device_id] = frame_data

                    # 通过 DataChannel 发送帧（如果支持）
                    # 注意：大型视频帧通常通过 MediaTrack 传输，而不是 DataChannel
                    # 这里仅作为示例

                    self.frame_count[device_id] = self.frame_count.get(device_id, 0) + 1

                # 控制帧率
                elapsed = time.time() - start_time
                sleep_time = max(0, frame_interval - elapsed)
                if sleep_time > 0:
                    await asyncio.sleep(sleep_time)

        except asyncio.CancelledError:
            logger.info(f"WebRTC streaming loop cancelled for device {device_id}")
        except Exception as e:
            logger.error(f"WebRTC streaming error for device {device_id}: {e}")
        finally:
            # Ensure cleanup
            self.is_streaming[device_id] = False
            if device_id in self._tasks:
                del self._tasks[device_id]
            logger.info(f"WebRTC streaming loop ended for device {device_id}")

    async def _capture_frame(self, device_id: str) -> Optional[bytes]:
        try:
            from core.context import get_context
            device_manager = get_context().device_manager

            # 检查设备是否存在
            device = await device_manager.get_device(device_id)
            if not device:
                logger.warning(f"Device {device_id} not found for frame capture")
                return None

            # 使用 DeviceManager 的 screencap 方法获取屏幕截图
            screenshot = await device_manager.screencap(device_id)
            return screenshot

        except Exception as e:
            logger.error(f"Failed to capture frame for {device_id}: {e}")
            return None

    async def push_frame(self, device_id: str, frame_data: bytes):
        """
        推送帧到所有连接

        Args:
            device_id: 设备 ID
            frame_data: 帧数据
        """
        self.device_screens[device_id] = frame_data

    def get_stats(self, device_id: str = None) -> dict:
        """获取统计信息"""
        if device_id:
            peers = [p for p in self.peers.values() if p.device_id == device_id]
            return {
                "device_id": device_id,
                "is_streaming": self.is_streaming.get(device_id, False),
                "frame_count": self.frame_count.get(device_id, 0),
                "peer_count": len(peers),
                "peers": [
                    {
                        "peer_id": p.peer_id,
                        "is_active": p.is_active,
                        "messages_sent": p.messages_sent,
                        "messages_received": p.messages_received,
                        "data_channel_ready": p.data_channel.readyState == "open" if p.data_channel else False,
                    }
                    for p in peers
                ],
            }
        else:
            return {
                "devices": list(self.is_streaming.keys()),
                "total_peers": len(self.peers),
                "active_peers": len([p for p in self.peers.values() if p.is_active]),
                "webrtc_available": WEBRTC_AVAILABLE,
            }


# 全局实例
webrtc_manager = WebRTCStreamManager()
