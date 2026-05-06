#!/usr/bin/env python3
"""
端到端流媒体测试脚本
模拟前端远程控制设备，验证视频流接收

测试流程:
1. 登录获取 JWT Token
2. 创建设备
3. 启动设备
4. 获取流会话 (session_key)
5. 连接 WebSocket 接收视频流
6. 发送控制命令 (触摸/按键)
7. 验证帧接收

使用方法:
    python tests/test_stream_flow.py --api http://111.231.192.204:8080 --device-name "Test Device"
"""

import argparse
import asyncio
import json
import time
import sys
import traceback
from pathlib import Path
from typing import Optional
from dataclasses import dataclass
from datetime import datetime

import aiohttp
import websockets


# 颜色输出
class Colors:
    GREEN = '\033[92m'
    RED = '\033[91m'
    YELLOW = '\033[93m'
    BLUE = '\033[94m'
    CYAN = '\033[96m'
    RESET = '\033[0m'
    BOLD = '\033[1m'


def log_info(msg: str):
    print(f"{Colors.BLUE}[INFO]{Colors.RESET} {msg}")


def log_success(msg: str):
    print(f"{Colors.GREEN}[SUCCESS]{Colors.RESET} {msg}")


def log_error(msg: str):
    print(f"{Colors.RED}[ERROR]{Colors.RESET} {msg}")


def log_warning(msg: str):
    print(f"{Colors.YELLOW}[WARNING]{Colors.RESET} {msg}")


def log_debug(msg: str):
    print(f"{Colors.CYAN}[DEBUG]{Colors.RESET} {msg}")


@dataclass
class TestConfig:
    api_url: str
    stream_url: str
    username: str
    password: str
    device_name: str
    timeout: int
    verbose: bool


@dataclass
class TestResult:
    step: str
    success: bool
    message: str
    duration_ms: float = 0
    data: dict = None


