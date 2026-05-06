#!/usr/bin/env python3
"""
快速流媒体测试脚本
直接连接 WebSocket 测试帧接收

使用方法:
    # 先通过 API 获取 session_key，然后:
    python tests/quick_stream_test.py --ws-url "ws://111.231.192.204:8081/ws/user" --session-key "eyJhbGci..."
"""

import argparse
import asyncio
import json
import time
import struct
from typing import Optional

try:
    import websockets
except ImportError:
    print("请安装 websockets: pip install websockets")
    exit(1)


class Colors:
    GREEN = '\033[92m'
    RED = '\033[91m'
    YELLOW = '\033[93m'
    BLUE = '\033[94m'
    CYAN = '\033[96m'
    RESET = '\033[0m'


def log_info(msg: str):
    print(f"{Colors.BLUE}[INFO]{Colors.RESET} {msg}")


def log_success(msg: str):
    print(f"{Colors.GREEN}[OK]{Colors.RESET} {msg}")


def log_error(msg: str):
    print(f"{Colors.RED}[ERROR]{Colors.RESET} {msg}")


def log_debug(msg: str):
    print(f"{Colors.CYAN}[DEBUG]{Colors.RESET} {msg}")


async def test_websocket_stream(ws_url: str, session_key: str, duration: int = 10):
    """测试 WebSocket 视频流"""
    url = f"{ws_url}?session_key={session_key}"

    log_info(f"连接 WebSocket: {ws_url}")
    log_info(f"测试时长: {duration} 秒")
    print()

    frame_count = 0
    total_bytes = 0
    start_time = time.time()
    first_frame_time = None
    last_fps_print = 0

    try:
        async with websockets.connect(
            url,
            max_size=10 * 1024 * 1024,
            ping_interval=30,
            ping_timeout=10
        ) as ws:
            log_success("WebSocket 连接成功!")
            print()

            while time.time() - start_time < duration:
                try:
                    data = await asyncio.wait_for(ws.recv(), timeout=3.0)

                    if isinstance(data, bytes):
                        frame_count += 1
                        total_bytes += len(data)

                        if first_frame_time is None:
                            first_frame_time = time.time()
                            delay_ms = (first_frame_time - start_time) * 1000
                            log_success(f"收到第一帧! 大小: {len(data)} bytes, 延迟: {delay_ms:.0f}ms")

                        # 每秒打印一次状态
                        now = time.time()
                        if now - last_fps_print >= 1.0:
                            elapsed = now - start_time
                            fps = frame_count / elapsed if elapsed > 0 else 0
                            bitrate = total_bytes * 8 / elapsed / 1000 if elapsed > 0 else 0  # kbps
                            log_info(f"帧: {frame_count}, FPS: {fps:.1f}, 码率: {bitrate:.0f}kbps")
                            last_fps_print = now

                    elif isinstance(data, str):
                        # 文本消息 (JSON)
                        try:
                            msg = json.loads(data)
                            log_debug(f"收到消息: {msg}")
                        except:
                            log_debug(f"收到文本: {data[:100]}")

                except asyncio.TimeoutError:
                    log_error("接收超时 (3秒无数据)")
                    break

    except websockets.exceptions.ConnectionClosed as e:
        log_error(f"连接关闭: code={e.code}, reason={e.reason}")
    except Exception as e:
        log_error(f"连接错误: {e}")

    # 统计
    print()
    print("=" * 50)
    elapsed = time.time() - start_time

    if frame_count > 0:
        fps = frame_count / elapsed if elapsed > 0 else 0
        bitrate = total_bytes * 8 / elapsed / 1000 if elapsed > 0 else 0

        log_success(f"测试完成!")
        print(f"  总帧数: {frame_count}")
        print(f"  总数据: {total_bytes / 1024:.1f} KB")
        print(f"  平均 FPS: {fps:.1f}")
        print(f"  平均码率: {bitrate:.0f} kbps")

        if first_frame_time:
            print(f"  首帧延迟: {(first_frame_time - start_time)*1000:.0f} ms")
    else:
        log_error("未收到任何帧!")
    print("=" * 50)

    return frame_count > 0


async def send_touch_test(ws_url: str, session_key: str):
    """测试发送触摸命令"""
    url = f"{ws_url}?session_key={session_key}"

    log_info("测试发送触摸命令...")

    try:
        async with websockets.connect(url, max_size=10 * 1024 * 1024) as ws:
            # 等待连接稳定
            await asyncio.sleep(0.5)

            # 发送点击命令
            commands = [
                {"type": "touch", "action": "tap", "x": 360, "y": 640},
                {"type": "key", "keycode": 3, "action": "press"},  # Home
                {"type": "key", "keycode": 4, "action": "press"},  # Back
            ]

            for cmd in commands:
                await ws.send(json.dumps(cmd))
                log_success(f"发送: {cmd}")
                await asyncio.sleep(0.2)

            log_success("所有命令发送完成!")
            return True

    except Exception as e:
        log_error(f"发送失败: {e}")
        return False


def main():
    parser = argparse.ArgumentParser(description="快速 WebSocket 流测试")
    parser.add_argument("--ws-url", required=True, help="WebSocket URL (如 ws://111.231.192.204:8081/ws/user)")
    parser.add_argument("--session-key", required=True, help="会话密钥 (JWT)")
    parser.add_argument("--duration", type=int, default=10, help="测试时长(秒)")
    parser.add_argument("--test-touch", action="store_true", help="测试发送触摸命令")

    args = parser.parse_args()

    if args.test_touch:
        asyncio.run(send_touch_test(args.ws_url, args.session_key))
    else:
        success = asyncio.run(test_websocket_stream(args.ws_url, args.session_key, args.duration))
        exit(0 if success else 1)


if __name__ == "__main__":
    main()
