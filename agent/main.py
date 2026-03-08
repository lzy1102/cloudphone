"""
Cloud Phone Agent 主入口
Agent 作为边缘节点，只通过 NATS 进行外部通信
不直接连接 MongoDB、Redis 或 API Gateway
"""
import asyncio
import signal
import sys
from contextlib import asynccontextmanager

import uvicorn
from fastapi import FastAPI
from fastapi.middleware.cors import CORSMiddleware
from loguru import logger

from core.config import Settings, get_settings
from core.nats_client import nats_client
from core.device_manager import device_manager
from core.command_handler import CommandHandler
from stream import stream_manager
from stream.server import ws_server


# 配置日志
def setup_logging(settings: Settings) -> None:
    """配置日志"""
    logger.remove()
    # loguru 需要大写的日志级别
    log_level = settings.log.level.upper()
    logger.add(
        sys.stdout,
        format=settings.log.format,
        level=log_level,
        colorize=True,
    )
    if settings.log.file:
        logger.add(
            settings.log.file,
            format=settings.log.format,
            level=log_level,
            rotation=settings.log.rotation,
            retention=settings.log.retention,
        )


# 生命周期管理
@asynccontextmanager
async def lifespan(app: FastAPI):
    """应用生命周期"""
    settings = get_settings()
    setup_logging(settings)

    logger.info(f"Starting Agent: {settings.agent_id}")
    logger.info(f"Environment: {settings.env}")

    # 连接 NATS (唯一的外部通信通道)
    await nats_client.connect()
    logger.info("NATS connected")

    # 注册 Agent
    await nats_client.register_agent({
        "agent_id": settings.agent_id,
        "name": settings.agent_name or settings.agent_id,
        "host": settings.agent_host or "",
        "port": settings.server.port,
        "max_devices": settings.max_devices,
        "version": settings.version,
        "labels": settings.agent_labels or {},
    })
    logger.info("Agent registered")

    # 初始化设备管理器
    await device_manager.initialize()
    logger.info("Device manager initialized")

    # 启动命令处理器
    command_handler = CommandHandler(device_manager)
    await nats_client.subscribe_commands(settings.agent_id, command_handler.handle)
    logger.info("Command handler started")

    # 启动心跳任务
    heartbeat_task = asyncio.create_task(heartbeat_loop())

    logger.info(f"Agent {settings.agent_id} is ready")

    yield

    # 清理
    logger.info("Shutting down agent...")

    heartbeat_task.cancel()
    try:
        await heartbeat_task
    except asyncio.CancelledError:
        pass

    # 注销 Agent
    await nats_client.unregister_agent(settings.agent_id)

    # 清理资源
    for gateway_id in list(ws_server.gateway_connections.keys()):
        await ws_server._cleanup_gateway(gateway_id)

    await stream_manager.cleanup()
    await nats_client.disconnect()

    logger.info("Agent stopped")


async def heartbeat_loop():
    """心跳循环"""
    while True:
        try:
            settings = get_settings()
            await nats_client.send_heartbeat(
                agent_id=settings.agent_id,
                device_count=len(device_manager._devices),
                running_count=await device_manager.get_running_count(),
                resources=await get_resource_usage(),
            )
            await asyncio.sleep(10)
        except asyncio.CancelledError:
            break
        except Exception as e:
            logger.error(f"Heartbeat error: {e}")
            await asyncio.sleep(5)


async def get_resource_usage() -> dict:
    """获取资源使用情况"""
    try:
        import psutil
        return {
            "cpu_percent": psutil.cpu_percent(interval=0.1),
            "memory_percent": psutil.virtual_memory().percent,
            "disk_percent": psutil.disk_usage('/').percent,
        }
    except ImportError:
        return {}


# 创建 FastAPI 应用
app = FastAPI(
    title="Cloud Phone Agent",
    description="Android device management service (Edge Node) - Fully decoupled via NATS",
    version="1.0.0",
    lifespan=lifespan,
)

# CORS 中间件
app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],
    allow_credentials=True,
    allow_methods=["*"],
    allow_headers=["*"],
)


