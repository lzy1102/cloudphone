"""
命令处理器
处理从 NATS 接收的命令
存储信息（如上传URL）包含在命令消息中，Agent 无需预配置存储连接
"""
import asyncio
import json
from typing import Any, Dict, Optional

import httpx
from loguru import logger
from nats.aio.msg import Msg

from core.config import get_settings
from core.nats_client import nats_client


class CommandHandler:
    """命令处理器"""

    def __init__(self, device_manager):
        self.device_manager = device_manager

    async def handle(self, msg: Msg) -> None:
        """处理命令"""
        try:
            subject = msg.subject
            # subject 格式: command.{agent_id}.{category}.{action}
            # 例如: command.agent-001.device.create
            parts = subject.split(".")
            if len(parts) >= 3:
                category = parts[2]  # device, input, backup, screenshot, recording, stream
                action = parts[3] if len(parts) > 3 else ""
            else:
                category = ""
                action = ""

            data = json.loads(msg.data) if msg.data else {}
            command_id = data.get("command_id", "unknown")

            logger.info(f"Received command: {category}.{action} [id={command_id}]")

            # 路由到对应的处理器
            handler_name = f"_handle_{category}_{action}" if action else f"_handle_{category}"
            handler = getattr(self, handler_name, None)

            if handler:
                result = await handler(data)
                result["command_id"] = command_id

                # 响应结果
                if msg.reply:
                    await msg.respond(json.dumps(result, default=str).encode())
            else:
                logger.warning(f"Unknown command: {category}.{action}")
                if msg.reply:
                    await msg.respond(json.dumps({
                        "success": False,
                        "error": f"Unknown command: {category}.{action}",
                        "command_id": command_id,
                    }).encode())

            # 确认消息
            await msg.ack()

        except Exception as e:
            logger.error(f"Command handler error: {e}", exc_info=True)
            if msg.reply:
                await msg.respond(json.dumps({
                    "success": False,
                    "error": str(e),
                }).encode())

    # ==================== 设备命令 ====================

    async def _handle_device_create(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """创建设备"""
        try:
            device = await self.device_manager.create_device(data)
            return {
                "success": True,
                "device_id": device.device_id,
                "status": device.status.value,
            }
        except Exception as e:
            return {"success": False, "error": str(e)}

    async def _handle_device_start(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """启动设备"""
        try:
            device_id = data.get("device_id")
            device = await self.device_manager.start_device(device_id)
            return {
                "success": True,
                "device_id": device.device_id,
                "status": device.status.value,
            }
        except Exception as e:
            return {"success": False, "error": str(e)}

    async def _handle_device_stop(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """停止设备"""
        try:
            device_id = data.get("device_id")
            device = await self.device_manager.stop_device(device_id)
            return {
                "success": True,
                "device_id": device.device_id,
                "status": device.status.value,
            }
        except Exception as e:
            return {"success": False, "error": str(e)}

    async def _handle_device_delete(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """删除设备"""
        try:
            device_id = data.get("device_id")
            await self.device_manager.delete_device(device_id)
            return {"success": True, "device_id": device_id}
        except Exception as e:
            return {"success": False, "error": str(e)}

    async def _handle_device_restart(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """重启设备"""
        try:
            device_id = data.get("device_id")
            device = await self.device_manager.restart_device(device_id)
            return {
                "success": True,
                "device_id": device.device_id,
                "status": device.status.value,
            }
        except Exception as e:
            return {"success": False, "error": str(e)}

    # ==================== 输入命令 ====================

    async def _handle_input_tap(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """点击"""
        try:
            device_id = data.get("device_id")
            x = int(data.get("x", 0))
            y = int(data.get("y", 0))
            success = await self.device_manager.tap(device_id, x, y)
            return {"success": success}
        except Exception as e:
            return {"success": False, "error": str(e)}

    async def _handle_input_swipe(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """滑动"""
        try:
            device_id = data.get("device_id")
            success = await self.device_manager.swipe(
                device_id,
                int(data.get("x1", 0)),
                int(data.get("y1", 0)),
                int(data.get("x2", 0)),
                int(data.get("y2", 0)),
                data.get("duration", 300),
            )
            return {"success": success}
        except Exception as e:
            return {"success": False, "error": str(e)}

    async def _handle_input_key(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """按键"""
        try:
            device_id = data.get("device_id")
            keycode = int(data.get("keycode", 0))
            success = await self.device_manager.key_event(device_id, keycode)
            return {"success": success}
        except Exception as e:
            return {"success": False, "error": str(e)}

    async def _handle_input_text(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """输入文本"""
        try:
            device_id = data.get("device_id")
            text = data.get("text", "")
            success = await self.device_manager.input_text(device_id, text)
            return {"success": success}
        except Exception as e:
            return {"success": False, "error": str(e)}

    # ==================== 截图命令 ====================

    async def _handle_screenshot_capture(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """
        截图
        上传 URL 由 API Gateway 生成并包含在命令中
        """
        device_id = data.get("device_id")
        screenshot_id = data.get("screenshot_id")
        upload_url = data.get("upload_url")
        upload_headers = data.get("upload_headers", {})

        if not upload_url:
            return {"success": False, "error": "No upload_url provided"}

        try:
            # 截图
            screenshot = await self.device_manager.screencap(device_id)
            if screenshot is None:
                return {"success": False, "error": "Failed to capture screen"}

            # 直接上传到预签名 URL
            async with httpx.AsyncClient(timeout=30.0) as client:
                response = await client.put(
                    upload_url,
                    content=screenshot,
                    headers=upload_headers or {"Content-Type": "image/jpeg"},
                )

                if response.status_code in [200, 204]:
                    logger.info(f"Screenshot uploaded: {screenshot_id}")

                    # 发布截图完成事件
                    settings = get_settings()
                    await nats_client.publish_event("screenshot", {
                        "agent_id": settings.agent_id,
                        "device_id": device_id,
                        "screenshot_id": screenshot_id,
                        "size": len(screenshot),
                    })

                    return {
                        "success": True,
                        "screenshot_id": screenshot_id,
                        "size": len(screenshot),
                    }
                else:
                    return {
                        "success": False,
                        "error": f"Upload failed: {response.status_code}",
                    }

        except Exception as e:
            logger.error(f"Screenshot failed: {e}")
            return {"success": False, "error": str(e)}

    # ==================== 录像命令 ====================

    async def _handle_recording_start(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """
        开始录像
        上传 URL 由 API Gateway 生成并包含在命令中
        """
        device_id = data.get("device_id")
        recording_id = data.get("recording_id")
        upload_url = data.get("upload_url")  # 分片上传的基础 URL
        duration = data.get("duration", 60)  # 录像时长（秒）

        if not upload_url:
            return {"success": False, "error": "No upload_url provided"}

        try:
            # 启动录像任务
            await self.device_manager.start_recording(
                device_id,
                recording_id,
                upload_url,
                duration,
            )

            return {
                "success": True,
                "recording_id": recording_id,
                "duration": duration,
            }
        except Exception as e:
            logger.error(f"Start recording failed: {e}")
            return {"success": False, "error": str(e)}

    async def _handle_recording_stop(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """停止录像"""
        device_id = data.get("device_id")

        try:
            await self.device_manager.stop_recording(device_id)
            return {"success": True}
        except Exception as e:
            return {"success": False, "error": str(e)}

    # ==================== 备份命令 ====================

    async def _handle_backup_create(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """
        创建备份
        上传 URL 由 API Gateway 生成并包含在命令中
        """
        device_id = data.get("device_id")
        backup_id = data.get("backup_id")
        upload_url = data.get("upload_url")
        upload_headers = data.get("upload_headers", {})
        timeout = data.get("timeout", 300)

        if not upload_url:
            return {"success": False, "error": "No upload_url provided"}

        try:
            # 执行备份
            backup_data = await self.device_manager.create_backup(device_id, timeout)
            if backup_data is None:
                return {"success": False, "error": "Backup failed"}

            # 上传到预签名 URL
            async with httpx.AsyncClient(timeout=timeout + 60) as client:
                response = await client.put(
                    upload_url,
                    content=backup_data,
                    headers=upload_headers or {"Content-Type": "application/octet-stream"},
                )

                if response.status_code in [200, 204]:
                    logger.info(f"Backup uploaded: {backup_id}, size: {len(backup_data)}")

                    # 发布备份完成事件
                    settings = get_settings()
                    await nats_client.publish_event("backup", {
                        "agent_id": settings.agent_id,
                        "device_id": device_id,
                        "backup_id": backup_id,
                        "size": len(backup_data),
                        "status": "completed",
                    })

                    return {
                        "success": True,
                        "backup_id": backup_id,
                        "size": len(backup_data),
                    }
                else:
                    return {
                        "success": False,
                        "error": f"Upload failed: {response.status_code}",
                    }

        except Exception as e:
            logger.error(f"Backup failed: {e}")

            # 发布备份失败事件
            settings = get_settings()
            await nats_client.publish_event("backup", {
                "agent_id": settings.agent_id,
                "device_id": device_id,
                "backup_id": backup_id,
                "status": "failed",
                "error": str(e),
            })

            return {"success": False, "error": str(e)}

    async def _handle_backup_restore(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """
        恢复备份
        下载 URL 由 API Gateway 生成并包含在命令中
        """
        device_id = data.get("device_id")
        backup_id = data.get("backup_id")
        download_url = data.get("download_url")
        timeout = data.get("timeout", 300)

        if not download_url:
            return {"success": False, "error": "No download_url provided"}

        try:
            # 从预签名 URL 下载备份
            async with httpx.AsyncClient(timeout=timeout) as client:
                response = await client.get(download_url)

                if response.status_code != 200:
                    return {
                        "success": False,
                        "error": f"Download failed: {response.status_code}",
                    }

                backup_data = response.content

            # 恢复备份
            success = await self.device_manager.restore_backup(device_id, backup_data, timeout)

            if success:
                logger.info(f"Backup restored: {backup_id}")

                # 发布恢复完成事件
                settings = get_settings()
                await nats_client.publish_event("restore", {
                    "agent_id": settings.agent_id,
                    "device_id": device_id,
                    "backup_id": backup_id,
                    "status": "completed",
                })

                return {"success": True, "backup_id": backup_id}
            else:
                return {"success": False, "error": "Restore failed"}

        except Exception as e:
            logger.error(f"Restore failed: {e}")
            return {"success": False, "error": str(e)}

    # ==================== 流媒体命令 ====================

    async def _handle_stream_start(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """
        开始推流
        Stream Server 地址包含在命令中
        """
        device_id = data.get("device_id")
        stream_url = data.get("stream_url")  # ws://stream-server:8081/ws/agent/{agent_id}
        session_key = data.get("session_key")
        fps = data.get("fps", 30)
        bitrate = data.get("bitrate", 4000000)

        if not stream_url:
            return {"success": False, "error": "No stream_url provided"}

        try:
            await self.device_manager.start_stream(
                device_id,
                stream_url,
                session_key,
                fps=fps,
                bitrate=bitrate,
            )

            return {
                "success": True,
                "device_id": device_id,
                "stream_url": stream_url,
            }
        except Exception as e:
            logger.error(f"Start stream failed: {e}")
            return {"success": False, "error": str(e)}

    async def _handle_stream_stop(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """停止推流"""
        device_id = data.get("device_id")

        try:
            await self.device_manager.stop_stream(device_id)
            return {"success": True}
        except Exception as e:
            return {"success": False, "error": str(e)}
