"""
WebSocket 视频流处理器
处理视频帧推送和输入事件接收
"""
import asyncio
import json
import time
from typing import Dict, Optional, Set
from dataclasses import dataclass, field
from enum import Enum

from loguru import logger
import av  # PyAV for video encoding


class FrameType(Enum):
    """帧类型"""
    KEYFRAME = "keyframe"  # I帧
    DELTA = "delta"        # P帧


@dataclass
class StreamConfig:
    """流配置"""
    width: int = 720
    height: int = 1280
    fps: int = 30
    bitrate: int = 2000000  # 2Mbps
    codec: str = "h264"
    keyframe_interval: int = 30  # 每30帧一个关键帧


@dataclass
class ViewerConnection:
    """查看者连接"""
    viewer_id: str
    user_id: str
    websocket: object
    last_active: float = field(default_factory=time.time)
    frames_sent: int = 0
    bytes_sent: int = 0


class VideoStreamManager:
    """视频流管理器"""

    def __init__(self, config: StreamConfig = None):
        self.config = config or StreamConfig()
        self.viewers: Dict[str, ViewerConnection] = {}
        self.device_screens: Dict[str, bytes] = {}  # device_id -> last_frame
        self.is_streaming: Dict[str, bool] = {}     # device_id -> is_streaming
        self.frame_count: Dict[str, int] = {}       # device_id -> frame_count
        self._tasks: Dict[str, asyncio.Task] = {}   # device_id -> streaming task

    async def add_viewer(self, device_id: str, viewer: ViewerConnection):
        """添加查看者"""
        if device_id not in self.viewers:
            self.viewers[device_id] = {}

        self.viewers[device_id][viewer.viewer_id] = viewer
        logger.info(f"Viewer {viewer.viewer_id} added for device {device_id}")

        # 如果是第一个查看者，开始推流
        if len(self.viewers[device_id]) == 1:
            await self.start_streaming(device_id)

        # 发送最近的帧给新查看者
        if device_id in self.device_screens:
            await self._send_frame_to_viewer(viewer, self.device_screens[device_id])

    async def remove_viewer(self, device_id: str, viewer_id: str):
        """移除查看者"""
        if device_id in self.viewers:
            self.viewers[device_id].pop(viewer_id, None)
            logger.info(f"Viewer {viewer_id} removed from device {device_id}")

            # 如果没有查看者了，停止推流
            if not self.viewers[device_id]:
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

        logger.info(f"Started streaming for device {device_id}")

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

        logger.info(f"Stopped streaming for device {device_id}")

    async def _streaming_loop(self, device_id: str):
        """推流循环"""
        frame_interval = 1.0 / self.config.fps
        last_keyframe = 0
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
                        logger.warning(f"Stopping stream for device {device_id}: too many consecutive failures")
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
                    # 确定帧类型
                    frame_count = self.frame_count.get(device_id, 0)
                    is_keyframe = (frame_count - last_keyframe) >= self.config.keyframe_interval

                    if is_keyframe:
                        last_keyframe = frame_count
                        frame_type = FrameType.KEYFRAME
                    else:
                        frame_type = FrameType.DELTA

                    # 编码帧
                    encoded_frame = await self._encode_frame(frame_data, frame_type)

                    # 缓存最新帧
                    self.device_screens[device_id] = encoded_frame

                    # 广播给所有查看者
                    await self._broadcast_frame(device_id, encoded_frame, frame_type)

                    self.frame_count[device_id] = frame_count + 1

                # 控制帧率
                elapsed = time.time() - start_time
                sleep_time = max(0, frame_interval - elapsed)
                if sleep_time > 0:
                    await asyncio.sleep(sleep_time)

        except asyncio.CancelledError:
            logger.info(f"Streaming loop cancelled for device {device_id}")
        except Exception as e:
            logger.error(f"Streaming error for device {device_id}: {e}")
        finally:
            # Ensure cleanup
            self.is_streaming[device_id] = False
            if device_id in self._tasks:
                del self._tasks[device_id]
            logger.info(f"Streaming loop ended for device {device_id}")

    async def _capture_frame(self, device_id: str) -> Optional[bytes]:
        """捕获屏幕帧"""
        try:
            from core.device_manager import device_manager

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

    async def _encode_frame(self, frame_data: bytes, frame_type: FrameType) -> bytes:
        """编码帧"""
        # 这里使用简单的 JPEG 编码作为示例
        # 实际生产环境应该使用 H.264/VP8 编码

        # 构建帧头
        header = {
            "type": "video_frame",
            "frame_type": frame_type.value,
            "timestamp": time.time(),
            "codec": "jpeg",  # 实际应该是 h264
        }
        header_bytes = json.dumps(header).encode() + b"\n"

        # 帧头长度（4字节大端序）
        header_len = len(header_bytes).to_bytes(4, "big")

        return header_len + header_bytes + frame_data

    async def _broadcast_frame(self, device_id: str, frame_data: bytes, frame_type: FrameType):
        """广播帧给所有查看者"""
        if device_id not in self.viewers:
            return

        # 并发发送给所有查看者
        tasks = []
        for viewer in self.viewers[device_id].values():
            tasks.append(self._send_frame_to_viewer(viewer, frame_data))

        if tasks:
            await asyncio.gather(*tasks, return_exceptions=True)

    async def _send_frame_to_viewer(self, viewer: ViewerConnection, frame_data: bytes):
        """发送帧给查看者"""
        try:
            await viewer.websocket.send_bytes(frame_data)
            viewer.frames_sent += 1
            viewer.bytes_sent += len(frame_data)
            viewer.last_active = time.time()
        except Exception as e:
            logger.warning(f"Failed to send frame to viewer {viewer.viewer_id}: {e}")

    def get_stats(self, device_id: str) -> dict:
        """获取流统计信息"""
        viewers = self.viewers.get(device_id, {})
        return {
            "device_id": device_id,
            "is_streaming": self.is_streaming.get(device_id, False),
            "viewer_count": len(viewers),
            "frame_count": self.frame_count.get(device_id, 0),
            "viewers": [
                {
                    "viewer_id": v.viewer_id,
                    "frames_sent": v.frames_sent,
                    "bytes_sent": v.bytes_sent,
                    "last_active": v.last_active,
                }
                for v in viewers.values()
            ],
        }


