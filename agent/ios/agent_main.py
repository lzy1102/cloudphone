"""
iOS Agent - Apple Silicon iOS 虚拟化代理

在 Apple Silicon Mac 上运行，管理 iOS 虚拟机

用法:
    python -m agent.ios.agent_main --agent-id ios-agent-001 --nats-url nats://admin:password@111.231.192.204:4222

环境变量:
    AGENT_ID: Agent 唯一标识
    AGENT_NAME: Agent 名称
    AGENT_HOST: Agent 外部地址
    NATS_URL: NATS 服务器地址
    VM_MANAGER_URL: Swift VM Manager 地址 (默认 http://localhost:8090)
    DEFAULT_IPSW: 默认 iOS IPSW 文件路径
    LOG_LEVEL: 日志级别
"""

import argparse
import asyncio
import logging
import os
import signal
import sys
from typing import Optional

# 添加父目录到路径
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))

from agent.ios.device_manager import iOSDeviceManager
from agent.ios.stream import iOSStreamManager, StreamConfig
from agent.ios.nats_handler import iOSAgentNATSHandler

# 类型别名
OptionalDeviceManager = Optional[iOSDeviceManager]
OptionalStreamManager = Optional[iOSStreamManager]
OptionalNATSHandler = Optional[iOSAgentNATSHandler]

logger = logging.getLogger(__name__)


class iOSAgent:
    """
    iOS Agent 主类

    管理 iOS 虚拟机，处理来自控制平面的命令
    """

    def __init__(
        self,
        agent_id: str,
        nats_url: str,
        vm_manager_url: str = "http://localhost:8090",
        default_ipsw: Optional[str] = None,
        stream_config: Optional[StreamConfig] = None,
    ):
        self.agent_id = agent_id
        self.nats_url = nats_url

        # 组件
        self.device_manager: OptionalDeviceManager = None
        self.stream_manager: OptionalStreamManager = None
        self.nats_handler: OptionalNATSHandler = None

        # 配置
        self._vm_manager_url = vm_manager_url
        self._default_ipsw = default_ipsw
        self._stream_config = stream_config or StreamConfig()

        self._running = False
        self._shutdown_event = asyncio.Event()

    async def start(self) -> None:
        """启动 Agent"""
        logger.info(f"Starting iOS Agent: {self.agent_id}")

        # 初始化设备管理器
        self.device_manager = iOSDeviceManager(
            vm_client_url=self._vm_manager_url,
            default_ipsw=self._default_ipsw,
        )

        # 连接设备管理器
        await self.device_manager.connect()
        logger.info(f"Connected to VM Manager: {self._vm_manager_url}")

        # 初始化流管理器
        self.stream_manager = iOSStreamManager(
            device_manager=self.device_manager,
            config=self._stream_config,
        )

        # 初始化 NATS 处理器
        self.nats_handler = iOSAgentNATSHandler(
            agent_id=self.agent_id,
            nats_url=self.nats_url,
            device_manager=self.device_manager,
            stream_manager=self.stream_manager,
        )

        # 启动 NATS 处理器
        await self.nats_handler.start()
        logger.info(f"NATS handler started")

        self._running = True
        logger.info(f"iOS Agent started successfully")

        # 等待关闭信号
        await self._shutdown_event.wait()

    async def stop(self) -> None:
        """停止 Agent"""
        logger.info("Stopping iOS Agent")

        self._running = False

        # 停止所有流
        await self.stream_manager.stop_all_streams()

        # 停止 NATS 处理器
        await self.nats_handler.stop()

        # 关闭设备管理器
        await self.device_manager.close()

        logger.info("iOS Agent stopped")

    def request_shutdown(self) -> None:
        """请求关闭"""
        logger.info("Shutdown requested")
        self._shutdown_event.set()


async def main_async(args: argparse.Namespace) -> None:
    """异步主函数"""

    # 配置日志
    log_level = getattr(logging, args.log_level.upper(), logging.INFO)
    logging.basicConfig(
        level=log_level,
        format="%(asctime)s [%(levelname)s] %(name)s: %(message)s",
        datefmt="%Y-%m-%d %H:%M:%S",
    )

    # 从环境变量获取配置
    agent_id = args.agent_id or os.environ.get("AGENT_ID", "ios-agent-001")
    nats_url = args.nats_url or os.environ.get(
        "NATS_URL",
        "nats://admin:cloudphone123@localhost:4222"
    )
    vm_manager_url = args.vm_manager_url or os.environ.get(
        "VM_MANAGER_URL",
        "http://localhost:8090"
    )
    default_ipsw = args.default_ipsw or os.environ.get("DEFAULT_IPSW")

    logger.info(f"""
╔════════════════════════════════════════════╗
║           iOS Agent for CloudPhone         ║
╠════════════════════════════════════════════╣
║  Agent ID:     {agent_id:<28} ║
║  NATS URL:     {nats_url:<28} ║
║  VM Manager:   {vm_manager_url:<28} ║
║  IPSW:         {(default_ipsw or 'not set'):<28} ║
╚════════════════════════════════════════════╝
    """)

    # 创建 Agent
    agent = iOSAgent(
        agent_id=agent_id,
        nats_url=nats_url,
        vm_manager_url=vm_manager_url,
        default_ipsw=default_ipsw,
    )

    # 注册信号处理
    loop = asyncio.get_running_loop()

    def signal_handler():
        logger.info("Received shutdown signal")
        agent.request_shutdown()

    for sig in (signal.SIGINT, signal.SIGTERM):
        loop.add_signal_handler(sig, signal_handler)

    try:
        await agent.start()
    except Exception as e:
        logger.error(f"Agent error: {e}", exc_info=True)
        raise
    finally:
        await agent.stop()


def main() -> None:
    """入口点"""
    parser = argparse.ArgumentParser(
        description="iOS Agent for CloudPhone",
        formatter_class=argparse.RawDescriptionHelpFormatter,
        epilog=__doc__,
    )

    parser.add_argument(
        "--agent-id",
        type=str,
        help="Agent unique identifier (default: env AGENT_ID or ios-agent-001)",
    )
    parser.add_argument(
        "--nats-url",
        type=str,
        help="NATS server URL (default: env NATS_URL)",
    )
    parser.add_argument(
        "--vm-manager-url",
        type=str,
        help="Swift VM Manager URL (default: http://localhost:8090)",
    )
    parser.add_argument(
        "--default-ipsw",
        type=str,
        help="Default iOS IPSW file path",
    )
    parser.add_argument(
        "--log-level",
        type=str,
        default="INFO",
        choices=["DEBUG", "INFO", "WARNING", "ERROR"],
        help="Log level (default: INFO)",
    )

    args = parser.parse_args()

    # 检查平台
    import platform
    if platform.system() != "Darwin" or platform.machine() != "arm64":
        logger.warning(
            "iOS Agent is designed for Apple Silicon Mac. "
            f"Current platform: {platform.system()} {platform.machine()}"
        )

    asyncio.run(main_async(args))


if __name__ == "__main__":
    main()
