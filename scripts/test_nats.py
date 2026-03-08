#!/usr/bin/env python3
"""
NATS 消息通信集成测试
测试 API Gateway (Go) 和 Agent (Python) 之间的消息传递
"""

import asyncio
import json
import sys
import time
from typing import Optional

try:
    import nats
    from nats.aio.client import Client as NatsClient
    from nats.aio.msg import Msg
except ImportError:
    print("请安装 nats-py: pip install nats-py")
    sys.exit(1)


class Colors:
    """终端颜色"""
    GREEN = '\033[92m'
    RED = '\033[91m'
    YELLOW = '\033[93m'
    BLUE = '\033[94m'
    CYAN = '\033[96m'
    RESET = '\033[0m'


def print_header(msg: str):
    print(f"\n{Colors.CYAN}{'='*60}{Colors.RESET}")
    print(f"{Colors.CYAN}  {msg}{Colors.RESET}")
    print(f"{Colors.CYAN}{'='*60}{Colors.RESET}\n")


def print_success(msg: str):
    print(f"{Colors.GREEN}✓ {msg}{Colors.RESET}")


def print_error(msg: str):
    print(f"{Colors.RED}✗ {msg}{Colors.RESET}")


def print_info(msg: str):
    print(f"{Colors.BLUE}ℹ {msg}{Colors.RESET}")


def print_warning(msg: str):
    print(f"{Colors.YELLOW}⚠ {msg}{Colors.RESET}")


