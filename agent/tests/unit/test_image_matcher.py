"""
图像识别模块单元测试
"""
import numpy as np
import pytest

from automation.image_matcher import ImageMatcher


class MockDeviceManager:
    def __init__(self, screenshot=None):
        self._screenshot = screenshot
        self.last_tap = None

    async def screencap(self, device_id):
        if self._screenshot is None:
            return None
        import cv2
        _, encoded = cv2.imencode(".png", self._screenshot)
        return encoded.tobytes()

    async def tap(self, device_id, x, y):
        self.last_tap = (device_id, x, y)


def _create_unique_image(width=50, height=50, seed=42):
    rng = np.random.RandomState(seed)
    return rng.randint(0, 256, (height, width, 3), dtype=np.uint8)


def _create_screenshot_with_template(template, pos_x=200, pos_y=100, size=(400, 400)):
    bg = np.random.randint(0, 256, (size[1], size[0], 3), dtype=np.uint8)
    h, w = template.shape[:2]
    bg[pos_y:pos_y+h, pos_x:pos_x+w] = template
    return bg


def _encode_image(img):
    import cv2
    _, encoded = cv2.imencode(".png", img)
    return encoded.tobytes()


@pytest.fixture
def template():
    return _create_unique_image(50, 50, seed=42)


@pytest.fixture
def screenshot(template):
    return _create_screenshot_with_template(template, pos_x=200, pos_y=100)


@pytest.fixture
def matcher(screenshot):
    dm = MockDeviceManager(screenshot=screenshot)
    return ImageMatcher(dm)


@pytest.mark.asyncio
async def test_find_image_found(matcher, template):
    template_bytes = _encode_image(template)
    pos = await matcher.find_image("device-1", template_bytes)
    assert pos is not None
    x, y = pos
    assert 200 <= x <= 250
    assert 100 <= y <= 150


@pytest.mark.asyncio
async def test_find_image_not_found(matcher):
    wrong_template = _create_unique_image(50, 50, seed=99)
    template_bytes = _encode_image(wrong_template)
    pos = await matcher.find_image("device-1", template_bytes, threshold=0.95)
    assert pos is None


@pytest.mark.asyncio
async def test_find_and_tap(matcher, template):
    template_bytes = _encode_image(template)
    result = await matcher.find_and_tap("device-1", template_bytes, timeout=2.0, interval=0.1)
    assert result is True
    assert matcher._device_manager.last_tap is not None


@pytest.mark.asyncio
async def test_find_and_tap_not_found(matcher):
    wrong_template = _create_unique_image(50, 50, seed=99)
    template_bytes = _encode_image(wrong_template)
    result = await matcher.find_and_tap(
        "device-1", template_bytes, threshold=0.95, timeout=1.0, interval=0.1
    )
    assert result is False


@pytest.mark.asyncio
async def test_wait_image_found(matcher, template):
    template_bytes = _encode_image(template)
    pos = await matcher.wait_image("device-1", template_bytes, timeout=2.0, interval=0.1)
    assert pos is not None


@pytest.mark.asyncio
async def test_wait_image_not_found(matcher):
    wrong_template = _create_unique_image(50, 50, seed=99)
    template_bytes = _encode_image(wrong_template)
    pos = await matcher.wait_image(
        "device-1", template_bytes, threshold=0.95, timeout=1.0, interval=0.1
    )
    assert pos is None


@pytest.mark.asyncio
async def test_screenshot_failure():
    dm = MockDeviceManager(screenshot=None)
    matcher = ImageMatcher(dm)
    template_bytes = _encode_image(_create_unique_image(50, 50))
    pos = await matcher.find_image("device-1", template_bytes)
    assert pos is None


def test_match_direct():
    dm = MockDeviceManager()
    matcher = ImageMatcher(dm)

    template = _create_unique_image(50, 50, seed=42)
    screenshot = _create_screenshot_with_template(template, pos_x=200, pos_y=100)

    result = matcher._match(screenshot, template, 0.8)
    assert result is not None
    x, y = result
    assert 200 <= x <= 250
    assert 100 <= y <= 150


def test_match_template_larger_than_screenshot():
    dm = MockDeviceManager()
    matcher = ImageMatcher(dm)

    screenshot = _create_unique_image(50, 50, seed=1)
    template = _create_unique_image(100, 100, seed=2)

    result = matcher._match(screenshot, template, 0.8)
    assert result is None


def test_match_none_inputs():
    dm = MockDeviceManager()
    matcher = ImageMatcher(dm)

    result = matcher._match(None, None, 0.8)
    assert result is None
