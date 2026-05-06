#!/usr/bin/env python3
"""
简单的 WebSocket 测试脚本 - 使用标准库
"""

import json
import time
import sys
import struct
import base64
import hashlib
import socket
import ssl
from datetime import datetime
from urllib.parse import urlparse

# 测试配置
TEST_CONFIG = {
    'stream_server': 'ws://111.231.192.204:8081',
    'api_server': '111.231.192.204',
    'api_port': 8080,
    'device_id': '69ccbc73a105e0834092b673',  # MongoDB ObjectID
    'test_duration': 60,
}

# 用户 token
USER_TOKEN = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VyX2lkIjoiNjljYTJlODdhZDk2ZWRjMDVkYTVhMWM4IiwidXNlcm5hbWUiOiJ1c2VyIiwiZW1haWwiOiJ1c2VyQGNsb3VkcGhvbmUubG9jYWwiLCJyb2xlIjoidXNlciIsImlzcyI6ImNsb3VkcGhvbmUiLCJzdWIiOiI2OWNhMmU4N2FkOTZlZGMwNWRhNWExYzgiLCJleHAiOjE3NzU3ODY0MjksIm5iZiI6MTc3NTcwMDAyOSwiaWF0IjoxNzc1NzAwMDI5fQ.KMFCEjL4ThGAlBbWd6OgnmiIBT9h0kdfK569bltkOb0"

stats = {
    'frames_received': 0,
    'bytes_received': 0,
    'messages_sent': 0,
    'messages_received': 0,
    'errors': [],
    'start_time': None,
}

def log(message, level='INFO'):
    timestamp = datetime.now().strftime('%H:%M:%S.%f')[:-3]
    prefix = {'INFO': '[INFO]', 'SUCCESS': '[OK]', 'WARNING': '[WARN]', 'ERROR': '[ERR]', 'HEADER': '[===]'}.get(level, '[INFO]')
    print(f"[{timestamp}] {prefix} {message}", flush=True)

def format_bytes(bytes_val):
    if bytes_val == 0:
        return '0 B'
    for unit in ['B', 'KB', 'MB', 'GB']:
        if bytes_val < 1024:
            return f"{bytes_val:.2f} {unit}"
        bytes_val /= 1024
    return f"{bytes_val:.2f} TB"