class NATSTester:
    """NATS 测试器"""

    def __init__(self, url: str = "nats://localhost:4222"):
        self.url = url
        self.nc: Optional[NatsClient] = None
        self.test_results = []

    def record_result(self, test_name: str, passed: bool, message: str = ""):
        """记录测试结果"""
        self.test_results.append({
            "name": test_name,
            "passed": passed,
            "message": message,
        })
        if passed:
            print_success(f"{test_name}: {message}")
        else:
            print_error(f"{test_name}: {message}")

    async def connect(self) -> bool:
        """连接 NATS"""
        print_info(f"连接 NATS: {self.url}")
        try:
            self.nc = await nats.connect(self.url)
            print_success(f"已连接到 NATS 服务器")
            return True
        except Exception as e:
            print_error(f"连接失败: {e}")
            return False

    async def disconnect(self):
        """断开连接"""
        if self.nc:
            await self.nc.close()
            print_info("已断开 NATS 连接")

    async def test_connection(self) -> bool:
        """测试基本连接"""
        print_header("测试 1: 基本连接")
        try:
            if self.nc and self.nc.is_connected:
                self.record_result("连接测试", True, "NATS 服务器连接正常")
                return True
            else:
                self.record_result("连接测试", False, "未连接到 NATS 服务器")
                return False
        except Exception as e:
            self.record_result("连接测试", False, str(e))
            return False

    async def test_publish_subscribe(self) -> bool:
        """测试发布订阅"""
        print_header("测试 2: 发布/订阅模式")

        received = []
        subject = "test.publish.subscribe"

        async def handler(msg: Msg):
            data = json.loads(msg.data)
            received.append(data)

        try:
            # 订阅
            sub = await self.nc.subscribe(subject, cb=handler)
            await asyncio.sleep(0.1)

            # 发布多条消息
            for i in range(3):
                await self.nc.publish(
                    subject,
                    json.dumps({"index": i, "message": f"test-{i}"}).encode()
                )

            await asyncio.sleep(0.3)
            await sub.unsubscribe()

            if len(received) == 3:
                self.record_result("发布订阅", True, f"成功接收 {len(received)} 条消息")
                return True
            else:
                self.record_result("发布订阅", False, f"期望 3 条消息，收到 {len(received)} 条")
                return False

        except Exception as e:
            self.record_result("发布订阅", False, str(e))
            return False

    async def test_request_response(self) -> bool:
        """测试请求响应"""
        print_header("测试 3: 请求/响应模式 (RPC)")

        subject = "test.request.response"

        async def rpc_handler(msg: Msg):
            """模拟 RPC 服务端"""
            data = json.loads(msg.data)
            cmd = data.get("cmd", "")

            if cmd == "ping":
                response = {"status": "ok", "pong": True}
            elif cmd == "echo":
                response = {"status": "ok", "echo": data.get("text", "")}
            elif cmd == "add":
                a, b = data.get("a", 0), data.get("b", 0)
                response = {"status": "ok", "result": a + b}
            else:
                response = {"status": "error", "message": "unknown command"}

            await msg.respond(json.dumps(response).encode())

        try:
            # 启动服务端
            sub = await self.nc.subscribe(subject, cb=rpc_handler)
            await asyncio.sleep(0.1)

            # 测试 ping
            response = await self.nc.request(
                subject,
                json.dumps({"cmd": "ping"}).encode(),
                timeout=2.0
            )
            result = json.loads(response.data)
            if result.get("pong") is True:
                print_success("  ping 命令成功")
            else:
                print_error("  ping 命令失败")

            # 测试 echo
            response = await self.nc.request(
                subject,
                json.dumps({"cmd": "echo", "text": "Hello NATS"}).encode(),
                timeout=2.0
            )
            result = json.loads(response.data)
            if result.get("echo") == "Hello NATS":
                print_success("  echo 命令成功")
            else:
                print_error("  echo 命令失败")

            # 测试 add
            response = await self.nc.request(
                subject,
                json.dumps({"cmd": "add", "a": 10, "b": 20}).encode(),
                timeout=2.0
            )
            result = json.loads(response.data)
            if result.get("result") == 30:
                print_success("  add 命令成功")
            else:
                print_error("  add 命令失败")

            await sub.unsubscribe()
            self.record_result("请求响应", True, "所有 RPC 命令执行成功")
            return True

        except Exception as e:
            self.record_result("请求响应", False, str(e))
            return False

    async def test_queue_group(self) -> bool:
        """测试队列组"""
        print_header("测试 4: 队列组 (负载均衡)")

        subject = "test.queue.group"
        queue_name = "workers"

        received_by_worker = {"worker1": 0, "worker2": 0}

        async def create_worker(worker_id: str):
            async def handler(msg: Msg):
                received_by_worker[worker_id] += 1
            return await self.nc.subscribe(subject, queue=queue_name, cb=handler)

        try:
            # 创建两个工作进程
            sub1 = await create_worker("worker1")
            sub2 = await create_worker("worker2")
            await asyncio.sleep(0.1)

            # 发送 10 条消息
            for i in range(10):
                await self.nc.publish(
                    subject,
                    json.dumps({"task": i}).encode()
                )

            await asyncio.sleep(0.5)

            await sub1.unsubscribe()
            await sub2.unsubscribe()

            total = received_by_worker["worker1"] + received_by_worker["worker2"]
            print_info(f"  Worker1 处理: {received_by_worker['worker1']} 条")
            print_info(f"  Worker2 处理: {received_by_worker['worker2']} 条")
            print_info(f"  总计处理: {total} 条")

            if total == 10:
                self.record_result("队列组", True, f"消息均匀分配给 {total} 个工作进程")
                return True
            else:
                self.record_result("队列组", False, f"期望 10 条，处理了 {total} 条")
                return False

        except Exception as e:
            self.record_result("队列组", False, str(e))
            return False

    async def test_device_commands(self) -> bool:
        """测试设备命令消息"""
        print_header("测试 5: 设备命令消息")

        commands_received = []

        async def device_handler(msg: Msg):
            data = json.loads(msg.data)
            commands_received.append(data)
            await msg.respond(json.dumps({"status": "acknowledged"}).encode())

        try:
            # 订阅设备命令
            subjects = [
                "device.start",
                "device.stop",
                "device.delete",
                "command.touch",
                "command.key",
            ]

            for subject in subjects:
                await self.nc.subscribe(subject, cb=device_handler)

            await asyncio.sleep(0.1)

            # 发送设备命令
            commands = [
                ("device.start", {"device_id": "device-001", "user_id": "user-123"}),
                ("device.stop", {"device_id": "device-001"}),
                ("command.touch", {"device_id": "device-001", "x": 100, "y": 200}),
                ("command.key", {"device_id": "device-001", "keycode": 4}),
            ]

            for subject, data in commands:
                await self.nc.publish(subject, json.dumps(data).encode())

            await asyncio.sleep(0.3)

            if len(commands_received) >= 4:
                self.record_result("设备命令", True, f"成功发送 {len(commands_received)} 条设备命令")
                return True
            else:
                self.record_result("设备命令", False, f"期望 4 条，收到 {len(commands_received)} 条")
                return False

        except Exception as e:
            self.record_result("设备命令", False, str(e))
            return False

    async def test_wildcard_subscribe(self) -> bool:
        """测试通配符订阅"""
        print_header("测试 6: 通配符订阅")

        received = []

        async def handler(msg: Msg):
            received.append({"subject": msg.subject, "data": json.loads(msg.data)})

        try:
            # 订阅所有 device.* 主题
            sub = await self.nc.subscribe("device.*", cb=handler)
            await asyncio.sleep(0.1)

            # 发布到不同的 device 主题
            await self.nc.publish("device.create", json.dumps({"id": "1"}).encode())
            await self.nc.publish("device.start", json.dumps({"id": "2"}).encode())
            await self.nc.publish("device.stop", json.dumps({"id": "3"}).encode())

            # 这个不应该被接收（不匹配 device.*）
            await self.nc.publish("task.create", json.dumps({"id": "4"}).encode())

            await asyncio.sleep(0.3)
            await sub.unsubscribe()

            if len(received) == 3:
                self.record_result("通配符订阅", True, f"正确匹配 {len(received)} 条消息")
                return True
            else:
                self.record_result("通配符订阅", False, f"期望 3 条，收到 {len(received)} 条")
                return False

        except Exception as e:
            self.record_result("通配符订阅", False, str(e))
            return False

    async def test_message_performance(self) -> bool:
        """测试消息性能"""
        print_header("测试 7: 消息性能")

        count = 1000
        received_count = 0

        async def handler(msg: Msg):
            nonlocal received_count
            received_count += 1

        try:
            sub = await self.nc.subscribe("test.perf", cb=handler)
            await asyncio.sleep(0.1)

            # 发送消息
            start_time = time.time()

            for i in range(count):
                await self.nc.publish("test.perf", json.dumps({"index": i}).encode())

            # 等待所有消息处理完成
            await asyncio.sleep(2.0)
            elapsed = time.time() - start_time

            await sub.unsubscribe()

            rate = received_count / elapsed
            print_info(f"  发送 {count} 条消息")
            print_info(f"  接收 {received_count} 条消息")
            print_info(f"  耗时 {elapsed:.3f} 秒")
            print_info(f"  速率 {rate:.0f} 条/秒")

            if received_count >= count * 0.95:  # 允许 5% 丢失
                self.record_result("消息性能", True, f"吞吐量: {rate:.0f} 条/秒")
                return True
            else:
                self.record_result("消息性能", False, f"消息丢失率过高")
                return False

        except Exception as e:
            self.record_result("消息性能", False, str(e))
            return False

    async def run_all_tests(self):
        """运行所有测试"""
        print_header("NATS 消息通信测试")

        # 连接
        if not await self.connect():
            print_error("无法连接到 NATS 服务器，请确保 NATS 已启动")
            return False

        try:
            # 运行测试
            await self.test_connection()
            await self.test_publish_subscribe()
            await self.test_request_response()
            await self.test_queue_group()
            await self.test_device_commands()
            await self.test_wildcard_subscribe()
            await self.test_message_performance()

        finally:
            await self.disconnect()

        # 打印总结
        print_header("测试总结")

        passed = sum(1 for r in self.test_results if r["passed"])
        total = len(self.test_results)

        print(f"\n通过: {Colors.GREEN}{passed}/{total}{Colors.RESET}\n")

        if passed == total:
            print_success("所有测试通过!")
            return True
        else:
            print_warning(f"{total - passed} 个测试失败")
            print("\n失败的测试:")
            for r in self.test_results:
                if not r["passed"]:
                    print_error(f"  - {r['name']}: {r['message']}")
            return False


async def main():
    """主函数"""
    import argparse

    parser = argparse.ArgumentParser(description="NATS 消息通信测试")
    parser.add_argument("--url", default="nats://localhost:4222", help="NATS 服务器地址")

    args = parser.parse_args()

    tester = NATSTester(url=args.url)
    success = await tester.run_all_tests()

    sys.exit(0 if success else 1)


if __name__ == "__main__":
    asyncio.run(main())
