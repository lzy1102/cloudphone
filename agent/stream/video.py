"""
视频流管理
支持真实 Android 屏幕捕获（通过 scrcpy）和模拟模式
集成控制通道用于输入操作
"""
import asyncio
import io
from typing import Optional

import av
import numpy as np
from PIL import Image
from loguru import logger

from core import get_settings
from core.models import Device, DeviceStatus
from stream.scrcpy import (
    ScrcpyManager,
    ScrcpyConfig,
    VideoFrame,
    get_scrcpy_manager,
)


class VideoStream:
    """视频流"""

    def __init__(self, device: Device):
        self.device = device
        self._running = False
        self._frame_queue: asyncio.Queue = asyncio.Queue(maxsize=30)
        self._last_frame: Optional[bytes] = None
        self._scrcpy_manager: Optional[ScrcpyManager] = None
        self._scrcpy_client = None  # scrcpy client reference
        self._use_real_capture = False
        self._scrcpy_client = None  # 保存 scrcpy client 引用

    async def start(self) -> None:
        """启动视频流"""
        if self._running:
            return

        self._running = True
        settings = get_settings()

        # 尝试使用真实屏幕捕获
        if settings.stream.use_real_capture:
            try:
                self._scrcpy_manager = get_scrcpy_manager()
                config = ScrcpyConfig(
                    max_size=max(self.device.config.width, self.device.config.height),
                    bit_rate=settings.stream.bitrate * 1_000_000,
                    max_fps=self.device.config.fps,
                    control=True,  # 启用控制通道
                )

                # ADB serial: 使用 adb_serial (host.docker.internal:mapped_port)
                adb_serial = self.device.adb_serial

                success = await self._scrcpy_manager.start_capture(
                    device_id=self.device.device_id,
                    device_serial=adb_serial,
                    frame_callback=self._on_frame,
                    config=config,
                )

                if success:
                    self._use_real_capture = True
                    # 获取 scrcpy client 并设置到 input_manager
                    self._scrcpy_client = self._scrcpy_manager.get_client(self.device.device_id)
                    if self._scrcpy_client and self._scrcpy_client.has_control:
                        from core.context import get_context
                        ctx = get_context()
                        if ctx.input_manager:
                            ctx.input_manager.set_scrcpy_client(
                                self.device.device_id,
                                self._scrcpy_client
                            )
                        logger.info(f"Scrcpy control channel enabled for {self.device.device_id}")
                    logger.info(f"Real video capture started: {self.device.device_id}")
                else:
                    logger.warning(f"Failed to start real capture, using mock: {self.device.device_id}")
                    asyncio.create_task(self._mock_capture_loop())
            except Exception as e:
                logger.warning(f"Real capture not available, using mock: {e}")
                asyncio.create_task(self._mock_capture_loop())
        else:
            # 使用模拟模式
            asyncio.create_task(self._mock_capture_loop())

        logger.info(f"Video stream started: {self.device.device_id}")

    async def _on_frame(self, frame: VideoFrame) -> None:
        """处理接收到的视频帧"""
        try:
            # 将 H264/H265 帧解码为 JPEG
            jpeg_data = await self._decode_frame(frame)

            if jpeg_data:
                self._last_frame = jpeg_data

                if not self._frame_queue.full():
                    await self._frame_queue.put(jpeg_data)
                else:
                    # 丢弃旧帧
                    try:
                        self._frame_queue.get_nowait()
                        await self._frame_queue.put(jpeg_data)
                    except asyncio.QueueEmpty:
                        pass

        except Exception as e:
            logger.error(f"Frame processing error: {e}")

    async def _decode_frame(self, frame: VideoFrame) -> Optional[bytes]:
        """解码视频帧为 JPEG"""
        try:
            # 使用 PyAV 解码
            # 注意：这需要 H264/H265 解码器支持
            # 对于实时流，直接转发编码帧可能更高效
            # 这里简化处理，实际生产环境应该使用专门的解码器

            # 由于直接解码可能复杂，这里返回原始帧数据
            # 上层可以根据 codec 类型处理
            return frame.data

        except Exception as e:
            logger.debug(f"Frame decode error: {e}")
            return None

    async def _mock_capture_loop(self) -> None:
        """模拟捕获循环"""
        settings = get_settings()

        try:
            while self._running:
                # 模拟帧生成
                frame = self._generate_test_frame(
                    settings.stream.quality,
                    self.device.config.width,
                    self.device.config.height,
                )

                self._last_frame = frame

                if not self._frame_queue.full():
                    await self._frame_queue.put(frame)

                await asyncio.sleep(1 / settings.stream.fps)

        except asyncio.CancelledError:
            pass
        except Exception as e:
            logger.error(f"Mock capture error: {e}")
        finally:
            self._running = False

    def _generate_test_frame(self, quality: int, width: int, height: int) -> bytes:
        """生成测试帧"""
        # 创建一个简单的测试图案
        img = Image.new("RGB", (width, height), color=(73, 109, 137))

        # 添加一些文字
        from PIL import ImageDraw, ImageFont
        draw = ImageDraw.Draw(img)
        text = f"Device: {self.device.device_id}"
        draw.text((50, 50), text, fill=(255, 255, 255))

        # 添加时间戳
        import time
        timestamp = time.strftime("%H:%M:%S")
        draw.text((50, 100), f"Time: {timestamp}", fill=(255, 255, 255))

        # 转换为 JPEG
        buffer = io.BytesIO()
        img.save(buffer, format="JPEG", quality=quality)
        return buffer.getvalue()

    async def stop(self) -> None:
        """停止视频流"""
        self._running = False

        # 清理 input_manager 中的 scrcpy client
        if self._use_real_capture:
            from core.context import get_context
            ctx = get_context()
            if ctx.input_manager:
                ctx.input_manager.set_scrcpy_client(self.device.device_id, None)

        # 停止真实捕获
        if self._scrcpy_manager and self._use_real_capture:
            adb_serial = self.device.adb_serial
            await self._scrcpy_manager.stop_capture(self.device.device_id, adb_serial)

        logger.info(f"Video stream stopped: {self.device.device_id}")

    async def get_frame(self, timeout: float = 1.0) -> Optional[bytes]:
        """获取当前帧"""
        try:
            return await asyncio.wait_for(self._frame_queue.get(), timeout=timeout)
        except asyncio.TimeoutError:
            return self._last_frame

    async def get_screenshot(self) -> bytes:
        """获取截图"""
        frame = await self.get_frame()
        if frame is None:
            frame = self._generate_test_frame(
                get_settings().stream.quality,
                self.device.config.width,
                self.device.config.height,
            )
        return frame

    @property
    def is_real_capture(self) -> bool:
        """是否使用真实捕获"""
        return self._use_real_capture

    @property
    def has_control(self) -> bool:
        """是否有控制通道"""
        return self._scrcpy_client is not None and self._scrcpy_client.has_control

    @property
    def scrcpy_client(self):
        """获取 scrcpy 客户端"""
        return self._scrcpy_client


