"""
Agent NATS 客户端
Agent 通过 NATS 进行所有外部通信，不直接连接 API Gateway
"""
import asyncio
import json
from datetime import datetime
from typing import Any, Callable, Dict, Optional

import nats
from nats.aio.client import Client as NatsClient
from nats.aio.msg import Msg
from nats.js import JetStreamContext

from loguru import logger

from core.config import get_settings


class NatsClient:
    """NATS 客户端 - Agent 的唯一通信通道"""

    def __init__(self):
        self._nc: Optional[NatsClient] = None
        self._js: Optional[JetStreamContext] = None
        self._subscriptions: list = []

    async def connect(self) -> None:
        """连接 NATS"""
        settings = get_settings()

        self._nc = await nats.connect(
            servers=[settings.nats.url],
            name=f"{settings.nats.client_id}-{settings.agent_id}",
        )
        self._js = self._nc.jetstream()

        # 确保流存在
        await self._ensure_streams()

        logger.info(f"Connected to NATS: {settings.nats.url}")

    async def disconnect(self) -> None:
        """断开连接"""
        # 取消所有订阅
        for sub in self._subscriptions:
            try:
                await sub.unsubscribe()
            except Exception:
                pass
        self._subscriptions.clear()

        if self._nc:
            await self._nc.close()
            self._nc = None
            self._js = None

    async def _ensure_streams(self) -> None:
        """确保流存在"""
        streams = {
            "AGENTS": ["agent.>"],      # Agent 注册、心跳
            "DEVICES": ["device.>"],    # 设备状态、指标
            "COMMANDS": ["command.>"],  # 命令
            "EVENTS": ["event.>"],      # 事件
            "STORAGE": ["storage.>"],   # 存储请求
        }

        for stream_name, subjects in streams.items():
            try:
                await self._js.add_stream(name=stream_name, subjects=subjects)
                logger.debug(f"Stream created: {stream_name}")
            except Exception as e:
                if "stream already exists" not in str(e).lower():
                    logger.warning(f"Stream {stream_name}: {e}")

    # ==================== 发布消息 ====================

    async def publish(self, subject: str, data: Dict[str, Any]) -> None:
        """发布消息"""
        payload = json.dumps(data, default=str).encode()
        await self._nc.publish(subject, payload)
        logger.debug(f"Published: {subject}")

    async def publish_jetstream(self, subject: str, data: Dict[str, Any]) -> None:
        """发布持久化消息"""
        payload = json.dumps(data, default=str).encode()
        await self._js.publish(subject, payload)

    async def request(
        self,
        subject: str,
        data: Dict[str, Any],
        timeout: float = 10.0,
    ) -> Optional[Dict[str, Any]]:
        """请求-响应模式"""
        payload = json.dumps(data, default=str).encode()
        try:
            response = await self._nc.request(subject, payload, timeout=timeout)
            return json.loads(response.data)
        except asyncio.TimeoutError:
            logger.error(f"Request timeout: {subject}")
            return None
        except Exception as e:
            logger.error(f"Request failed: {subject}, {e}")
            return None

    # ==================== 订阅消息 ====================

    async def subscribe(
        self,
        subject: str,
        handler: Callable[[Msg], Any],
        queue: Optional[str] = None,
    ) -> Any:
        """订阅消息"""
        sub = await self._nc.subscribe(subject, cb=handler, queue=queue)
        self._subscriptions.append(sub)
        logger.info(f"Subscribed: {subject}")
        return sub

    async def subscribe_jetstream(
        self,
        subject: str,
        handler: Callable[[Msg], Any],
        durable: Optional[str] = None,
    ) -> Any:
        """订阅持久化消息"""
        from nats.js.api import ConsumerConfig, DeliverPolicy

        config = ConsumerConfig(
            durable_name=durable,
            deliver_policy=DeliverPolicy.ALL,
            ack_policy="explicit",
        )
        try:
            sub = await self._js.subscribe(subject, cb=handler, config=config, manual_ack=True)
        except Exception as e:
            if "consumer name already in use" in str(e).lower():
                # Consumer already exists, use it without durable config
                logger.warning(f"Consumer {durable} already exists, reusing")
                sub = await self._js.subscribe(subject, cb=handler, manual_ack=True)
            else:
                raise
        self._subscriptions.append(sub)
        logger.info(f"Subscribed (JetStream): {subject}")
        return sub

    # ==================== Agent 业务方法 ====================

    async def register_agent(self, agent_info: Dict[str, Any]) -> None:
        """注册 Agent"""
        await self.publish_jetstream("agent.register", {
            **agent_info,
            "timestamp": datetime.utcnow().isoformat(),
        })
        logger.info(f"Agent registered: {agent_info.get('agent_id')}")

    async def unregister_agent(self, agent_id: str) -> None:
        """注销 Agent"""
        await self.publish_jetstream("agent.unregister", {
            "agent_id": agent_id,
            "timestamp": datetime.utcnow().isoformat(),
        })
        logger.info(f"Agent unregistered: {agent_id}")

    async def send_heartbeat(
        self,
        agent_id: str,
        device_count: int,
        running_count: int,
        resources: Optional[Dict[str, Any]] = None,
    ) -> None:
        """发送心跳"""
        await self.publish("agent.heartbeat", {
            "agent_id": agent_id,
            "device_count": device_count,
            "running_count": running_count,
            "resources": resources or {},
            "timestamp": datetime.utcnow().isoformat(),
        })

    async def subscribe_commands(
        self,
        agent_id: str,
        handler: Callable[[Msg], Any],
    ) -> Any:
        """订阅 Agent 的命令"""
        subject = f"command.{agent_id}.>"
        return await self.subscribe_jetstream(
            subject,
            handler,
            durable=f"agent-{agent_id}-commands",
        )

    async def publish_event(
        self,
        event_type: str,
        data: Dict[str, Any],
    ) -> None:
        """发布事件"""
        await self.publish_jetstream(f"event.{event_type}", {
            **data,
            "event_type": event_type,
            "timestamp": datetime.utcnow().isoformat(),
        })

    async def get_upload_url(
        self,
        object_name: str,
        content_type: str = "application/octet-stream",
    ) -> Optional[str]:
        """获取上传 URL (请求-响应)"""
        settings = get_settings()
        response = await self.request(
            "storage.upload.request",
            {
                "agent_id": settings.agent_id,
                "object_name": object_name,
                "content_type": content_type,
            },
            timeout=5.0,
        )
        if response and response.get("success"):
            return response.get("url")
        return None

    async def get_download_url(
        self,
        object_name: str,
    ) -> Optional[str]:
        """获取下载 URL (请求-响应)"""
        settings = get_settings()
        response = await self.request(
            "storage.download.request",
            {
                "agent_id": settings.agent_id,
                "object_name": object_name,
            },
            timeout=5.0,
        )
        if response and response.get("success"):
            return response.get("url")
        return None


# 全局实例
nats_client = NatsClient()


def get_nats_client() -> NatsClient:
    """获取 NATS 客户端"""
    return nats_client
