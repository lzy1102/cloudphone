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


def _create_multi_color_screenshot():
    img = np.zeros((200, 300, 3), dtype=np.uint8)
    img[:] = (100, 100, 100)
    img[50, 100] = (0, 0, 255)
    img[50, 110] = (0, 255, 0)
    img[60, 100] = (255, 0, 0)
    return img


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


@pytest.fixture
def multi_color_matcher():
    img = _create_multi_color_screenshot()
    dm = MockDeviceManager(screenshot=img)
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


def test_parse_color_valid():
    dm = MockDeviceManager()
    matcher = ImageMatcher(dm)

    assert matcher._parse_color("ff0000") == (255, 0, 0)
    assert matcher._parse_color("00ff00") == (0, 255, 0)
    assert matcher._parse_color("0000ff") == (0, 0, 255)
    assert matcher._parse_color("aabbcc") == (170, 187, 204)
    assert matcher._parse_color("AABBCC") == (170, 187, 204)


def test_parse_color_invalid():
    dm = MockDeviceManager()
    matcher = ImageMatcher(dm)

    assert matcher._parse_color("") is None
    assert matcher._parse_color("fff") is None
    assert matcher._parse_color("gggggg") is None
    assert matcher._parse_color("12345") is None


def test_parse_offset_colors_valid():
    dm = MockDeviceManager()
    matcher = ImageMatcher(dm)

    result = matcher._parse_offset_colors("10|20|ff0000")
    assert len(result) == 1
    assert result[0] == (10, 20, (255, 0, 0))

    result = matcher._parse_offset_colors("10|20|ff0000|30|40|00ff00")
    assert len(result) == 2
    assert result[0] == (10, 20, (255, 0, 0))
    assert result[1] == (30, 40, (0, 255, 0))


def test_parse_offset_colors_invalid():
    dm = MockDeviceManager()
    matcher = ImageMatcher(dm)

    assert matcher._parse_offset_colors("") == []
    assert matcher._parse_offset_colors("10|20") == []
    assert matcher._parse_offset_colors("10|20|gggggg") == []


def test_find_multi_color_in_image_basic():
    dm = MockDeviceManager()
    matcher = ImageMatcher(dm)

    img = np.zeros((200, 300, 3), dtype=np.uint8)
    img[:] = (100, 100, 100)
    img[50, 100] = (0, 0, 255)
    img[50, 110] = (0, 255, 0)

    result = matcher._find_multi_color_in_image(
        img, "ff0000", "10|0|00ff00", None, 0.9, 10, 1, False
    )
    assert result is not None
    x, y = result
    assert x == 100
    assert y == 50


def test_find_multi_color_in_image_not_found():
    dm = MockDeviceManager()
    matcher = ImageMatcher(dm)

    img = np.zeros((200, 300, 3), dtype=np.uint8)
    img[:] = (100, 100, 100)

    result = matcher._find_multi_color_in_image(
        img, "ff0000", "10|0|00ff00", None, 0.9, 10, 1, False
    )
    assert result is None


def test_find_multi_color_in_image_with_region():
    dm = MockDeviceManager()
    matcher = ImageMatcher(dm)

    img = np.zeros((200, 300, 3), dtype=np.uint8)
    img[:] = (100, 100, 100)
    img[50, 100] = (0, 0, 255)
    img[50, 110] = (0, 255, 0)

    result = matcher._find_multi_color_in_image(
        img, "ff0000", "10|0|00ff00", (90, 40, 30, 20), 0.9, 10, 1, False
    )
    assert result is not None
    x, y = result
    assert x == 100
    assert y == 50


def test_find_multi_color_in_image_region_excludes_target():
    dm = MockDeviceManager()
    matcher = ImageMatcher(dm)

    img = np.zeros((200, 300, 3), dtype=np.uint8)
    img[:] = (100, 100, 100)
    img[50, 100] = (0, 0, 255)
    img[50, 110] = (0, 255, 0)

    result = matcher._find_multi_color_in_image(
        img, "ff0000", "10|0|00ff00", (0, 0, 50, 50), 0.9, 10, 1, False
    )
    assert result is None


def test_find_multi_color_in_image_find_all():
    dm = MockDeviceManager()
    matcher = ImageMatcher(dm)

    img = np.zeros((200, 300, 3), dtype=np.uint8)
    img[:] = (100, 100, 100)
    img[50, 100] = (0, 0, 255)
    img[50, 110] = (0, 255, 0)
    img[80, 150] = (0, 0, 255)
    img[80, 160] = (0, 255, 0)

    result = matcher._find_multi_color_in_image(
        img, "ff0000", "10|0|00ff00", None, 0.9, 10, 1, True
    )
    assert isinstance(result, list)
    assert len(result) == 2
    positions = sorted(result)
    assert positions[0] == (100, 50)
    assert positions[1] == (150, 80)


