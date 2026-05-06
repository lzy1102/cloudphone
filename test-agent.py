#!/usr/bin/env python3
"""
WebSocket 测试脚本 - 在 Agent 容器中运行
使用容器内已安装的 websockets 库
"""

import asyncio
import websockets
import json
import time
import sys
from datetime import datetime

# 配置
STREAM_SERVER = 'ws://111.231.192.204:8081'
DEVICE_ID = '69ccbc73a105e0834092b673'  # MongoDB ObjectID
USER_TOKEN = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VyX2lkIjoiNjljYTJlODdhZDk2ZWRjMDVkYTVhMWM4IiwidXNlcm5hbWUiOiJ1c2VyIiwiZW1haWwiOiJ1c2VyQGNsb3VkcGhvbmUubG9jYWwiLCJyb2xlIjoidXNlciIsImlzcyI6ImNsb3VkcGhvbmUiLCJzdWIiOiI2OWNhMmU4N2FkOTZlZGMwNWRhNWExYzgiLCJleHAiOjE3NzU3ODY0MjksIm5iZiI6MTc3NTcwMDAyOSwiaWF0IjoxNzc1NzAwMDI5fQ.KMFCEjL4ThGAlBbWd6OgnmiIBT9h0kdfK569bltkOb0"

# 统计
frames = 0
bytes_recv = 0
start_time = None

def log(msg, level='INFO'):
    ts = datetime.now().strftime('%H:%M:%S.%f')[:-3]
    print(f"[{ts}] [{level}] {msg}", flush=True)

async def get_session():
    """获取 session token"""
    import aiohttp
    
    log("获取 session token...")
    
    async with aiohttp.ClientSession() as session:
        headers = {'Authorization': f'Bearer {USER_TOKEN}'}
        url = f'http://111.231.192.204:8080/api/v1/devices/{DEVICE_ID}/stream-session'
        
        async with session.get(url, headers=headers) as resp:
            if resp.status == 200:
                data = await resp.json()
                token = data.get('data', {}).get('user_token')
                if token:
                    log("获取 token 成功", "OK")
                    return token
            log(f"获取失败: {resp.status}", "ERR")
            return None

async def test_websocket():
    """测试 WebSocket 连接"""
    global frames, bytes_recv, start_time
    
    # 获取 token
    token = await get_session()
    if not token:
        return
    
    uri = f"{STREAM_SERVER}/ws/user?session_key={token}"
    log(f"连接: {uri[:60]}...")
    
    try:
        async with websockets.connect(uri) as ws:
            log("WebSocket 连接成功", "OK")
            start_time = time.time()
            
            # 发送 connect
            await ws.send(json.dumps({
                'type': 'connect',
                'device_id': 'D69CCBC73',
                'timestamp': int(time.time() * 1000)
            }))
            log("发送 connect")
            
            # 接收消息
            last_ping = time.time()
            
            while time.time() - start_time < 30:  # 测试30秒
                try:
                    # 发送心跳
                    if time.time() - last_ping > 10:
                        await ws.send(json.dumps({
                            'type': 'ping',
                            'timestamp': int(time.time() * 1000)
                        }))
                        log("发送 ping")
                        last_ping = time.time()
                    
                    # 接收消息（带超时）
                    msg = await asyncio.wait_for(ws.recv(), timeout=1.0)
                    
                    if isinstance(msg, bytes):
                        frames += 1
                        bytes_recv += len(msg)
                        
                        if frames <= 5 or frames % 30 == 0:
                            log(f"收到视频帧 #{frames}: {len(msg)} bytes", "OK")
                    else:
                        data = json.loads(msg)
                        msg_type = data.get('type')
                        
                        if msg_type == 'pong':
                            latency = int(time.time() * 1000) - data.get('timestamp', 0)
                            log(f"收到 pong, 延迟: {latency}ms")
                        else:
                            log(f"收到: {msg_type}")
                            
                except asyncio.TimeoutError:
                    continue
                except Exception as e:
                    log(f"错误: {e}", "ERR")
                    break
                    
    except Exception as e:
        log(f"连接错误: {e}", "ERR")

# 打印报告
def print_report():
    duration = time.time() - (start_time or time.time())
    
    log("\n" + "="*50)
    log("测试报告")
    log("="*50)
    log(f"时长: {duration:.1f}s")
    log(f"帧数: {frames}")
    log(f"字节: {bytes_recv}")
    
    if frames > 0:
        fps = frames / duration
        log(f"帧率: {fps:.1f} FPS")
        log("结果: 成功", "OK")
    else:
        log("结果: 失败 - 未收到视频帧", "ERR")
    log("="*50)

# 运行
if __name__ == '__main__':
    log("="*50)
    log("WebSocket 测试开始")
    log("="*50)
    
    try:
        asyncio.run(test_websocket())
    except KeyboardInterrupt:
        log("中断")
    
    print_report()
