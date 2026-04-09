"""
Scrcpy 控制协议
实现 scrcpy 控制消息的序列化和发送
基于 scrcpy 2.4 协议
"""
import struct
from dataclasses import dataclass
from enum import IntEnum
from typing import Optional, Tuple, Union

from loguru import logger


class ControlMessageType(IntEnum):
    """控制消息类型"""
    KEYCODE = 0
    TEXT = 1
    MOUSE = 2
    BACK_OR_SCREEN_ON = 3
    EXPAND_NOTIFICATION_PANEL = 4
    COLLAPSE_NOTIFICATION_PANEL = 5
    GET_CLIPBOARD = 6
    SET_CLIPBOARD = 7
    SET_SCREEN_POWER_MODE = 8
    ROTATE_DEVICE = 9
    # scrcpy 2.0+
    OPEN_HARD_KEYBOARD_SETTINGS = 10
    TEXT_INPUT = 11  # 新版文本输入，支持更复杂的输入
    # scrcpy 2.3+ (触控事件)
    TOUCH = 4  # 在 scrcpy 2.3+ 中，TOUCH 使用消息类型 4
    SCROLL = 5  # 滚动使用消息类型 5


class KeyEventAction(IntEnum):
    """按键事件动作"""
    DOWN = 0
    UP = 1


class TouchAction(IntEnum):
    """触摸事件动作"""
    DOWN = 0
    UP = 1
    MOVE = 2


class MouseButton(IntEnum):
    """鼠标按键"""
    LEFT = 0x01
    RIGHT = 0x02
    MIDDLE = 0x04
    BACK = 0x08
    FORWARD = 0x10


class ScreenPowerMode(IntEnum):
    """屏幕电源模式"""
    OFF = 0
    ON = 1


# Android Keycode 常量
class AndroidKeyCode:
    """Android 按键码"""
    UNKNOWN = 0
    HOME = 3
    BACK = 4
    CALL = 5
    ENDCALL = 6
    VOLUME_UP = 24
    VOLUME_DOWN = 25
    POWER = 26
    CAMERA = 27
    MENU = 82
    SEARCH = 84
    MEDIA_PLAY_PAUSE = 85
    MEDIA_STOP = 86
    MEDIA_NEXT = 87
    MEDIA_PREVIOUS = 88
    ENTER = 66
    DEL = 67  # 退格
    TAB = 61
    SPACE = 62
    DPAD_UP = 19
    DPAD_DOWN = 20
    DPAD_LEFT = 21
    DPAD_RIGHT = 22
    DPAD_CENTER = 23
    APP_SWITCH = 187  # 最近任务

    # 字母键
    A = 29
    B = 30
    C = 31
    D = 32
    E = 33
    F = 34
    G = 35
    H = 36
    I = 37
    J = 38
    K = 39
    L = 40
    M = 41
    N = 42
    O = 43
    P = 44
    Q = 45
    R = 46
    S = 47
    T = 48
    U = 49
    V = 50
    W = 51
    X = 52
    Y = 53
    Z = 54

    # 数字键
    KEYCODE_0 = 7
    KEYCODE_1 = 8
    KEYCODE_2 = 9
    KEYCODE_3 = 10
    KEYCODE_4 = 11
    KEYCODE_5 = 12
    KEYCODE_6 = 13
    KEYCODE_7 = 14
    KEYCODE_8 = 15
    KEYCODE_9 = 16


# Meta state 常量
class MetaState:
    """Meta 键状态"""
    NONE = 0
    ALT_ON = 0x02
    ALT_LEFT_ON = 0x10
    ALT_RIGHT_ON = 0x20
    SHIFT_ON = 0x01
    SHIFT_LEFT_ON = 0x40
    SHIFT_RIGHT_ON = 0x80
    SYM_ON = 0x04
    CTRL_ON = 0x1000
    CTRL_LEFT_ON = 0x2000
    CTRL_RIGHT_ON = 0x4000
    META_ON = 0x10000
    META_LEFT_ON = 0x20000
    META_RIGHT_ON = 0x40000
    CAPS_LOCK_ON = 0x100000
    NUM_LOCK_ON = 0x200000
    SCROLL_LOCK_ON = 0x400000