class StreamManager:
    """流管理器"""

    def __init__(self):
        self._streams: dict[str, VideoStream] = {}
        self._lock = asyncio.Lock()

    async def get_stream(self, device: Device) -> VideoStream:
        """获取或创建视频流"""
        async with self._lock:
            if device.device_id not in self._streams:
                stream = VideoStream(device)
                self._streams[device.device_id] = stream

                if device.status == DeviceStatus.RUNNING:
                    await stream.start()

            return self._streams[device.device_id]

    async def start_stream(self, device: Device) -> VideoStream:
        """启动视频流"""
        stream = await self.get_stream(device)
        await stream.start()
        return stream

    async def stop_stream(self, device_id: str) -> None:
        """停止视频流"""
        async with self._lock:
            stream = self._streams.pop(device_id, None)
            if stream:
                await stream.stop()

    async def get_screenshot(self, device: Device) -> bytes:
        """获取截图"""
        stream = await self.get_stream(device)
        return await stream.get_screenshot()

    async def get_frame(self, device: Device) -> Optional[bytes]:
        """获取帧"""
        stream = await self.get_stream(device)
        return await stream.get_frame()

    async def cleanup(self) -> None:
        """清理所有流"""
        for stream in list(self._streams.values()):
            await stream.stop()
        self._streams.clear()

    def get_stream_status(self, device_id: str) -> dict:
        """获取流状态"""
        stream = self._streams.get(device_id)
        if not stream:
            return {"active": False}

        return {
            "active": stream._running,
            "real_capture": stream.is_real_capture,
            "has_control": stream.has_control,
        }

    def get_scrcpy_client(self, device_id: str):
        """获取设备的 scrcpy 客户端"""
        stream = self._streams.get(device_id)
        if stream:
            return stream.scrcpy_client
        return None


# 全局实例
stream_manager = StreamManager()


async def get_stream_manager() -> StreamManager:
    """获取流管理器"""
    return stream_manager
