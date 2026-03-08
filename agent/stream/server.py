"""
WebSocket 服务端 - 与 API Gateway 通信
"""
import asyncio
import json
import time
from typing import Dict, Optional
from dataclasses import dataclass, field

from fastapi import WebSocket, WebSocketDisconnect
from loguru import logger

from stream.websocket_handler import (
    stream_manager,
    input_handler,
    ViewerConnection,
)


@dataclass
class GatewayConnection:
    """API Gateway 连接"""
    gateway_id: str
    websocket: WebSocket
    connected_at: float = field(default_factory=time.time)
    devices: set = field(default_factory=set)


class AgentWebSocketServer:
    """Agent WebSocket 服务端"""

    def __init__(self):
        self.gateway_connections: Dict[str, GatewayConnection] = {}
        self.device_to_gateway: Dict[str, str] = {}  # device_id -> gateway_id
        self._running = False

    async def handle_gateway_connection(
        self,
        websocket: WebSocket,
        gateway_id: str,
    ):
        """处理来自 API Gateway 的连接"""
        await websocket.accept()

        connection = GatewayConnection(
            gateway_id=gateway_id,
            websocket=websocket,
        )
        self.gateway_connections[gateway_id] = connection

        logger.info(f"Gateway {gateway_id} connected")

        try:
            while True:
                # 接收消息
                data = await websocket.receive()

                if "text" in data:
                    await self._handle_text_message(gateway_id, data["text"])
                elif "bytes" in data:
                    await self._handle_binary_message(gateway_id, data["bytes"])

        except WebSocketDisconnect:
            logger.info(f"Gateway {gateway_id} disconnected")
        except Exception as e:
            logger.error(f"Gateway connection error: {e}")
        finally:
            await self._cleanup_gateway(gateway_id)

    async def handle_viewer_connection(
        self,
        websocket: WebSocket,
        device_id: str,
        viewer_id: str,
        user_id: str,
    ):
        """处理来自用户的查看器连接"""
        await websocket.accept()

        viewer = ViewerConnection(
            viewer_id=viewer_id,
            user_id=user_id,
            websocket=websocket,
        )

        # 添加到流管理器
        await stream_manager.add_viewer(device_id, viewer)

        # 发送初始状态
        await websocket.send_json({
            "type": "connected",
            "device_id": device_id,
            "config": {
                "width": stream_manager.config.width,
                "height": stream_manager.config.height,
                "fps": stream_manager.config.fps,
            },
        })

        try:
            while True:
                # 接收用户输入
                data = await websocket.receive()

                if "text" in data:
                    await self._handle_viewer_input(device_id, data["text"])
                elif "bytes" in data:
                    await self._handle_viewer_binary_input(device_id, data["bytes"])

        except WebSocketDisconnect:
            logger.info(f"Viewer {viewer_id} disconnected from device {device_id}")
        except Exception as e:
            logger.error(f"Viewer connection error: {e}")
        finally:
            await stream_manager.remove_viewer(device_id, viewer_id)

    async def _handle_text_message(self, gateway_id: str, message: str):
        """处理文本消息"""
        try:
            msg = json.loads(message)
            msg_type = msg.get("type")

            if msg_type == "register_device":
                # 注册设备到这个 Gateway
                device_id = msg.get("device_id")
                if device_id:
                    self.gateway_connections[gateway_id].devices.add(device_id)
                    self.device_to_gateway[device_id] = gateway_id
                    logger.info(f"Device {device_id} registered to gateway {gateway_id}")

            elif msg_type == "unregister_device":
                device_id = msg.get("device_id")
                if device_id:
                    self.gateway_connections[gateway_id].devices.discard(device_id)
                    self.device_to_gateway.pop(device_id, None)

            elif msg_type == "ping":
                # 心跳响应
                gateway = self.gateway_connections.get(gateway_id)
                if gateway:
                    await gateway.websocket.send_json({"type": "pong"})

        except json.JSONDecodeError:
            logger.warning(f"Invalid JSON from gateway {gateway_id}")

    async def _handle_binary_message(self, gateway_id: str, data: bytes):
        """处理二进制消息"""
        # 二进制消息通常是输入事件
        pass

    async def _handle_viewer_input(self, device_id: str, message: str):
        """处理查看器输入"""
        try:
            msg = json.loads(message)
            msg_type = msg.get("type")

            if msg_type == "touch":
                await input_handler.handle_touch_event(device_id, msg)
            elif msg_type == "key":
                await input_handler.handle_key_event(device_id, msg)
            elif msg_type == "text":
                await input_handler.handle_text_event(device_id, msg)
            elif msg_type == "scroll":
                await input_handler.handle_scroll_event(device_id, msg)

        except json.JSONDecodeError:
            logger.warning(f"Invalid JSON input for device {device_id}")

    async def _handle_viewer_binary_input(self, device_id: str, data: bytes):
        """处理查看器二进制输入"""
        # 解析二进制输入格式
        try:
            # 前4字节是消息类型长度
            type_len = int.from_bytes(data[:4], "big")
            type_str = data[4:4 + type_len].decode()
            payload = data[4 + type_len:]

            if type_str == "touch":
                # 解析触摸事件
                import struct
                x, y = struct.unpack(">ff", payload[:8])
                pointer = struct.unpack(">I", payload[8:12])[0]

                await input_handler.handle_touch_event(device_id, {
                    "action": "tap",
                    "x": x,
                    "y": y,
                    "pointer": pointer,
                })

        except Exception as e:
            logger.error(f"Failed to parse binary input: {e}")

    async def _cleanup_gateway(self, gateway_id: str):
        """清理 Gateway 连接"""
        connection = self.gateway_connections.pop(gateway_id, None)
        if connection:
            # 清理设备映射
            for device_id in connection.devices:
                self.device_to_gateway.pop(device_id, None)

    async def broadcast_to_viewers(self, device_id: str, data: bytes):
        """向设备的所有查看者广播数据"""
        # 通过流管理器广播
        await stream_manager._broadcast_frame(
            device_id,
            data,
            __import__("stream.websocket_handler", fromlist=["FrameType"]).FrameType.DELTA,
        )

    async def send_to_gateway(self, gateway_id: str, message: dict):
        """发送消息到 Gateway"""
        gateway = self.gateway_connections.get(gateway_id)
        if gateway:
            await gateway.websocket.send_json(message)

    def get_stats(self) -> dict:
        """获取统计信息"""
        return {
            "gateways": len(self.gateway_connections),
            "devices": len(self.device_to_gateway),
            "streaming_stats": {
                device_id: stream_manager.get_stats(device_id)
                for device_id in stream_manager.is_streaming
                if stream_manager.is_streaming[device_id]
            },
        }


# 全局实例
ws_server = AgentWebSocketServer()