@dataclass
class ControlMessage:
    """控制消息基类"""
    msg_type: ControlMessageType

    def serialize(self) -> bytes:
        """序列化消息"""
        raise NotImplementedError


@dataclass
class KeyCodeMessage(ControlMessage):
    """
    按键码消息
    格式: [type:1][action:1][keycode:4][metastate:4]
    """
    action: KeyEventAction
    keycode: int
    metastate: int = MetaState.NONE

    def __init__(
        self,
        action: KeyEventAction,
        keycode: int,
        metastate: int = MetaState.NONE,
    ):
        super().__init__(ControlMessageType.KEYCODE)
        self.action = action
        self.keycode = keycode
        self.metastate = metastate

    def serialize(self) -> bytes:
        return struct.pack(
            ">BBII",
            self.msg_type,
            self.action,
            self.keycode,
            self.metastate,
        )


@dataclass
class TextMessage(ControlMessage):
    """
    文本消息
    格式: [type:1][length:4][text:length]
    """
    text: str

    def __init__(self, text: str):
        super().__init__(ControlMessageType.TEXT)
        self.text = text

    def serialize(self) -> bytes:
        text_bytes = self.text.encode("utf-8")
        return struct.pack(
            ">BI",
            self.msg_type,
            len(text_bytes),
        ) + text_bytes


class TouchMessage(ControlMessage):
    """
    触摸消息 (scrcpy 2.3+)
    格式: [type:1][action:1][pointer_id:8][position:8][pressure:4][action_button:4][buttons:4]

    position 是一个 64 位值，高 32 位是 x，低 32 位是 y
    """

    def __init__(
        self,
        action: TouchAction,
        pointer_id: int,
        x: int,
        y: int,
        screen_width: int,
        screen_height: int,
        pressure: float = 1.0,
    ):
        super().__init__(ControlMessageType.TOUCH)
        self.action = action
        self.pointer_id = pointer_id
        self.x = x
        self.y = y
        self.screen_width = screen_width
        self.screen_height = screen_height
        self.pressure = pressure
        self.action_button = 0
        self.buttons = 0

    def serialize(self) -> bytes:
        # 位置编码：将 x 和 y 归一化到 0-0xFFFFFFF 范围
        # scrcpy 使用定点数表示位置
        if self.screen_width > 0 and self.screen_height > 0:
            x_normalized = int((self.x / self.screen_width) * 0xFFFFFF)
            y_normalized = int((self.y / self.screen_height) * 0xFFFFFF)
        else:
            x_normalized = self.x
            y_normalized = self.y

        position = (x_normalized << 32) | y_normalized

        # 压力值转换为定点数 (0.0-1.0 -> 0-0xFFFFFFFF)
        pressure_fixed = int(self.pressure * 0xFFFFFFFF)

        # 确保所有值都在有效范围内
        pointer_id = max(0, min(self.pointer_id, 0xFFFFFFFFFFFFFFFF))
        position = max(0, min(position, 0xFFFFFFFFFFFFFFFF))
        pressure_fixed = max(0, min(pressure_fixed, 0xFFFFFFFF))
        action_button = max(0, min(self.action_button, 0xFFFFFFFF))
        buttons = max(0, min(self.buttons, 0xFFFFFFFF))

        return struct.pack(
            ">BBQQIIII",
            self.msg_type,
            self.action,
            pointer_id,
            position,
            pressure_fixed,
            action_button,
            buttons,
        )


