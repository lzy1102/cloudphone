#!/usr/bin/env python3
"""
scrcpy 控制协议单元测试

运行: pytest tests/unit/test_scrcpy_control.py -v
"""
import pytest
import struct

# 添加父目录到路径
import sys
sys.path.insert(0, '/app')

from stream.scrcpy_control import (
    ScrcpyControlProtocol,
    KeyCodeMessage,
    TextMessage,
    TouchMessage,
    ScrollMessage,
    KeyEventAction,
    TouchAction,
    AndroidKeyCode,
    MetaState,
)


class TestScrcpyControlProtocol:
    """测试 scrcpy 控制协议"""

    @pytest.fixture
    def protocol(self):
        return ScrcpyControlProtocol(1080, 1920)

    def test_create_protocol(self, protocol):
        """测试协议创建"""
        assert protocol.screen_width == 1080
        assert protocol.screen_height == 1920

    def test_create_keycode_message_down(self, protocol):
        """测试按键按下消息"""
        msg = protocol.create_keycode_message(
            AndroidKeyCode.HOME,
            KeyEventAction.DOWN,
            MetaState.NONE
        )

        assert msg is not None
        assert msg.keycode == AndroidKeyCode.HOME
        assert msg.action == KeyEventAction.DOWN

    def test_create_keycode_message_up(self, protocol):
        """测试按键抬起消息"""
        msg = protocol.create_keycode_message(
            AndroidKeyCode.BACK,
            KeyEventAction.UP,
            MetaState.NONE
        )

        assert msg is not None
        assert msg.keycode == AndroidKeyCode.BACK
        assert msg.action == KeyEventAction.UP

    def test_create_text_message(self, protocol):
        """测试文本消息"""
        msg = protocol.create_text_message("Hello World")

        assert msg is not None
        assert msg.text == "Hello World"

    def test_create_touch_down(self, protocol):
        """测试触摸按下消息"""
        msg = protocol.create_touch_message(
            x=540,
            y=960,
            action=TouchAction.DOWN,
            pointer_id=0,
            pressure=1.0
        )

        assert msg is not None
        assert msg.action == TouchAction.DOWN
        assert msg.pointer_id == 0

    def test_create_touch_up(self, protocol):
        """测试触摸抬起消息"""
        msg = protocol.create_touch_message(
            x=540,
            y=960,
            action=TouchAction.UP,
            pointer_id=0
        )

        assert msg is not None
        assert msg.action == TouchAction.UP

    def test_create_touch_move(self, protocol):
        """测试触摸移动消息"""
        msg = protocol.create_touch_message(
            x=540,
            y=960,
            action=TouchAction.MOVE,
            pointer_id=0
        )

        assert msg is not None
        assert msg.action == TouchAction.MOVE

    def test_create_scroll_message(self, protocol):
        """测试滚动消息"""
        msg = protocol.create_scroll_message(
            x=540,
            y=960,
            dx=0.0,
            dy=-1.0
        )

        assert msg is not None
        assert msg.x == 540
        assert msg.y == 960

    def test_update_screen_size(self, protocol):
        """测试更新屏幕尺寸"""
        protocol.update_screen_size(720, 1280)

        assert protocol.screen_width == 720
        assert protocol.screen_height == 1280


class TestKeyCodeMessage:
    """测试按键消息序列化"""

    def test_serialize_keycode_down(self):
        """测试按键按下序列化"""
        msg = KeyCodeMessage(
            action=KeyEventAction.DOWN,
            keycode=AndroidKeyCode.HOME,
            metastate=MetaState.NONE
        )

        data = msg.serialize()

        assert isinstance(data, bytes)
        assert len(data) >= 14  # type(1) + action(1) + keycode(4) + metastate(4) + spare(4)
        assert data[0] == 0  # KEYCODE type
        assert data[1] == KeyEventAction.DOWN.value

    def test_serialize_keycode_up(self):
        """测试按键抬起序列化"""
        msg = KeyCodeMessage(
            action=KeyEventAction.UP,
            keycode=AndroidKeyCode.BACK,
            metastate=MetaState.NONE
        )

        data = msg.serialize()

        assert data[0] == 0  # KEYCODE type
        assert data[1] == KeyEventAction.UP.value

    def test_serialize_with_metastate(self):
        """测试带组合键的序列化"""
        msg = KeyCodeMessage(
            action=KeyEventAction.DOWN,
            keycode=AndroidKeyCode.A,
            metastate=MetaState.SHIFT_LEFT
        )

        data = msg.serialize()

        assert len(data) >= 14
        # 解析 metastate 字段 (bytes 6-9)
        metastate = struct.unpack(">I", data[6:10])[0]
        assert metastate == MetaState.SHIFT_LEFT