# ==================== 健康检查 ====================

@app.get("/health")
async def health_check():
    """健康检查"""
    return {"status": "healthy", "agent_id": get_settings().agent_id}


@app.get("/ready")
async def readiness_check():
    """就绪检查"""
    if nats_client._nc and nats_client._nc.is_connected:
        return {"status": "ready"}
    return {"status": "not ready"}, 503


# ==================== 设备管理 API (本地调用) ====================

from pydantic import BaseModel
from typing import Any, Dict, List, Optional


class DeviceResponse(BaseModel):
    """设备响应"""
    device_id: str
    name: str
    status: str


@app.get("/devices")
async def list_devices():
    """列出本地设备"""
    devices = await device_manager.list_devices()
    return [
        {
            "device_id": d.device_id,
            "name": d.name,
            "status": d.status.value,
        }
        for d in devices
    ]


@app.get("/devices/{device_id}")
async def get_device(device_id: str):
    """获取设备"""
    device = await device_manager.get_device(device_id)
    if not device:
        return {"error": "Device not found"}, 404
    return device.model_dump()


# ==================== 输入控制 API ====================

class TouchRequest(BaseModel):
    x: float
    y: float
    action: str = "tap"


class SwipeRequest(BaseModel):
    start_x: float
    start_y: float
    end_x: float
    end_y: float
    duration: int = 300


class KeyRequest(BaseModel):
    keycode: int


class TextRequest(BaseModel):
    text: str


@app.post("/devices/{device_id}/touch")
async def touch(device_id: str, request: TouchRequest):
    """触摸操作"""
    device = await device_manager.get_device(device_id)
    if not device:
        return {"error": "Device not found"}, 404
    success = await device_manager.tap(device_id, int(request.x), int(request.y))
    return {"success": success}


@app.post("/devices/{device_id}/swipe")
async def swipe(device_id: str, request: SwipeRequest):
    """滑动操作"""
    device = await device_manager.get_device(device_id)
    if not device:
        return {"error": "Device not found"}, 404
    success = await device_manager.swipe(
        device_id,
        int(request.start_x), int(request.start_y),
        int(request.end_x), int(request.end_y),
        request.duration,
    )
    return {"success": success}


@app.post("/devices/{device_id}/key")
async def key(device_id: str, request: KeyRequest):
    """按键操作"""
    success = await device_manager.key_event(device_id, request.keycode)
    return {"success": success}


@app.post("/devices/{device_id}/text")
async def text(device_id: str, request: TextRequest):
    """输入文本"""
    success = await device_manager.input_text(device_id, request.text)
    return {"success": success}


# ==================== 截图 ====================

@app.get("/devices/{device_id}/screenshot")
async def get_screenshot(device_id: str):
    """获取截图"""
    from fastapi.responses import Response

    screenshot = await device_manager.screencap(device_id)
    if screenshot is None:
        return {"error": "Failed to capture screen"}, 500
    return Response(content=screenshot, media_type="image/jpeg")


# ==================== WebSocket (Stream) ====================

from fastapi import WebSocket, WebSocketDisconnect
import uuid


@app.websocket("/ws/viewer/{device_id}")
async def websocket_viewer(websocket: WebSocket, device_id: str):
    """WebSocket 设备查看器连接"""
    viewer_id = str(uuid.uuid4())
    user_id = websocket.query_params.get("user_id", "anonymous")

    await ws_server.handle_viewer_connection(
        websocket,
        device_id,
        viewer_id,
        user_id,
    )


@app.websocket("/ws/gateway/{gateway_id}")
async def websocket_gateway(websocket: WebSocket, gateway_id: str):
    """WebSocket Gateway 连接"""
    await ws_server.handle_gateway_connection(websocket, gateway_id)


# ==================== 主入口 ====================

def main():
    """主入口"""
    settings = get_settings()

    uvicorn.run(
        "main:app",
        host=settings.server.host,
        port=settings.server.port,
        workers=1,  # 单进程
        log_level=settings.log.level.lower(),
    )


if __name__ == "__main__":
    main()