@dataclass
class ScrollMessage(ControlMessage):
    """
    滚动消息
    格式: [type:1][position:8][delta:8]

    position: 高32位是 x，低32位是 y
    delta: 高32位是 dx，低32位是 dy
    """
    x: int
    y: int
    screen_width: int
    screen_height: int
    dx: float = 0.0
    dy: float = 0.0

    def __init__(
        self,
        x: int,
        y: int,
        screen_width: int,
        screen_height: int,
        dx: float = 0.0,
        dy: float = 0.0,
    ):
        super().__init__(ControlMessageType.SCROLL)
        self.x = x
        self.y = y
        self.screen_width = screen_width
        self.screen_height = screen_height
        self.dx = dx
        self.dy = dy

    def serialize(self) -> bytes:
        # 位置编码
        if self.screen_width > 0 and self.screen_height > 0:
            x_normalized = int((self.x / self.screen_width) * 0xFFFFFF)
            y_normalized = int((self.y / self.screen_height) * 0xFFFFFF)
        else:
            x_normalized = self.x
            y_normalized = self.y

        # delta 编码 (浮点数转定点数)
        dx_fixed = int(self.dx * 0xFFFF)
        dy_fixed = int(self.dy * 0xFFFF)

        return struct.pack(
            ">BIIii",
            self.msg_type,
            x_normalized,
            y_normalized,
            dx_fixed,
            dy_fixed,
        )


@dataclass
class BackOrScreenOnMessage(ControlMessage):
    """
    返回键或屏幕开启消息
    格式: [type:1][action:1]
    action: 0 = 按下返回键, 1 = 开启屏幕, 2 = 关闭屏幕 (某些设备)
    """
    action: int  # 0 = 按下返回键

    def __init__(self, action: int = 0):
        super().__init__(ControlMessageType.BACK_OR_SCREEN_ON)
        self.action = action

    def serialize(self) -> bytes:
        return struct.pack(">BB", self.msg_type, self.action)


@dataclass
class SetScreenPowerModeMessage(ControlMessage):
    """
    设置屏幕电源模式
    格式: [type:1][mode:1]
    """
    mode: ScreenPowerMode

    def __init__(self, mode: ScreenPowerMode):
        super().__init__(ControlMessageType.SET_SCREEN_POWER_MODE)
        self.mode = mode

    def serialize(self) -> bytes:
        return struct.pack(">BB", self.msg_type, self.mode)


@dataclass
class ExpandNotificationPanelMessage(ControlMessage):
    """
    展开通知面板
    格式: [type:1]
    """
    def __init__(self):
        super().__init__(ControlMessageType.EXPAND_NOTIFICATION_PANEL)

    def serialize(self) -> bytes:
        return struct.pack(">B", self.msg_type)


@dataclass
class CollapseNotificationPanelMessage(ControlMessage):
    """
    收起通知面板
    格式: [type:1]
    """
    def __init__(self):
        super().__init__(ControlMessageType.COLLAPSE_NOTIFICATION_PANEL)

    def serialize(self) -> bytes:
        return struct.pack(">B", self.msg_type)


@dataclass
class RotateDeviceMessage(ControlMessage):
    """
    旋转设备
    格式: [type:1]
    """
    def __init__(self):
        super().__init__(ControlMessageType.ROTATE_DEVICE)

    def serialize(self) -> bytes:
        return struct.pack(">B", self.msg_type)