class StreamFlowTester:
    """流媒体端到端测试器"""

    def __init__(self, config: TestConfig):
        self.config = config
        self.token: Optional[str] = None
        self.user_id: Optional[str] = None
        self.device_id: Optional[str] = None
        self.device_mongo_id: Optional[str] = None  # MongoDB ObjectID for API calls
        self.session: Optional[aiohttp.ClientSession] = None
        self.results: list[TestResult] = []

    async def run_all_tests(self) -> bool:
        """运行所有测试"""
        log_info(f"{Colors.BOLD}开始端到端流媒体测试{Colors.RESET}")
        log_info(f"API URL: {self.config.api_url}")
        log_info(f"Stream URL: {self.config.stream_url}")
        print()

        async with aiohttp.ClientSession() as session:
            self.session = session

            # 测试步骤
            steps = [
                ("健康检查", self.test_health_check),
                ("用户登录", self.test_login),
                ("创建设备", self.test_create_device),
                ("等待设备就绪", self.test_wait_device_ready),
                ("获取流会话", self.test_get_stream_session),
                ("WebSocket 连接", self.test_websocket_connection),
                ("接收视频帧", self.test_receive_frames),
                ("发送控制命令", self.test_send_commands),
                ("断开连接", self.test_disconnect),
                ("清理设备", self.test_cleanup_device),
            ]

            for step_name, step_func in steps:
                print(f"\n{Colors.BOLD}▶ {step_name}{Colors.RESET}")
                print("-" * 50)

                start_time = time.time()
                try:
                    # 接收视频帧步骤需要更长的超时时间，因为设备启动需要时间
                    step_timeout = 90 if step_name == "接收视频帧" else self.config.timeout
                    result = await asyncio.wait_for(
                        step_func(),
                        timeout=step_timeout
                    )
                    duration_ms = (time.time() - start_time) * 1000

                    if result:
                        log_success(f"{step_name} 通过 ({duration_ms:.0f}ms)")
                        self.results.append(TestResult(
                            step=step_name,
                            success=True,
                            message="OK",
                            duration_ms=duration_ms
                        ))
                    else:
                        log_error(f"{step_name} 失败")
                        self.results.append(TestResult(
                            step=step_name,
                            success=False,
                            message="返回 False"
                        ))
                        # 关键步骤失败则停止
                        if step_name in ["用户登录", "创建设备", "获取流会话"]:
                            break

                except asyncio.TimeoutError:
                    log_error(f"{step_name} 超时")
                    self.results.append(TestResult(
                        step=step_name,
                        success=False,
                        message=f"超时 (>{self.config.timeout}s)"
                    ))
                    break
                except Exception as e:
                    log_error(f"{step_name} 异常: {e}")
                    traceback.print_exc()
                    self.results.append(TestResult(
                        step=step_name,
                        success=False,
                        message=str(e)
                    ))
                    break

        # 打印结果汇总
        self.print_summary()

        # 返回是否全部通过
        return all(r.success for r in self.results)

    async def test_health_check(self) -> bool:
        """测试 API 健康检查"""
        try:
            async with self.session.get(f"{self.config.api_url}/health") as resp:
                if resp.status == 200:
                    data = await resp.json()
                    log_debug(f"API 健康状态: {data}")
                    return True
                else:
                    log_error(f"健康检查失败: HTTP {resp.status}")
                    return False
        except Exception as e:
            log_error(f"无法连接 API: {e}")
            return False

    async def test_login(self) -> bool:
        """测试用户登录"""
        # 先尝试注册
        register_data = {
            "username": self.config.username,
            "password": self.config.password,
            "email": f"{self.config.username}@test.com"
        }

        async with self.session.post(
            f"{self.config.api_url}/api/v1/auth/register",
            json=register_data
        ) as resp:
            if resp.status in [200, 201]:
                log_debug("用户注册成功")
            elif resp.status == 400:
                log_debug("用户已存在，继续登录")
            else:
                text = await resp.text()
                log_warning(f"注册响应: {resp.status} - {text}")

        # 登录 (使用 email 登录)
        login_data = {
            "email": f"{self.config.username}@test.com",
            "password": self.config.password
        }

        async with self.session.post(
            f"{self.config.api_url}/api/v1/auth/login",
            json=login_data
        ) as resp:
            log_info(f"登录响应状态: {resp.status}")
            if resp.status == 200:
                resp_data = await resp.json()
                # Response is wrapped in {"code": 0, "message": "success", "data": {...}}
                data = resp_data.get("data", {})
                # API returns access_token in data.access_token
                self.token = data.get("access_token")
                # user_id is in data.user.user_id
                user_data = data.get("user", {})
                self.user_id = user_data.get("user_id") if isinstance(user_data, dict) else None
                log_debug(f"登录成功, user_id: {self.user_id}")
                if self.token:
                    log_debug(f"Token: {self.token[: min(50, len(self.token))]}...")
                return True
            else:
                text = await resp.text()
                log_error(f"登录失败: {resp.status} - {text}")
                return False

    async def test_create_device(self) -> bool:
        """测试创建设备"""
        headers = {"Authorization": f"Bearer {self.token}"}
        device_data = {
            "name": self.config.device_name,
            "config": {
                "cpu": 2,
                "memory": 2048,
                "storage": 8192,
                "width": 720,
                "height": 1280,
                "dpi": 320,
                "fps": 30
            }
        }

        async with self.session.post(
            f"{self.config.api_url}/api/v1/devices",
            json=device_data,
            headers=headers
        ) as resp:
            if resp.status in [200, 201]:
                resp_data = await resp.json()
                # Response is wrapped in {"code": 0, "message": "success", "data": device}
                data = resp_data.get("data", {})
                # Store both IDs - MongoDB ObjectID for API calls, device_id for reference
                self.device_mongo_id = data.get("id")  # MongoDB _id (ObjectID hex)
                self.device_id = data.get("device_id")  # Device string ID
                log_debug(f"设备创建中: device_id={self.device_id}, mongo_id={self.device_mongo_id}")
                return True
            else:
                text = await resp.text()
                log_error(f"创建设备失败: {resp.status} - {text}")
                return False

    async def test_wait_device_ready(self) -> bool:
        """等待设备就绪"""
        headers = {"Authorization": f"Bearer {self.token}"}
        max_wait = 60  # 最多等待 60 秒

        for i in range(max_wait):
            async with self.session.get(
                f"{self.config.api_url}/api/v1/devices/{self.device_mongo_id}",
                headers=headers
            ) as resp:
                if resp.status == 200:
                    resp_data = await resp.json()
                    data = resp_data.get("data", {})
                    status = data.get("status")
                    log_debug(f"设备状态: {status} ({i+1}s)")

                    if status == "stopped":
                        # 设备创建完成，需要启动
                        log_info("设备已创建，正在启动...")
                        await self._start_device()
                    elif status == "running":
                        log_success(f"设备已运行")
                        return True
                    elif status == "error":
                        log_error(f"设备错误: {data.get('error_message')}")
                        return False

            await asyncio.sleep(1)

        log_error("等待设备就绪超时")
        return False

    async def _start_device(self):
        """启动设备"""
        headers = {"Authorization": f"Bearer {self.token}"}
        async with self.session.post(
            f"{self.config.api_url}/api/v1/devices/{self.device_mongo_id}/start",
            headers=headers
        ) as resp:
            if resp.status == 200:
                log_debug("启动命令已发送")
            else:
                text = await resp.text()
                log_warning(f"启动设备响应: {resp.status} - {text}")

    async def test_get_stream_session(self) -> bool:
        """测试获取流会话"""
        headers = {"Authorization": f"Bearer {self.token}"}

        # Correct endpoint is GET /:id/stream-session
        async with self.session.get(
            f"{self.config.api_url}/api/v1/devices/{self.device_mongo_id}/stream-session",
            headers=headers
        ) as resp:
            if resp.status == 200:
                resp_data = await resp.json()
                data = resp_data.get("data", {})
                self.stream_url = data.get("user_ws_url")
                self.session_key = data.get("user_token") or data.get("session_key")
                self.session_id = data.get("session_id")

                log_debug(f"Session ID: {self.session_id}")
                log_debug(f"Stream URL: {self.stream_url}")
                log_debug(f"Session Key: {self.session_key[:50] if self.session_key else 'None'}...")
                return True
            else:
                text = await resp.text()
                log_error(f"获取流会话失败: {resp.status} - {text}")
                return False

    async def test_websocket_connection(self) -> bool:
        """测试 WebSocket 连接"""
        ws_url = f"{self.stream_url}?session_key={self.session_key}"
        log_debug(f"连接 WebSocket: {ws_url}")

        try:
            self.ws = await websockets.connect(
                ws_url,
                max_size=10 * 1024 * 1024,  # 10MB
                ping_interval=30,
                ping_timeout=10
            )
            log_success("WebSocket 连接成功")
            return True
        except Exception as e:
            log_error(f"WebSocket 连接失败: {e}")
            return False

    async def test_receive_frames(self) -> bool:
        """测试接收视频帧"""
        frame_count = 0
        total_bytes = 0
        start_time = time.time()
        test_duration = 60  # 测试 60 秒 (给 Agent 足够时间启动设备并开始推流)
        first_frame_time = None

        log_info(f"开始接收视频帧 (测试 {test_duration} 秒)...")
        log_info("等待 Agent 连接到 Stream Server 并开始推流...")

        try:
            while time.time() - start_time < test_duration:
                try:
                    # 设置接收超时 (增加到 10 秒，因为设备启动需要时间)
                    data = await asyncio.wait_for(
                        self.ws.recv(),
                        timeout=10.0
                    )

                    if isinstance(data, bytes):
                        frame_count += 1
                        total_bytes += len(data)

                        if first_frame_time is None:
                            first_frame_time = time.time()
                            log_success(f"收到第一帧! 大小: {len(data)} bytes")

                        # 每 10 帧打印一次状态
                        if frame_count % 10 == 0:
                            elapsed = time.time() - start_time
                            fps = frame_count / elapsed if elapsed > 0 else 0
                            log_debug(f"已接收 {frame_count} 帧, {total_bytes/1024:.1f}KB, {fps:.1f} FPS")

                except asyncio.TimeoutError:
                    if frame_count == 0:
                        # 还没收到任何帧，继续等待
                        log_debug(f"等待帧中... (已等待 {time.time() - start_time:.1f}s)")
                        continue
                    else:
                        # 已经收到帧，超时可能是正常的间隙
                        break

        except websockets.exceptions.ConnectionClosed as e:
            log_warning(f"WebSocket 连接关闭: {e}")

        elapsed = time.time() - start_time
        fps = frame_count / elapsed if elapsed > 0 else 0

        if frame_count > 0:
            log_success(f"共接收 {frame_count} 帧, {total_bytes/1024:.1f}KB")
            log_success(f"平均 FPS: {fps:.1f}")
            log_success(f"首帧延迟: {(first_frame_time - start_time)*1000:.0f}ms")
            return True
        else:
            log_error("未接收到任何视频帧")
            return False

    async def test_send_commands(self) -> bool:
        """测试发送控制命令"""
        log_info("测试发送控制命令...")

        commands = [
            # 点击屏幕中心
            {
                "type": "touch",
                "action": "tap",
                "x": 360,
                "y": 640
            },
            # 发送 Home 键
            {
                "type": "key",
                "keycode": 3,  # KEYCODE_HOME
                "action": "press"
            },
            # 发送返回键
            {
                "type": "key",
                "keycode": 4,  # KEYCODE_BACK
                "action": "press"
            },
        ]

        success_count = 0
        for cmd in commands:
            try:
                await self.ws.send(json.dumps(cmd))
                log_debug(f"发送命令: {cmd['type']} - {cmd.get('action', cmd.get('keycode', ''))}")
                success_count += 1
                await asyncio.sleep(0.1)
            except Exception as e:
                log_error(f"发送命令失败: {e}")

        if success_count == len(commands):
            log_success(f"所有命令发送成功 ({success_count}/{len(commands)})")
            return True
        else:
            log_warning(f"部分命令发送失败 ({success_count}/{len(commands)})")
            return success_count > 0

    async def test_disconnect(self) -> bool:
        """测试断开连接"""
        try:
            if hasattr(self, 'ws') and self.ws:
                await self.ws.close()
                log_success("WebSocket 已断开")
            return True
        except Exception as e:
            log_warning(f"断开连接异常: {e}")
            return True

    async def test_cleanup_device(self) -> bool:
        """清理测试设备"""
        if not self.device_mongo_id:
            return True

        headers = {"Authorization": f"Bearer {self.token}"}

        try:
            async with self.session.delete(
                f"{self.config.api_url}/api/v1/devices/{self.device_mongo_id}",
                headers=headers
            ) as resp:
                if resp.status in [200, 204]:
                    log_success(f"设备已删除: {self.device_id}")
                    return True
                else:
                    log_warning(f"删除设备响应: {resp.status}")
                    return True
        except Exception as e:
            log_warning(f"清理设备异常: {e}")
            return True

    def print_summary(self):
        """打印测试结果汇总"""
        print("\n")
        print("=" * 60)
        print(f"{Colors.BOLD}测试结果汇总{Colors.RESET}")
        print("=" * 60)

        total = len(self.results)
        passed = sum(1 for r in self.results if r.success)
        failed = total - passed

        for result in self.results:
            status = f"{Colors.GREEN}✓ PASS{Colors.RESET}" if result.success else f"{Colors.RED}✗ FAIL{Colors.RESET}"
            duration = f"({result.duration_ms:.0f}ms)" if result.duration_ms > 0 else ""
            print(f"  {status} {result.step} {duration}")
            if not result.success and result.message:
                print(f"         └─ {result.message}")

        print("-" * 60)
        pass_rate = (passed / total * 100) if total > 0 else 0
        color = Colors.GREEN if pass_rate == 100 else Colors.YELLOW if pass_rate >= 50 else Colors.RED
        print(f"  总计: {passed}/{total} 通过 ({color}{pass_rate:.0f}%{Colors.RESET})")
        print("=" * 60)

        if pass_rate == 100:
            print(f"\n{Colors.GREEN}{Colors.BOLD}🎉 所有测试通过!{Colors.RESET}\n")
        else:
            print(f"\n{Colors.RED}{Colors.BOLD}⚠ 部分测试失败{Colors.RESET}\n")


