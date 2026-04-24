"""
图像识别模块
使用 OpenCV 模板匹配和多点找色实现屏幕截图中的元素查找
"""
import asyncio
import io
import re
from typing import Optional, Tuple, List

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

    async def find_multi_color(
        self,
        device_id: str,
        first_color: str,
        offset_colors: str,
        region: Optional[Tuple[int, int, int, int]] = None,
        threshold: float = 0.9,
    ) -> Optional[Tuple[int, int]]:
        """
        多点找色 - 在屏幕区域中查找颜色组合

        Args:
            device_id: 设备 ID
            first_color: 第一个颜色 (hex: "ffffff")
            offset_colors: 偏移颜色字符串，格式: "dx1|dy1|color1|dx2|dy2|color2|..."
            region: 搜索区域 (x, y, width, height)，None 表示全屏
            threshold: 匹配阈值 (0.0-1.0)

        Returns:
            匹配位置的 (x, y) 或 None

        Example:
            # 查找颜色 "ffffff"，周围有 "a7a8a8" 在偏移 (-7, -15)
            await matcher.find_multi_color(
                device_id,
                "ffffff",
                "-7|-15|a7a8a8|-31|-4|ffffff",
                region=(0, 0, 1080, 1920)
            )
        """
        screenshot = await self._take_screenshot(device_id)
        if screenshot is None:
            return None

        return self._find_multi_color_in_image(screenshot, first_color, offset_colors, region, threshold)

    async def find_multi_color_loop(
        self,
        device_id: str,
        first_color: str,
        offset_colors: str,
        region: Optional[Tuple[int, int, int, int]] = None,
        threshold: float = 0.9,
        timeout: float = 0,
        interval: float = 0.5,
    ) -> Optional[Tuple[int, int]]:
        """
        多点找色循环 - 持续查找直到找到或超时

        Args:
            device_id: 设备 ID
            first_color: 第一个颜色
            offset_colors: 偏移颜色字符串
            region: 搜索区域
            threshold: 匹配阈值
            timeout: 超时时间（秒），0 表示无限循环
            interval: 每次查找间隔（秒）

        Returns:
            匹配位置的 (x, y) 或 None
        """
        import time
        start_time = time.time()

        while True:
            pos = await self.find_multi_color(device_id, first_color, offset_colors, region, threshold)
            if pos:
                return pos

            if timeout > 0 and (time.time() - start_time) >= timeout:
                logger.warning(f"find_multi_color_loop timeout after {timeout}s")
                return None

            await asyncio.sleep(interval)

    async def find_multi_color_and_tap(
        self,
        device_id: str,
        first_color: str,
        offset_colors: str,
        region: Optional[Tuple[int, int, int, int]] = None,
        threshold: float = 0.9,
        timeout: float = 10.0,
        interval: float = 0.5,
    ) -> bool:
        """
        多点找色并点击 - 持续查找直到找到并点击

        Returns:
            True 如果找到并点击成功
        """
        elapsed = 0.0
        while elapsed < timeout:
            pos = await self.find_multi_color(device_id, first_color, offset_colors, region, threshold)
            if pos:
                await self._device_manager.tap(device_id, pos[0], pos[1])
                return True

            await asyncio.sleep(interval)
            elapsed += interval

        logger.warning(f"find_multi_color_and_tap: not found within {timeout}s")
        return False

    def _parse_color(self, color_str: str) -> Optional[Tuple[int, int, int]]:
        """将 hex 颜色字符串转换为 RGB 元组"""
        color_str = color_str.strip().lower()
        if not re.match(r'^[0-9a-f]{6}$', color_str):
            return None
        return (
            int(color_str[0:2], 16),
            int(color_str[2:4], 16),
            int(color_str[4:6], 16),
        )

    def _parse_offset_colors(self, offset_colors: str) -> List[Tuple[int, int, Tuple[int, int, int]]]:
        """
        解析偏移颜色字符串
        格式: "dx1|dy1|color1|dx2|dy2|color2|..."
        """
        parts = offset_colors.split('|')
        if len(parts) % 3 != 0:
            logger.error(f"Invalid offset_colors format: expected multiples of 3, got {len(parts)}")
            return []

        result = []
        for i in range(0, len(parts), 3):
            try:
                dx = int(parts[i])
                dy = int(parts[i + 1])
                color = self._parse_color(parts[i + 2])
                if color:
                    result.append((dx, dy, color))
            except ValueError:
                continue

        return result

    def _find_multi_color_in_image(
        self,
        screenshot: np.ndarray,
        first_color: str,
        offset_colors: str,
        region: Optional[Tuple[int, int, int, int]],
        threshold: float,
    ) -> Optional[Tuple[int, int]]:
        """
        在截图中执行多点找色

        Args:
            screenshot: BGR 格式的 OpenCV 图像
            first_color: 第一个颜色 (hex)
            offset_colors: 偏移颜色字符串
            region: 搜索区域 (x, y, width, height)
            threshold: 匹配阈值

        Returns:
            匹配位置的 (x, y) 或 None
        """
        first_rgb = self._parse_color(first_color)
        if first_rgb is None:
            logger.error(f"Invalid first_color: {first_color}")
            return None

        offsets = self._parse_offset_colors(offset_colors)
        if not offsets:
            logger.error("No valid offset colors parsed")
            return None

        first_bgr = (first_rgb[2], first_rgb[1], first_rgb[0])
        offset_bgrs = [(dx, dy, (c[2], c[1], c[0])) for dx, dy, c in offsets]

        h, w = screenshot.shape[:2]
        x_start, y_start = 0, 0
        x_end, y_end = w, h

        if region:
            rx, ry, rw, rh = region
            x_start = max(0, rx)
            y_start = max(0, ry)
            x_end = min(w, rx + rw)
            y_end = min(h, ry + rh)

        bgr_first = np.array([first_bgr], dtype=np.uint8)
        first_lower = np.array([[[max(0, c - 5) for c in first_bgr]]], dtype=np.uint8)
        first_upper = np.array([[[min(255, c + 6) for c in first_bgr]]], dtype=np.uint8)

        roi = screenshot[y_start:y_end, x_start:x_end]

        mask = cv2.inRange(roi, first_lower[0][0], first_upper[0][0])

        locations = cv2.findNonZero(mask)
        if locations is None:
            return None

        locations = locations.reshape(-1, 2)

        best_match = None
        best_match_count = 0

        for loc in locations:
            px, py = int(loc[0]) + x_start, int(loc[1]) + y_start

            match_count = 0
            for dx, dy, (br, bg, bb) in offset_bgrs:
                ox, oy = px + dx, py + dy
                if ox < 0 or oy < 0 or ox >= w or oy >= h:
                    break

                pixel = screenshot[oy, ox]
                color_lower = np.array([max(0, br - 5), max(0, bg - 5), max(0, bb - 5)], dtype=np.uint8)
                color_upper = np.array([min(255, br + 6), min(255, bg + 6), min(255, bb + 6)], dtype=np.uint8)

                if np.all(pixel >= color_lower) and np.all(pixel <= color_upper):
                    match_count += 1
                else:
                    break

            if match_count > best_match_count:
                best_match_count = match_count
                best_match = (px, py)

            if match_count == len(offsets):
                logger.debug(f"find_multi_color: found perfect match at ({px}, {py})")
                return (px, py)

        if best_match and best_match_count > 0:
            match_ratio = best_match_count / len(offsets)
            if match_ratio >= threshold:
                logger.debug(f"find_multi_color: found at ({best_match[0]}, {best_match[1]}) with {match_ratio:.1%} match")
                return best_match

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
