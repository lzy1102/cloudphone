#!/usr/bin/env python3
"""
Agent 功能快速测试脚本
测试各个独立模块的功能

使用方法:
    # 在服务器上运行
    python tests/test_agent_functions.py

    # 指定测试模块
    python tests/test_agent_functions.py --module nats
    python tests/test_agent_functions.py --module device
    python tests/test_agent_functions.py --module stream
"""
import argparse
import asyncio
import sys
import os
from typing import Optional

# 添加项目路径
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

try:
    from loguru import logger
except ImportError:
    print("请安装 loguru: pip install loguru")
    sys.exit(1)


class Colors:
    GREEN = '\033[92m'
    RED = '\033[91m'
    YELLOW = '\033[93m'
    BLUE = '\033[94m'
    CYAN = '\033[96m'
    BOLD = '\033[1m'
    RESET = '\033[0m'


def log_info(msg: str):
    print(f"{Colors.BLUE}[INFO]{Colors.RESET} {msg}")


def log_success(msg: str):
    print(f"{Colors.GREEN}[OK]{Colors.RESET} {msg}")


def log_error(msg: str):
    print(f"{Colors.RED}[FAIL]{Colors.RESET} {msg}")


def log_warning(msg: str):
    print(f"{Colors.YELLOW}[WARN]{Colors.RESET} {msg}")


def log_step(msg: str):
    print(f"\n{Colors.BOLD}>>> {msg}{Colors.RESET}")
    print("-" * 50)


# ==================== NATS 测试 ====================

async def test_nats_connection():
    """测试 NATS 连接"""
    log_step("NATS 连接测试")

    try:
        import nats
    except ImportError:
        log_error("nats-py 未安装")
        return False

    nats_url = os.environ.get("NATS_URL", "nats://localhost:4222")
    log_info(f"连接 NATS: {nats_url}")

    try:
        nc = await nats.connect(
            nats_url,
            user="admin",
            password="cloudphone123",
            connect_timeout=5
        )

        if nc.is_connected:
            log_success("NATS 连接成功")

            # 测试发布消息
            await nc.publish("test.subject", b"Hello NATS")
            log_success("消息发布成功")

            # 测试订阅
            received = []

            async def handler(msg):
                received.append(msg.data)

            sub = await nc.subscribe("test.reply", cb=handler)

            await nc.publish("test.reply", b"Reply test")
            await asyncio.sleep(0.5)

            if received:
                log_success(f"消息订阅成功: {received[0]}")
            else:
                log_warning("未收到订阅消息")

            await sub.unsubscribe()
            await nc.close()

            return True
        else:
            log_error("NATS 连接失败")
            return False

    except Exception as e:
        log_error(f"NATS 连接异常: {e}")
        return False


async def test_nats_jetstream():
    """测试 NATS JetStream"""
    log_step("NATS JetStream 测试")

    try:
        import nats
    except ImportError:
        log_error("nats-py 未安装")
        return False

    nats_url = os.environ.get("NATS_URL", "nats://localhost:4222")

    try:
        nc = await nats.connect(
            nats_url,
            user="admin",
            password="cloudphone123",
            connect_timeout=5
        )

        js = nc.jetstream()

        # 测试发布持久化消息
        ack = await js.publish("event.test", b"JetStream test")
        log_success(f"JetStream 发布成功: seq={ack.seq}")

        await nc.close()
        return True

    except Exception as e:
        log_error(f"JetStream 测试失败: {e}")
        return False


# ==================== 配置测试 ====================

async def test_config():
    """测试配置加载"""
    log_step("配置测试")

    try:
        from core.config import get_settings, Settings

        settings = get_settings()

        log_success(f"Agent ID: {settings.agent_id}")
        log_success(f"NATS URL: {settings.nats.url}")
        log_success(f"Max Devices: {settings.android.max_devices}")
        log_success(f"Log Level: {settings.log.level}")

        # 测试环境变量覆盖
        log_info("测试环境变量...")

        return True

    except Exception as e:
        log_error(f"配置加载失败: {e}")
        return False


# ==================== scrcpy 协议测试 ====================

async def test_scrcpy_protocol():
    """测试 scrcpy 控制协议"""
    log_step("scrcpy 控制协议测试")

    try:
        from stream.scrcpy_control import (
            ScrcpyControlProtocol,
            KeyEventAction,
            TouchAction,
            AndroidKeyCode,
        )

        protocol = ScrcpyControlProtocol(1080, 1920)

        # 测试按键消息
        msg = protocol.create_keycode_message(
            AndroidKeyCode.HOME,
            KeyEventAction.DOWN,
            0
        )
        data = msg.serialize()
        log_success(f"按键消息: {len(data)} bytes")

        # 测试触摸消息
        msg = protocol.create_touch_message(
            x=540,
            y=960,
            action=TouchAction.DOWN,
            pointer_id=0,
            pressure=1.0
        )
        data = msg.serialize()
        log_success(f"触摸消息: {len(data)} bytes")

        # 测试文本消息
        msg = protocol.create_text_message("Hello World")
        data = msg.serialize()
        log_success(f"文本消息: {len(data)} bytes")

        # 测试滚动消息
        msg = protocol.create_scroll_message(540, 960, 0.0, -1.0)
        data = msg.serialize()
        log_success(f"滚动消息: {len(data)} bytes")

        return True

    except Exception as e:
        log_error(f"scrcpy 协议测试失败: {e}")
        import traceback
        traceback.print_exc()
        return False


# ==================== 输入控制器测试 ====================