class SimpleWebSocket:
    """简单的 WebSocket 客户端实现"""
    
    def __init__(self, url):
        self.url = url
        self.socket = None
        self.connected = False
        self.buffer = b''
        
    def connect(self):
        """建立 WebSocket 连接"""
        parsed = urlparse(self.url)
        host = parsed.hostname
        port = parsed.port or (443 if parsed.scheme == 'wss' else 80)
        path = parsed.path + '?' + parsed.query if parsed.query else parsed.path
        
        log(f"连接到 {host}:{port}{path}", 'INFO')
        
        # 创建 socket
        self.socket = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        self.socket.settimeout(10)
        
        try:
            self.socket.connect((host, port))
        except Exception as e:
            log(f"连接失败: {e}", 'ERROR')
            return False
        
        # 发送 WebSocket 握手请求
        key = base64.b64encode(bytes([0] * 16)).decode()
        request = (
            f"GET {path} HTTP/1.1\r\n"
            f"Host: {host}:{port}\r\n"
            f"Upgrade: websocket\r\n"
            f"Connection: Upgrade\r\n"
            f"Sec-WebSocket-Key: {key}\r\n"
            f"Sec-WebSocket-Version: 13\r\n"
            f"\r\n"
        )
        
        self.socket.send(request.encode())
        
        # 接收响应
        response = b''
        while b'\r\n\r\n' not in response:
            try:
                data = self.socket.recv(1024)
                if not data:
                    break
                response += data
            except socket.timeout:
                log("握手超时", 'ERROR')
                return False
        
        # 检查响应
        if b'101 Switching Protocols' in response or b'101' in response:
            log("WebSocket 握手成功", 'SUCCESS')
            self.connected = True
            self.socket.settimeout(1)  # 设置为非阻塞模式
            return True
        else:
            log(f"握手失败: {response[:200]}", 'ERROR')
            return False
    
    def send_text(self, data):
        """发送文本消息"""
        if not self.connected:
            return False
        
        payload = json.dumps(data).encode('utf-8')
        
        # WebSocket 文本帧格式
        frame = bytearray()
        frame.append(0x81)  # FIN=1, opcode=text
        
        if len(payload) < 126:
            frame.append(len(payload))
        elif len(payload) < 65536:
            frame.append(126)
            frame.extend(struct.pack('>H', len(payload)))
        else:
            frame.append(127)
            frame.extend(struct.pack('>Q', len(payload)))
        
        frame.extend(payload)
        
        try:
            self.socket.send(frame)
            stats['messages_sent'] += 1
            return True
        except Exception as e:
            log(f"发送失败: {e}", 'ERROR')
            return False
    
    def receive(self):
        """接收消息"""
        if not self.connected:
            return None
        
        try:
            data = self.socket.recv(65536)
            if not data:
                self.connected = False
                return None
            
            self.buffer += data
            
            # 解析 WebSocket 帧
            if len(self.buffer) < 2:
                return None
            
            # 解析帧头
            fin = (self.buffer[0] & 0x80) != 0
            opcode = self.buffer[0] & 0x0f
            masked = (self.buffer[1] & 0x80) != 0
            payload_len = self.buffer[1] & 0x7f
            
            offset = 2
            
            if payload_len == 126:
                if len(self.buffer) < 4:
                    return None
                payload_len = struct.unpack('>H', self.buffer[2:4])[0]
                offset = 4
            elif payload_len == 127:
                if len(self.buffer) < 10:
                    return None
                payload_len = struct.unpack('>Q', self.buffer[2:10])[0]
                offset = 10
            
            mask_key = b''
            if masked:
                if len(self.buffer) < offset + 4:
                    return None
                mask_key = self.buffer[offset:offset+4]
                offset += 4
            
            if len(self.buffer) < offset + payload_len:
                return None
            
            payload = self.buffer[offset:offset+payload_len]
            
            # 解码掩码数据
            if masked:
                payload = bytes(b ^ mask_key[i % 4] for i, b in enumerate(payload))
            
            # 移除已处理的数据
            self.buffer = self.buffer[offset+payload_len:]
            
            # 处理 opcode
            if opcode == 0x1:  # 文本帧
                try:
                    return ('text', payload.decode('utf-8'))
                except:
                    return ('text', payload)
            elif opcode == 0x2:  # 二进制帧
                return ('binary', payload)
            elif opcode == 0x8:  # 关闭帧
                log("收到关闭帧", 'WARNING')
                self.connected = False
                return ('close', payload)
            elif opcode == 0x9:  # ping
                # 发送 pong
                pong_frame = bytearray([0x8a, len(payload)])
                pong_frame.extend(payload)
                self.socket.send(pong_frame)
                return ('ping', payload)
            elif opcode == 0xa:  # pong
                return ('pong', payload)
            
            return None
            
        except socket.timeout:
            return None
        except Exception as e:
            log(f"接收错误: {e}", 'ERROR')
            self.connected = False
            return None
    
    def close(self):
        """关闭连接"""
        if self.socket:
            try:
                # 发送关闭帧
                close_frame = bytearray([0x88, 0x00])
                self.socket.send(close_frame)
                self.socket.close()
            except:
                pass
        self.connected = False

def get_session_key():
    """通过 HTTP API 获取 session_key"""
    import http.client
    
    log("正在从 API 获取 session_key...", 'INFO')
    
    try:
        conn = http.client.HTTPConnection(TEST_CONFIG['api_server'], TEST_CONFIG['api_port'], timeout=10)
        
        headers = {
            'Authorization': f'Bearer {USER_TOKEN}',
            'Content-Type': 'application/json'
        }
        
        conn.request("GET", f"/api/v1/devices/{TEST_CONFIG['device_id']}/stream-session", headers=headers)
        
        response = conn.getresponse()
        data = response.read().decode('utf-8')
        
        if response.status == 200:
            result = json.loads(data)
            log(f"API 响应: {data[:500]}", 'INFO')
            session_key = result.get('data', {}).get('user_token')
            if session_key:
                log("获取 session_key 成功", 'SUCCESS')
                return session_key
            else:
                log(f"响应中没有 session_key: {result}", 'ERROR')
        else:
            log(f"获取 session 失败: {response.status} - {data[:200]}", 'ERROR')
        
        conn.close()
        
    except Exception as e:
        log(f"获取 session_key 异常: {e}", 'ERROR')
    
    return None

