"""
Agent 注册与心跳管理
通过 NATS 与 API Gateway 通信，不直接连接数据库
"""
import asyncio
from datetime import datetime
from typing import Any, Dict, Optional

from loguru import logger

from core.config import get_settings
from core.nats_client import nats_client


class AgentRegistry:
    """Agent 注册管理器 - 通过 NATS 通信"""

    def __init__(self):
        self._agent_info: Dict[str, Any] = {}
        self._heartbeat_task: Optional[asyncio.Task] = None

    async def register(self) -> None:
        """注册 Agent (通过 NATS)"""
        settings = get_settings()

        agent_info = {
            "agent_id": settings.agent_id,
            "name": settings.agent_name or settings.agent_id,
            "host": settings.agent_host or await self._get_ip_address(),
            "port": settings.server.port,
            "status": "online",
            "max_devices": settings.max_devices,
            "device_count": 0,
            "running_count": 0,
            "version": settings.version,
            "labels": settings.get_labels(),  # 自动包含 platform 标签
            "resources": {
                "cpu_cores": settings.max_cpu_cores,
                "memory_mb": settings.max_memory_mb,
            },
        }

        # 通过 NATS 注册
        await nats_client.register_agent(agent_info)

        self._agent_info = agent_info
        logger.info(f"Agent registered via NATS: {settings.agent_id}")

    async def unregister(self) -> None:
        """注销 Agent (通过 NATS)"""
        settings = get_settings()

        # 通过 NATS 注销
        await nats_client.unregister_agent(settings.agent_id)

        logger.info(f"Agent unregistered: {settings.agent_id}")

    async def send_heartbeat(
        self,
        device_count: int = 0,
        running_count: int = 0,
    ) -> None:
        """发送心跳 (通过 NATS)"""
        settings = get_settings()

        await nats_client.send_heartbeat(
            agent_id=settings.agent_id,
            device_count=device_count,
            running_count=running_count,
            resources=await self._get_resource_usage(),
        )

    async def _get_resource_usage(self) -> Dict[str, Any]:
        """获取资源使用情况"""
        try:
            import psutil
            return {
                "cpu_percent": psutil.cpu_percent(interval=0.1),
                "memory_percent": psutil.virtual_memory().percent,
                "disk_percent": psutil.disk_usage('/').percent,
            }
        except ImportError:
            return {}

    async def _get_ip_address(self) -> str:
        """获取本机 IP 地址"""
        try:
            import socket
            s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
            s.connect(("8.8.8.8", 80))
            ip = s.getsockname()[0]
            s.close()
            return ip
        except Exception:
            return "unknown"

    async def start_heartbeat(self, get_stats_callback) -> None:
        """启动心跳任务"""
        async def heartbeat_loop():
            while True:
                try:
                    stats = await get_stats_callback()
                    await self.send_heartbeat(
                        device_count=stats.get("device_count", 0),
                        running_count=stats.get("running_count", 0),
                    )
                    await asyncio.sleep(10)
                except asyncio.CancelledError:
                    break
                except Exception as e:
                    logger.error(f"Heartbeat error: {e}")
                    await asyncio.sleep(5)

        self._heartbeat_task = asyncio.create_task(heartbeat_loop())
        logger.info("Heartbeat task started")

    async def stop_heartbeat(self) -> None:
        """停止心跳任务"""
        if self._heartbeat_task:
            self._heartbeat_task.cancel()
            try:
                await self._heartbeat_task
            except asyncio.CancelledError:
                pass
            self._heartbeat_task = None
            logger.info("Heartbeat task stopped")


# 全局实例
agent_registry = AgentRegistry()


async def get_agent_registry() -> AgentRegistry:
    """获取 Agent 注册器"""
    return agent_registry
