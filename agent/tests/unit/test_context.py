#!/usr/bin/env python3
import pytest
import sys
sys.path.insert(0, '/app')

from core.context import AgentContext, init_context, get_context


class TestAgentContext:

    def test_init_context(self):
        mock_bus = object()
        mock_dm = object()
        mock_im = object()

        ctx = init_context(
            message_bus=mock_bus,
            device_manager=mock_dm,
            input_manager=mock_im,
        )

        assert ctx.message_bus is mock_bus
        assert ctx.device_manager is mock_dm
        assert ctx.input_manager is mock_im

    def test_get_context(self):
        import core.context as ctx_mod
        mock_bus = object()
        mock_dm = object()

        ctx_mod._context = None
        init_context(message_bus=mock_bus, device_manager=mock_dm)

        ctx = get_context()
        assert ctx.message_bus is mock_bus
        assert ctx.device_manager is mock_dm

    def test_get_context_not_initialized(self):
        import core.context as ctx_mod
        ctx_mod._context = None

        with pytest.raises(RuntimeError, match="AgentContext not initialized"):
            get_context()

    def test_context_optional_fields(self):
        mock_bus = object()
        mock_dm = object()

        ctx = init_context(message_bus=mock_bus, device_manager=mock_dm)

        assert ctx.input_manager is None
        assert ctx.stream_client is None


if __name__ == "__main__":
    pytest.main([__file__, "-v"])
