"""
Cloud Phone Agent 主入口
Agent 作为边缘节点，只通过 NATS 进行外部通信
不暴露任何 HTTP 服务，纯后台进程
"""
import asyncio
import signal
import sys

from loguru import logger

from core.config import Settings, get_settings
from core.nats_client import nats_client
from core.device_manager import device_manager
from core.command_handler import CommandHandler
from stream import stream_manager
from automation.script import create_script_engine


def setup_logging(settings: Settings) -> None:
    """配置日志"""
    logger.remove()
    # loguru 需要大写的日志级别
    log_level = settings.log.level.upper()
    logger.add(
        sys.stdout,
        format=settings.log.format,
        level=log_level,
        colorize=True,
    )
    if settings.log.file:
        logger.add(
            settings.log.file,
            format=settings.log.format,
            level=log_level,
            rotation=settings.log.rotation,
            retention=settings.log.retention,
        )


async def heartbeat_loop():
    """心跳循环"""
    while True:
        try:
            settings = get_settings()
            await nats_client.send_heartbeat(
                agent_id=settings.agent_id,
                device_count=len(device_manager._devices),
                running_count=await device_manager.get_running_count(),
                resources=await get_resource_usage(),
            )
            await asyncio.sleep(10)
        except asyncio.CancelledError:
            break
        except Exception as e:
            logger.error(f"Heartbeat error: {e}")
            await asyncio.sleep(5)


async def get_resource_usage() -> dict:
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


class AgentService:
    """Agent 后台服务"""

    def __init__(self):
        self._running = False
        self._tasks: list[asyncio.Task] = []
        self._shutdown_event = asyncio.Event()

    async def start(self) -> None:
        """启动 Agent 服务"""
        settings = get_settings()
        setup_logging(settings)

        logger.info(f"Starting Agent: {settings.agent_id}")
        logger.info(f"Environment: {settings.env}")

        self._running = True

        # 连接 NATS (唯一的外部通信通道)
        await nats_client.connect()
        logger.info("NATS connected")

        # 注册 Agent
        await nats_client.register_agent({
            "agent_id": settings.agent_id,
            "name": settings.agent_name or settings.agent_id,
            "host": settings.agent_host or "",
            "max_devices": settings.max_devices,
            "version": settings.version,
            "labels": settings.get_labels(),  # 使用 get_labels() 自动包含 platform 标签
        })
        logger.info("Agent registered")

        # 初始化设备管理器
        await device_manager.initialize()
        logger.info("Device manager initialized")

        # 启动命令处理器
        script_engine = create_script_engine(device_manager)
        command_handler = CommandHandler(device_manager, script_engine)
        await nats_client.subscribe_commands(settings.agent_id, command_handler.handle)
        logger.info("Command handler started (with automation support)")

        # 启动心跳任务
        heartbeat_task = asyncio.create_task(heartbeat_loop())
        self._tasks.append(heartbeat_task)

        logger.info(f"Agent {settings.agent_id} is ready (NATS-only mode, no HTTP)")

        # 等待关闭信号
        await self._shutdown_event.wait()

    async def stop(self) -> None:
        """停止 Agent 服务"""
        if not self._running:
            return

        logger.info("Shutting down agent...")
        self._running = False

        # 取消所有任务
        for task in self._tasks:
            task.cancel()
            try:
                await task
            except asyncio.CancelledError:
                pass
        self._tasks.clear()

        # 注销 Agent
        try:
            await nats_client.unregister_agent(get_settings().agent_id)
        except Exception as e:
            logger.warning(f"Failed to unregister agent: {e}")

        # 清理资源
        try:
            await stream_manager.cleanup()
        except Exception as e:
            logger.warning(f"Failed to cleanup stream manager: {e}")

        try:
            await nats_client.disconnect()
        except Exception as e:
            logger.warning(f"Failed to disconnect NATS: {e}")

        logger.info("Agent stopped")

    def signal_shutdown(self) -> None:
        """信号触发关闭"""
        self._shutdown_event.set()


async def main():
    """主入口"""
    agent = AgentService()

    # 设置信号处理
    loop = asyncio.get_event_loop()

    def handle_signal():
        logger.info("Received shutdown signal")
        agent.signal_shutdown()

    for sig in (signal.SIGINT, signal.SIGTERM):
        loop.add_signal_handler(sig, handle_signal)

    try:
        await agent.start()
    finally:
        await agent.stop()

        # 移除信号处理器
        for sig in (signal.SIGINT, signal.SIGTERM):
            loop.remove_signal_handler(sig)


if __name__ == "__main__":
    asyncio.run(main())