def test_find_multi_color_in_image_color_tolerance():
    dm = MockDeviceManager()
    matcher = ImageMatcher(dm)

    img = np.zeros((200, 300, 3), dtype=np.uint8)
    img[:] = (100, 100, 100)
    img[50, 100] = (0, 0, 250)
    img[50, 110] = (0, 250, 0)

    result = matcher._find_multi_color_in_image(
        img, "ff0000", "10|0|00ff00", None, 0.9, 5, 1, False
    )
    assert result is not None

    result = matcher._find_multi_color_in_image(
        img, "ff0000", "10|0|00ff00", None, 0.9, 2, 1, False
    )
    assert result is None


def test_find_multi_color_in_image_invalid_first_color():
    dm = MockDeviceManager()
    matcher = ImageMatcher(dm)

    img = np.zeros((200, 300, 3), dtype=np.uint8)
    result = matcher._find_multi_color_in_image(
        img, "invalid", "10|0|ff0000", None, 0.9, 10, 1, False
    )
    assert result is None


def test_find_multi_color_in_image_invalid_offset_colors():
    dm = MockDeviceManager()
    matcher = ImageMatcher(dm)

    img = np.zeros((200, 300, 3), dtype=np.uint8)
    result = matcher._find_multi_color_in_image(
        img, "ff0000", "", None, 0.9, 10, 1, False
    )
    assert result is None


def test_find_multi_color_in_image_similarity():
    dm = MockDeviceManager()
    matcher = ImageMatcher(dm)

    img = np.zeros((200, 300, 3), dtype=np.uint8)
    img[:] = (100, 100, 100)
    img[50, 100] = (0, 0, 255)
    img[50, 110] = (0, 255, 0)

    result = matcher._find_multi_color_in_image(
        img, "ff0000", "10|0|00ff00", None, 0.9, 10, 5, False
    )
    assert result is not None


@pytest.mark.asyncio
async def test_pick_color():
    img = np.zeros((200, 300, 3), dtype=np.uint8)
    img[50, 100] = (183, 203, 222)

    dm = MockDeviceManager(screenshot=img)
    matcher = ImageMatcher(dm)

    result = await matcher.pick_color("device-1", 100, 50)
    assert result is not None
    assert result["hex"] == "decbb7"
    assert result["rgb"] == [222, 203, 183]
    assert result["bgr"] == [183, 203, 222]
    assert result["x"] == 100
    assert result["y"] == 50


@pytest.mark.asyncio
async def test_pick_color_out_of_bounds():
    img = np.zeros((200, 300, 3), dtype=np.uint8)
    dm = MockDeviceManager(screenshot=img)
    matcher = ImageMatcher(dm)

    result = await matcher.pick_color("device-1", 500, 500)
    assert result is None


@pytest.mark.asyncio
async def test_pick_color_screenshot_failure():
    dm = MockDeviceManager(screenshot=None)
    matcher = ImageMatcher(dm)

    result = await matcher.pick_color("device-1", 100, 50)
    assert result is None


@pytest.mark.asyncio
async def test_pick_colors():
    img = np.zeros((200, 300, 3), dtype=np.uint8)
    img[50, 100] = (0, 0, 255)
    img[50, 110] = (0, 255, 0)

    dm = MockDeviceManager(screenshot=img)
    matcher = ImageMatcher(dm)

    result = await matcher.pick_colors("device-1", [(100, 50), (110, 50)])
    assert result is not None
    assert result["first_color"] == "ff0000"
    assert "10|0|00ff00" in result["offset_colors"]
    assert len(result["points"]) == 2
    assert result["points"][0]["hex"] == "ff0000"
    assert result["points"][1]["hex"] == "00ff00"
    assert result["points"][1]["dx"] == 10
    assert result["points"][1]["dy"] == 0


@pytest.mark.asyncio
async def test_pick_colors_empty_points():
    dm = MockDeviceManager(screenshot=np.zeros((200, 300, 3), dtype=np.uint8))
    matcher = ImageMatcher(dm)

    result = await matcher.pick_colors("device-1", [])
    assert result == {}


@pytest.mark.asyncio
async def test_find_multi_color_async(multi_color_matcher):
    result = await multi_color_matcher.find_multi_color(
        "device-1", "ff0000", "10|0|00ff00", None, 0.9, 10, 1, False
    )
    assert result is not None
    x, y = result
    assert x == 100
    assert y == 50


@pytest.mark.asyncio
async def test_find_multi_color_not_found():
    img = np.zeros((200, 300, 3), dtype=np.uint8)
    img[:] = (100, 100, 100)
    dm = MockDeviceManager(screenshot=img)
    matcher = ImageMatcher(dm)

    result = await matcher.find_multi_color(
        "device-1", "ff0000", "10|0|00ff00", None, 0.9, 10, 1, False
    )
    assert result is None


@pytest.mark.asyncio
async def test_find_multi_color_loop():
    img = np.zeros((200, 300, 3), dtype=np.uint8)
    img[:] = (100, 100, 100)
    img[50, 100] = (0, 0, 255)
    img[50, 110] = (0, 255, 0)

    dm = MockDeviceManager(screenshot=img)
    matcher = ImageMatcher(dm)

    result = await matcher.find_multi_color_loop(
        "device-1", "ff0000", "10|0|00ff00", None, 0.9, 2.0, 0.1, 10, 1
    )
    assert result is not None


