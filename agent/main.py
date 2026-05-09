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
from core.nats_client import NatsClient
from core.device_manager import DeviceManager
from core.command_handler import CommandHandler
from core.context import init_context
from stream import stream_manager
from automation.script import create_script_engine


def setup_logging(settings: Settings) -> None:
    logger.remove()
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


async def get_resource_usage() -> dict:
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
    """Agent 后台服务 - 使用依赖注入管理核心组件"""

    def __init__(
        self,
        message_bus: NatsClient,
        device_manager: DeviceManager,
    ):
        self._message_bus = message_bus
        self._device_manager = device_manager
        self._running = False
        self._tasks: list[asyncio.Task] = []
        self._shutdown_event = asyncio.Event()

    async def start(self) -> None:
        settings = get_settings()
        setup_logging(settings)

        logger.info(f"Starting Agent: {settings.agent_id}")
        logger.info(f"Environment: {settings.env}")

        self._running = True

        await self._message_bus.connect()
        logger.info("NATS connected")

        await self._message_bus.register_agent({
            "agent_id": settings.agent_id,
            "name": settings.agent_name or settings.agent_id,
            "host": settings.agent_host or "",
            "max_devices": settings.max_devices,
            "version": settings.version,
            "labels": settings.get_labels(),
        })
        logger.info("Agent registered")

        self._message_bus.on_reconnect(self._on_nats_reconnect)

        await self._device_manager.initialize()
        logger.info("Device manager initialized")

        script_engine = create_script_engine(self._device_manager)
        command_handler = CommandHandler(
            self._device_manager, script_engine, message_bus=self._message_bus
        )
        await self._message_bus.subscribe_commands(settings.agent_id, command_handler.handle)
        logger.info("Command handler started (with automation support)")

        heartbeat_task = asyncio.create_task(self._heartbeat_loop())
        self._tasks.append(heartbeat_task)

        logger.info(f"Agent {settings.agent_id} is ready (NATS-only mode, no HTTP)")

        await self._shutdown_event.wait()

    async def _on_nats_reconnect(self):
        settings = get_settings()
        logger.info("NATS reconnected, re-registering agent")
        try:
            await self._message_bus.register_agent({
                "agent_id": settings.agent_id,
                "name": settings.agent_name or settings.agent_id,
                "host": settings.agent_host or "",
                "max_devices": settings.max_devices,
                "version": settings.version,
                "labels": settings.get_labels(),
            })
            logger.info("Agent re-registered after NATS reconnect")
        except Exception as e:
            logger.error(f"Failed to re-register agent after NATS reconnect: {e}")

    async def _heartbeat_loop(self):
        while True:
            try:
                settings = get_settings()
                await self._message_bus.send_heartbeat(
                    agent_id=settings.agent_id,
                    device_count=len(self._device_manager._devices),
                    running_count=await self._device_manager.get_running_count(),
                    resources=await get_resource_usage(),
                )
                await asyncio.sleep(10)
            except asyncio.CancelledError:
                break
            except Exception as e:
                logger.error(f"Heartbeat error: {e}")
                await asyncio.sleep(5)

    async def stop(self) -> None:
        if not self._running:
            return

        logger.info("Shutting down agent...")
        self._running = False

        for task in self._tasks:
            task.cancel()
            try:
                await task
            except asyncio.CancelledError:
                pass
        self._tasks.clear()

        try:
            await self._message_bus.unregister_agent(get_settings().agent_id)
        except Exception as e:
            logger.warning(f"Failed to unregister agent: {e}")

        try:
            await stream_manager.cleanup()
        except Exception as e:
            logger.warning(f"Failed to cleanup stream manager: {e}")

        try:
            await self._message_bus.disconnect()
        except Exception as e:
            logger.warning(f"Failed to disconnect NATS: {e}")

        logger.info("Agent stopped")

    def signal_shutdown(self) -> None:
        self._shutdown_event.set()


async def main():
    from control.input import InputManager, input_manager

    message_bus = NatsClient()
    device_mgr = DeviceManager(message_bus=message_bus)

    init_context(
        message_bus=message_bus,
        device_manager=device_mgr,
        input_manager=input_manager,
    )

    agent = AgentService(
        message_bus=message_bus,
        device_manager=device_mgr,
    )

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

        for sig in (signal.SIGINT, signal.SIGTERM):
            loop.remove_signal_handler(sig)


if __name__ == "__main__":
    asyncio.run(main())