class ScrcpyControlProtocol:
    """
    Scrcpy 控制协议助手类
    提供高级 API 来创建控制消息
    """

    def __init__(self, screen_width: int = 1080, screen_height: int = 1920):
        """
        初始化控制协议

        Args:
            screen_width: 屏幕宽度
            screen_height: 屏幕高度
        """
        self.screen_width = screen_width
        self.screen_height = screen_height

    def update_screen_size(self, width: int, height: int) -> None:
        """更新屏幕尺寸"""
        self.screen_width = width
        self.screen_height = height

    def create_keycode_message(
        self,
        keycode: int,
        action: KeyEventAction = KeyEventAction.DOWN,
        metastate: int = MetaState.NONE,
    ) -> KeyCodeMessage:
        """
        创建按键码消息

        Args:
            keycode: Android 按键码
            action: 动作 (DOWN 或 UP)
            metastate: Meta 键状态

        Returns:
            按键码消息
        """
        return KeyCodeMessage(action, keycode, metastate)

    def create_text_message(self, text: str) -> TextMessage:
        """
        创建文本消息

        Args:
            text: 要输入的文本

        Returns:
            文本消息
        """
        return TextMessage(text)

    def create_touch_message(
        self,
        x: int,
        y: int,
        action: TouchAction,
        pointer_id: int = 0,
        pressure: float = 1.0,
    ) -> TouchMessage:
        """
        创建触摸消息

        Args:
            x: X 坐标
            y: Y 坐标
            action: 动作 (DOWN, UP, MOVE)
            pointer_id: 指针 ID (多点触控)
            pressure: 压力值 (0.0-1.0)

        Returns:
            触摸消息
        """
        return TouchMessage(
            action=action,
            pointer_id=pointer_id,
            x=x,
            y=y,
            screen_width=self.screen_width,
            screen_height=self.screen_height,
            pressure=pressure,
        )

    def create_scroll_message(
        self,
        x: int,
        y: int,
        dx: float = 0.0,
        dy: float = 0.0,
    ) -> ScrollMessage:
        """
        创建滚动消息

        Args:
            x: X 坐标
            y: Y 坐标
            dx: 水平滚动距离
            dy: 垂直滚动距离

        Returns:
            滚动消息
        """
        return ScrollMessage(
            x=x,
            y=y,
            screen_width=self.screen_width,
            screen_height=self.screen_height,
            dx=dx,
            dy=dy,
        )

    def create_back_message(self) -> BackOrScreenOnMessage:
        """创建返回键消息"""
        return BackOrScreenOnMessage(action=0)

    def create_power_on_message(self) -> SetScreenPowerModeMessage:
        """创建开启屏幕消息"""
        return SetScreenPowerModeMessage(ScreenPowerMode.ON)

    def create_power_off_message(self) -> SetScreenPowerModeMessage:
        """创建关闭屏幕消息"""
        return SetScreenPowerModeMessage(ScreenPowerMode.OFF)

    # ========== 高级 API ==========

    def serialize_key_press(self, keycode: int) -> bytes:
        """
        序列化按键按下和抬起事件

        Args:
            keycode: 按键码

        Returns:
            序列化的字节数据 (包含 DOWN 和 UP)
        """
        down_msg = self.create_keycode_message(keycode, KeyEventAction.DOWN)
        up_msg = self.create_keycode_message(keycode, KeyEventAction.UP)
        return down_msg.serialize() + up_msg.serialize()

    def serialize_tap(self, x: int, y: int) -> bytes:
        """
        序列化点击事件

        Args:
            x: X 坐标
            y: Y 坐标

        Returns:
            序列化的字节数据 (包含 DOWN 和 UP)
        """
        down_msg = self.create_touch_message(x, y, TouchAction.DOWN)
        up_msg = self.create_touch_message(x, y, TouchAction.UP)
        return down_msg.serialize() + up_msg.serialize()

    def serialize_long_press(
        self,
        x: int,
        y: int,
        duration_ms: int = 500,
    ) -> Tuple[bytes, int]:
        """
        序列化长按事件

        Args:
            x: X 坐标
            y: Y 坐标
            duration_ms: 持续时间 (毫秒)

        Returns:
            (序列化的字节数据, 需要等待的毫秒数)
        """
        down_msg = self.create_touch_message(x, y, TouchAction.DOWN)
        up_msg = self.create_touch_message(x, y, TouchAction.UP)
        return down_msg.serialize(), duration_ms, up_msg.serialize()

    def serialize_swipe(
        self,
        start_x: int,
        start_y: int,
        end_x: int,
        end_y: int,
        steps: int = 10,
    ) -> bytes:
        """
        序列化滑动事件

        Args:
            start_x: 起始 X 坐标
            start_y: 起始 Y 坐标
            end_x: 结束 X 坐标
            end_y: 结束 Y 坐标
            steps: 步数 (用于平滑滑动)

        Returns:
            序列化的字节数据
        """
        data = b""

        # DOWN 事件
        data += self.create_touch_message(
            start_x, start_y, TouchAction.DOWN
        ).serialize()

        # MOVE 事件
        for i in range(1, steps):
            progress = i / steps
            x = int(start_x + (end_x - start_x) * progress)
            y = int(start_y + (end_y - start_y) * progress)
            data += self.create_touch_message(x, y, TouchAction.MOVE).serialize()

        # 最后一个 MOVE 事件到终点
        data += self.create_touch_message(end_x, end_y, TouchAction.MOVE).serialize()

        # UP 事件
        data += self.create_touch_message(end_x, end_y, TouchAction.UP).serialize()

        return data
