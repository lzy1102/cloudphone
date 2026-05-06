#!/usr/bin/env python3
"""
WebSocket 自动化测试脚本 - 简化版
直接使用 session_key 进行测试
"""

import asyncio
import websockets
import json
import time
import sys
from datetime import datetime

# 测试配置
TEST_CONFIG = {
    'stream_server': 'ws://111.231.192.204:8081',
    'device_id': 'D69CCBC73',
    'test_duration': 60,  # 测试1分钟
    'ping_interval': 10,   # 心跳间隔10秒
}

# 统计信息
stats = {
    'frames_received': 0,
    'bytes_received': 0,
    'messages_sent': 0,
    'messages_received': 0,
    'reconnect_count': 0,
    'errors': [],
    'start_time': None,
}

def log(message, level='INFO'):
    """打印日志"""
    timestamp = datetime.now().strftime('%H:%M:%S.%f')[:-3]
    print(f"[{timestamp}] [{level}] {message}")
    sys.stdout.flush()

def format_bytes(bytes_val):
    """格式化字节数"""
    if bytes_val == 0:
        return '0 B'
    for unit in ['B', 'KB', 'MB', 'GB']:
        if bytes_val < 1024:
            return f"{bytes_val:.2f} {unit}"
        bytes_val /= 1024
    return f"{bytes_val:.2f} TB"

async def send_ping(websocket):
    """发送心跳"""
    while True:
        try:
            await asyncio.sleep(TEST_CONFIG['ping_interval'])
            
            if websocket.open:
                ping_msg = {
                    'type': 'ping',
                    'timestamp': int(time.time() * 1000)
                }
                await websocket.send(json.dumps(ping_msg))
                stats['messages_sent'] += 1
                log("发送 ping", 'INFO')
            else:
                log("WebSocket 已关闭，停止心跳", 'WARNING')
                break
                
        except Exception as e:
            log(f"心跳错误: {e}", 'ERROR')
            break

async def handle_messages(websocket):
    """处理接收到的消息"""
    try:
        async for message in websocket:
            if isinstance(message, bytes):
                # 二进制消息（视频帧）
                stats['frames_received'] += 1
                stats['bytes_received'] += len(message)
                
                # 解析帧头
                if len(message) >= 4:
                    header_len = int.from_bytes(message[:4], 'big')
                    
                    if stats['frames_received'] <= 5 or stats['frames_received'] % 100 == 0:
                        log(f"收到视频帧 #{stats['frames_received']}: {format_bytes(len(message))}, header_len={header_len}", 'SUCCESS')
                        
                        # 尝试解析帧头
                        try:
                            header_bytes = message[4:4+header_len]
                            header = json.loads(header_bytes.decode('utf-8'))
                            log(f"  帧类型: {header.get('frame_type', 'unknown')}, 编码: {header.get('codec', 'unknown')}, 分辨率: {header.get('width')}x{header.get('height')}", 'INFO')
                        except Exception as e:
                            log(f"  解析帧头失败: {e}", 'WARNING')
                
            else:
                # 文本消息
                stats['messages_received'] += 1
                try:
                    data = json.loads(message)
                    msg_type = data.get('type', 'unknown')
                    
                    if msg_type == 'pong':
                        latency = int(time.time() * 1000) - data.get('timestamp', 0)
                        log(f"收到 pong, 延迟: {latency}ms", 'INFO')
                    elif msg_type == 'user_disconnected':
                        log("收到 user_disconnected 消息", 'WARNING')
                    else:
                        log(f"收到文本消息: {msg_type}", 'INFO')
                        
                except json.JSONDecodeError:
                    log(f"收到非 JSON 文本: {message[:100]}", 'WARNING')
                    
    except websockets.exceptions.ConnectionClosed as e:
        log(f"连接关闭: code={e.code}, reason={e.reason}", 'WARNING')
    except Exception as e:
        log(f"消息处理错误: {e}", 'ERROR')
        stats['errors'].append(str(e))

async def test_connection(session_key):
    """测试 WebSocket 连接"""
    uri = f"{TEST_CONFIG['stream_server']}/ws/user?session_key={session_key}"
    
    log("=" * 60)
    log("WebSocket 自动化测试")
    log("=" * 60)
    log(f"连接到: {uri[:80]}...")
    log(f"设备ID: {TEST_CONFIG['device_id']}")
    log(f"测试时长: {TEST_CONFIG['test_duration']} 秒")
    log("=" * 60)
    
    try:
        async with websockets.connect(uri) as websocket:
            log("✓ WebSocket 连接成功")
            stats['start_time'] = time.time()
            
            # 发送连接消息
            connect_msg = {
                'type': 'connect',
                'device_id': TEST_CONFIG['device_id'],
                'timestamp': int(time.time() * 1000)
            }
            await websocket.send(json.dumps(connect_msg))
            stats['messages_sent'] += 1
            log("发送 connect 消息")
            
            # 启动心跳任务
            ping_task = asyncio.create_task(send_ping(websocket))
            
            # 处理消息
            try:
                await asyncio.wait_for(
                    handle_messages(websocket),
                    timeout=TEST_CONFIG['test_duration']
                )
            except asyncio.TimeoutError:
                log(f"✓ 测试完成，运行了 {TEST_CONFIG['test_duration']} 秒")
            finally:
                ping_task.cancel()
                try:
                    await ping_task
                except asyncio.CancelledError:
                    pass
                
    except websockets.exceptions.InvalidStatusCode as e:
        log(f"✗ 连接失败: HTTP {e.status_code}")
        if e.status_code == 401:
            log("✗ session_key 已过期或无效")
        stats['errors'].append(f"HTTP {e.status_code}")
    except Exception as e:
        log(f"✗ 连接异常: {e}")
        stats['errors'].append(str(e))

def print_report():
    """打印测试报告"""
    duration = time.time() - (stats['start_time'] or time.time())
    
    log("\n" + "=" * 60)
    log("测试报告")
    log("=" * 60)
    
    log(f"测试时长: {duration:.1f} 秒")
    log(f"接收帧数: {stats['frames_received']}")
    log(f"接收字节: {format_bytes(stats['bytes_received'])}")
    log(f"发送消息: {stats['messages_sent']}")
    log(f"接收消息: {stats['messages_received']}")
    log(f"重连次数: {stats['reconnect_count']}")
    log(f"错误次数: {len(stats['errors'])}")
    
    if stats['frames_received'] > 0:
        fps = stats['frames_received'] / duration
        log(f"平均帧率: {fps:.2f} FPS")
    
    if stats['errors']:
        log("\n错误列表:")
        for i, error in enumerate(stats['errors'][:10], 1):
            log(f"  {i}. {error}")
    
    # 判断测试结果
    if stats['frames_received'] > 0 and len(stats['errors']) == 0:
        log("\n✓ 测试通过 - 视频流正常接收")
    elif stats['frames_received'] > 0:
        log("\n⚠ 测试部分通过 - 有错误但收到了视频帧")
    else:
        log("\n✗ 测试失败 - 未收到视频帧")
    
    log("=" * 60)

if __name__ == '__main__':
    import