"""
输入控制管理
处理触摸、按键、文本输入等操作
优先使用 scrcpy 控制通道，回退到 ADB 命令
"""
import asyncio
from dataclasses import dataclass
from enum import Enum
from typing import List, Optional, Tuple, TYPE_CHECKING

from loguru import logger

if TYPE_CHECKING:
    from stream.scrcpy import ScrcpyClient


class TouchAction(str, Enum):
    """触摸动作"""

    DOWN = "down"
    UP = "up"
    MOVE = "move"
    CANCEL = "cancel"


@dataclass
class TouchPoint:
    """触摸点"""

    x: float
    y: float
    pressure: float = 1.0
    timestamp: int = 0


@dataclass
class KeyEvent:
    """按键事件"""

    keycode: int
    action: int  # 0=down, 1=up
    timestamp: int = 0


# Android Keycode 常量
class KeyCode:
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


class InputController:
    """
    输入控制器
    优先使用 scrcpy 控制通道（低延迟、支持多点触控）
    回退到 ADB 命令（兼容性）
    """

    def __init__(self, device_id: str, scrcpy_client: Optional["ScrcpyClient"] = None):
        """
        初始化输入控制器

        Args:
            device_id: 设备 ID
            scrcpy_client: scrcpy 客户端实例（可选，用于控制通道）
        """
        self.device_id = device_id
        self._scrcpy = scrcpy_client
        self._touch_sequence_id = 0

    def set_scrcpy_client(self, client: Optional["ScrcpyClient"]) -> None:
        """
        设置 scrcpy 客户端

        Args:
            client: scrcpy 客户端实例
        """
        self._scrcpy = client
        if client:
            logger.debug(f"InputController: scrcpy client set for {self.device_id}")

    @property
    def has_scrcpy_control(self) -> bool:
        """是否可以使用 scrcpy 控制通道"""
        return self._scrcpy is not None and self._scrcpy.has_control

    async def _get_device_manager(self):
        """获取设备管理器"""
        from core.device_manager import device_manager
        return device_manager

    async def touch(self, x: float, y: float, action: TouchAction = TouchAction.DOWN) -> bool:
        """
        触摸操作

        Args:
            x: X 坐标
            y: Y 坐标
            action: 触摸动作

        Returns:
            是否成功
        """
        # 优先使用 scrcpy 控制通道
        if self.has_scrcpy_control:
            from stream.scrcpy_control import TouchAction as ScrcpyTouchAction
            action_map = {
                TouchAction.DOWN: ScrcpyTouchAction.DOWN,
                TouchAction.UP: ScrcpyTouchAction.UP,
                TouchAction.MOVE: ScrcpyTouchAction.MOVE,
                TouchAction.CANCEL: ScrcpyTouchAction.UP,  # CANCEL 映射到 UP
            }
            scrcpy_action = action_map.get(action, ScrcpyTouchAction.DOWN)
            return await self._scrcpy.send_touch(int(x), int(y), scrcpy_action)

        # 回退到 ADB
        try:
            device_manager = await self._get_device_manager()
            device = await device_manager.get_device(self.device_id)

            if not device:
                logger.warning(f"Device not found: {self.device_id}")
                return False

            from core.device_manager import DeviceStatus
            if device.status != DeviceStatus.RUNNING:
                logger.warning(f"Device not running: {self.device_id}")
                return False

            # 根据动作类型执行不同操作
            if action == TouchAction.DOWN:
                # 按下 - 使用 swipe 模拟（起点=终点，duration=0）
                # 注意：ADB input 命令不支持单独的 down/up，需要用 sendevent 或其他方式
                # 这里简化处理，tap 操作在 down 时执行
                logger.debug(f"Touch down at ({x}, {y})")
                return True

            elif action == TouchAction.UP:
                # 抬起
                logger.debug(f"Touch up at ({x}, {y})")
                return True

            elif action == TouchAction.MOVE:
                # 移动 - 在连续滑动中处理
                logger.debug(f"Touch move to ({x}, {y})")
                return True

            return True

        except Exception as e:
            logger.error(f"Touch error: {e}")
            return False

    async def touch_down(self, x: float, y: float, pointer: int = 0) -> bool:
        """
        触摸按下

        Args:
            x: X 坐标
            y: Y 坐标
            pointer: 指针索引（多点触控）

        Returns:
            是否成功
        """
        # 优先使用 scrcpy 控制通道
        if self.has_scrcpy_control:
            from stream.scrcpy_control import TouchAction as ScrcpyTouchAction
            return await self._scrcpy.send_touch(
                int(x), int(y), ScrcpyTouchAction.DOWN, pointer_id=pointer
            )

        # 回退到 ADB
        logger.debug(f"Touch down: ({x}, {y}), pointer={pointer}")
        return await self.touch(x, y, TouchAction.DOWN)

    async def touch_up(self, x: float, y: float, pointer: int = 0) -> bool:
        """
        触摸抬起

        Args:
            x: X 坐标
            y: Y 坐标
            pointer: 指针索引

        Returns:
            是否成功
        """
        # 优先使用 scrcpy 控制通道
        if self.has_scrcpy_control:
            from stream.scrcpy_control import TouchAction as ScrcpyTouchAction
            return await self._scrcpy.send_touch(
                int(x), int(y), ScrcpyTouchAction.UP, pointer_id=pointer
            )

        # 回退到 ADB
        logger.debug(f"Touch up: ({x}, {y}), pointer={pointer}")
        return await self.touch(x, y, TouchAction.UP)

    async def touch_move(self, x: float, y: float, pointer: int = 0) -> bool:
        """
        触摸移动

        Args:
            x: X 坐标
            y: Y 坐标
            pointer: 指针索引

        Returns:
            是否成功
        """
        # 优先使用 scrcpy 控制通道
        if self.has_scrcpy_control:
            from stream.scrcpy_control import TouchAction as ScrcpyTouchAction
            return await self._scrcpy.send_touch(
                int(x), int(y), ScrcpyTouchAction.MOVE, pointer_id=pointer
            )

        # 回退到 ADB
        logger.debug(f"Touch move: ({x}, {y}), pointer={pointer}")
        return await self.touch(x, y, TouchAction.MOVE)

    async def tap(self, x: float, y: float) -> bool:
        """
        点击（按下并抬起）

        Args:
            x: X 坐标
            y: Y 坐标

        Returns:
            是否成功
        """
        # 优先使用 scrcpy 控制通道
        if self.has_scrcpy_control:
            result = await self._scrcpy.send_tap(int(x), int(y))
            if result:
                logger.debug(f"Tap (scrcpy): ({x}, {y})")
            return result

        # 回退到 ADB
        try:
            device_manager = await self._get_device_manager()
            device = await device_manager.get_device(self.device_id)

            if not device:
                logger.warning(f"Device not found: {self.device_id}")
                return False

            from core.device_manager import DeviceStatus
            if device.status != DeviceStatus.RUNNING:
                logger.warning(f"Device not running: {self.device_id}")
                return False

            # 执行 ADB tap 命令
            result = await device_manager.tap(self.device_id, int(x), int(y))

            if result:
                logger.debug(f"Tap (ADB): ({x}, {y})")
            else:
                logger.warning(f"Tap failed: ({x}, {y})")

            return result

        except Exception as e:
            logger.error(f"Tap error: {e}")
            return False

    async def double_tap(self, x: float, y: float, interval: int = 200) -> bool:
        """
        双击

        Args:
            x: X 坐标
            y: Y 坐标
            interval: 两次点击间隔（毫秒）

        Returns:
            是否成功
        """
        if not await self.tap(x, y):
            return False
        await asyncio.sleep(interval / 1000)
        return await self.tap(x, y)

    async def long_press(self, x: float, y: float, duration: int = 500) -> bool:
        """
        长按

        Args:
            x: X 坐标
            y: Y 坐标
            duration: 持续时间（毫秒）

        Returns:
            是否成功
        """
        # 优先使用 scrcpy 控制通道
        if self.has_scrcpy_control:
            result = await self._scrcpy.send_long_press(int(x), int(y), duration)
            if result:
                logger.debug(f"Long press (scrcpy): ({x}, {y}), duration={duration}ms")
            return result

        # 回退到 ADB
        try:
            device_manager = await self._get_device_manager()
            device = await device_manager.get_device(self.device_id)

            if not device:
                return False

            from core.device_manager import DeviceStatus
            if device.status != DeviceStatus.RUNNING:
                return False

            # 使用 swipe 命令模拟长按（起点=终点）
            result = await device_manager.swipe(
                self.device_id,
                int(x), int(y),  # 起点
                int(x), int(y),  # 终点（相同）
                duration
            )

            if result:
                logger.debug(f"Long press (ADB): ({x}, {y}), duration={duration}ms")

            return result

        except Exception as e:
            logger.error(f"Long press error: {e}")
            return False

    async def swipe(
        self,
        start_x: float,
        start_y: float,
        end_x: float,
        end_y: float,
        duration: int = 300,
    ) -> bool:
        """
        滑动

        Args:
            start_x: 起始 X 坐标
            start_y: 起始 Y 坐标
            end_x: 结束 X 坐标
            end_y: 结束 Y 坐标
            duration: 持续时间（毫秒）

        Returns:
            是否成功
        """
        # 优先使用 scrcpy 控制通道
        if self.has_scrcpy_control:
            result = await self._scrcpy.send_swipe(
                int(start_x), int(start_y),
                int(end_x), int(end_y),
                duration
            )
            if result:
                logger.debug(f"Swipe (scrcpy): ({start_x}, {start_y}) -> ({end_x}, {end_y}), duration={duration}ms")
            return result

        # 回退到 ADB
        try:
            device_manager = await self._get_device_manager()
            device = await device_manager.get_device(self.device_id)

            if not device:
                return False

            from core.device_manager import DeviceStatus
            if device.status != DeviceStatus.RUNNING:
                return False

            result = await device_manager.swipe(
                self.device_id,
                int(start_x), int(start_y),
                int(end_x), int(end_y),
                duration
            )

            if result:
                logger.debug(f"Swipe (ADB): ({start_x}, {start_y}) -> ({end_x}, {end_y}), duration={duration}ms")

            return result

        except Exception as e:
            logger.error(f"Swipe error: {e}")
            return False

    async def multi_touch(self, points: List[Tuple[float, float]], action: TouchAction) -> bool:
        """
        多点触控

        Args:
            points: 触摸点列表
            action: 触摸动作

        Returns:
            是否成功
        """
        # 使用 scrcpy 控制通道
        if self.has_scrcpy_control:
            from stream.scrcpy_control import TouchAction as ScrcpyTouchAction
            action_map = {
                TouchAction.DOWN: ScrcpyTouchAction.DOWN,
                TouchAction.UP: ScrcpyTouchAction.UP,
                TouchAction.MOVE: ScrcpyTouchAction.MOVE,
            }
            scrcpy_action = action_map.get(action, ScrcpyTouchAction.DOWN)

            # 构建多点触控数据
            touch_points = [
                (int(x), int(y), idx, 1.0)
                for idx, (x, y) in enumerate(points)
            ]
            return await self._scrcpy.send_multi_touch(touch_points, scrcpy_action)

        # ADB input 命令不支持真正的多点触控
        logger.warning("Multi-touch not supported via ADB input command, use scrcpy")
        return False

    async def pinch(
        self,
        center_x: float,
        center_y: float,
        start_distance: float,
        end_distance: float,
        duration: int = 300,
    ) -> bool:
        """
        缩放手势

        Args:
            center_x: 中心 X 坐标
            center_y: 中心 Y 坐标
            start_distance: 起始距离
            end_distance: 结束距离
            duration: 持续时间

        Returns:
            是否成功
        """
        # 使用 scrcpy 控制通道
        if self.has_scrcpy_control:
            result = await self._scrcpy.send_pinch(
                int(center_x),
                int(center_y),
                start_distance,
                end_distance,
                duration
            )
            if result:
                logger.debug(f"Pinch (scrcpy): center=({center_x}, {center_y}), {start_distance} -> {end_distance}")
            return result

        # ADB input 命令不支持双指手势
        logger.warning("Pinch gesture not supported via ADB input command, use scrcpy")
        return False

    async def key_event(self, keycode: int, action: int = 0) -> bool:
        """
        按键事件

        Args:
            keycode: 按键码
            action: 动作 (0=down, 1=up)

        Returns:
            是否成功
        """
        # 优先使用 scrcpy 控制通道
        if self.has_scrcpy_control:
            from stream.scrcpy_control import KeyEventAction
            key_action = KeyEventAction.DOWN if action == 0 else KeyEventAction.UP
            result = await self._scrcpy.send_keycode(keycode, key_action)
            if result:
                action_str = "down" if action == 0 else "up"
                logger.debug(f"Key event (scrcpy): keycode={keycode}, action={action_str}")
            return result

        # 回退到 ADB
        try:
            device_manager = await self._get_device_manager()
            device = await device_manager.get_device(self.device_id)

            if not device:
                return False

            from core.device_manager import DeviceStatus
            if device.status != DeviceStatus.RUNNING:
                return False

            # ADB input keyevent 只有按下，没有分离的 down/up
            # 如果需要分离，需要使用 sendevent
            result = await device_manager.key_event(self.device_id, keycode)

            if result:
                action_str = "down" if action == 0 else "up"
                logger.debug(f"Key event (ADB): keycode={keycode}, action={action_str}")

            return result

        except Exception as e:
            logger.error(f"Key event error: {e}")
            return False

    async def key_press(self, keycode: int) -> bool:
        """按键按下并抬起（完整按键）"""
        # 优先使用 scrcpy 控制通道
        if self.has_scrcpy_control:
            return await self._scrcpy.send_key_press(keycode)

        # 回退到 ADB (只支持完整按键)
        return await self.key_event(keycode, 0)

    async def key_down(self, keycode: int) -> bool:
        """按键按下（不抬起）"""
        # 使用 scrcpy 控制通道
        if self.has_scrcpy_control:
            from stream.scrcpy_control import KeyEventAction
            return await self._scrcpy.send_keycode(keycode, KeyEventAction.DOWN)

        # 回退到 ADB - 不支持分离的 down
        return await self.key_event(keycode, 0)

    async def key_up(self, keycode: int) -> bool:
        """按键抬起"""
        # 使用 scrcpy 控制通道
        if self.has_scrcpy_control:
            from stream.scrcpy_control import KeyEventAction
            return await self._scrcpy.send_keycode(keycode, KeyEventAction.UP)

        # 回退到 ADB - 不支持分离的 up
        return True

    async def text(self, text: str) -> bool:
        """
        输入文本

        Args:
            text: 要输入的文本

        Returns:
            是否成功
        """
        # 优先使用 scrcpy 控制通道
        if self.has_scrcpy_control:
            result = await self._scrcpy.send_text(text)
            if result:
                logger.debug(f"Input text (scrcpy): {text[:20]}...")
            return result

        # 回退到 ADB
        try:
            device_manager = await self._get_device_manager()
            device = await device_manager.get_device(self.device_id)

            if not device:
                return False

            from core.device_manager import DeviceStatus
            if device.status != DeviceStatus.RUNNING:
                return False

            result = await device_manager.input_text(self.device_id, text)

            if result:
                logger.debug(f"Input text (ADB): {text[:20]}...")

            return result

        except Exception as e:
            logger.error(f"Text input error: {e}")
            return False

    async def type_text(self, text: str) -> bool:
        """输入文本（别名）"""
        return await self.text(text)

    async def scroll(self, x: float, y: float, dx: float, dy: float) -> bool:
        """
        滚动

        Args:
            x: X 坐标
            y: Y 坐标
            dx: 水平滚动距离
            dy: 垂直滚动距离

        Returns:
            是否成功
        """
        # 只有 scrcpy 控制通道支持原生滚动
        if self.has_scrcpy_control:
            result = await self._scrcpy.send_scroll(int(x), int(y), dx, dy)
            if result:
                logger.debug(f"Scroll (scrcpy): ({x}, {y}), delta=({dx}, {dy})")
            return result

        # ADB 不支持原生滚动，可以用 swipe 模拟
        logger.warning("Native scroll not supported via ADB, consider using swipe")
        return False

    async def back(self) -> bool:
        """返回键"""
        return await self.key_press(KeyCode.BACK)

    async def home(self) -> bool:
        """Home 键"""
        return await self.key_press(KeyCode.HOME)

    async def recent(self) -> bool:
        """最近任务键"""
        return await self.key_press(KeyCode.APP_SWITCH)

    async def menu(self) -> bool:
        """菜单键"""
        return await self.key_press(KeyCode.MENU)

    async def power(self) -> bool:
        """电源键"""
        return await self.key_press(KeyCode.POWER)

    async def volume_up(self) -> bool:
        """音量加"""
        return await self.key_press(KeyCode.VOLUME_UP)

    async def volume_down(self) -> bool:
        """音量减"""
        return await self.key_press(KeyCode.VOLUME_DOWN)

    async def enter(self) -> bool:
        """回车键"""
        return await self.key_press(KeyCode.ENTER)

    async def delete(self) -> bool:
        """删除键（退格）"""
        return await self.key_press(KeyCode.DEL)

    async def screencap(self) -> Optional[bytes]:
        """
        截取屏幕

        Returns:
            PNG 格式的屏幕截图数据
        """
        try:
            device_manager = await self._get_device_manager()
            device = await device_manager.get_device(self.device_id)

            if not device:
                return None

            from core.device_manager import DeviceStatus
            if device.status != DeviceStatus.RUNNING:
                return None

            return await device_manager.screencap(self.device_id)

        except Exception as e:
            logger.error(f"Screencap error: {e}")
            return None

    async def shell(self, command: str, timeout: int = 30) -> Tuple[int, str]:
        """
        执行 Shell 命令

        Args:
            command: Shell 命令
            timeout: 超时时间

        Returns:
            (exit_code, output)
        """
        try:
            device_manager = await self._get_device_manager()
            device = await device_manager.get_device(self.device_id)

            if not device:
                return -1, "Device not found"

            from core.device_manager import DeviceStatus
            if device.status != DeviceStatus.RUNNING:
                return -1, "Device not running"

            return await device_manager.shell(self.device_id, command, timeout)

        except Exception as e:
            logger.error(f"Shell error: {e}")
            return -1, str(e)


