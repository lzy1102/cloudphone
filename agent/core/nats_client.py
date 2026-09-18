"""
Agent NATS 客户端
Agent 通过 NATS 进行所有外部通信，不直接连接 API Gateway
"""
import asyncio
import json
from datetime import datetime, timezone
from typing import Any, Callable, Dict, Optional

import nats
from nats.aio.client import Client as NatsClient
from nats.aio.msg import Msg
from nats.js import JetStreamContext
from nats.js.errors import ServerError as NatsServerError

from loguru import logger

from core.config import get_settings


class NatsClient:
    """NATS 客户端 - Agent 的唯一通信通道"""

    def __init__(self):
        self._nc: Optional[NatsClient] = None
        self._js: Optional[JetStreamContext] = None
        self._subscriptions: list = []
        self._on_reconnect_callbacks: list[Callable] = []

    async def connect(self) -> None:
        """连接 NATS（带自动重连）"""
        settings = get_settings()

        async def disconnected_cb():
            logger.warning("[NATS] Disconnected from server, will attempt reconnect...")

        async def reconnected_cb():
            logger.info("[NATS] Reconnected to server")
            if self._nc:
                self._js = self._nc.jetstream()
                try:
                    await self._ensure_streams()
                except Exception as e:
                    logger.warning(f"[NATS] Re-ensure streams failed: {e}")
                for cb in self._on_reconnect_callbacks:
                    try:
                        await cb()
                    except Exception as e:
                        logger.error(f"[NATS] Reconnect callback failed: {e}")

        async def closed_cb():
            logger.warning("[NATS] Connection closed")

        async def error_cb(e):
            logger.error(f"[NATS] Error: {e}")

        self._nc = await nats.connect(
            servers=[settings.nats.url],
            name=f"{settings.nats.client_id}-{settings.agent_id}",
            reconnect_time_wait=2,
            disconnected_cb=disconnected_cb,
            reconnected_cb=reconnected_cb,
            closed_cb=closed_cb,
            error_cb=error_cb,
        )
        self._js = self._nc.jetstream()

        await self._ensure_streams()

        logger.info(f"Connected to NATS: {settings.nats.url}")

    def on_reconnect(self, callback: Callable) -> None:
        self._on_reconnect_callbacks.append(callback)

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

        for obsolete in ["COMMANDS"]:
            try:
                await self._js.delete_stream(name=obsolete)
                logger.info(f"Deleted obsolete stream: {obsolete}")
            except Exception:
                pass

    _STREAM_MAP = {
        "agent.": "AGENTS",
        "device.": "DEVICES",
        "event.": "EVENTS",
        "storage.": "STORAGE",
    }

    def _subject_to_stream(self, subject: str) -> str:
        """根据 subject 前缀推断 JetStream stream 名称"""
        for prefix, stream_name in self._STREAM_MAP.items():
            if subject.startswith(prefix):
                return stream_name
        return subject.split(".")[0].upper()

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
        from nats.js.errors import ServerError

        logger.info(f"[NATS_SUB] ====== 订阅 JetStream ======")
        logger.info(f"[NATS_SUB] subject: {subject}")
        logger.info(f"[NATS_SUB] durable: {durable}")
        logger.info(f"[NATS_SUB] deliver_policy: NEW (只接收新消息，不接收历史)")

        config = ConsumerConfig(
            durable_name=durable,
            deliver_policy=DeliverPolicy.NEW,  # Only receive new messages, not historical
            ack_policy="explicit",
        )
        try:
            sub = await self._js.subscribe(subject, cb=handler, config=config, manual_ack=True)
            logger.info(f"[NATS_SUB] ✓ 成功订阅 JetStream: {subject}")
        except ServerError as e:
            logger.warning(f"[NATS_SUB] ServerError: {e}, err_code={getattr(e, 'err_code', None)}")
            err_code = getattr(e, 'err_code', None)
            if err_code == 10012 or "deliver policy" in str(e).lower():
                logger.warning(f"[NATS_SUB] Consumer {durable} 配置冲突，尝试删除并重建...")
                try:
                    stream_name = self._subject_to_stream(subject)
                    await self._js.delete_consumer(stream_name, durable)
                    logger.info(f"[NATS_SUB] ✓ 已删除旧 consumer: {durable}")
                    sub = await self._js.subscribe(subject, cb=handler, config=config, manual_ack=True)
                    logger.info(f"[NATS_SUB] ✓ 重建 consumer 成功: {subject}")
                except Exception as e2:
                    logger.warning(f"[NATS_SUB] 删除 consumer 失败，使用无 durable 配置: {e2}")
                    sub = await self._js.subscribe(subject, cb=handler, manual_ack=True)
                    logger.info(f"[NATS_SUB] ✓ 使用非 durable 订阅: {subject}")
            else:
                logger.error(f"[NATS_SUB] ✗ 订阅失败: {e}")
                raise
        except Exception as e:
            error_str = str(e).lower()
            logger.warning(f"[NATS_SUB] 其他异常: {e}")
            if "consumer name already in use" in error_str or "deliver policy" in error_str:
                logger.warning(f"[NATS_SUB] Consumer {durable} 已存在，尝试删除并重建...")
                try:
                    stream_name = self._subject_to_stream(subject)
                    await self._js.delete_consumer(stream_name, durable)
                    logger.info(f"[NATS_SUB] ✓ 已删除旧 consumer: {durable}")
                    sub = await self._js.subscribe(subject, cb=handler, config=config, manual_ack=True)
                    logger.info(f"[NATS_SUB] ✓ 重建 consumer 成功: {subject}")
                except Exception as e2:
                    logger.warning(f"[NATS_SUB] 删除失败，使用非 durable 配置: {e2}")
                    sub = await self._js.subscribe(subject, cb=handler, manual_ack=True)
                    logger.info(f"[NATS_SUB] ✓ 使用非 durable 订阅: {subject}")
            else:
                logger.error(f"[NATS_SUB] ✗ 订阅失败: {e}")
                raise
        self._subscriptions.append(sub)
        logger.info(f"[NATS_SUB] ====== JetStream 订阅完成 ======")
        return sub

    # ==================== Agent 业务方法 ====================

    async def register_agent(self, agent_info: Dict[str, Any]) -> None:
        """注册 Agent"""
        await self.publish_jetstream("agent.register", {
            **agent_info,
            "timestamp": datetime.now(timezone.utc).isoformat(),
        })
        logger.info(f"Agent registered: {agent_info.get('agent_id')}")

    async def unregister_agent(self, agent_id: str) -> None:
        """注销 Agent"""
        await self.publish_jetstream("agent.unregister", {
            "agent_id": agent_id,
            "timestamp": datetime.now(timezone.utc).isoformat(),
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
            "timestamp": datetime.now(timezone.utc).isoformat(),
        })

    async def subscribe_commands(
        self,
        agent_id: str,
        handler: Callable[[Msg], Any],
    ) -> Any:
        """订阅 Agent 的命令（使用核心 NATS 以支持 request-reply）"""
        subject = f"command.{agent_id}.>"
        return await self._nc.subscribe(subject, cb=handler)

    async def publish_event(
        self,
        event_type: str,
        data: Dict[str, Any],
    ) -> None:
        """发布事件"""
        await self.publish_jetstream(f"event.{event_type}", {
            **data,
            "event_type": event_type,
            "timestamp": datetime.now(timezone.utc).isoformat(),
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
