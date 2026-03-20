"""
WebSocket 视频流处理器测试
"""
import asyncio
import json
import pytest
from unittest.mock import AsyncMock, MagicMock, patch
import time

from stream.websocket_handler import (
    FrameType,
    StreamConfig,
    ViewerConnection,
    VideoStreamManager,
    InputEventHandler,
    stream_manager,
    input_handler,
)


class TestStreamConfig:
    """测试流配置"""

    def test_default_config(self):
        """测试默认配置"""
        config = StreamConfig()
        assert config.width == 720
        assert config.height == 1280
        assert config.fps == 30
        assert config.bitrate == 2000000
        assert config.codec == "h264"
        assert config.keyframe_interval == 30

    def test_custom_config(self):
        """测试自定义配置"""
        config = StreamConfig(
            width=1080,
            height=1920,
            fps=60,
            bitrate=5000000,
        )
        assert config.width == 1080
        assert config.height == 1920
        assert config.fps == 60
        assert config.bitrate == 5000000


class TestViewerConnection:
    """测试查看者连接"""

    def test_create_viewer(self):
        """测试创建查看者"""
        ws = MagicMock()
        viewer = ViewerConnection(
            viewer_id="viewer-1",
            user_id="user-1",
            websocket=ws,
        )
        assert viewer.viewer_id == "viewer-1"
        assert viewer.user_id == "user-1"
        assert viewer.websocket == ws
        assert viewer.frames_sent == 0
        assert viewer.bytes_sent == 0


class TestVideoStreamManager:
    """测试视频流管理器"""

    @pytest.fixture
    def manager(self):
        """创建管理器"""
        return VideoStreamManager()

    def test_create_manager(self, manager):
        """测试创建管理器"""
        assert manager.viewers == {}
        assert manager.device_screens == {}
        assert manager.is_streaming == {}

    @pytest.mark.asyncio
    async def test_add_viewer(self, manager):
        """测试添加查看者"""
        ws = AsyncMock()
        viewer = ViewerConnection(
            viewer_id="viewer-1",
            user_id="user-1",
            websocket=ws,
        )

        await manager.add_viewer("device-1", viewer)

        assert "device-1" in manager.viewers
        assert "viewer-1" in manager.viewers["device-1"]

    @pytest.mark.asyncio
    async def test_remove_viewer(self, manager):
        """测试移除查看者"""
        ws = AsyncMock()
        viewer = ViewerConnection(
            viewer_id="viewer-1",
            user_id="user-1",
            websocket=ws,
        )

        await manager.add_viewer("device-1", viewer)
        await manager.remove_viewer("device-1", "viewer-1")

        assert "device-1" not in manager.viewers or "viewer-1" not in manager.viewers.get("device-1", {})

    @pytest.mark.asyncio
    async def test_multiple_viewers(self, manager):
        """测试多个查看者"""
        for i in range(3):
            ws = AsyncMock()
            viewer = ViewerConnection(
                viewer_id=f"viewer-{i}",
                user_id="user-1",
                websocket=ws,
            )
            await manager.add_viewer("device-1", viewer)

        assert len(manager.viewers.get("device-1", {})) == 3

    def test_get_stats(self, manager):
        """测试获取统计信息"""
        stats = manager.get_stats("device-1")
        assert stats["device_id"] == "device-1"
        assert "is_streaming" in stats
        assert "viewer_count" in stats


