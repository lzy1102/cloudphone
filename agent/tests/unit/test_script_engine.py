"""
自动化脚本引擎单元测试
"""
import asyncio
import json
import pytest

from automation.script import (
    ScriptEngine,
    ScriptLanguage,
    TaskStatus,
    create_script_engine,
)


class MockDeviceManager:
    def __init__(self):
        self.calls = []

    async def tap(self, device_id, x, y):
        self.calls.append(("tap", device_id, x, y))

    async def swipe(self, device_id, x1, y1, x2, y2, duration=300):
        self.calls.append(("swipe", device_id, x1, y1, x2, y2, duration))

    async def key_event(self, device_id, keycode):
        self.calls.append(("key", device_id, keycode))

    async def input_text(self, device_id, text):
        self.calls.append(("text", device_id, text))

    async def long_press(self, device_id, x, y, duration=500):
        self.calls.append(("long_press", device_id, x, y, duration))


@pytest.fixture
def mock_dm():
    return MockDeviceManager()


@pytest.fixture
def engine(mock_dm):
    return create_script_engine(mock_dm)


@pytest.mark.asyncio
async def test_visual_script_tap(engine, mock_dm):
    content = json.dumps([{"type": "tap", "params": {"x": 100, "y": 200}}])
    task = await engine.run_script("device-1", "script-1", "visual", content)

    await asyncio.sleep(0.1)

    assert task.status == TaskStatus.COMPLETED
    assert len(mock_dm.calls) == 1
    assert mock_dm.calls[0] == ("tap", "device-1", 100, 200)


@pytest.mark.asyncio
async def test_visual_script_multiple_blocks(engine, mock_dm):
    content = json.dumps([
        {"type": "tap", "params": {"x": 100, "y": 200}},
        {"type": "wait", "params": {"duration": 50}},
        {"type": "swipe", "params": {"start_x": 0, "start_y": 0, "end_x": 100, "end_y": 100, "duration": 200}},
    ])
    task = await engine.run_script("device-1", "script-1", "visual", content)

    await asyncio.sleep(0.2)

    assert task.status == TaskStatus.COMPLETED
    assert len(mock_dm.calls) == 2
    assert mock_dm.calls[0] == ("tap", "device-1", 100, 200)
    assert mock_dm.calls[1] == ("swipe", "device-1", 0, 0, 100, 100, 200)


@pytest.mark.asyncio
async def test_visual_script_key_and_text(engine, mock_dm):
    content = json.dumps([
        {"type": "key", "params": {"keycode": 4}},
        {"type": "text", "params": {"text": "hello"}},
    ])
    task = await engine.run_script("device-1", "script-1", "visual", content)

    await asyncio.sleep(0.1)

    assert task.status == TaskStatus.COMPLETED
    assert len(mock_dm.calls) == 2
    assert mock_dm.calls[0] == ("key", "device-1", 4)
    assert mock_dm.calls[1] == ("text", "device-1", "hello")


@pytest.mark.asyncio
async def test_visual_script_invalid_json(engine):
    task = await engine.run_script("device-1", "script-1", "visual", "not json")

    await asyncio.sleep(0.1)

    assert task.status == TaskStatus.FAILED
    assert "Invalid visual script format" in task.error


@pytest.mark.asyncio
async def test_visual_script_not_array(engine):
    task = await engine.run_script("device-1", "script-1", "visual", '{"type": "tap"}')

    await asyncio.sleep(0.1)

    assert task.status == TaskStatus.FAILED
    assert "must be a JSON array" in task.error


@pytest.mark.asyncio
async def test_cancel_task(engine, mock_dm):
    content = json.dumps([
        {"type": "wait", "params": {"duration": 10000}},
    ])
    task = await engine.run_script("device-1", "script-1", "visual", content)

    await asyncio.sleep(0.05)
    assert task.status == TaskStatus.RUNNING

    cancelled = await engine.cancel_task(task.id)
    assert cancelled is True

    await asyncio.sleep(0.1)
    assert task.status == TaskStatus.CANCELLED


@pytest.mark.asyncio
async def test_cancel_nonexistent_task(engine):
    cancelled = await engine.cancel_task("nonexistent-id")
    assert cancelled is False


@pytest.mark.asyncio
async def test_get_task(engine, mock_dm):
    content = json.dumps([{"type": "tap", "params": {"x": 0, "y": 0}}])
    task = await engine.run_script("device-1", "script-1", "visual", content)

    found = engine.get_task(task.id)
    assert found is not None
    assert found.id == task.id

    not_found = engine.get_task("nonexistent-id")
    assert not_found is None


@pytest.mark.asyncio
async def test_running_count(engine, mock_dm):
    assert engine.running_count == 0

    content = json.dumps([{"type": "wait", "params": {"duration": 5000}}])
    task1 = await engine.run_script("device-1", "script-1", "visual", content)
    task2 = await engine.run_script("device-2", "script-2", "visual", content)

    await asyncio.sleep(0.05)
    assert engine.running_count == 2

    await engine.cancel_task(task1.id)
    await engine.cancel_task(task2.id)
    await asyncio.sleep(0.1)
    assert engine.running_count == 0


@pytest.mark.asyncio
async def test_unknown_block_type(engine, mock_dm):
    content = json.dumps([{"type": "unknown_action", "params": {}}])
    task = await engine.run_script("device-1", "script-1", "visual", content)

    await asyncio.sleep(0.1)

    assert task.status == TaskStatus.COMPLETED
    assert len(mock_dm.calls) == 0


@pytest.mark.asyncio
async def test_long_press_block(engine, mock_dm):
    content = json.dumps([{"type": "long_press", "params": {"x": 50, "y": 60, "duration": 1000}}])
    task = await engine.run_script("device-1", "script-1", "visual", content)

    await asyncio.sleep(0.1)

    assert task.status == TaskStatus.COMPLETED
    assert len(mock_dm.calls) == 1
    assert mock_dm.calls[0] == ("long_press", "device-1", 50, 60, 1000)


@pytest.mark.asyncio
async def test_python_script_execution(engine):
    code = 'print("hello from python")'
    task = await engine.run_script("device-1", "script-1", "python", code)

    await asyncio.sleep(3)

    assert task.status == TaskStatus.COMPLETED
    assert task.result is not None
    assert "hello from python" in task.result


@pytest.mark.asyncio
async def test_python_script_error(engine):
    code = 'raise ValueError("test error")'
    task = await engine.run_script("device-1", "script-1", "python", code)

    await asyncio.sleep(3)

    assert task.status == TaskStatus.FAILED
    assert "test error" in task.error


@pytest.mark.asyncio
async def test_lua_script_not_supported(engine):
    task = await engine.run_script("device-1", "script-1", "lua", "print('hi')")

    await asyncio.sleep(0.1)

    assert task.status == TaskStatus.FAILED
    assert "not supported" in task.error


@pytest.mark.asyncio
async def test_unsupported_language(engine):
    task = await engine.run_script("device-1", "script-1", "ruby", "puts 'hi'")

    await asyncio.sleep(0.1)

    assert task.status == TaskStatus.FAILED
    assert "Unsupported" in task.error
