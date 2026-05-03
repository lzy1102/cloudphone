"""
图像识别模块
使用 OpenCV 模板匹配和多点找色实现屏幕截图中的元素查找

多点找色算法：向量化偏移验证
- cv2.inRange 找首色 → mask
- 对每个偏移点，平移 mask 并验证偏移颜色
- numpy 布尔索引取交集 → 最终匹配点
- 性能：1080x2400 全屏搜索 ~50-200ms（原逐像素循环 ~2-5s）
"""
import asyncio
import re
import time
from typing import Dict, List, Optional, Tuple

import cv2
import numpy as np
from loguru import logger


_DEFAULT_COLOR_TOLERANCE = 10
_DEFAULT_SIMILARITY = 1


class ImageMatcher:
    def __init__(self, device_manager, threshold: float = 0.8):
        self._device_manager = device_manager
        self._threshold = threshold
        self._screenshot_cache: Dict[str, Tuple[float, np.ndarray]] = {}
        self._cache_ttl = 0.5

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
        color_tolerance: int = _DEFAULT_COLOR_TOLERANCE,
        similarity: int = _DEFAULT_SIMILARITY,
        find_all: bool = False,
        ref_width: int = 0,
        ref_height: int = 0,
    ) -> Optional[Tuple[int, int]]:
        screenshot = await self._take_screenshot(device_id)
        if screenshot is None:
            return [] if find_all else None

        h, w = screenshot.shape[:2]

        if ref_width > 0 and ref_height > 0 and (ref_width != w or ref_height != h) and region:
            sx = w / ref_width
            sy = h / ref_height
            region = (
                int(region[0] * sx),
                int(region[1] * sy),
                int(region[2] * sx),
                int(region[3] * sy),
            )
            logger.debug(f"find_multi_color: scaled region to {region} for screenshot {w}x{h}")

        return self._find_multi_color_in_image(
            screenshot, first_color, offset_colors, region, threshold,
            color_tolerance, similarity, find_all,
        )

    async def find_multi_color_loop(
        self,
        device_id: str,
        first_color: str,
        offset_colors: str,
        region: Optional[Tuple[int, int, int, int]] = None,
        threshold: float = 0.9,
        timeout: float = 0,
        interval: float = 0.5,
        color_tolerance: int = _DEFAULT_COLOR_TOLERANCE,
        similarity: int = _DEFAULT_SIMILARITY,
        ref_width: int = 0,
        ref_height: int = 0,
    ) -> Optional[Tuple[int, int]]:
        start_time = time.monotonic()

        while True:
            pos = await self.find_multi_color(
                device_id, first_color, offset_colors, region, threshold,
                color_tolerance, similarity, ref_width=ref_width, ref_height=ref_height,
            )
            if pos:
                return pos

            if timeout > 0 and (time.monotonic() - start_time) >= timeout:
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
        color_tolerance: int = _DEFAULT_COLOR_TOLERANCE,
        similarity: int = _DEFAULT_SIMILARITY,
        ref_width: int = 0,
        ref_height: int = 0,
    ) -> bool:
        start_time = time.monotonic()
        while (time.monotonic() - start_time) < timeout:
            pos = await self.find_multi_color(
                device_id, first_color, offset_colors, region, threshold,
                color_tolerance, similarity, ref_width=ref_width, ref_height=ref_height,
            )
            if pos:
                await self._device_manager.tap(device_id, pos[0], pos[1])
                return True

            await asyncio.sleep(interval)

        logger.warning(f"find_multi_color_and_tap: not found within {timeout}s")
        return False

    async def cmp_color_ex(
        self,
        device_id: str,
        color_str: str,
        sim: float = 0.9,
        region: Optional[Tuple[int, int, int, int]] = None,
        color_tolerance: int = _DEFAULT_COLOR_TOLERANCE,
        ref_width: int = 0,
        ref_height: int = 0,
    ) -> Optional[Tuple[int, int]]:
        points = self._parse_cmp_color_str(color_str)
        if not points:
            logger.error(f"cmp_color_ex: invalid color_str: {color_str}")
            return None

        first_x, first_y, first_bgr_hex = points[0]
        first_rgb_hex = first_bgr_hex[4:6] + first_bgr_hex[2:4] + first_bgr_hex[0:2]

        offset_parts = []
        for px, py, bgr_hex in points[1:]:
            rgb_hex = bgr_hex[4:6] + bgr_hex[2:4] + bgr_hex[0:2]
            dx = px - first_x
            dy = py - first_y
            offset_parts.append(f"{dx}|{dy}|{rgb_hex}")

        offset_colors = "|".join(offset_parts)

        return await self.find_multi_color(
            device_id, first_rgb_hex, offset_colors, region, sim,
            color_tolerance=color_tolerance, ref_width=ref_width, ref_height=ref_height,
        )

    def _parse_cmp_color_str(self, color_str: str) -> List[Tuple[int, int, str]]:
        result = []
        for part in color_str.split(','):
            part = part.strip()
            fields = part.split('|')
            if len(fields) != 3:
                continue
            try:
                x = int(fields[0])
                y = int(fields[1])
                color = fields[2].strip().lower()
                if not re.match(r'^[0-9a-f]{6}$', color):
                    continue
                result.append((x, y, color))
            except ValueError:
                continue
        return result

    async def pick_color(
        self,
        device_id: str,
        x: int,
        y: int,
        ref_width: int = 0,
        ref_height: int = 0,
    ) -> Optional[Dict[str, any]]:
        screenshot = await self._take_screenshot(device_id)
        if screenshot is None:
            return None

        h, w = screenshot.shape[:2]

        if ref_width > 0 and ref_height > 0 and (ref_width != w or ref_height != h):
            x = int(x * w / ref_width)
            y = int(y * h / ref_height)
            logger.debug(f"pick_color: scaled coords from ref {ref_width}x{ref_height} to screenshot {w}x{h}: ({x}, {y})")

        if x < 0 or y < 0 or x >= w or y >= h:
            logger.warning(f"pick_color: ({x}, {y}) out of bounds ({w}x{h})")
            return None

        b, g, r = int(screenshot[y, x, 0]), int(screenshot[y, x, 1]), int(screenshot[y, x, 2])
        hex_color = f"{r:02x}{g:02x}{b:02x}"

        return {
            "hex": hex_color,
            "rgb": [r, g, b],
            "bgr": [b, g, r],
            "x": x,
            "y": y,
        }

    async def pick_colors(
        self,
        device_id: str,
        points: List[Tuple[int, int]],
        ref_width: int = 0,
        ref_height: int = 0,
    ) -> Dict[str, any]:
        if not points:
            return {}

        screenshot = await self._take_screenshot(device_id)
        if screenshot is None:
            return {}

        h, w = screenshot.shape[:2]

        scale_x = w / ref_width if ref_width > 0 and ref_width != w else 1.0
        scale_y = h / ref_height if ref_height > 0 and ref_height != h else 1.0

        if scale_x != 1.0 or scale_y != 1.0:
            logger.debug(f"pick_colors: scaling coords from ref {ref_width}x{ref_height} to screenshot {w}x{h}")

        scaled_points = []
        for px, py in points:
            sx = int(px * scale_x)
            sy = int(py * scale_y)
            scaled_points.append((sx, sy))

        base_x, base_y = scaled_points[0]
        result_points = []
        offset_parts = []

        for i, (px, py) in enumerate(scaled_points):
            if px < 0 or py < 0 or px >= w or py >= h:
                logger.warning(f"pick_colors: ({px}, {py}) out of bounds ({w}x{h})")
                continue

            b, g, r = int(screenshot[py, px, 0]), int(screenshot[py, px, 1]), int(screenshot[py, px, 2])
            hex_color = f"{r:02x}{g:02x}{b:02x}"
            dx, dy = px - base_x, py - base_y

            point_info = {
                "x": px, "y": py,
                "hex": hex_color,
                "rgb": [r, g, b],
                "dx": dx, "dy": dy,
            }
            result_points.append(point_info)

            if i > 0:
                offset_parts.append(f"{dx}|{dy}|{hex_color}")

        first_color = result_points[0]["hex"] if result_points else ""
        offset_colors = "|".join(offset_parts)

        return {
            "first_color": first_color,
            "offset_colors": offset_colors,
            "points": result_points,
        }

    def _parse_color(self, color_str: str) -> Optional[Tuple[int, int, int]]:
        color_str = color_str.strip().lower()
        if not re.match(r'^[0-9a-f]{6}$', color_str):
            return None
        return (
            int(color_str[0:2], 16),
            int(color_str[2:4], 16),
            int(color_str[4:6], 16),
        )

    def _parse_offset_colors(self, offset_colors: str) -> List[Tuple[int, int, Tuple[int, int, int]]]:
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
        color_tolerance: int = _DEFAULT_COLOR_TOLERANCE,
        similarity: int = _DEFAULT_SIMILARITY,
        find_all: bool = False,
    ):
        """
        向量化多点找色算法

        核心思路：
        1. cv2.inRange 找首色 → first_mask (bool ndarray)
        2. 对每个偏移点 (dx, dy, color)：
           a. 计算偏移后的 ROI 区域
           b. cv2.inRange 找偏移颜色 → offset_mask
           c. 将 offset_mask 平移 (-dx, -dy) 回基准坐标系 → shifted_mask
           d. first_mask &= shifted_mask
        3. first_mask 中 True 的位置即为匹配点

        性能：numpy 向量化操作，无 Python 逐像素循环
        """
        first_rgb = self._parse_color(first_color)
        if first_rgb is None:
            logger.error(f"Invalid first_color: {first_color}")
            return [] if find_all else None

        offsets = self._parse_offset_colors(offset_colors)
        if not offsets:
            logger.error("No valid offset colors parsed")
            return [] if find_all else None

        first_bgr = np.array([first_rgb[2], first_rgb[1], first_rgb[0]], dtype=np.uint8)
        offset_bgrs = [(dx, dy, np.array([c[2], c[1], c[0]], dtype=np.uint8)) for dx, dy, c in offsets]

        h, w = screenshot.shape[:2]
        x_start, y_start = 0, 0
        x_end, y_end = w, h

        if region:
            rx, ry, rw, rh = region
            x_start = max(0, rx)
            y_start = max(0, ry)
            x_end = min(w, rx + rw)
            y_end = min(h, ry + rh)

        roi = screenshot[y_start:y_end, x_start:x_end]
        roi_h, roi_w = roi.shape[:2]

        tol = color_tolerance
        first_lower = np.clip(first_bgr.astype(np.int16) - tol, 0, 255).astype(np.uint8)
        first_upper = np.clip(first_bgr.astype(np.int16) + tol, 0, 255).astype(np.uint8)

        first_mask = cv2.inRange(roi, first_lower, first_upper).astype(bool)

        if similarity > 1:
            step_mask = np.zeros_like(first_mask)
            step_mask[::similarity, ::similarity] = first_mask[::similarity, ::similarity]
            first_mask = step_mask

        if not first_mask.any():
            return [] if find_all else None

        total_offsets = len(offset_bgrs)
        match_counts = np.zeros((roi_h, roi_w), dtype=np.int32)

        for dx, dy, bgr_color in offset_bgrs:
            offset_lower = np.clip(bgr_color.astype(np.int16) - tol, 0, 255).astype(np.uint8)
            offset_upper = np.clip(bgr_color.astype(np.int16) + tol, 0, 255).astype(np.uint8)

            src_x_start = max(0, x_start + dx)
            src_y_start = max(0, y_start + dy)
            src_x_end = min(w, x_end + dx)
            src_y_end = min(h, y_end + dy)

            dst_x_start = src_x_start - x_start - dx
            dst_y_start = src_y_start - y_start - dy
            dst_x_end = dst_x_start + (src_x_end - src_x_start)
            dst_y_end = dst_y_start + (src_y_end - src_y_start)

            if dst_x_end <= 0 or dst_y_end <= 0:
                continue
            if dst_x_start >= roi_w or dst_y_start >= roi_h:
                continue

            dst_x_start = max(0, dst_x_start)
            dst_y_start = max(0, dst_y_start)
            dst_x_end = min(roi_w, dst_x_end)
            dst_y_end = min(roi_h, dst_y_end)

            actual_src_x = x_start + dst_x_start + dx
            actual_src_y = y_start + dst_y_start + dy
            actual_src_x_end = actual_src_x + (dst_x_end - dst_x_start)
            actual_src_y_end = actual_src_y + (dst_y_end - dst_y_start)

            offset_roi = screenshot[actual_src_y:actual_src_y_end, actual_src_x:actual_src_x_end]
            offset_mask = cv2.inRange(offset_roi, offset_lower, offset_upper).astype(bool)

            match_counts[dst_y_start:dst_y_end, dst_x_start:dst_x_end] += offset_mask.astype(np.int32)

        candidate_mask = first_mask & (match_counts > 0)
        if not candidate_mask.any():
            if threshold <= 0:
                perfect_mask = first_mask & (match_counts == total_offsets)
                if perfect_mask.any():
                    ys, xs = np.where(perfect_mask)
                    px, py = int(xs[0]) + x_start, int(ys[0]) + y_start
                    return (px, py)
            return [] if find_all else None

        match_ratio = match_counts / total_offsets

        if threshold >= 1.0:
            result_mask = candidate_mask & (match_counts == total_offsets)
        else:
            result_mask = candidate_mask & (match_ratio >= threshold)

        if not result_mask.any():
            if threshold < 1.0:
                best_ratio = match_ratio[candidate_mask].max()
                logger.debug(
                    f"find_multi_color: best match ratio {best_ratio:.1%} below threshold {threshold:.1%}"
                )
            return [] if find_all else None

        ys, xs = np.where(result_mask)

        if find_all:
            return [(int(xs[i]) + x_start, int(ys[i]) + y_start) for i in range(len(xs))]

        px, py = int(xs[0]) + x_start, int(ys[0]) + y_start
        ratio = match_ratio[ys[0], xs[0]]
        logger.debug(f"find_multi_color: found at ({px}, {py}) with {ratio:.1%} match")
        return (px, py)

    async def _take_screenshot(self, device_id: str) -> Optional[np.ndarray]:
        now = time.monotonic()
        if device_id in self._screenshot_cache:
            cache_time, cached_img = self._screenshot_cache[device_id]
            if (now - cache_time) < self._cache_ttl:
                return cached_img

        try:
            screenshot_bytes = await self._device_manager.screencap(device_id)
            if screenshot_bytes is None:
                return None

            img_array = np.frombuffer(screenshot_bytes, dtype=np.uint8)
            img = cv2.imdecode(img_array, cv2.IMREAD_COLOR)
            if img is not None:
                self._screenshot_cache[device_id] = (now, img)
            return img
        except Exception as e:
            logger.error(f"Failed to take screenshot: {e}")
            return None

    def invalidate_screenshot_cache(self, device_id: Optional[str] = None) -> None:
        if device_id:
            self._screenshot_cache.pop(device_id, None)
        else:
            self._screenshot_cache.clear()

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