@pytest.mark.asyncio
async def test_find_multi_color_loop_timeout():
    img = np.zeros((200, 300, 3), dtype=np.uint8)
    img[:] = (100, 100, 100)
    dm = MockDeviceManager(screenshot=img)
    matcher = ImageMatcher(dm)

    result = await matcher.find_multi_color_loop(
        "device-1", "ff0000", "10|0|00ff00", None, 0.9, 0.5, 0.1, 10, 1
    )
    assert result is None


@pytest.mark.asyncio
async def test_find_multi_color_and_tap():
    img = np.zeros((200, 300, 3), dtype=np.uint8)
    img[:] = (100, 100, 100)
    img[50, 100] = (0, 0, 255)
    img[50, 110] = (0, 255, 0)

    dm = MockDeviceManager(screenshot=img)
    matcher = ImageMatcher(dm)

    result = await matcher.find_multi_color_and_tap(
        "device-1", "ff0000", "10|0|00ff00", None, 0.9, 2.0, 0.1, 10, 1
    )
    assert result is True
    assert dm.last_tap == ("device-1", 100, 50)


def test_screenshot_cache():
    dm = MockDeviceManager(screenshot=np.zeros((100, 100, 3), dtype=np.uint8))
    matcher = ImageMatcher(dm)

    matcher._screenshot_cache["dev"] = (0.0, np.zeros((100, 100, 3), dtype=np.uint8))
    assert "dev" in matcher._screenshot_cache

    matcher.invalidate_screenshot_cache("dev")
    assert "dev" not in matcher._screenshot_cache

    matcher._screenshot_cache["dev1"] = (0.0, np.zeros((100, 100, 3), dtype=np.uint8))
    matcher._screenshot_cache["dev2"] = (0.0, np.zeros((100, 100, 3), dtype=np.uint8))
    matcher.invalidate_screenshot_cache()
    assert len(matcher._screenshot_cache) == 0


@pytest.mark.asyncio
async def test_pick_color_with_ref_resolution_scaling():
    img = np.zeros((200, 300, 3), dtype=np.uint8)
    img[50, 100] = (0, 0, 255)

    dm = MockDeviceManager(screenshot=img)
    matcher = ImageMatcher(dm)

    result = await matcher.pick_color("device-1", 200, 100, ref_width=600, ref_height=400)
    assert result is not None
    assert result["x"] == 100
    assert result["y"] == 50
    assert result["hex"] == "ff0000"


@pytest.mark.asyncio
async def test_pick_color_no_scaling_when_ref_matches():
    img = np.zeros((200, 300, 3), dtype=np.uint8)
    img[50, 100] = (0, 0, 255)

    dm = MockDeviceManager(screenshot=img)
    matcher = ImageMatcher(dm)

    result = await matcher.pick_color("device-1", 100, 50, ref_width=300, ref_height=200)
    assert result is not None
    assert result["x"] == 100
    assert result["y"] == 50


@pytest.mark.asyncio
async def test_pick_color_no_scaling_when_ref_zero():
    img = np.zeros((200, 300, 3), dtype=np.uint8)
    img[50, 100] = (0, 0, 255)

    dm = MockDeviceManager(screenshot=img)
    matcher = ImageMatcher(dm)

    result = await matcher.pick_color("device-1", 100, 50, ref_width=0, ref_height=0)
    assert result is not None
    assert result["x"] == 100
    assert result["y"] == 50


@pytest.mark.asyncio
async def test_pick_colors_with_ref_resolution_scaling():
    img = np.zeros((200, 300, 3), dtype=np.uint8)
    img[50, 100] = (0, 0, 255)
    img[50, 120] = (0, 255, 0)

    dm = MockDeviceManager(screenshot=img)
    matcher = ImageMatcher(dm)

    result = await matcher.pick_colors("device-1", [(200, 100), (240, 100)], ref_width=600, ref_height=400)
    assert result is not None
    assert len(result["points"]) == 2
    assert result["points"][0]["x"] == 100
    assert result["points"][0]["y"] == 50
    assert result["points"][1]["x"] == 120
    assert result["points"][1]["y"] == 50


@pytest.mark.asyncio
async def test_find_multi_color_with_region_scaling():
    img = np.zeros((200, 300, 3), dtype=np.uint8)
    img[:] = (100, 100, 100)
    img[50, 100] = (0, 0, 255)
    img[50, 110] = (0, 255, 0)

    dm = MockDeviceManager(screenshot=img)
    matcher = ImageMatcher(dm)

    result = await matcher.find_multi_color(
        "device-1", "ff0000", "10|0|00ff00",
        region=(0, 0, 600, 400),
        threshold=0.9,
        ref_width=600, ref_height=400,
    )
    assert result is not None
    assert result == (100, 50)