async def main():
    parser = argparse.ArgumentParser(description="端到端流媒体测试")
    parser.add_argument("--api", default="http://localhost:8080", help="API Gateway URL")
    parser.add_argument("--stream", default=None, help="Stream Server URL (默认从 API 获取)")
    parser.add_argument("--username", default="testuser", help="测试用户名")
    parser.add_argument("--password", default="testpass123", help="测试密码")
    parser.add_argument("--device-name", default="E2E Test Device", help="测试设备名称")
    parser.add_argument("--timeout", type=int, default=30, help="超时时间(秒)")
    parser.add_argument("--verbose", "-v", action="store_true", help="详细输出")

    args = parser.parse_args()

    # 推断 Stream URL
    if args.stream is None:
        # 从 API URL 推断
        # http://111.231.192.204:8080 -> ws://111.231.192.204:8081
        api_host = args.api.replace("http://", "").replace("https://", "")
        stream_host = api_host.split(":")[0]
        args.stream = f"ws://{stream_host}:8081"

    config = TestConfig(
        api_url=args.api,
        stream_url=args.stream,
        username=args.username,
        password=args.password,
        device_name=args.device_name,
        timeout=args.timeout,
        verbose=args.verbose
    )

    tester = StreamFlowTester(config)
    success = await tester.run_all_tests()

    sys.exit(0 if success else 1)


if __name__ == "__main__":
    asyncio.run(main())