class TestInputEventHandler:
    """测试输入事件处理器"""

    @pytest.fixture
    def handler(self):
        """创建处理器"""
        return InputEventHandler()

    @pytest.mark.asyncio
    async def test_handle_touch_tap(self, handler):
        """测试处理触摸点击事件"""
        event = {
            "action": "tap",
            "x": 100,
            "y": 200,
            "pointer": 0,
        }

        with patch("stream.websocket_handler.device_manager") as mock_dm, \
             patch("stream.websocket_handler.input_manager") as mock_im:
            mock_device = MagicMock()
            mock_dm.get_device = AsyncMock(return_value=mock_device)
            mock_im.tap = AsyncMock()

            await handler.handle_touch_event("device-1", event)

            mock_im.tap.assert_called_once_with(mock_device, 100.0, 200.0)

    @pytest.mark.asyncio
    async def test_handle_touch_down(self, handler):
        """测试处理触摸按下事件"""
        event = {
            "action": "down",
            "x": 100,
            "y": 200,
            "pointer": 0,
        }

        with patch("stream.websocket_handler.device_manager") as mock_dm, \
             patch("stream.websocket_handler.input_manager") as mock_im:
            mock_device = MagicMock()
            mock_dm.get_device = AsyncMock(return_value=mock_device)
            mock_im.touch_down = AsyncMock()

            await handler.handle_touch_event("device-1", event)

            mock_im.touch_down.assert_called_once()

    @pytest.mark.asyncio
    async def test_handle_key_event(self, handler):
        """测试处理按键事件"""
        event = {
            "keycode": 4,
            "action": "press",
        }

        with patch("stream.websocket_handler.device_manager") as mock_dm, \
             patch("stream.websocket_handler.input_manager") as mock_im:
            mock_device = MagicMock()
            mock_dm.get_device = AsyncMock(return_value=mock_device)
            mock_im.key_press = AsyncMock()

            await handler.handle_key_event("device-1", event)

            mock_im.key_press.assert_called_once_with(mock_device, 4)

    @pytest.mark.asyncio
    async def test_handle_text_event(self, handler):
        """测试处理文本输入事件"""
        event = {
            "text": "Hello World",
        }

        with patch("stream.websocket_handler.device_manager") as mock_dm, \
             patch("stream.websocket_handler.input_manager") as mock_im:
            mock_device = MagicMock()
            mock_dm.get_device = AsyncMock(return_value=mock_device)
            mock_im.type_text = AsyncMock()

            await handler.handle_text_event("device-1", event)

            mock_im.type_text.assert_called_once_with(mock_device, "Hello World")

    @pytest.mark.asyncio
    async def test_handle_scroll_event(self, handler):
        """测试处理滚动事件"""
        event = {
            "start_x": 100,
            "start_y": 500,
            "end_x": 100,
            "end_y": 100,
            "duration": 300,
        }

        with patch("stream.websocket_handler.device_manager") as mock_dm, \
             patch("stream.websocket_handler.input_manager") as mock_im:
            mock_device = MagicMock()
            mock_dm.get_device = AsyncMock(return_value=mock_device)
            mock_im.swipe = AsyncMock()

            await handler.handle_scroll_event("device-1", event)

            mock_im.swipe.assert_called_once_with(
                mock_device, 100.0, 500.0, 100.0, 100.0, 300
            )


class TestFrameEncoding:
    """测试帧编码"""

    @pytest.mark.asyncio
    async def test_encode_frame(self):
        """测试帧编码"""
        manager = VideoStreamManager()
        frame_data = b"fake_frame_data"

        encoded = await manager._encode_frame(frame_data, FrameType.KEYFRAME)

        # 验证帧头
        assert len(encoded) > len(frame_data)

        # 解析帧头长度
        header_len = int.from_bytes(encoded[:4], "big")
        assert header_len > 0

        # 解析帧头
        header_bytes = encoded[4:4 + header_len]
        header = json.loads(header_bytes.strip())

        assert header["type"] == "video_frame"
        assert header["frame_type"] == "keyframe"
        assert "timestamp" in header

    @pytest.mark.asyncio
    async def test_encode_delta_frame(self):
        """测试增量帧编码"""
        manager = VideoStreamManager()
        frame_data = b"delta_frame_data"

        encoded = await manager._encode_frame(frame_data, FrameType.DELTA)

        header_len = int.from_bytes(encoded[:4], "big")
        header_bytes = encoded[4:4 + header_len]
        header = json.loads(header_bytes.strip())

        assert header["frame_type"] == "delta"


class TestBroadcasting:
    """测试广播功能"""

    @pytest.mark.asyncio
    async def test_broadcast_to_viewers(self):
        """测试向查看者广播"""
        manager = VideoStreamManager()

        # 添加多个查看者
        viewers = []
        for i in range(3):
            ws = AsyncMock()
            viewer = ViewerConnection(
                viewer_id=f"viewer-{i}",
                user_id="user-1",
                websocket=ws,
            )
            viewers.append(viewer)
            await manager.add_viewer("device-1", viewer)

        # 广播帧
        frame_data = b"test_frame"
        await manager._broadcast_frame("device-1", frame_data, FrameType.KEYFRAME)

        # 验证所有查看者收到帧
        for viewer in viewers:
            viewer.websocket.send_bytes.assert_called_once()

    @pytest.mark.asyncio
    async def test_send_frame_to_viewer(self):
        """测试发送帧到单个查看者"""
        manager = VideoStreamManager()

        ws = AsyncMock()
        viewer = ViewerConnection(
            viewer_id="viewer-1",
            user_id="user-1",
            websocket=ws,
        )

        frame_data = b"test_frame_data"
        await manager._send_frame_to_viewer(viewer, frame_data)

        ws.send_bytes.assert_called_once_with(frame_data)
        assert viewer.frames_sent == 1
        assert viewer.bytes_sent == len(frame_data)


# 运行测试的入口
if __name__ == "__main__":
    pytest.main([__file__, "-v"])
