import asyncio
from typing import Optional

from loguru import logger

from core.models import DeviceStatus


class InputController:
    def __init__(self, device_manager):
        self._dm = device_manager

    def _get_scrcpy_manager(self):
        from stream.scrcpy import get_scrcpy_manager
        return get_scrcpy_manager()

    async def tap(self, device_id: str, x: int, y: int) -> bool:
        scrcpy_manager = self._get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        px, py = self._dm._normalize_coords(device_id, x, y)
        return await scrcpy_manager.send_tap(device_id, px, py)

    async def swipe(
        self, device_id: str, x1: int, y1: int, x2: int, y2: int, duration_ms: int = 300
    ) -> bool:
        scrcpy_manager = self._get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        px1, py1 = self._dm._normalize_coords(device_id, x1, y1)
        px2, py2 = self._dm._normalize_coords(device_id, x2, y2)
        return await scrcpy_manager.send_swipe(device_id, px1, py1, px2, py2, duration_ms)

    async def input_text(self, device_id: str, text: str) -> bool:
        scrcpy_manager = self._get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        return await scrcpy_manager.send_text(device_id, text)

    async def key_event(self, device_id: str, keycode: int) -> bool:
        scrcpy_manager = self._get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        return await scrcpy_manager.send_key_press(device_id, keycode)

    async def long_press(self, device_id: str, x: int, y: int, duration_ms: int = 500) -> bool:
        scrcpy_manager = self._get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        px, py = self._dm._normalize_coords(device_id, x, y)
        return await scrcpy_manager.send_long_press(device_id, px, py, duration_ms)

    async def scroll(self, device_id: str, x: int, y: int, dx: float, dy: float) -> bool:
        scrcpy_manager = self._get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        px, py = self._dm._normalize_coords(device_id, x, y)
        return await scrcpy_manager.send_scroll(device_id, px, py, dx, dy)

    async def set_clipboard(self, device_id: str, text: str, paste: bool = False) -> bool:
        scrcpy_manager = self._get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        return await scrcpy_manager.send_set_clipboard(device_id, text, paste)

    async def get_clipboard(self, device_id: str) -> bool:
        scrcpy_manager = self._get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        return await scrcpy_manager.send_get_clipboard(device_id)

    async def rotate_device(self, device_id: str) -> bool:
        scrcpy_manager = self._get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        return await scrcpy_manager.send_rotate(device_id)

    async def pinch(
        self,
        device_id: str,
        center_x: int,
        center_y: int,
        start_distance: float,
        end_distance: float,
        duration_ms: int = 300,
    ) -> bool:
        scrcpy_manager = self._get_scrcpy_manager()
        if not scrcpy_manager.has_control(device_id):
            logger.warning(f"No scrcpy control channel for device {device_id}")
            return False
        return await scrcpy_manager.send_pinch(
            device_id, center_x, center_y, start_distance, end_distance, duration_ms
        )
