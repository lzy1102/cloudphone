"""
iOS Stream Manager

iOS 设备屏幕流媒体管理，与 CloudPhone Stream Server 集成
"""

import asyncio
import io
import logging
import time
from dataclasses import dataclass
from typing import Optional

import aiohttp

from .device_manager import iOSDeviceManager

logger = logging.getLogger(__name__)


@dataclass
class StreamConfig:
    """流配置"""
    fps: int = 30
    quality: int = 80  # JPEG 质量 (1-100)
    max_width: int = 720  # 最大宽度 (缩放)
    resize_enabled: bool = True


class iOSStreamManager:
    """
    iOS 流媒体管理器

    从 iOS 虚拟机采集屏幕并推送到 Stream Server

    用法:
        stream_manager = iOSStreamManager(device_manager)

        # 开始推流
        await stream_manager.start_stream(
            device_id="ios-001",
            stream_url="ws://stream-server:8081/ws",
            session_key="jwt_token"
        )

        # 停止推流
        await stream_manager.stop_stream("ios-001")
    """

    def __init__(
        self,
        device_manager: iOSDeviceManager,
        config: Optional[StreamConfig] = None,
    ):
        self.device_manager = device_manager
        self.config = config or StreamConfig()
        self._streams: dict[str, asyncio.Task] = {}
        self._running: dict[str, bool] = {}

    # ==================== 流控制 ====================

    async def start_stream(
        self,
        device_id: str,
        stream_url: str,
        session_key: str,
    ) -> None:
        """
        开始屏幕推流

        Args:
            device_id: 设备 ID
            stream_url: Stream Server WebSocket URL
            session_key: JWT 会话密钥
        """
        if device_id in self._streams:
            logger.warning(f"Stream already running for device: {device_id}")
            return

        logger.info(f"Starting stream for device: {device_id}")

        self._running[device_id] = True

        # 创建推流任务
        task = asyncio.create_task(
            self._stream_loop(device_id, stream_url, session_key)
        )
        self._streams[device_id] = task

    async def stop_stream(self, device_id: str) -> None:
        """
        停止屏幕推流

        修复: 先获取任务引用，设置停止标志，再清理，避免竞态条件
        """
        # 获取任务引用 (如果存在)
        task = self._streams.get(device_id)
        if not task:
            logger.debug(f"No stream found for device: {device_id}")
            return

        logger.info(f"Stopping stream for device: {device_id}")

        # 设置停止标志，通知流循环退出
        self._running[device_id] = False

        # 等待任务完成 (在 pop 之前，避免竞态条件)
        try:
            task.cancel()
            await asyncio.wait_for(task, timeout=5.0)
        except (asyncio.CancelledError, asyncio.TimeoutError):
            # 任务已取消或超时，这是预期的
            pass
        finally:
            # 任务完成后清理，防止其他任务在此期间启动同名设备流
            self._streams.pop(device_id, None)
            self._running.pop(device_id, None)

        logger.info(f"Stream stopped for device: {device_id}")

    async def stop_all_streams(self) -> None:
        """停止所有推流"""
        for device_id in list(self._streams.keys()):
            await self.stop_stream(device_id)

    def is_streaming(self, device_id: str) -> bool:
        """检查是否正在推流"""
        return device_id in self._streams and self._running.get(device_id, False)

    # ==================== 内部方法 ====================

    async def _stream_loop(
        self,
        device_id: str,
        stream_url: str,
        session_key: str,
    ) -> None:
        """推流循环"""
        retry_count = 0
        max_retries = 5
        retry_delay = 1.0

        while self._running.get(device_id, False):
            try:
                await self._connect_and_stream(device_id, stream_url, session_key)
                retry_count = 0  # 连接成功，重置重试计数
            except asyncio.CancelledError:
                break
            except Exception as e:
                retry_count += 1
                logger.error(f"Stream error for {device_id}: {e}")

                if retry_count >= max_retries:
                    logger.error(f"Max retries reached for {device_id}, stopping")
                    break

                # 指数退避
                delay = min(retry_delay * (2 ** (retry_count - 1)), 30.0)
                logger.info(f"Retrying in {delay:.1f}s (attempt {retry_count}/{max_retries})")
                await asyncio.sleep(delay)

        # 清理 (使用 pop 的默认值避免 KeyError)
        self._running.pop(device_id, None)
        self._streams.pop(device_id, None)

    async def _connect_and_stream(
        self,
        device_id: str,
        stream_url: str,
        session_key: str,
    ) -> None:
        """连接到 Stream Server 并开始推流"""
        headers = {
            "Authorization": f"Bearer {session_key}",
        }

        async with aiohttp.ClientSession() as session:
            async with session.ws_connect(stream_url, headers=headers) as ws:
                logger.info(f"Connected to stream server for {device_id}")

                # 发送初始化消息
                await ws.send_json({
                    "type": "init",
                    "device_id": device_id,
                    "source": "ios_agent",
                })

                # 开始帧采集循环
                frame_interval = 1.0 / self.config.fps
                last_frame_time = 0

                while self._running.get(device_id, False):
                    current_time = time.time()

                    # 帧率控制
                    elapsed = current_time - last_frame_time
                    if elapsed < frame_interval:
                        await asyncio.sleep(frame_interval - elapsed)

                    last_frame_time = time.time()

                    # 采集屏幕
                    try:
                        frame_data = await self.device_manager.capture_screen(device_id)

                        # 可选: 缩放图像
                        if self.config.resize_enabled and self.config.max_width < 1170:
                            frame_data = await self._resize_frame(frame_data)

                        # 发送帧数据
                        await ws.send_bytes(frame_data)

                    except Exception as e:
                        logger.warning(f"Frame capture error: {e}")
                        continue

                    # 检查 WebSocket 状态
                    if ws.closed:
                        logger.info(f"WebSocket closed for {device_id}")
                        break

    async def _resize_frame(self, frame_data: bytes) -> bytes:
        """
        缩放帧图像

        使用 PIL/Pillow 进行图像缩放
        """
        try:
            from PIL import Image

            # 加载图像
            image = Image.open(io.BytesIO(frame_data))

            # 计算缩放比例
            width, height = image.size
            if width > self.config.max_width:
                ratio = self.config.max_width / width
                new_width = self.config.max_width
                new_height = int(height * ratio)

                # 缩放
                image = image.resize((new_width, new_height), Image.LANCZOS)

            # 编码为 JPEG
            output = io.BytesIO()
            image.save(output, format="JPEG", quality=self.config.quality)
            return output.getvalue()

        except ImportError:
            logger.warning("PIL not installed, skipping resize")
            return frame_data
        except Exception as e:
            logger.warning(f"Resize failed: {e}")
            return frame_data

    # ==================== 统计信息 ====================

    def get_stats(self) -> dict:
        """获取流统计信息"""
        return {
            "active_streams": len([d for d in self._running if self._running[d]]),
            "devices": list(self._streams.keys()),
            "config": {
                "fps": self.config.fps,
                "quality": self.config.quality,
                "max_width": self.config.max_width,
            }
        }


# ==================== 兼容现有 Android Agent 接口 ====================

class iOSStreamSource:
    """
    iOS 流源

    兼容现有 Android Agent 的 StreamSource 接口
    """

    def __init__(
        self,
        device_manager: iOSDeviceManager,
        device_id: str,
        config: Optional[StreamConfig] = None,
    ):
        self.device_manager = device_manager
        self.device_id = device_id
        self.config = config or StreamConfig()
        self._running = False

    async def start(self) -> None:
        """开始采集"""
        self._running = True
        logger.info(f"iOS stream source started: {self.device_id}")

    async def stop(self) -> None:
        """停止采集"""
        self._running = False
        logger.info(f"iOS stream source stopped: {self.device_id}")

    async def read_frame(self) -> Optional[bytes]:
        """
        读取一帧

        Returns:
            bytes: JPEG 帧数据，或 None 如果已停止
        """
        if not self._running:
            return None

        try:
            return await self.device_manager.capture_screen(self.device_id)
        except Exception as e:
            logger.error(f"Failed to read frame: {e}")
            return None

    @property
    def is_running(self) -> bool:
        return self._running