class TestTextMessage:
    """测试文本消息序列化"""

    def test_serialize_simple_text(self):
        """测试简单文本序列化"""
        msg = TextMessage(text="Hello")

        data = msg.serialize()

        assert isinstance(data, bytes)
        assert data[0] == 1  # TEXT type
        assert len(data) > 5  # type + length + text

    def test_serialize_unicode_text(self):
        """测试 Unicode 文本序列化"""
        msg = TextMessage(text="你好世界")

        data = msg.serialize()

        assert data[0] == 1  # TEXT type
        # UTF-8 编码后长度
        text_bytes = "你好世界".encode('utf-8')
        assert len(data) > 1 + 4 + len(text_bytes)

    def test_serialize_empty_text(self):
        """测试空文本序列化"""
        msg = TextMessage(text="")

        data = msg.serialize()

        assert data[0] == 1  # TEXT type


class TestTouchMessage:
    """测试触摸消息序列化"""

    def test_serialize_touch_down(self):
        """测试触摸按下序列化"""
        msg = TouchMessage(
            action=TouchAction.DOWN,
            pointer_id=0,
            x=540,
            y=960,
            screen_width=1080,
            screen_height=1920,
            pressure=1.0
        )

        data = msg.serialize()

        assert isinstance(data, bytes)
        assert data[0] == 2  # TOUCH type

    def test_serialize_touch_with_pointer_id(self):
        """测试多点触控 pointer_id"""
        msg = TouchMessage(
            action=TouchAction.DOWN,
            pointer_id=1,
            x=540,
            y=960,
            screen_width=1080,
            screen_height=1920,
            pressure=1.0
        )

        data = msg.serialize()

        assert data[0] == 2  # TOUCH type
        # pointer_id 在第二个字节
        pointer_id = data[1]
        assert pointer_id == 1

    def test_coordinate_conversion(self):
        """测试坐标转换"""
        # 测试边界坐标
        test_cases = [
            (0, 0, 1080, 1920),      # 左上角
            (1079, 1919, 1080, 1920),  # 右下角
            (540, 960, 1080, 1920),    # 中心点
        ]

        for x, y, width, height in test_cases:
            msg = TouchMessage(
                action=TouchAction.DOWN,
                pointer_id=0,
                x=x,
                y=y,
                screen_width=width,
                screen_height=height,
                pressure=1.0
            )

            data = msg.serialize()
            assert len(data) > 0, f"Failed for point ({x}, {y})"


class TestScrollMessage:
    """测试滚动消息序列化"""

    def test_serialize_scroll_vertical(self):
        """测试垂直滚动序列化"""
        msg = ScrollMessage(
            x=540,
            y=960,
            dx=0.0,
            dy=-1.0,  # 向上滚动
            screen_width=1080,
            screen_height=1920
        )

        data = msg.serialize()

        assert isinstance(data, bytes)
        assert data[0] == 3  # SCROLL type

    def test_serialize_scroll_horizontal(self):
        """测试水平滚动序列化"""
        msg = ScrollMessage(
            x=540,
            y=960,
            dx=1.0,  # 向右滚动
            dy=0.0,
            screen_width=1080,
            screen_height=1920
        )

        data = msg.serialize()

        assert data[0] == 3  # SCROLL type


class TestAndroidKeyCodes:
    """测试 Android 按键码常量"""

    def test_common_keycodes(self):
        """测试常用按键码"""
        assert AndroidKeyCode.HOME == 3
        assert AndroidKeyCode.BACK == 4
        assert AndroidKeyCode.MENU == 82
        assert AndroidKeyCode.POWER == 26
        assert AndroidKeyCode.VOLUME_UP == 24
        assert AndroidKeyCode.VOLUME_DOWN == 25
        assert AndroidKeyCode.ENTER == 66
        assert AndroidKeyCode.DEL == 67

    def test_directional_keycodes(self):
        """测试方向键"""
        assert AndroidKeyCode.DPAD_UP == 19
        assert AndroidKeyCode.DPAD_DOWN == 20
        assert AndroidKeyCode.DPAD_LEFT == 21
        assert AndroidKeyCode.DPAD_RIGHT == 22
        assert AndroidKeyCode.DPAD_CENTER == 23


class TestMetaState:
    """测试组合键状态"""

    def test_meta_state_values(self):
        """测试组合键状态值"""
        assert MetaState.NONE == 0
        assert MetaState.SHIFT_LEFT != 0
        assert MetaState.SHIFT_RIGHT != 0
        assert MetaState.CTRL_LEFT != 0
        assert MetaState.ALT_LEFT != 0

    def test_meta_state_combine(self):
        """测试组合键组合"""
        combined = MetaState.SHIFT_LEFT | MetaState.CTRL_LEFT
        assert combined != 0
        assert combined & MetaState.SHIFT_LEFT != 0
        assert combined & MetaState.CTRL_LEFT != 0


if __name__ == "__main__":
    pytest.main([__file__, "-v"])
