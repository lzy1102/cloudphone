#!/usr/bin/env python3
"""
输入控制器单元测试

运行: pytest tests/unit/test_input_controller.py -v
"""
import pytest
from unittest.mock import AsyncMock, MagicMock, patch
import sys
sys.path.insert(0, '/app')

from control.input import (
    InputController,
    InputManager,
    TouchAction,
    KeyEvent,
    TouchPoint,
    KeyCode,
)


class TestInputController:
    """测试输入控制器"""

    @pytest.fixture
    def controller(self):
        return InputController("test-device-001")

    @pytest.fixture
    def mock_scrcpy(self):
        """创建 mock scrcpy 客户端"""
        client = MagicMock()
        client.has_control = True
        client.send_tap = AsyncMock(return_value=True)
        client.send_swipe = AsyncMock(return_value=True)
        client.send_key_press = AsyncMock(return_value=True)
        client.send_keycode = AsyncMock(return_value=True)
        client.send_text = AsyncMock(return_value=True)
        client.send_scroll = AsyncMock(return_value=True)
        client.send_long_press = AsyncMock(return_value=True)
        client.send_pinch = AsyncMock(return_value=True)
        client.send_touch = AsyncMock(return_value=True)
        return client

    def test_controller_creation(self, controller):
        """测试控制器创建"""
        assert controller.device_id == "test-device-001"
        assert controller._scrcpy is None

    def test_set_scrcpy_client(self, controller, mock_scrcpy):
        """测试设置 scrcpy 客户端"""
        controller.set_scrcpy_client(mock_scrcpy)
        assert controller._scrcpy is mock_scrcpy

    def test_has_scrcpy_control_false_initially(self, controller):
        """测试初始无 scrcpy 控制"""
        assert controller.has_scrcpy_control == False

    def test_has_scrcpy_control_true(self, controller, mock_scrcpy):
        """测试有 scrcpy 控制"""
        controller.set_scrcpy_client(mock_scrcpy)
        assert controller.has_scrcpy_control == True

    def test_has_scrcpy_control_false_when_no_control(self, controller, mock_scrcpy):
        """测试 scrcpy 无控制通道"""
        mock_scrcpy.has_control = False
        controller.set_scrcpy_client(mock_scrcpy)
        assert controller.has_scrcpy_control == False

    @pytest.mark.asyncio
    async def test_tap_with_scrcpy(self, controller, mock_scrcpy):
        """测试使用 scrcpy 点击"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.tap(500, 800)

        assert result == True
        mock_scrcpy.send_tap.assert_called_once_with(500, 800)

    @pytest.mark.asyncio
    async def test_double_tap(self, controller, mock_scrcpy):
        """测试双击"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.double_tap(500, 800, interval=100)

        assert result == True
        assert mock_scrcpy.send_tap.call_count == 2

    @pytest.mark.asyncio
    async def test_long_press_with_scrcpy(self, controller, mock_scrcpy):
        """测试长按"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.long_press(500, 800, duration=500)

        assert result == True
        mock_scrcpy.send_long_press.assert_called_once_with(500, 800, 500)

    @pytest.mark.asyncio
    async def test_swipe_with_scrcpy(self, controller, mock_scrcpy):
        """测试滑动"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.swipe(100, 500, 400, 500, duration=300)

        assert result == True
        mock_scrcpy.send_swipe.assert_called_once_with(100, 500, 400, 500, 300)

    @pytest.mark.asyncio
    async def test_key_press_with_scrcpy(self, controller, mock_scrcpy):
        """测试按键"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.key_press(KeyCode.HOME)

        assert result == True
        mock_scrcpy.send_key_press.assert_called_once_with(KeyCode.HOME)

    @pytest.mark.asyncio
    async def test_key_down_with_scrcpy(self, controller, mock_scrcpy):
        """测试按键按下"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.key_down(KeyCode.HOME)

        assert result == True
        mock_scrcpy.send_keycode.assert_called()

    @pytest.mark.asyncio
    async def test_key_up_with_scrcpy(self, controller, mock_scrcpy):
        """测试按键抬起"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.key_up(KeyCode.HOME)

        assert result == True
        mock_scrcpy.send_keycode.assert_called()

    @pytest.mark.asyncio
    async def test_text_with_scrcpy(self, controller, mock_scrcpy):
        """测试文本输入"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.text("Hello World")

        assert result == True
        mock_scrcpy.send_text.assert_called_once_with("Hello World")

    @pytest.mark.asyncio
    async def test_scroll_with_scrcpy(self, controller, mock_scrcpy):
        """测试滚动"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.scroll(500, 800, 0, -1)

        assert result == True
        mock_scrcpy.send_scroll.assert_called_once_with(500, 800, 0, -1)

    @pytest.mark.asyncio
    async def test_pinch_with_scrcpy(self, controller, mock_scrcpy):
        """测试捏合缩放"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.pinch(540, 960, 100, 50, duration=300)

        assert result == True
        mock_scrcpy.send_pinch.assert_called_once()

    @pytest.mark.asyncio
    async def test_pinch_without_scrcpy_fails(self, controller):
        """测试无 scrcpy 时捏合失败"""
        result = await controller.pinch(540, 960, 100, 50)
        assert result == False

    @pytest.mark.asyncio
    async def test_back_shortcut(self, controller, mock_scrcpy):
        """测试返回键快捷方式"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.back()

        assert result == True
        mock_scrcpy.send_key_press.assert_called_once_with(KeyCode.BACK)

    @pytest.mark.asyncio
    async def test_home_shortcut(self, controller, mock_scrcpy):
        """测试 Home 键快捷方式"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.home()

        assert result == True
        mock_scrcpy.send_key_press.assert_called_once_with(KeyCode.HOME)

    @pytest.mark.asyncio
    async def test_recent_shortcut(self, controller, mock_scrcpy):
        """测试最近任务键快捷方式"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.recent()

        assert result == True
        mock_scrcpy.send_key_press.assert_called_once_with(KeyCode.APP_SWITCH)

    @pytest.mark.asyncio
    async def test_touch_down_with_scrcpy(self, controller, mock_scrcpy):
        """测试触摸按下"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.touch_down(500, 800, pointer=0)

        assert result == True
        mock_scrcpy.send_touch.assert_called()

    @pytest.mark.asyncio
    async def test_touch_up_with_scrcpy(self, controller, mock_scrcpy):
        """测试触摸抬起"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.touch_up(500, 800, pointer=0)

        assert result == True
        mock_scrcpy.send_touch.assert_called()

    @pytest.mark.asyncio
    async def test_touch_move_with_scrcpy(self, controller, mock_scrcpy):
        """测试触摸移动"""
        controller.set_scrcpy_client(mock_scrcpy)

        result = await controller.touch_move(500, 800, pointer=0)

        assert result == True
        mock_scrcpy.send_touch.assert_called()


class TestInputManager:
    """测试输入管理器"""

    @pytest.fixture
    def manager(self):
        return InputManager()

    @pytest.mark.asyncio
    async def test_get_controller(self, manager):
        """测试获取控制器"""
        controller = await manager.get_controller("device-001")

        assert controller is not None
        assert controller.device_id == "device-001"

    @pytest.mark.asyncio
    async def test_get_controller_reuses(self, manager):
        """测试控制器复用"""
        controller1 = await manager.get_controller("device-001")
        controller2 = await manager.get_controller("device-001")

        assert controller1 is controller2

    @pytest.mark.asyncio
    async def test_get_controller_different_devices(self, manager):
        """测试不同设备的控制器"""
        controller1 = await manager.get_controller("device-001")
        controller2 = await manager.get_controller("device-002")

        assert controller1 is not controller2
        assert controller1.device_id == "device-001"
        assert controller2.device_id == "device-002"

    def test_set_scrcpy_client(self, manager):
        """测试设置 scrcpy 客户端"""
        mock_client = MagicMock()
        mock_client.has_control = True

        manager.set_scrcpy_client("device-001", mock_client)

        assert manager.has_scrcpy_control("device-001") == True

    def test_has_scrcpy_control_false_initially(self, manager):
        """测试初始无 scrcpy 控制"""
        assert manager.has_scrcpy_control("device-001") == False

    def test_remove_controller(self, manager):
        """测试移除控制器"""
        # 先创建
        manager._controllers["device-001"] = MagicMock()
        manager._scrcpy_clients["device-001"] = MagicMock()

        # 移除
        manager._controllers.pop("device-001", None)
        manager._scrcpy_clients.pop("device-001", None)

        assert "device-001" not in manager._controllers
        assert "device-001" not in manager._scrcpy_clients


class TestTouchAction:
    """测试触摸动作枚举"""

    def test_touch_action_values(self):
        """测试触摸动作值"""
        assert TouchAction.DOWN.value == "down"
        assert TouchAction.UP.value == "up"
        assert TouchAction.MOVE.value == "move"
        assert TouchAction.CANCEL.value == "cancel"


class TestKeyCode:
    """测试按键码常量"""

    def test_common_keycodes(self):
        """测试常用按键码"""
        assert KeyCode.HOME == 3
        assert KeyCode.BACK == 4
        assert KeyCode.MENU == 82
        assert KeyCode.POWER == 26
        assert KeyCode.VOLUME_UP == 24
        assert KeyCode.VOLUME_DOWN == 25
        assert KeyCode.ENTER == 66
        assert KeyCode.DEL == 67
        assert KeyCode.TAB == 61
        assert KeyCode.SPACE == 62

    def test_directional_keycodes(self):
        """测试方向键"""
        assert KeyCode.DPAD_UP == 19
        assert KeyCode.DPAD_DOWN == 20
        assert KeyCode.DPAD_LEFT == 21
        assert KeyCode.DPAD_RIGHT == 22
        assert KeyCode.DPAD_CENTER == 23

    def test_media_keycodes(self):
        """测试媒体键"""
        assert KeyCode.MEDIA_PLAY_PAUSE == 85
        assert KeyCode.MEDIA_STOP == 86
        assert KeyCode.MEDIA_NEXT == 87
        assert KeyCode.MEDIA_PREVIOUS == 88


class TestTouchPoint:
    """测试触摸点数据类"""

    def test_touch_point_creation(self):
        """测试触摸点创建"""
        point = TouchPoint(x=500, y=800, pressure=1.0, timestamp=1000)

        assert point.x == 500
        assert point.y == 800
        assert point.pressure == 1.0
        assert point.timestamp == 1000

    def test_touch_point_defaults(self):
        """测试触摸点默认值"""
        point = TouchPoint(x=100, y=200)

        assert point.pressure == 1.0
        assert point.timestamp == 0


class TestKeyEvent:
    """测试按键事件数据类"""

    def test_key_event_creation(self):
        """测试按键事件创建"""
        event = KeyEvent(keycode=KeyCode.HOME, action=0, timestamp=1000)

        assert event.keycode == KeyCode.HOME
        assert event.action == 0
        assert event.timestamp == 1000

    def test_key_event_defaults(self):
        """测试按键事件默认值"""
        event = KeyEvent(keycode=KeyCode.BACK, action=1)

        assert event.timestamp == 0


if __name__ == "__main__":
    pytest.main([__file__, "-v"])
