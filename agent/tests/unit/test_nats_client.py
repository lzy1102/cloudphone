#!/usr/bin/env python3
"""
NATS 客户端单元测试

运行: pytest tests/unit/test_nats_client.py -v
"""
import pytest
from unittest.mock import AsyncMock, MagicMock, patch
import json

import sys
sys.path.insert(0, '/app')

from core.nats_client import NatsClient


@pytest.fixture
def mock_nats_connection():
    """创建 mock NATS 连接"""
    nc = MagicMock()
    nc.is_connected = True
    nc.publish = AsyncMock()
    nc.subscribe = AsyncMock()
    nc.request = AsyncMock()
    nc.close = AsyncMock()
    return nc


@pytest.fixture
def mock_jetstream():
    """创建 mock JetStream 上下文"""
    js = MagicMock()
    js.publish = AsyncMock()
    js.subscribe = AsyncMock()
    js.add_stream = AsyncMock()
    js.delete_consumer = AsyncMock()
    return js


@pytest.fixture
def client():
    """创建 NATS 客户端实例"""
    return NatsClient()


class TestNatsClient:
    """测试 NATS 客户端"""

    def test_client_initialization(self, client):
        """测试客户端初始化"""
        assert client._nc is None
        assert client._js is None
        assert client._subscriptions == []

    @pytest.mark.asyncio
    async def test_connect(self, client, mock_nats_connection, mock_jetstream):
        """测试连接"""
        with patch("core.nats_client.nats.connect", AsyncMock(return_value=mock_nats_connection)) as mock_connect:
            mock_nats_connection.jetstream = MagicMock(return_value=mock_jetstream)
            mock_jetstream.add_stream = AsyncMock()

            await client.connect()

            assert client._nc is not None
            assert client._js is not None
            mock_connect.assert_called_once()

    @pytest.mark.asyncio
    async def test_disconnect(self, client, mock_nats_connection):
        """测试断开连接"""
        client._nc = mock_nats_connection
        client._subscriptions = [MagicMock(unsubscribe=AsyncMock())]

        await client.disconnect()

        assert client._nc is None
        assert client._js is None
        assert len(client._subscriptions) == 0

    @pytest.mark.asyncio
    async def test_publish(self, client):
        """测试发布消息"""
        client._nc = MagicMock()
        client._nc.publish = AsyncMock()

        await client.publish("test.subject", {"key": "value"})

        client._nc.publish.assert_called_once()
        call_args = client._nc.publish.call_args
        assert call_args[0][0] == "test.subject"
        data = json.loads(call_args[0][1])
        assert data["key"] == "value"

    @pytest.mark.asyncio
    async def test_publish_jetstream(self, client):
        """测试发布 JetStream 消息"""
        client._js = MagicMock()
        client._js.publish = AsyncMock()

        await client.publish_jetstream("event.test", {"event": "data"})

        client._js.publish.assert_called_once()

    @pytest.mark.asyncio
    async def test_request_success(self, client):
        """测试请求-响应成功"""
        mock_response = MagicMock()
        mock_response.data = json.dumps({"success": True, "result": "ok"}).encode()

        client._nc = MagicMock()
        client._nc.request = AsyncMock(return_value=mock_response)

        result = await client.request("test.request", {"query": "data"})

        assert result is not None
        assert result["success"] is True
        assert result["result"] == "ok"

    @pytest.mark.asyncio
    async def test_request_timeout(self, client):
        """测试请求超时"""
        client._nc = MagicMock()
        client._nc.request = AsyncMock(side_effect=TimeoutError("Request timeout"))

        result = await client.request("test.request", {"query": "data"})

        assert result is None

    @pytest.mark.asyncio
    async def test_subscribe(self, client):
        """测试订阅"""
        mock_sub = MagicMock()
        mock_sub.unsubscribe = AsyncMock()

        client._nc = MagicMock()
        client._nc.subscribe = AsyncMock(return_value=mock_sub)

        async def handler(msg):
            pass

        result = await client.subscribe("test.subject", handler)

        assert result is not None
        assert result in client._subscriptions
        client._nc.subscribe.assert_called_once()

    @pytest.mark.asyncio
    async def test_register_agent(self, client):
        """测试注册 Agent"""
        client._js = MagicMock()
        client._js.publish = AsyncMock()

        agent_info = {
            "agent_id": "agent-001",
            "host": "192.168.1.100",
            "capabilities": ["android", "backup"],
        }

        await client.register_agent(agent_info)

        client._js.publish.assert_called_once()
        call_args = client._js.publish.call_args
        assert "agent.register" in call_args[0][0]

    @pytest.mark.asyncio
    async def test_unregister_agent(self, client):
        """测试注销 Agent"""
        client._js = MagicMock()
        client._js.publish = AsyncMock()

        await client.unregister_agent("agent-001")

        client._js.publish.assert_called_once()
        call_args = client._js.publish.call_args
        assert "agent.unregister" in call_args[0][0]

    @pytest.mark.asyncio
    async def test_send_heartbeat(self, client):
        """测试发送心跳"""
        client._nc = MagicMock()
        client._nc.publish = AsyncMock()

        await client.send_heartbeat("agent-001", 5, 3, {"cpu": 50.0})

        client._nc.publish.assert_called_once()
        call_args = client._nc.publish.call_args
        assert "agent.heartbeat" in call_args[0][0]

    @pytest.mark.asyncio
    async def test_publish_event(self, client):
        """测试发布事件"""
        client._js = MagicMock()
        client._js.publish = AsyncMock()

        await client.publish_event("device.started", {
            "device_id": "device-001",
            "status": "running",
        })

        client._js.publish.assert_called_once()
        call_args = client._js.publish.call_args
        assert "event.device.started" in call_args[0][0]

    @pytest.mark.asyncio
    async def test_get_upload_url_success(self, client):
        """测试获取上传 URL 成功"""
        mock_response = MagicMock()
        mock_response.data = json.dumps({
            "success": True,
            "url": "https://minio.example.com/presigned-upload-url"
        }).encode()

        client._nc = MagicMock()
        client._nc.request = AsyncMock(return_value=mock_response)

        with patch("core.nats_client.get_settings") as mock_settings:
            mock_settings.return_value.agent_id = "agent-001"

            url = await client.get_upload_url("backup.tar.gz")

            assert url == "https://minio.example.com/presigned-upload-url"

    @pytest.mark.asyncio
    async def test_get_upload_url_failure(self, client):
        """测试获取上传 URL 失败"""
        mock_response = MagicMock()
        mock_response.data = json.dumps({"success": False}).encode()

        client._nc = MagicMock()
        client._nc.request = AsyncMock(return_value=mock_response)

        with patch("core.nats_client.get_settings") as mock_settings:
            mock_settings.return_value.agent_id = "agent-001"

            url = await client.get_upload_url("backup.tar.gz")

            assert url is None

    @pytest.mark.asyncio
    async def test_get_download_url_success(self, client):
        """测试获取下载 URL 成功"""
        mock_response = MagicMock()
        mock_response.data = json.dumps({
            "success": True,
            "url": "https://minio.example.com/presigned-download-url"
        }).encode()

        client._nc = MagicMock()
        client._nc.request = AsyncMock(return_value=mock_response)

        with patch("core.nats_client.get_settings") as mock_settings:
            mock_settings.return_value.agent_id = "agent-001"

            url = await client.get_download_url("backup.tar.gz")

            assert url == "https://minio.example.com/presigned-download-url"

    @pytest.mark.asyncio
    async def test_subscribe_commands(self, client):
        """测试订阅命令"""
        mock_sub = MagicMock()

        client._js = MagicMock()
        client._js.subscribe = AsyncMock(return_value=mock_sub)

        async def handler(msg):
            pass

        result = await client.subscribe_commands("agent-001", handler)

        assert result is not None
        client._js.subscribe.assert_called_once()
        call_args = client._js.subscribe.call_args
        assert "command.agent-001.>" in call_args[0][0]