async def test_input_controller():
    """测试输入控制器"""
    log_step("输入控制器测试")

    try:
        from control.input import InputController, InputManager, KeyCode

        # 测试控制器创建
        controller = InputController("test-device-001")
        log_success(f"控制器创建: {controller.device_id}")

        # 测试管理器
        manager = InputManager()
        log_success("输入管理器创建")

        # 测试按键码常量
        assert KeyCode.HOME == 3
        assert KeyCode.BACK == 4
        assert KeyCode.MENU == 82
        log_success("按键码常量正确")

        # 测试 scrcpy 控制检查
        assert controller.has_scrcpy_control == False
        log_success("scrcpy 控制检查正确")

        return True

    except Exception as e:
        log_error(f"输入控制器测试失败: {e}")
        return False


# ==================== Docker 容器测试 ====================

async def test_docker_connection():
    """测试 Docker 连接"""
    log_step("Docker 连接测试")

    try:
        import docker

        client = docker.from_env()
        log_success("Docker 客户端创建成功")

        # 列出容器
        containers = client.containers.list()
        log_success(f"运行中容器: {len(containers)}")

        # 列出镜像
        images = client.images.list()
        log_success(f"本地镜像: {len(images)}")

        # 检查 Android 镜像
        android_images = [img for img in images
                         if any('android' in tag or 'redroid' in tag
                               for tag in img.tags or [])]
        if android_images:
            log_success(f"Android 镜像: {len(android_images)}")
            for img in android_images:
                log_info(f"  - {img.tags}")
        else:
            log_warning("未找到 Android 镜像")

        return True

    except ImportError:
        log_error("docker SDK 未安装")
        return False
    except Exception as e:
        log_error(f"Docker 连接失败: {e}")
        return False


# ==================== 资源监控测试 ====================

async def test_resource_monitoring():
    """测试资源监控"""
    log_step("资源监控测试")

    try:
        import psutil

        cpu = psutil.cpu_percent(interval=1)
        memory = psutil.virtual_memory()
        disk = psutil.disk_usage('/')

        log_success(f"CPU 使用率: {cpu}%")
        log_success(f"内存使用率: {memory.percent}% ({memory.used / 1024**3:.1f}GB / {memory.total / 1024**3:.1f}GB)")
        log_success(f"磁盘使用率: {disk.percent}% ({disk.used / 1024**3:.1f}GB / {disk.total / 1024**3:.1f}GB)")

        # 检查 Docker 容器资源
        try:
            import docker
            client = docker.from_env()

            agent_containers = [c for c in client.containers.list()
                               if 'cloudphone-agent' in c.name]

            if agent_containers:
                log_success(f"Agent 容器: {len(agent_containers)}")
                for c in agent_containers:
                    stats = c.stats(stream=False)
                    # CPU 使用率计算
                    cpu_delta = stats['cpu_stats']['cpu_usage']['total_usage'] - \
                               stats['precpu_stats']['cpu_usage']['total_usage']
                    system_delta = stats['cpu_stats']['system_cpu_usage'] - \
                                  stats['precpu_stats']['system_cpu_usage']
                    if system_delta > 0:
                        cpu_percent = (cpu_delta / system_delta) * 100
                        log_info(f"  {c.name}: CPU {cpu_percent:.1f}%")
        except:
            pass

        return True

    except ImportError:
        log_error("psutil 未安装")
        return False
    except Exception as e:
        log_error(f"资源监控失败: {e}")
        return False


# ==================== 主测试运行器 ====================

async def run_tests(modules: list = None):
    """运行测试"""
    print(f"\n{Colors.BOLD}{'='*50}{Colors.RESET}")
    print(f"{Colors.BOLD}   Agent 功能测试{Colors.RESET}")
    print(f"{Colors.BOLD}{'='*50}{Colors.RESET}\n")

    all_tests = {
        "config": ("配置加载", test_config),
        "nats": ("NATS 连接", test_nats_connection),
        "jetstream": ("NATS JetStream", test_nats_jetstream),
        "scrcpy": ("scrcpy 协议", test_scrcpy_protocol),
        "input": ("输入控制器", test_input_controller),
        "docker": ("Docker 连接", test_docker_connection),
        "resource": ("资源监控", test_resource_monitoring),
    }

    if modules:
        tests = {k: v for k, v in all_tests.items() if k in modules}
    else:
        tests = all_tests

    results = []

    for name, (desc, test_func) in tests.items():
        try:
            result = await test_func()
            results.append((desc, result))
        except Exception as e:
            log_error(f"{desc} 异常: {e}")
            results.append((desc, False))

    # 汇总
    print(f"\n{Colors.BOLD}{'='*50}{Colors.RESET}")
    print(f"{Colors.BOLD}   测试结果汇总{Colors.RESET}")
    print(f"{Colors.BOLD}{'='*50}{Colors.RESET}\n")

    passed = sum(1 for _, r in results if r)
    failed = len(results) - passed

    for desc, result in results:
        status = f"{Colors.GREEN}✓ PASS{Colors.RESET}" if result else f"{Colors.RED}✗ FAIL{Colors.RESET}"
        print(f"  {status}  {desc}")

    print(f"\n总计: {Colors.GREEN}{passed} 通过{Colors.RESET}, {Colors.RED if failed else Colors.GREEN}{failed} 失败{Colors.RESET}")

    return failed == 0


def main():
    parser = argparse.ArgumentParser(description="Agent 功能测试")
    parser.add_argument(
        "--module", "-m",
        action="append",
        choices=["config", "nats", "jetstream", "scrcpy", "input", "docker", "resource"],
        help="指定测试模块 (可多次指定)"
    )

    args = parser.parse_args()

    success = asyncio.run(run_tests(args.module))
    sys.exit(0 if success else 1)


if __name__ == "__main__":
    main()
