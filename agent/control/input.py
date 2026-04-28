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
    DOWN = "down"
    UP = "up"
    MOVE = "move"
    CANCEL = "cancel"


@dataclass
class TouchPoint:
    x: float
    y: float
    pressure: float = 1.0
    timestamp: int = 0


@dataclass
class KeyEvent:
    keycode: int
    action: int
    timestamp: int = 0


class KeyCode:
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
    DEL = 67
    TAB = 61
    SPACE = 62
    DPAD_UP = 19
    DPAD_DOWN = 20
    DPAD_LEFT = 21
    DPAD_RIGHT = 22
    DPAD_CENTER = 23
    APP_SWITCH = 187


class InputController:
    """
    输入控制器
    优先使用 scrcpy 控制通道（低延迟、支持多点触控）
    回退到 ADB 命令（兼容性）
    """

    def __init__(self, device_id: str, scrcpy_client: Optional["ScrcpyClient"] = None):
        self.device_id = device_id
        self._scrcpy = scrcpy_client
        self._touch_sequence_id = 0

    def set_scrcpy_client(self, client: Optional["ScrcpyClient"]) -> None:
        self._scrcpy = client
        if client:
            logger.debug(f"InputController: scrcpy client set for {self.device_id}")

    @property
    def has_scrcpy_control(self) -> bool:
        return self._scrcpy is not None and self._scrcpy.has_control

    async def _get_device_manager(self):
        from core.device_manager import device_manager
        return device_manager

    async def touch(self, x: float, y: float, action: TouchAction = TouchAction.DOWN) -> bool:
        if self.has_scrcpy_control:
            from stream.scrcpy_control import TouchAction as ScrcpyTouchAction
            action_map = {
                TouchAction.DOWN: ScrcpyTouchAction.DOWN,
                TouchAction.UP: ScrcpyTouchAction.UP,
                TouchAction.MOVE: ScrcpyTouchAction.MOVE,
                TouchAction.CANCEL: ScrcpyTouchAction.UP,
            }
            scrcpy_action = action_map.get(action, ScrcpyTouchAction.DOWN)
            return await self._scrcpy.send_touch(int(x), int(y), scrcpy_action)

        try:
            device_manager = await self._get_device_manager()
            device = await device_manager.get_device(self.device_id)

            if not device:
                logger.warning(f"Device not found: {self.device_id}")
                return False

            from core.models import DeviceStatus
            if device.status != DeviceStatus.RUNNING:
                logger.warning(f"Device not running: {self.device_id}")
                return False

            if action == TouchAction.DOWN:
                logger.debug(f"Touch down at ({x}, {y})")
                return True
            elif action == TouchAction.UP:
                logger.debug(f"Touch up at ({x}, {y})")
                return True
            elif action == TouchAction.MOVE:
                logger.debug(f"Touch move to ({x}, {y})")
                return True

            return True

        except Exception as e:
            logger.error(f"Touch error: {e}")
            return False

    async def touch_down(self, x: float, y: float, pointer: int = 0) -> bool:
        if self.has_scrcpy_control:
            from stream.scrcpy_control import TouchAction as ScrcpyTouchAction
            return await self._scrcpy.send_touch(
                int(x), int(y), ScrcpyTouchAction.DOWN, pointer_id=pointer
            )

        logger.debug(f"Touch down: ({x}, {y}), pointer={pointer}")
        return await self.touch(x, y, TouchAction.DOWN)

    async def touch_up(self, x: float, y: float, pointer: int = 0) -> bool:
        if self.has_scrcpy_control:
            from stream.scrcpy_control import TouchAction as ScrcpyTouchAction
            return await self._scrcpy.send_touch(
                int(x), int(y), ScrcpyTouchAction.UP, pointer_id=pointer
            )

        logger.debug(f"Touch up: ({x}, {y}), pointer={pointer}")
        return await self.touch(x, y, TouchAction.UP)

    async def touch_move(self, x: float, y: float, pointer: int = 0) -> bool:
        if self.has_scrcpy_control:
            from stream.scrcpy_control import TouchAction as ScrcpyTouchAction
            return await self._scrcpy.send_touch(
                int(x), int(y), ScrcpyTouchAction.MOVE, pointer_id=pointer
            )

        logger.debug(f"Touch move: ({x}, {y}), pointer={pointer}")
        return await self.touch(x, y, TouchAction.MOVE)

    async def tap(self, x: float, y: float) -> bool:
        if self.has_scrcpy_control:
            result = await self._scrcpy.send_tap(int(x), int(y))
            if result:
                logger.debug(f"Tap (scrcpy): ({x}, {y})")
            return result

        try:
            device_manager = await self._get_device_manager()
            device = await device_manager.get_device(self.device_id)

            if not device:
                logger.warning(f"Device not found: {self.device_id}")
                return False

            from core.models import DeviceStatus
            if device.status != DeviceStatus.RUNNING:
                logger.warning(f"Device not running: {self.device_id}")
                return False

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
        if not await self.tap(x, y):
            return False
        await asyncio.sleep(interval / 1000)
        return await self.tap(x, y)

    async def long_press(self, x: float, y: float, duration: int = 500) -> bool:
        if self.has_scrcpy_control:
            result = await self._scrcpy.send_long_press(int(x), int(y), duration)
            if result:
                logger.debug(f"Long press (scrcpy): ({x}, {y}), duration={duration}ms")
            return result

        try:
            device_manager = await self._get_device_manager()
            device = await device_manager.get_device(self.device_id)

            if not device:
                return False

            from core.models import DeviceStatus
            if device.status != DeviceStatus.RUNNING:
                return False

            result = await device_manager.swipe(
                self.device_id,
                int(x), int(y),
                int(x), int(y),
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
        if self.has_scrcpy_control:
            result = await self._scrcpy.send_swipe(
                int(start_x), int(start_y),
                int(end_x), int(end_y),
                duration
            )
            if result:
                logger.debug(f"Swipe (scrcpy): ({start_x}, {start_y}) -> ({end_x}, {end_y}), duration={duration}ms")
            return result

        try:
            device_manager = await self._get_device_manager()
            device = await device_manager.get_device(self.device_id)

            if not device:
                return False

            from core.models import DeviceStatus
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
        if self.has_scrcpy_control:
            from stream.scrcpy_control import TouchAction as ScrcpyTouchAction
            action_map = {
                TouchAction.DOWN: ScrcpyTouchAction.DOWN,
                TouchAction.UP: ScrcpyTouchAction.UP,
                TouchAction.MOVE: ScrcpyTouchAction.MOVE,
            }
            scrcpy_action = action_map.get(action, ScrcpyTouchAction.DOWN)

            touch_points = [
                (int(x), int(y), idx, 1.0)
                for idx, (x, y) in enumerate(points)
            ]
            return await self._scrcpy.send_multi_touch(touch_points, scrcpy_action)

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

        logger.warning("Pinch gesture not supported via ADB input command, use scrcpy")
        return False

    async def key_event(self, keycode: int, action: int = 0) -> bool:
        if self.has_scrcpy_control:
            from stream.scrcpy_control import KeyEventAction
            key_action = KeyEventAction.DOWN if action == 0 else KeyEventAction.UP
            result = await self._scrcpy.send_keycode(keycode, key_action)
            if result:
                action_str = "down" if action == 0 else "up"
                logger.debug(f"Key event (scrcpy): keycode={keycode}, action={action_str}")
            return result

        try:
            device_manager = await self._get_device_manager()
            device = await device_manager.get_device(self.device_id)

            if not device:
                return False

            from core.models import DeviceStatus
            if device.status != DeviceStatus.RUNNING:
                return False

            result = await device_manager.key_event(self.device_id, keycode)

            if result:
                action_str = "down" if action == 0 else "up"
                logger.debug(f"Key event (ADB): keycode={keycode}, action={action_str}")

            return result

        except Exception as e:
            logger.error(f"Key event error: {e}")
            return False

    async def key_press(self, keycode: int) -> bool:
        if self.has_scrcpy_control:
            return await self._scrcpy.send_key_press(keycode)

        return await self.key_event(keycode, 0)

    async def key_down(self, keycode: int) -> bool:
        if self.has_scrcpy_control:
            from stream.scrcpy_control import KeyEventAction
            return await self._scrcpy.send_keycode(keycode, KeyEventAction.DOWN)

        return await self.key_event(keycode, 0)

    async def key_up(self, keycode: int) -> bool:
        if self.has_scrcpy_control:
            from stream.scrcpy_control import KeyEventAction
            return await self._scrcpy.send_keycode(keycode, KeyEventAction.UP)

        return True

    async def text(self, text: str) -> bool:
        if self.has_scrcpy_control:
            result = await self._scrcpy.send_text(text)
            if result:
                logger.debug(f"Input text (scrcpy): {text[:20]}...")
            return result

        try:
            device_manager = await self._get_device_manager()
            device = await device_manager.get_device(self.device_id)

            if not device:
                return False

            from core.models import DeviceStatus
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
        return await self.text(text)

    async def scroll(self, x: float, y: float, dx: float, dy: float) -> bool:
        if self.has_scrcpy_control:
            result = await self._scrcpy.send_scroll(int(x), int(y), dx, dy)
            if result:
                logger.debug(f"Scroll (scrcpy): ({x}, {y}), delta=({dx}, {dy})")
            return result

        logger.warning("Native scroll not supported via ADB, consider using swipe")
        return False

    async def back(self) -> bool:
        return await self.key_press(KeyCode.BACK)

    async def home(self) -> bool:
        return await self.key_press(KeyCode.HOME)

    async def recent(self) -> bool:
        return await self.key_press(KeyCode.APP_SWITCH)

    async def menu(self) -> bool:
        return await self.key_press(KeyCode.MENU)

    async def power(self) -> bool:
        return await self.key_press(KeyCode.POWER)

    async def volume_up(self) -> bool:
        return await self.key_press(KeyCode.VOLUME_UP)

    async def volume_down(self) -> bool:
        return await self.key_press(KeyCode.VOLUME_DOWN)

    async def enter(self) -> bool:
        return await self.key_press(KeyCode.ENTER)

    async def delete(self) -> bool:
        return await self.key_press(KeyCode.DEL)

    async def screencap(self) -> Optional[bytes]:
        try:
            device_manager = await self._get_device_manager()
            device = await device_manager.get_device(self.device_id)

            if not device:
                return None

            from core.models import DeviceStatus
            if device.status != DeviceStatus.RUNNING:
                return None

            return await device_manager.screencap(self.device_id)

        except Exception as e:
            logger.error(f"Screencap error: {e}")
            return None

    async def shell(self, command: str, timeout: int = 30) -> Tuple[int, str]:
        try:
            device_manager = await self._get_device_manager()
            device = await device_manager.get_device(self.device_id)

            if not device:
                return -1, "Device not found"

            from core.models import DeviceStatus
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
        self._scrcpy_clients: dict = {}
        self._lock = asyncio.Lock()

    async def get_controller(self, device_id: str) -> InputController:
        async with self._lock:
            if device_id not in self._controllers:
                controller = InputController(device_id)
                if device_id in self._scrcpy_clients:
                    controller.set_scrcpy_client(self._scrcpy_clients[device_id])
                self._controllers[device_id] = controller
            return self._controllers[device_id]

    def set_scrcpy_client(self, device_id: str, client: Optional["ScrcpyClient"]) -> None:
        if client:
            self._scrcpy_clients[device_id] = client
        else:
            self._scrcpy_clients.pop(device_id, None)

        if device_id in self._controllers:
            self._controllers[device_id].set_scrcpy_client(client)

    def get_scrcpy_client(self, device_id: str) -> Optional["ScrcpyClient"]:
        return self._scrcpy_clients.get(device_id)

    def has_scrcpy_control(self, device_id: str) -> bool:
        client = self._scrcpy_clients.get(device_id)
        return client is not None and client.has_control

    async def touch_down(self, device, x: float, y: float, pointer: int = 0) -> bool:
        controller = await self.get_controller(device.device_id)
        return await controller.touch_down(x, y, pointer)

    async def touch_up(self, device, x: float, y: float, pointer: int = 0) -> bool:
        controller = await self.get_controller(device.device_id)
        return await controller.touch_up(x, y, pointer)

    async def touch_move(self, device, x: float, y: float, pointer: int = 0) -> bool:
        controller = await self.get_controller(device.device_id)
        return await controller.touch_move(x, y, pointer)

    async def tap(self, device, x: float, y: float) -> bool:
        controller = await self.get_controller(device.device_id)
        return await controller.tap(x, y)

    async def double_tap(self, device, x: float, y: float) -> bool:
        controller = await self.get_controller(device.device_id)
        return await controller.double_tap(x, y)

    async def long_press(self, device, x: float, y: float, duration: int = 500) -> bool:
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
        controller = await self.get_controller(device.device_id)
        return await controller.swipe(start_x, start_y, end_x, end_y, duration)

    async def scroll(self, device, x: float, y: float, dx: float, dy: float) -> bool:
        controller = await self.get_controller(device.device_id)
        return await controller.scroll(x, y, dx, dy)

    async def multi_touch(self, device, points: List[Tuple[float, float]], action: TouchAction) -> bool:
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
        controller = await self.get_controller(device.device_id)
        return await controller.pinch(center_x, center_y, start_distance, end_distance, duration)

    async def key(self, device, keycode: int) -> bool:
        controller = await self.get_controller(device.device_id)
        return await controller.key_press(keycode)

    async def key_press(self, device, keycode: int) -> bool:
        controller = await self.get_controller(device.device_id)
        return await controller.key_press(keycode)

    async def key_down(self, device, keycode: int) -> bool:
        controller = await self.get_controller(device.device_id)
        return await controller.key_down(keycode)

    async def key_up(self, device, keycode: int) -> bool:
        controller = await self.get_controller(device.device_id)
        return await controller.key_up(keycode)

    async def text(self, device, text: str) -> bool:
        controller = await self.get_controller(device.device_id)
        return await controller.text(text)

    async def type_text(self, device, text: str) -> bool:
        controller = await self.get_controller(device.device_id)
        return await controller.type_text(text)

    async def back(self, device) -> bool:
        controller = await self.get_controller(device.device_id)
        return await controller.back()

    async def home(self, device) -> bool:
        controller = await self.get_controller(device.device_id)
        return await controller.home()

    async def recent(self, device) -> bool:
        controller = await self.get_controller(device.device_id)
        return await controller.recent()

    async def screencap(self, device) -> Optional[bytes]:
        controller = await self.get_controller(device.device_id)
        return await controller.screencap()

    async def shell(self, device, command: str, timeout: int = 30) -> Tuple[int, str]:
        controller = await self.get_controller(device.device_id)
        return await controller.shell(command, timeout)

    async def remove_controller(self, device_id: str) -> None:
        async with self._lock:
            self._controllers.pop(device_id, None)
            self._scrcpy_clients.pop(device_id, None)


input_manager = InputManager()


async def get_input_manager() -> InputManager:
    return input_manager
