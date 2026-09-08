"""拥塞自适应单测：发送延迟 EWMA -> 背压阈值收紧/恢复."""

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
    BASE_MAX_PENDING,
    CONGESTED_MAX_PENDING,
    CONGESTION_ENTER_COUNT,
    CONGESTION_EXIT_COUNT,
)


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