class TestNatsClientIntegration:
    """集成测试 - 消息序列化"""

    @pytest.mark.asyncio
    async def test_message_serialization(self, client):
        """测试消息序列化"""
        client._nc = MagicMock()
        client._nc.publish = AsyncMock()

        test_data = {
            "string": "value",
            "number": 123,
            "float": 45.67,
            "bool": True,
            "null": None,
            "nested": {"key": "value"},
        }

        await client.publish("test.serialize", test_data)

        call_args = client._nc.publish.call_args
        serialized = call_args[0][1]
        deserialized = json.loads(serialized)

        assert deserialized == test_data

    @pytest.mark.asyncio
    async def test_datetime_serialization(self, client):
        """测试日期时间序列化"""
        from datetime import datetime

        client._nc = MagicMock()
        client._nc.publish = AsyncMock()

        test_data = {
            "timestamp": datetime(2026, 3, 17, 12, 0, 0),
        }

        await client.publish("test.datetime", test_data)

        call_args = client._nc.publish.call_args
        serialized = call_args[0][1]
        deserialized = json.loads(serialized)

        # datetime 应该被转换为 ISO 字符串
        assert "timestamp" in deserialized
        assert isinstance(deserialized["timestamp"], str)


if __name__ == "__main__":
    pytest.main([__file__, "-v"])