def run_test():
    """运行测试"""
    log("=" * 60, 'HEADER')
    log("WebSocket 自动化测试开始", 'HEADER')
    log("=" * 60, 'HEADER')
    
    # 获取 session_key
    session_key = get_session_key()
    if not session_key:
        log("无法获取 session_key，测试终止", 'ERROR')
        return
    
    # 创建 WebSocket 连接
    ws_url = f"{TEST_CONFIG['stream_server']}/ws/user?session_key={session_key}"
    ws = SimpleWebSocket(ws_url)
    
    if not ws.connect():
        log("WebSocket 连接失败", 'ERROR')
        return
    
    log("WebSocket 连接成功", 'SUCCESS')
    stats['start_time'] = time.time()
    
    # 发送 connect 消息
    connect_msg = {
        'type': 'connect',
        'device_id': TEST_CONFIG['device_id'],
        'timestamp': int(time.time() * 1000)
    }
    ws.send_text(connect_msg)
    log("发送 connect 消息", 'INFO')
    
    # 接收消息循环
    last_ping_time = time.time()
    
    try:
        while time.time() - stats['start_time'] < TEST_CONFIG['test_duration']:
            # 发送心跳
            if time.time() - last_ping_time >= 10:
                ping_msg = {'type': 'ping', 'timestamp': int(time.time() * 1000)}
                ws.send_text(ping_msg)
                last_ping_time = time.time()
                log("发送 ping", 'INFO')
            
            # 接收消息
            msg = ws.receive()
            if msg:
                msg_type, payload = msg
                
                if msg_type == 'text':
                    stats['messages_received'] += 1
                    try:
                        data = json.loads(payload)
                        msg_type_str = data.get('type', 'unknown')
                        
                        if msg_type_str == 'pong':
                            latency = int(time.time() * 1000) - data.get('timestamp', 0)
                            log(f"收到 pong, 延迟: {latency}ms", 'INFO')
                        elif msg_type_str == 'user_disconnected':
                            log("收到 user_disconnected 消息", 'WARNING')
                        else:
                            log(f"收到文本消息: {msg_type_str}", 'INFO')
                    except:
                        log(f"收到文本: {payload[:100]}", 'INFO')
                
                elif msg_type == 'binary':
                    stats['frames_received'] += 1
                    stats['bytes_received'] += len(payload)
                    
                    # 解析帧头
                    if len(payload) >= 4:
                        header_len = struct.unpack('>I', payload[:4])[0]
                        
                        if stats['frames_received'] <= 5 or stats['frames_received'] % 100 == 0:
                            log(f"收到视频帧 #{stats['frames_received']}: {format_bytes(len(payload))}, header_len={header_len}", 'SUCCESS')
                            
                            try:
                                header_bytes = payload[4:4+header_len]
                                header = json.loads(header_bytes.decode('utf-8'))
                                log(f"  帧类型: {header.get('frame_type', 'unknown')}, 编码: {header.get('codec', 'unknown')}, 分辨率: {header.get('width')}x{header.get('height')}", 'INFO')
                            except Exception as e:
                                log(f"  解析帧头失败: {e}", 'WARNING')
                
                elif msg_type == 'close':
                    log("连接被关闭", 'WARNING')
                    break
            
            time.sleep(0.01)  # 短暂休眠避免 CPU 占用过高
            
    except KeyboardInterrupt:
        log("\n测试被用户中断", 'WARNING')
    except Exception as e:
        log(f"测试异常: {e}", 'ERROR')
        import traceback
        traceback.print_exc()
    finally:
        ws.close()
    
    print_report()

def print_report():
    """打印测试报告"""
    duration = time.time() - (stats['start_time'] or time.time())
    
    log("\n" + "=" * 60, 'HEADER')
    log("测试报告", 'HEADER')
    log("=" * 60, 'HEADER')
    
    log(f"测试时长: {duration:.1f} 秒", 'INFO')
    log(f"接收帧数: {stats['frames_received']}", 'INFO')
    log(f"接收字节: {format_bytes(stats['bytes_received'])}", 'INFO')
    log(f"发送消息: {stats['messages_sent']}", 'INFO')
    log(f"接收消息: {stats['messages_received']}", 'INFO')
    log(f"错误次数: {len(stats['errors'])}", 'INFO')
    
    if stats['frames_received'] > 0:
        fps = stats['frames_received'] / duration
        log(f"平均帧率: {fps:.2f} FPS", 'INFO')
    
    if stats['errors']:
        log("\n错误列表:", 'ERROR')
        for i, error in enumerate(stats['errors'][:10], 1):
            log(f"  {i}. {error}", 'ERROR')
    
    if stats['frames_received'] > 0 and len(stats['errors']) == 0:
        log("\n测试通过 - 视频流正常接收", 'SUCCESS')
    elif stats['frames_received'] > 0:
        log("\n测试部分通过 - 有错误但收到了视频帧", 'WARNING')
    else:
        log("\n测试失败 - 未收到视频帧", 'ERROR')
    
    log("=" * 60, 'HEADER')

if __name__ == '__main__':
    run_test()
