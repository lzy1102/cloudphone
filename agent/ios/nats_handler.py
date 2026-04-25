"""
iOS Agent NATS Handler

处理来自 CloudPhone 控制平面的 NATS 命令
"""

import asyncio
import json
import logging
from dataclasses import dataclass
from typing import Any, Callable, Optional

import nats
from nats.aio.client import Client as NatsClient
from nats.aio.msg import Msg
from nats.js import JetStreamContext

from .device_manager import iOSDeviceManager, DeviceStatus
from .stream import iOSStreamManager
from .vm_client import Resolution

logger = logging.getLogger(__name__)

# 心跳间隔 (秒)
HEARTBEAT_INTERVAL = 10


@dataclass
class CommandContext:
    """命令上下文"""
    agent_id: str
    subject: str
    reply_subject: Optional[str]
    payload: dict


class iOSAgentNATSHandler:
    """
    iOS Agent NATS 命令处理器

    处理来自控制平面的命令并返回响应

    支持的命令:
        - device.create: 创建 iOS 设备
        - device.start: 启动设备
        - device.stop: 停止设备
        - device.delete: 删除设备
        - device.restart: 重启设备
        - input.tap: 点击
        - input.swipe: 滑动
        - input.key: 按键
        - input.text: 文本输入
        - stream.start: 开始推流
        - stream.stop: 停止推流
    """

    def __init__(
        self,
        agent_id: str,
        nats_url: str,
        device_manager: iOSDeviceManager,
        stream_manager: Optional[iOSStreamManager] = None,
    ):
        self.agent_id = agent_id
        self.nats_url = nats_url
        self.device_manager = device_manager
        self.stream_manager = stream_manager

        self._nc: Optional[NatsClient] = None
        self._js: Optional[JetStreamContext] = None
        self._subscriptions = []
        self._heartbeat_task: Optional[asyncio.Task] = None
        self._running = False

    async def start(self) -> None:
        """启动 NATS 处理器"""
        logger.info(f"Starting iOS Agent NATS handler: {self.agent_id}")

        # 连接 NATS
        self._nc = await nats.connect(self.nats_url)
        self._js = self._nc.jetstream()
        logger.info(f"Connected to NATS: {self.nats_url}")

        # 确保 JetStream 流存在
        await self._ensure_streams()

        # 订阅命令主题 (使用 > 通配符以匹配多级主题)
        command_subject = f"command.{self.agent_id}.>"
        sub = await self._nc.subscribe(command_subject, cb=self._handle_message)
        self._subscriptions.append(sub)

        # 订阅广播主题
        broadcast_sub = await self._nc.subscribe("command.*.broadcast", cb=self._handle_message)
        self._subscriptions.append(broadcast_sub)

        self._running = True

        # 注册 Agent (使用 JetStream 以确保持久化)
        await self._register_agent()

        # 启动心跳任务
        self._heartbeat_task = asyncio.create_task(self._heartbeat_loop())
        logger.info("Heartbeat task started")

        logger.info(f"iOS Agent NATS handler started, listening on: {command_subject}")

    async def stop(self) -> None:
        """停止 NATS 处理器"""
        logger.info("Stopping iOS Agent NATS handler")

        self._running = False

        # 取消心跳任务
        if self._heartbeat_task:
            self._heartbeat_task.cancel()
            try:
                await self._heartbeat_task
            except asyncio.CancelledError:
                pass
            self._heartbeat_task = None

        # 取消订阅
        for sub in self._subscriptions:
            await sub.unsubscribe()
        self._subscriptions.clear()

        # 注销 Agent
        try:
            await self._unregister_agent()
        except Exception as e:
            logger.warning(f"Failed to unregister agent: {e}")

        # 关闭连接
        if self._nc:
            await self._nc.close()
            self._nc = None
            self._js = None

        logger.info("iOS Agent NATS handler stopped")

    async def _ensure_streams(self) -> None:
        """确保 JetStream 流存在"""
        if not self._js:
            return

        streams = {
            "AGENTS": ["agent.>", "agent.heartbeat"],  # Agent 注册、心跳
            "DEVICES": ["device.>"],  # 设备状态
            "EVENTS": ["event.>"],  # 事件
        }

        for stream_name, subjects in streams.items():
            try:
                await self._js.add_stream(name=stream_name, subjects=subjects)
                logger.debug(f"Stream ensured: {stream_name}")
            except Exception as e:
                if "stream name already in use" not in str(e).lower():
                    logger.warning(f"Stream {stream_name}: {e}")

        for obsolete in ["COMMANDS"]:
            try:
                await self._js.delete_stream(name=obsolete)
                logger.info(f"Deleted obsolete stream: {obsolete}")
            except Exception:
                pass

    async def _heartbeat_loop(self) -> None:
        """心跳循环 - 定期发送心跳以保持 Agent 活跃状态"""
        while self._running:
            try:
                await self._send_heartbeat()
                await asyncio.sleep(HEARTBEAT_INTERVAL)
            except asyncio.CancelledError:
                break
            except Exception as e:
                logger.error(f"Heartbeat error: {e}")
                await asyncio.sleep(5)  # 错误后等待 5 秒重试

    async def _send_heartbeat(self) -> None:
        """发送心跳消息"""
        if not self._nc:
            return

        try:
            # 获取设备统计
            devices = await self.device_manager.list_devices()
            running_count = sum(1 for d in devices if d.status == DeviceStatus.RUNNING)

            heartbeat = {
                "agent_id": self.agent_id,
                "agent_type": "ios",
                "device_count": len(devices),
                "running_count": running_count,
                "resources": await self._get_resource_usage(),
                "timestamp": self._get_timestamp(),
            }

            # 心跳使用普通发布，不需要 JetStream 持久化
            await self._nc.publish("agent.heartbeat", json.dumps(heartbeat).encode())
            logger.debug(f"Heartbeat sent: {len(devices)} devices, {running_count} running")
        except Exception as e:
            logger.error(f"Failed to send heartbeat: {e}")

    async def _get_resource_usage(self) -> dict:
        """获取资源使用情况"""
        try:
            import psutil
            return {
                "cpu_percent": psutil.cpu_percent(interval=0.1),
                "memory_percent": psutil.virtual_memory().percent,
                "disk_percent": psutil.disk_usage('/').percent if hasattr(psutil, 'disk_usage') else 0,
            }
        except (ImportError, Exception):
            return {}

    async def _register_agent(self) -> None:
        """注册 Agent 到控制平面 (使用 JetStream 以确保持久化)"""
        registration = {
            "type": "agent.register",
            "agent_id": self.agent_id,
            "agent_type": "ios",
            "capabilities": {
                "platform": "ios",
                "max_devices": 10,
                "features": ["stream", "input", "screenshot"],
            },
            "timestamp": self._get_timestamp(),
        }

        # 使用 JetStream 发布以确保持久化
        if self._js:
            await self._js.publish("agent.register", json.dumps(registration).encode())
        else:
            # 回退到普通发布
            await self._nc.publish("agent.register", json.dumps(registration).encode())
        logger.info(f"Agent registration sent: {self.agent_id}")

    async def _unregister_agent(self) -> None:
        """注销 Agent"""
        unregistration = {
            "agent_id": self.agent_id,
            "agent_type": "ios",
            "timestamp": self._get_timestamp(),
        }

        # 使用 JetStream 发布以确保持久化
        if self._js:
            await self._js.publish("agent.unregister", json.dumps(unregistration).encode())
        else:
            await self._nc.publish("agent.unregister", json.dumps(unregistration).encode())
        logger.info(f"Agent unregistered: {self.agent_id}")

    async def _publish_event(self, event_type: str, data: dict) -> None:
        """发布设备事件到 Event Processor"""
        event = {
            "event_type": event_type,
            "agent_id": self.agent_id,
            "agent_type": "ios",
            "timestamp": self._get_timestamp(),
            **data,
        }

        # 使用 JetStream 发布以确保持久化
        subject = f"event.device.{event_type}"
        if self._js:
            await self._js.publish(subject, json.dumps(event).encode())
        else:
            await self._nc.publish(subject, json.dumps(event).encode())
        logger.debug(f"Event published: {event_type}")

    async def _handle_message(self, msg: Msg) -> None:
        """处理 NATS 消息"""
        subject = msg.subject
        reply = msg.reply
        data = msg.data

        try:
            payload = json.loads(data) if data else {}
        except json.JSONDecodeError:
            logger.warning(f"Invalid JSON payload: {subject}")
            return

        logger.debug(f"Received command: {subject}")

        # 提取命令类型
        command = subject.split(".")[-1]

        # 创建上下文
        ctx = CommandContext(
            agent_id=self.agent_id,
            subject=subject,
            reply_subject=reply,
            payload=payload,
        )

        # 路由到对应处理器
        try:
            result = await self._route_command(command, ctx)
            response = {"success": True, "data": result}
        except Exception as e:
            logger.error(f"Command error: {command} - {e}")
            response = {"success": False, "error": str(e)}

        # 发送响应
        if reply:
            await msg.respond(json.dumps(response).encode())

    async def _route_command(self, command: str, ctx: CommandContext) -> Any:
        """路由命令到处理器"""

        # 设备管理命令
        if command == "device.create":
            return await self._handle_device_create(ctx)
        elif command == "device.start":
            return await self._handle_device_start(ctx)
        elif command == "device.stop":
            return await self._handle_device_stop(ctx)
        elif command == "device.delete":
            return await self._handle_device_delete(ctx)
        elif command == "device.restart":
            return await self._handle_device_restart(ctx)
        elif command == "device.get":
            return await self._handle_device_get(ctx)
        elif command == "device.list":
            return await self._handle_device_list(ctx)

        # 输入命令
        elif command == "input.tap":
            return await self._handle_input_tap(ctx)
        elif command == "input.swipe":
            return await self._handle_input_swipe(ctx)
        elif command == "input.key":
            return await self._handle_input_key(ctx)
        elif command == "input.text":
            return await self._handle_input_text(ctx)

        # 流命令
        elif command == "stream.start":
            return await self._handle_stream_start(ctx)
        elif command == "stream.stop":
            return await self._handle_stream_stop(ctx)

        # 截图
        elif command == "device.screenshot":
            return await self._handle_screenshot(ctx)

        else:
            raise ValueError(f"Unknown command: {command}")

    # ==================== 设备管理 ====================

    async def _handle_device_create(self, ctx: CommandContext) -> dict:
        """创建设备"""
        device_id = ctx.payload.get("device_id")
        resolution = ctx.payload.get("resolution", {})
        ipsw_path = ctx.payload.get("ipsw_path")

        if not device_id:
            raise ValueError("device_id is required")

        # 创建分辨率对象
        res = Resolution(
            width=resolution.get("width", 1170),
            height=resolution.get("height", 2532),
        )

        device = await self.device_manager.create_device(
            device_id=device_id,
            resolution=res,
            ipsw_path=ipsw_path,
            name=ctx.payload.get("name"),
        )

        return {
            "device_id": device.device_id,
            "status": device.status.value,
            "resolution": {
                "width": device.resolution.width,
                "height": device.resolution.height,
            },
        }

    async def _handle_device_start(self, ctx: CommandContext) -> dict:
        """启动设备"""
        device_id = ctx.payload.get("device_id")
        if not device_id:
            raise ValueError("device_id is required")

        device = await self.device_manager.start_device(device_id)

        return {
            "device_id": device.device_id,
            "status": device.status.value,
        }

    async def _handle_device_stop(self, ctx: CommandContext) -> dict:
        """停止设备"""
        device_id = ctx.payload.get("device_id")
        if not device_id:
            raise ValueError("device_id is required")

        await self.device_manager.stop_device(device_id)

        return {"device_id": device_id, "status": "stopped"}

    async def _handle_device_delete(self, ctx: CommandContext) -> dict:
        """删除设备"""
        device_id = ctx.payload.get("device_id")
        if not device_id:
            raise ValueError("device_id is required")

        await self.device_manager.delete_device(device_id)

        return {"device_id": device_id, "deleted": True}

    async def _handle_device_restart(self, ctx: CommandContext) -> dict:
        """重启设备"""
        device_id = ctx.payload.get("device_id")
        if not device_id:
            raise ValueError("device_id is required")

        device = await self.device_manager.restart_device(device_id)

        return {
            "device_id": device.device_id,
            "status": device.status.value,
        }

    async def _handle_device_get(self, ctx: CommandContext) -> dict:
        """获取设备信息"""
        device_id = ctx.payload.get("device_id")
        if not device_id:
            raise ValueError("device_id is required")

        return await self.device_manager.get_device_info(device_id)

    async def _handle_device_list(self, ctx: CommandContext) -> list:
        """列出设备"""
        devices = await self.device_manager.list_devices()
        return [
            {
                "device_id": d.device_id,
                "status": d.status.value,
                "resolution": {
                    "width": d.resolution.width,
                    "height": d.resolution.height,
                },
            }
            for d in devices
        ]

    # ==================== 输入控制 ====================

    async def _handle_input_tap(self, ctx: CommandContext) -> dict:
        """点击"""
        device_id = ctx.payload.get("device_id")
        x = ctx.payload.get("x")
        y = ctx.payload.get("y")

        if not all([device_id, x is not None, y is not None]):
            raise ValueError("device_id, x, y are required")

        await self.device_manager.send_tap(device_id, float(x), float(y))

        return {"device_id": device_id, "action": "tap", "x": x, "y": y}

    async def _handle_input_swipe(self, ctx: CommandContext) -> dict:
        """滑动"""
        device_id = ctx.payload.get("device_id")
        start_x = ctx.payload.get("start_x")
        start_y = ctx.payload.get("start_y")
        end_x = ctx.payload.get("end_x")
        end_y = ctx.payload.get("end_y")
        duration = ctx.payload.get("duration", 300)

        if not all([device_id, start_x, start_y, end_x, end_y]):
            raise ValueError("device_id, start_x, start_y, end_x, end_y are required")

        await self.device_manager.send_swipe(
            device_id,
            float(start_x), float(start_y),
            float(end_x), float(end_y),
            duration_ms=int(duration),
        )

        return {
            "device_id": device_id,
            "action": "swipe",
            "start_x": start_x,
            "start_y": start_y,
            "end_x": end_x,
            "end_y": end_y,
        }

    async def _handle_input_key(self, ctx: CommandContext) -> dict:
        """按键"""
        device_id = ctx.payload.get("device_id")
        key_code = ctx.payload.get("key_code")

        if not all([device_id, key_code is not None]):
            raise ValueError("device_id, key_code are required")

        await self.device_manager.send_key(device_id, int(key_code))

        return {"device_id": device_id, "action": "key", "key_code": key_code}

    async def _handle_input_text(self, ctx: CommandContext) -> dict:
        """文本输入"""
        device_id = ctx.payload.get("device_id")
        text = ctx.payload.get("text")

        if not all([device_id, text]):
            raise ValueError("device_id, text are required")

        await self.device_manager.send_text(device_id, text)

        return {"device_id": device_id, "action": "text", "length": len(text)}

    # ==================== 流控制 ====================

    async def _handle_stream_start(self, ctx: CommandContext) -> dict:
        """开始推流"""
        if not self.stream_manager:
            raise ValueError("Stream manager not configured")

        device_id = ctx.payload.get("device_id")
        stream_url = ctx.payload.get("stream_url")
        session_key = ctx.payload.get("session_key")

        if not all([device_id, stream_url, session_key]):
            raise ValueError("device_id, stream_url, session_key are required")

        await self.stream_manager.start_stream(device_id, stream_url, session_key)

        return {"device_id": device_id, "streaming": True}

    async def _handle_stream_stop(self, ctx: CommandContext) -> dict:
        """停止推流"""
        if not self.stream_manager:
            raise ValueError("Stream manager not configured")

        device_id = ctx.payload.get("device_id")
        if not device_id:
            raise ValueError("device_id is required")

        await self.stream_manager.stop_stream(device_id)

        return {"device_id": device_id, "streaming": False}

    # ==================== 截图 ====================

    async def _handle_screenshot(self, ctx: CommandContext) -> dict:
        """获取截图"""
        device_id = ctx.payload.get("device_id")
        if not device_id:
            raise ValueError("device_id is required")

        # 获取截图 (返回 base64)
        import base64
        image_data = await self.device_manager.capture_screen(device_id)
        image_base64 = base64.b64encode(image_data).decode()

        return {
            "device_id": device_id,
            "image": image_base64,
            "format": "jpeg",
        }

    # ==================== 辅助方法 ====================

    def _get_timestamp(self) -> str:
        """获取 ISO 时间戳"""
        from datetime import datetime, timezone
        return datetime.now(timezone.utc).isoformat()