class InputEventHandler:
    """输入事件处理器"""

    def __init__(self):
        self.device_controllers: Dict[str, object] = {}

    async def handle_touch_event(self, device_id: str, event: dict):
        """处理触摸事件"""
        try:
            from core.device_manager import device_manager
            from control.input import input_manager

            device = await device_manager.get_device(device_id)
            if not device:
                logger.warning(f"Device {device_id} not found")
                return

            action = event.get("action", "tap")
            x = float(event.get("x", 0))
            y = float(event.get("y", 0))
            pointer = int(event.get("pointer", 0))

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
                await input_manager.long_press(device, x, y)

        except Exception as e:
            logger.error(f"Failed to handle touch event: {e}")

    async def handle_key_event(self, device_id: str, event: dict):
        """处理按键事件"""
        try:
            from core.device_manager import device_manager
            from control.input import input_manager

            device = await device_manager.get_device(device_id)
            if not device:
                return

            keycode = int(event.get("keycode", 0))
            action = event.get("action", "press")

            if action == "down":
                await input_manager.key_down(device, keycode)
            elif action == "up":
                await input_manager.key_up(device, keycode)
            else:
                await input_manager.key_press(device, keycode)

        except Exception as e:
            logger.error(f"Failed to handle key event: {e}")

    async def handle_text_event(self, device_id: str, event: dict):
        """处理文本输入事件"""
        try:
            from core.device_manager import device_manager
            from control.input import input_manager

            device = await device_manager.get_device(device_id)
            if not device:
                return

            text = event.get("text", "")
            await input_manager.type_text(device, text)

        except Exception as e:
            logger.error(f"Failed to handle text event: {e}")

    async def handle_scroll_event(self, device_id: str, event: dict):
        """处理滚动事件"""
        try:
            from core.device_manager import device_manager
            from control.input import input_manager

            device = await device_manager.get_device(device_id)
            if not device:
                return

            start_x = float(event.get("start_x", 0))
            start_y = float(event.get("start_y", 0))
            end_x = float(event.get("end_x", 0))
            end_y = float(event.get("end_y", 0))
            duration = int(event.get("duration", 300))

            await input_manager.swipe(device, start_x, start_y, end_x, end_y, duration)

        except Exception as e:
            logger.error(f"Failed to handle scroll event: {e}")


# 全局实例
stream_manager = VideoStreamManager()
input_handler = InputEventHandler()