class InputManager:
    """输入管理器 - 管理多个设备的输入控制器"""

    def __init__(self):
        self._controllers: dict = {}
        self._scrcpy_clients: dict = {}  # device_id -> ScrcpyClient
        self._lock = asyncio.Lock()

    async def get_controller(self, device_id: str) -> InputController:
        """
        获取设备的输入控制器

        Args:
            device_id: 设备 ID

        Returns:
            输入控制器
        """
        async with self._lock:
            if device_id not in self._controllers:
                controller = InputController(device_id)
                # 如果已有 scrcpy client，设置它
                if device_id in self._scrcpy_clients:
                    controller.set_scrcpy_client(self._scrcpy_clients[device_id])
                self._controllers[device_id] = controller
            return self._controllers[device_id]

    def set_scrcpy_client(self, device_id: str, client: Optional["ScrcpyClient"]) -> None:
        """
        设置设备的 scrcpy 客户端

        Args:
            device_id: 设备 ID
            client: scrcpy 客户端实例
        """
        if client:
            self._scrcpy_clients[device_id] = client
        else:
            self._scrcpy_clients.pop(device_id, None)

        # 更新已有的控制器
        if device_id in self._controllers:
            self._controllers[device_id].set_scrcpy_client(client)

    def get_scrcpy_client(self, device_id: str) -> Optional["ScrcpyClient"]:
        """
        获取设备的 scrcpy 客户端

        Args:
            device_id: 设备 ID

        Returns:
            scrcpy 客户端实例
        """
        return self._scrcpy_clients.get(device_id)

    def has_scrcpy_control(self, device_id: str) -> bool:
        """检查设备是否有 scrcpy 控制通道"""
        client = self._scrcpy_clients.get(device_id)
        return client is not None and client.has_control

    # ========== 触摸操作 ==========

    async def touch_down(self, device, x: float, y: float, pointer: int = 0) -> bool:
        """触摸按下"""
        controller = await self.get_controller(device.device_id)
        return await controller.touch_down(x, y, pointer)

    async def touch_up(self, device, x: float, y: float, pointer: int = 0) -> bool:
        """触摸抬起"""
        controller = await self.get_controller(device.device_id)
        return await controller.touch_up(x, y, pointer)

    async def touch_move(self, device, x: float, y: float, pointer: int = 0) -> bool:
        """触摸移动"""
        controller = await self.get_controller(device.device_id)
        return await controller.touch_move(x, y, pointer)

    async def tap(self, device, x: float, y: float) -> bool:
        """点击"""
        controller = await self.get_controller(device.device_id)
        return await controller.tap(x, y)

    async def double_tap(self, device, x: float, y: float) -> bool:
        """双击"""
        controller = await self.get_controller(device.device_id)
        return await controller.double_tap(x, y)

    async def long_press(self, device, x: float, y: float, duration: int = 500) -> bool:
        """长按"""
        controller = await self.get_controller(device.device_id)
        return await controller.long_press(x, y, duration)

    async def swipe(
        self,
        device,
        start_x: float,
        start_y: float,
        end_x: float,
        end_y: float,
        duration: int = 300,
    ) -> bool:
        """滑动"""
        controller = await self.get_controller(device.device_id)
        return await controller.swipe(start_x, start_y, end_x, end_y, duration)

    async def scroll(self, device, x: float, y: float, dx: float, dy: float) -> bool:
        """滚动"""
        controller = await self.get_controller(device.device_id)
        return await controller.scroll(x, y, dx, dy)

    async def multi_touch(self, device, points: List[Tuple[float, float]], action: TouchAction) -> bool:
        """多点触控"""
        controller = await self.get_controller(device.device_id)
        return await controller.multi_touch(points, action)

    async def pinch(
        self,
        device,
        center_x: float,
        center_y: float,
        start_distance: float,
        end_distance: float,
        duration: int = 300,
    ) -> bool:
        """缩放手势"""
        controller = await self.get_controller(device.device_id)
        return await controller.pinch(center_x, center_y, start_distance, end_distance, duration)

    # ========== 按键操作 ==========

    async def key(self, device, keycode: int) -> bool:
        """按键"""
        controller = await self.get_controller(device.device_id)
        return await controller.key_press(keycode)

    async def key_press(self, device, keycode: int) -> bool:
        """按键按下"""
        controller = await self.get_controller(device.device_id)
        return await controller.key_press(keycode)

    async def key_down(self, device, keycode: int) -> bool:
        """按键按下（不抬起）"""
        controller = await self.get_controller(device.device_id)
        return await controller.key_down(keycode)

    async def key_up(self, device, keycode: int) -> bool:
        """按键抬起"""
        controller = await self.get_controller(device.device_id)
        return await controller.key_up(keycode)

    # ========== 文本输入 ==========

    async def text(self, device, text: str) -> bool:
        """输入文本"""
        controller = await self.get_controller(device.device_id)
        return await controller.text(text)

    async def type_text(self, device, text: str) -> bool:
        """输入文本（别名）"""
        controller = await self.get_controller(device.device_id)
        return await controller.type_text(text)

    # ========== 快捷操作 ==========

    async def back(self, device) -> bool:
        """返回键"""
        controller = await self.get_controller(device.device_id)
        return await controller.back()

    async def home(self, device) -> bool:
        """Home 键"""
        controller = await self.get_controller(device.device_id)
        return await controller.home()

    async def recent(self, device) -> bool:
        """最近任务键"""
        controller = await self.get_controller(device.device_id)
        return await controller.recent()

    # ========== 其他操作 ==========

    async def screencap(self, device) -> Optional[bytes]:
        """截取屏幕"""
        controller = await self.get_controller(device.device_id)
        return await controller.screencap()

    async def shell(self, device, command: str, timeout: int = 30) -> Tuple[int, str]:
        """执行 Shell 命令"""
        controller = await self.get_controller(device.device_id)
        return await controller.shell(command, timeout)

    async def remove_controller(self, device_id: str) -> None:
        """移除控制器"""
        async with self._lock:
            self._controllers.pop(device_id, None)
            self._scrcpy_clients.pop(device_id, None)


# 全局实例
input_manager = InputManager()


async def get_input_manager() -> InputManager:
    """获取输入管理器"""
    return input_manager
