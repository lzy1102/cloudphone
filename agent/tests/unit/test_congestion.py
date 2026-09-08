"""拥塞自适应单测：发送延迟 EWMA -> 背压阈值收紧/恢复."""

import asyncio
import sys
import types
from types import SimpleNamespace

sys.path.insert(0, "/app")

# stub nats（Windows 测试环境无 nats 包）；aiohttp 缺失则一并 stub
nats_mod = types.ModuleType("nats")
aio_mod = types.ModuleType("nats.aio")
msg_mod = types.ModuleType("nats.aio.msg")
client_mod = types.ModuleType("nats.aio.client")
js_mod = types.ModuleType("nats.js")
js_errors_mod = types.ModuleType("nats.js.errors")


class Msg:
    pass


class _StubClient:
    pass


class _StubJS:
    pass


class _StubServerError(Exception):
    pass


msg_mod.Msg = Msg
client_mod.Client = _StubClient
js_mod.JetStreamContext = _StubJS
js_errors_mod.ServerError = _StubServerError
aio_mod.msg = msg_mod
aio_mod.client = client_mod
nats_mod.aio = aio_mod
nats_mod.js = js_mod
sys.modules.setdefault("nats", nats_mod)
sys.modules.setdefault("nats.aio", aio_mod)
sys.modules.setdefault("nats.aio.msg", msg_mod)
sys.modules.setdefault("nats.aio.client", client_mod)
sys.modules.setdefault("nats.js", js_mod)
sys.modules.setdefault("nats.js.errors", js_errors_mod)

try:
    import aiohttp  # noqa: F401
except ModuleNotFoundError:
    sys.modules.setdefault("aiohttp", types.ModuleType("aiohttp"))

from stream.stream_client import (
    _apply_congestion_sample,
    _send_frame,
    BASE_MAX_PENDING,
    CONGESTED_MAX_PENDING,
    CONGESTION_ENTER_COUNT,
    CONGESTION_EXIT_COUNT,
)
# 注意：stream/__init__.py 把 stream_client 名字指向了单例，需用 sys.modules 取模块
stream_client_mod = sys.modules["stream.stream_client"]
from stream.scrcpy import ScrcpyClient


def _conn():
    return SimpleNamespace(
        device_id="d1",
        _send_latency_ewma=0.0,
        _congested=False,
        _consec_slow=0,
        _consec_fast=0,
        _effective_max_pending=BASE_MAX_PENDING,
    )


class TestCongestion:
    def test_enter_on_sustained_slow(self):
        c = _conn()
        for _ in range(CONGESTION_ENTER_COUNT - 1):
            _apply_congestion_sample(c, 0.2)
            assert not c._congested
        _apply_congestion_sample(c, 0.2)
        assert c._congested
        assert c._effective_max_pending == CONGESTED_MAX_PENDING

    def test_no_enter_on_spike(self):
        c = _conn()
        _apply_congestion_sample(c, 0.5)
        _apply_congestion_sample(c, 0.01)
        assert not c._congested
        assert c._effective_max_pending == BASE_MAX_PENDING

    def test_exit_on_sustained_fast(self):
        c = _conn()
        for _ in range(CONGESTION_ENTER_COUNT):
            _apply_congestion_sample(c, 0.2)
        assert c._congested
        for _ in range(CONGESTION_EXIT_COUNT - 1):
            _apply_congestion_sample(c, 0.01)
            assert c._congested
        _apply_congestion_sample(c, 0.01)
        assert not c._congested
        assert c._effective_max_pending == BASE_MAX_PENDING

    def test_ewma_tracks_latency(self):
        c = _conn()
        _apply_congestion_sample(c, 0.1)
        assert c._send_latency_ewma == 0.1
        _apply_congestion_sample(c, 0.1)
        assert abs(c._send_latency_ewma - 0.1) < 1e-9
        _apply_congestion_sample(c, 0.2)
        assert 0.1 < c._send_latency_ewma < 0.2


class FakeWS:
    """可控发送延迟的 WS 桩."""

    def __init__(self, delay: float = 0.0):
        self.delay = delay
        self.sent = []
        self.closed = False

    async def send_bytes(self, msg: bytes):
        await asyncio.sleep(self.delay)
        self.sent.append(msg)

    async def close(self):
        self.closed = True


def _send_conn(delay: float = 0.0):
    return SimpleNamespace(
        device_id="d1",
        websocket=FakeWS(delay),
        _send_latency_ewma=0.0,
        _congested=False,
        _consec_slow=0,
        _consec_fast=0,
        _effective_max_pending=BASE_MAX_PENDING,
    )


class TestSendFrameTimeout:
    async def test_fast_send_ok(self):
        c = _send_conn(0.0)
        assert await _send_frame(c, b"frame") is True
        assert c.websocket.sent == [b"frame"]
        # Windows 时钟粒度下耗时可能为 0，按计数断言
        assert c._consec_fast == 1
        assert c._send_latency_ewma >= 0

    async def test_stuck_send_timeout(self, monkeypatch):
        # 超时值必须大于 slow 阈值(0.066)，超时样本才记为 slow
        monkeypatch.setattr(stream_client_mod, "SEND_TIMEOUT_S", 0.2)
        c = _send_conn(10.0)
        assert await _send_frame(c, b"frame") is False
        assert c.websocket.sent == []
        # 超时按最坏延迟 feeding 拥塞统计
        assert c._consec_slow == 1
        assert c._send_latency_ewma == 0.2


class TestStopCancelsReceiveTask:
    async def test_stop_cancels_stuck_receive(self):
        client = ScrcpyClient()
        stuck = asyncio.create_task(asyncio.sleep(3600))
        client._receive_task = stuck
        await asyncio.wait_for(client.stop(), timeout=10)
        assert stuck.done()
        assert client._receive_task is None

    async def test_stop_without_task_ok(self):
        client = ScrcpyClient()
        await asyncio.wait_for(client.stop(), timeout=10)
