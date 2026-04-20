"""
图像识别模块
使用 OpenCV 模板匹配实现屏幕截图中的图像查找
"""
import asyncio
import io
from typing import Optional, Tuple

import cv2
import numpy as np
from loguru import logger
from PIL import Image


class ImageMatcher:
    def __init__(self, device_manager, threshold: float = 0.8):
        self._device_manager = device_manager
        self._threshold = threshold

    async def find_image(
        self,
        device_id: str,
        template: bytes,
        threshold: Optional[float] = None,
    ) -> Optional[Tuple[int, int]]:
        screenshot = await self._take_screenshot(device_id)
        if screenshot is None:
            return None

        template_img = self._load_image(template)
        if template_img is None:
            logger.error("Failed to load template image")
            return None

        thresh = threshold or self._threshold
        result = self._match(screenshot, template_img, thresh)
        return result

    async def find_and_tap(
        self,
        device_id: str,
        template: bytes,
        threshold: Optional[float] = None,
        timeout: float = 10.0,
        interval: float = 1.0,
    ) -> bool:
        elapsed = 0.0
        while elapsed < timeout:
            pos = await self.find_image(device_id, template, threshold)
            if pos:
                await self._device_manager.tap(device_id, pos[0], pos[1])
                return True

            await asyncio.sleep(interval)
            elapsed += interval

        logger.warning(f"Image not found within {timeout}s on device {device_id}")
        return False

    async def wait_image(
        self,
        device_id: str,
        template: bytes,
        threshold: Optional[float] = None,
        timeout: float = 30.0,
        interval: float = 1.0,
    ) -> Optional[Tuple[int, int]]:
        elapsed = 0.0
        while elapsed < timeout:
            pos = await self.find_image(device_id, template, threshold)
            if pos:
                return pos

            await asyncio.sleep(interval)
            elapsed += interval

        return None

    async def _take_screenshot(self, device_id: str) -> Optional[np.ndarray]:
        try:
            screenshot_bytes = await self._device_manager.screencap(device_id)
            if screenshot_bytes is None:
                return None

            img_array = np.frombuffer(screenshot_bytes, dtype=np.uint8)
            img = cv2.imdecode(img_array, cv2.IMREAD_COLOR)
            return img
        except Exception as e:
            logger.error(f"Failed to take screenshot: {e}")
            return None

    def _load_image(self, image_data: bytes) -> Optional[np.ndarray]:
        try:
            img_array = np.frombuffer(image_data, dtype=np.uint8)
            img = cv2.imdecode(img_array, cv2.IMREAD_COLOR)
            return img
        except Exception as e:
            logger.error(f"Failed to load image: {e}")
            return None

    def _match(
        self,
        screenshot: np.ndarray,
        template: np.ndarray,
        threshold: float,
    ) -> Optional[Tuple[int, int]]:
        if screenshot is None or template is None:
            return None

        if template.shape[0] > screenshot.shape[0] or template.shape[1] > screenshot.shape[1]:
            logger.warning("Template is larger than screenshot")
            return None

        result = cv2.matchTemplate(screenshot, template, cv2.TM_CCOEFF_NORMED)
        _, max_val, _, max_loc = cv2.minMaxLoc(result)

        if max_val >= threshold:
            center_x = max_loc[0] + template.shape[1] // 2
            center_y = max_loc[1] + template.shape[0] // 2
            logger.debug(f"Image matched at ({center_x}, {center_y}), confidence: {max_val:.3f}")
            return (center_x, center_y)

        return None
