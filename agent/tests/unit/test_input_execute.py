"""input.execute 分发单测：以后端 InputRequest 字段直测，不依赖 nats 包."""

import asyncio
import sys
import types
from unittest.mock import AsyncMock, MagicMock

# stub nats.aio.msg（Windows 测试环境无 nats 包）
nats_mod = types.ModuleType("nats")
aio_mod = types.ModuleType("nats.aio")
msg_mod = types.ModuleType("nats.aio.msg")


class Msg:  # minimal stub
    pass


msg_mod.Msg = Msg
aio_mod.msg = msg_mod
nats_mod.aio = aio_mod
sys.modules.setdefault("nats", nats_mod)
sys.modules.setdefault("nats.aio", aio_mod)
sys.modules.setdefault("nats.aio.msg", msg_mod)

sys.path.insert(0, "/app")

from core.command_handler import CommandHandler


def _handler():
    dm = MagicMock()
    dm.tap = AsyncMock(return_value=True)
    dm.swipe = AsyncMock(return_value=True)
    dm.input_text = AsyncMock(return_value=True)
    dm.key_event = AsyncMock(return_value=True)
    h = CommandHandler(device_manager=dm, message_bus=MagicMock())
    return h, dm


class TestInputExecute:
    def test_tap(self):
        h, dm = _handler()
        r = asyncio.run(h._handle_input_execute(
            {"device_id": "d1", "input_type": "tap", "x": 10, "y": 20}))
        assert r == {"success": True}
        dm.tap.assert_called_once_with("d1", 10, 20)

    def test_swipe_go_field_names(self):
        h, dm = _handler()
        r = asyncio.run(h._handle_input_execute(
            {"device_id": "d1", "input_type": "swipe",
             "x": 1, "y": 2, "x2": 3, "y2": 4, "duration": 300}))
        assert r == {"success": True}
        dm.swipe.assert_called_once_with("d1", 1, 2, 3, 4, 300)

    def test_text(self):
        h, dm = _handler()
        r = asyncio.run(h._handle_input_execute(
            {"device_id": "d1", "input_type": "input", "text": "hi"}))
        assert r == {"success": True}
        dm.input_text.assert_called_once_with("d1", "hi")

    def test_key_snake_case(self):
        h, dm = _handler()
        r = asyncio.run(h._handle_input_execute(
            {"device_id": "d1", "input_type": "key", "key_code": 66}))
        assert r == {"success": True}
        dm.key_event.assert_called_once_with("d1", 66)

    def test_unknown_type(self):
        h, _ = _handler()
        r = asyncio.run(h._handle_input_execute(
            {"device_id": "d1", "input_type": "bogus"}))
        assert r["success"] is False
