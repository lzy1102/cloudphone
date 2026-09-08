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


class CommandHandler:

    def __init__(self, device_manager, script_engine=None, message_bus=None):
        self.device_manager = device_manager
        self.script_engine = script_engine
        self._bus = message_bus
        from control.app_manager import AppManager
        self._app_manager = AppManager(device_manager)
        from automation.image_matcher import ImageMatcher
        self._image_matcher = ImageMatcher(device_manager)

    async def handle(self, msg: Msg) -> None:
        """
        处理命令 - 并发调度

        用 asyncio.create_task 将处理器放入独立 Task，不阻塞 NATS 订阅回调。
        nats-py 的订阅回调 (`self._cb(msg)`) 是顺序执行的，如果直接 await
        长时间操作（如 APK 下载+安装），会导致后续所有命令（如 stream.start）
        排队等待，直到当前命令完成。
        """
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

            logger.info(f"[CMD] ====== 收到命令 ======")
            logger.info(f"[CMD] subject: {subject}")
            logger.info(f"[CMD] category: {category}, action: {action}")
            logger.info(f"[CMD] command_id: {command_id}")

            # 对于 stream.start 命令，打印更详细的信息
            if category == "stream" and action == "start":
                logger.info(f"[CMD] stream.start 详细信息:")
                logger.info(f"[CMD]   device_id: {data.get('device_id')}")
                logger.info(f"[CMD]   stream_url: {data.get('stream_url')}")
                logger.info(f"[CMD]   session_key (前50字符): {data.get('session_key', '')[:50]}...")
                logger.info(f"[CMD]   fps: {data.get('fps')}")
                logger.info(f"[CMD]   bitrate: {data.get('bitrate')}")

            # 路由到对应的处理器
            handler_name = f"_handle_{category}_{action}" if action else f"_handle_{category}"
            handler = getattr(self, handler_name, None)

            if handler:
                logger.info(f"[CMD] 调度处理器: {handler_name} (并发)")
                # 创建独立 Task 处理 — NATS 订阅回调立即返回，不阻塞后续消息
                asyncio.create_task(self._execute_handler(handler, data, command_id, msg))
            else:
                logger.warning(f"[CMD] 未知命令: {category}.{action}")
                if msg.reply:
                    await msg.respond(json.dumps({
                        "success": False,
                        "error": f"Unknown command: {category}.{action}",
                        "command_id": command_id,
                    }).encode())

        except Exception as e:
            logger.error(f"[CMD] 调度命令失败: {e}", exc_info=True)
            if msg.reply:
                await msg.respond(json.dumps({
                    "success": False,
                    "error": str(e),
                }).encode())

    async def _execute_handler(self, handler, data, command_id, msg):
        try:
            result = await handler(data)
            result["command_id"] = command_id

            if msg.reply:
                await msg.respond(json.dumps(result, default=str).encode())
                logger.info(f"[CMD] 已发送响应: success={result.get('success')}")
        except Exception as e:
            logger.error(f"[CMD] 处理器执行失败: {e}", exc_info=True)
            if msg.reply:
                try:
                    await msg.respond(json.dumps({
                        "success": False,
                        "error": str(e),
                        "command_id": command_id,
                    }).encode())
                except Exception as respond_err:
                    logger.warning(f"[CMD] 响应发送失败: {respond_err}")
        finally:
            # 成功/失败都要 ack，否则 JetStream 会重投
            try:
                await msg.ack()
            except Exception as ack_err:
                logger.warning(f"[CMD] ack失败: {ack_err}")
            logger.info("[CMD] ====== 命令处理完成 ======")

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
            logger.error(f"[CMD] device.create failed: {e}", exc_info=True)
            return {"success": False, "error": str(e)}

    async def _handle_device_start(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """启动设备"""
        try:
            device_id = data.get("device_id")
            device = await self.device_manager.start_device(device_id)
            if device.status.value in ("error", "stopped"):
                return {
                    "success": False,
                    "device_id": device.device_id,
                    "status": device.status.value,
                    "error": device.error_message or "Device start failed",
                }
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
            if device.status.value == "error":
                return {
                    "success": False,
                    "device_id": device.device_id,
                    "status": device.status.value,
                    "error": device.error_message or "Device stop failed",
                }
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
            if device.status.value == "error":
                return {
                    "success": False,
                    "device_id": device.device_id,
                    "status": device.status.value,
                    "error": device.error_message or "Device restart failed",
                }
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
        """滑动（兼容 x1/y1 与 x/y 两种命名）"""
        try:
            device_id = data.get("device_id")
            success = await self.device_manager.swipe(
                device_id,
                int(data.get("x1", data.get("x", 0))),
                int(data.get("y1", data.get("y", 0))),
                int(data.get("x2", 0)),
                int(data.get("y2", 0)),
                data.get("duration", 300),
            )
            return {"success": success}
        except Exception as e:
            return {"success": False, "error": str(e)}

    async def _handle_input_key(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """按键（兼容 keycode/key_code/keyCode）"""
        try:
            device_id = data.get("device_id")
            keycode = data.get("keycode", data.get("key_code", data.get("keyCode", 0)))
            success = await self.device_manager.key_event(device_id, int(keycode))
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

    async def _handle_input_long_press(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """长按"""
        try:
            device_id = data.get("device_id")
            x = int(data.get("x", 0))
            y = int(data.get("y", 0))
            duration = data.get("duration", 500)
            success = await self.device_manager.long_press(device_id, x, y, duration)
            return {"success": success}
        except Exception as e:
            return {"success": False, "error": str(e)}

    async def _handle_input_scroll(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """滚动"""
        try:
            device_id = data.get("device_id")
            x = int(data.get("x", 0))
            y = int(data.get("y", 0))
            dx = float(data.get("dx", 0))
            dy = float(data.get("dy", 0))
            success = await self.device_manager.scroll(device_id, x, y, dx, dy)
            return {"success": success}
        except Exception as e:
            return {"success": False, "error": str(e)}

    async def _handle_input_pinch(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """捏合缩放"""
        try:
            device_id = data.get("device_id")
            center_x = int(data.get("center_x", 0))
            center_y = int(data.get("center_y", 0))
            start_distance = float(data.get("start_distance", 100))
            end_distance = float(data.get("end_distance", 50))
            duration = data.get("duration", 300)
            success = await self.device_manager.pinch(
                device_id, center_x, center_y, start_distance, end_distance, duration
            )
            return {"success": success}
        except Exception as e:
            return {"success": False, "error": str(e)}

    async def _handle_input_execute(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """统一输入入口（后端 pkg/agent/client.go 经 input.execute 下发）.

        input_type: tap | swipe | input(text) | key
        字段兼容 Go InputRequest 的 x/y/x2/y2/key_code/duration 命名。
        """
        try:
            input_type = (data.get("input_type") or data.get("type") or "").lower()
            if input_type == "tap":
                return await self._handle_input_tap(data)
            if input_type == "swipe":
                # Go 发 x/y/x2/y2，老处理器要 x1/y1：此处归一化
                norm = dict(data)
                norm.setdefault("x1", data.get("x1", data.get("x", 0)))
                norm.setdefault("y1", data.get("y1", data.get("y", 0)))
                norm.setdefault("x2", data.get("x2", 0))
                norm.setdefault("y2", data.get("y2", 0))
                return await self._handle_input_swipe(norm)
            if input_type in ("input", "text"):
                return await self._handle_input_text(data)
            if input_type == "key":
                norm = dict(data)
                if "keycode" not in norm:
                    for alias in ("key_code", "keyCode", "code"):
                        if alias in data:
                            norm["keycode"] = data[alias]
                            break
                return await self._handle_input_key(norm)
            return {"success": False, "error": f"Unknown input_type: {input_type}"}
        except Exception as e:
            return {"success": False, "error": str(e)}

    # ==================== 剪贴板命令 ====================

    async def _handle_clipboard_get(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """获取设备剪贴板"""
        try:
            device_id = data.get("device_id")
            success = await self.device_manager.get_clipboard(device_id)
            return {"success": success}
        except Exception as e:
            return {"success": False, "error": str(e)}

    async def _handle_clipboard_set(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """设置设备剪贴板"""
        try:
            device_id = data.get("device_id")
            text = data.get("text", "")
            paste = data.get("paste", False)
            success = await self.device_manager.set_clipboard(device_id, text, paste)
            return {"success": success}
        except Exception as e:
            return {"success": False, "error": str(e)}

    # ==================== 设备旋转命令 ====================

    async def _handle_device_rotate(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """旋转设备"""
        try:
            device_id = data.get("device_id")
            success = await self.device_manager.rotate_device(device_id)
            return {"success": success}
        except Exception as e:
            return {"success": False, "error": str(e)}

    # ==================== 定位模拟命令 ====================

    async def _handle_location_mock(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """模拟设备定位"""
        try:
            device_id = data.get("device_id")
            latitude = float(data.get("latitude", 0))
            longitude = float(data.get("longitude", 0))
            success = await self.device_manager.mock_location(device_id, latitude, longitude)
            return {"success": success}
        except Exception as e:
            return {"success": False, "error": str(e)}

    # ==================== 文件推送命令 ====================

    async def _handle_file_push(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """
        推送文件到设备
        流程：从 MinIO 下载文件 → adb push 到 Android
        """
        import tempfile
        import os

        device_id = data.get("device_id")
        download_url = data.get("download_url")
        download_headers = data.get("download_headers", {})
        remote_path = data.get("remote_path", "/sdcard/Download/")
        file_name = data.get("file_name", "unknown")
        timeout = data.get("timeout", 300)

        logger.info(f"[FILE_PUSH] _handle_file_push called: device_id={device_id}, file_name={file_name}, remote_path={remote_path}")

        if not download_url:
            logger.error("[FILE_PUSH] No download_url provided")
            return {"success": False, "error": "No download_url provided"}

        temp_file = None
        try:
            temp_dir = tempfile.mkdtemp(prefix=f"filepush_{device_id}_")
            temp_file = os.path.join(temp_dir, file_name)

            logger.info(f"[FILE_PUSH] Downloading {file_name} from MinIO...")
            async with httpx.AsyncClient(timeout=timeout) as client:
                resp = await client.get(download_url, headers=download_headers)
                if resp.status_code != 200:
                    logger.error(f"[FILE_PUSH] Download failed: HTTP {resp.status_code}")
                    return {"success": False, "error": f"Download failed: HTTP {resp.status_code}"}
                with open(temp_file, "wb") as f:
                    f.write(resp.content)

            file_size = os.path.getsize(temp_file)
            logger.info(f"[FILE_PUSH] Downloaded {file_name}, size: {file_size / (1024*1024):.2f} MB")

            if remote_path.endswith("/"):
                target_path = remote_path + file_name
            else:
                target_path = remote_path

            logger.info(f"[FILE_PUSH] Pushing to device {device_id}: {target_path}")
            success = await self.device_manager.push_file(device_id, temp_file, target_path)

            if success:
                logger.info(f"[FILE_PUSH] Successfully pushed {file_name} to {target_path}")
                try:
                    await self.device_manager.scan_media(device_id, target_path)
                    logger.info(f"[FILE_PUSH] Media scan triggered for {target_path}")
                except Exception as e:
                    logger.warning(f"[FILE_PUSH] Media scan failed (non-fatal): {e}")
                return {"success": True, "remote_path": target_path, "file_size": file_size}
            else:
                logger.error(f"[FILE_PUSH] adb push failed: {file_name} to {target_path}")
                return {"success": False, "error": "adb push failed"}

        except Exception as e:
            logger.error(f"[FILE_PUSH] Error: {e}", exc_info=True)
            return {"success": False, "error": str(e)}
        finally:
            if temp_file and os.path.exists(temp_file):
                try:
                    import shutil
                    shutil.rmtree(os.path.dirname(temp_file), ignore_errors=True)
                except Exception:
                    pass

    async def _handle_file_list(self, data: Dict[str, Any]) -> Dict[str, Any]:
        device_id = data.get("device_id")
        remote_path = data.get("path", "/sdcard/")
        if not device_id:
            return {"success": False, "error": "No device_id provided"}
        logger.info(f"[FILE_LIST] Listing {remote_path} on device {device_id}")
        result = await self.device_manager.list_files(device_id, remote_path)
        return result

    async def _handle_file_delete(self, data: Dict[str, Any]) -> Dict[str, Any]:
        device_id = data.get("device_id")
        file_path = data.get("path", "")
        if not device_id:
            return {"success": False, "error": "No device_id provided"}
        if not file_path:
            return {"success": False, "error": "No path provided"}
        logger.info(f"[FILE_DELETE] Deleting {file_path} on device {device_id}")
        result = await self.device_manager.delete_file(device_id, file_path)
        return result

    # ==================== 应用安装命令 ====================

    async def _handle_app_install(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """安装应用 (支持单 APK 和分包)"""
        try:
            device_id = data.get("device_id")
            apk_paths = data.get("apk_paths", [])
            download_url = data.get("download_url")
            file_name = data.get("file_name", "app.apk")
            reinstall = data.get("reinstall", False)

            if download_url:
                result = await self._app_manager.install_from_url(
                    device_id, download_url, file_name, reinstall
                )
                return result

            if not apk_paths:
                return {"success": False, "error": "No apk_paths or download_url provided"}

            result = await self._app_manager.install_app(device_id, apk_paths, reinstall)
            return result

        except Exception as e:
            logger.error(f"[APP_INSTALL] Error: {e}", exc_info=True)
            return {"success": False, "error": str(e)}

    async def _handle_app_uninstall(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """卸载应用"""
        try:
            device_id = data.get("device_id")
            package_name = data.get("package_name")
            if not package_name:
                return {"success": False, "error": "No package_name provided"}

            success = await self._app_manager.uninstall_app(device_id, package_name)
            return {"success": success}
        except Exception as e:
            logger.error(f"[APP_UNINSTALL] Error: {e}", exc_info=True)
            return {"success": False, "error": str(e)}

    async def _handle_app_list(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """列出已安装应用"""
        try:
            device_id = data.get("device_id")
            packages = await self._app_manager.list_packages(device_id)
            return {"success": True, "packages": packages}
        except Exception as e:
            logger.error(f"[APP_LIST] Error: {e}", exc_info=True)
            return {"success": False, "error": str(e)}

    # ==================== 截图命令 ====================

    async def _handle_device_screenshot(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """设备截图（兼容 device.screenshot 命令）"""
        return await self._handle_screenshot_capture(data)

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
                    await self._bus.publish_event("screenshot", {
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

    # ==================== 备份命令 (Docker commit + save 方案) ====================

    async def _handle_backup_create(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """
        创建备份 (Docker commit + save 方案)

        流程：
        1. docker commit 容器为镜像
        2. docker save 镜像为 tar 文件
        3. 上传 tar 和 manifest 到 MinIO
        4. 删除容器和镜像
        """
        import tempfile
        import os
        import json

        device_id = data.get("device_id")
        backup_id = data.get("backup_id")
        upload_url = data.get("upload_url")
        upload_headers = data.get("upload_headers", {})
        manifest_upload_url = data.get("manifest_upload_url")  # manifest 上传 URL
        cleanup_after_upload = data.get("cleanup_after_upload", True)  # 是否在上传后清理容器
        timeout = data.get("timeout", 600)

        if not upload_url:
            return {"success": False, "error": "No upload_url provided"}

        temp_dir = None
        try:
            # 创建临时目录
            temp_dir = tempfile.mkdtemp(prefix=f"backup_{device_id}_")
            logger.info(f"Creating backup for device {device_id} in {temp_dir}")

            # 1. 执行备份 (commit + save)
            backup_info = await self.device_manager.create_backup(
                device_id,
                temp_dir,
                timeout=timeout,
            )

            if backup_info is None:
                return {"success": False, "error": "Backup creation failed"}

            tar_path = backup_info["tar_path"]
            manifest_path = backup_info["manifest_path"]
            manifest = backup_info["manifest"]
            image_name = backup_info["image_name"]

            # 2. 上传 tar 文件到 MinIO
            tar_size = os.path.getsize(tar_path)
            logger.info(f"Uploading backup tar: {tar_path}, size: {tar_size / (1024*1024):.2f} MB")

            async with httpx.AsyncClient(timeout=timeout + 120) as client:
                with open(tar_path, "rb") as f:
                    response = await client.put(
                        upload_url,
                        content=f,
                        headers=upload_headers or {"Content-Type": "application/octet-stream"},
                    )

                if response.status_code not in [200, 204]:
                    return {
                        "success": False,
                        "error": f"Tar upload failed: {response.status_code}",
                    }

            # 3. 上传 manifest (如果有单独的 URL)
            if manifest_upload_url:
                async with httpx.AsyncClient(timeout=60) as client:
                    response = await client.put(
                        manifest_upload_url,
                        content=json.dumps(manifest).encode(),
                        headers={"Content-Type": "application/json"},
                    )
                    if response.status_code not in [200, 204]:
                        logger.warning(f"Manifest upload failed: {response.status_code}")

            logger.info(f"Backup uploaded: {backup_id}, size: {tar_size}")

            # 4. 发布备份完成事件
            settings = get_settings()
            await self._bus.publish_event("backup", {
                "agent_id": settings.agent_id,
                "device_id": device_id,
                "backup_id": backup_id,
                "size": tar_size,
                "status": "completed",
                "manifest": manifest,
            })

            # 5. 清理容器和镜像（如果需要）
            if cleanup_after_upload:
                logger.info(f"Cleaning up container and image after backup")
                await self.device_manager.cleanup_after_backup(
                    device_id,
                    image_name,
                    tar_path,
                )
                # manifest 文件在 temp_dir 中，会被清理
                temp_dir = None  # 防止 finally 中重复清理
            else:
                # 只清理 tar 和临时目录
                if os.path.exists(tar_path):
                    os.unlink(tar_path)
                if temp_dir and os.path.exists(temp_dir):
                    import shutil
                    shutil.rmtree(temp_dir, ignore_errors=True)
                temp_dir = None

            return {
                "success": True,
                "backup_id": backup_id,
                "size": tar_size,
                "manifest": manifest,
            }

        except Exception as e:
            logger.error(f"Backup failed: {e}")

            # 发布备份失败事件
            settings = get_settings()
            await self._bus.publish_event("backup", {
                "agent_id": settings.agent_id,
                "device_id": device_id,
                "backup_id": backup_id,
                "status": "failed",
                "error": str(e),
            })

            return {"success": False, "error": str(e)}

        finally:
            # 清理临时目录
            if temp_dir and os.path.exists(temp_dir):
                import shutil
                try:
                    shutil.rmtree(temp_dir, ignore_errors=True)
                except Exception:
                    pass

    async def _handle_backup_restore(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """
        恢复备份 (Docker load + run 方案)

        流程：
        1. 下载 tar 和 manifest
        2. docker load 加载镜像
        3. 根据 manifest 配置创建容器
        4. 启动容器
        """
        import tempfile
        import os
        import json

        device_id = data.get("device_id")
        backup_id = data.get("backup_id")
        download_url = data.get("download_url")
        manifest_url = data.get("manifest_url")  # manifest 下载 URL
        timeout = data.get("timeout", 600)

        if not download_url:
            return {"success": False, "error": "No download_url provided"}

        temp_dir = None
        try:
            # 创建临时目录
            temp_dir = tempfile.mkdtemp(prefix=f"restore_{device_id}_")

            # 1. 下载 tar 文件
            tar_path = os.path.join(temp_dir, f"{device_id}.tar")
            logger.info(f"Downloading backup from {download_url}")

            async with httpx.AsyncClient(timeout=timeout) as client:
                async with client.stream("GET", download_url) as response:
                    if response.status_code != 200:
                        return {
                            "success": False,
                            "error": f"Download failed: {response.status_code}",
                        }

                    tar_size = 0
                    with open(tar_path, "wb") as f:
                        async for chunk in response.aiter_bytes(chunk_size=1024 * 1024):
                            f.write(chunk)
                            tar_size += len(chunk)

                    logger.info(f"Downloaded backup: {tar_size / (1024*1024):.2f} MB")

            # 2. 下载 manifest (如果有)
            manifest = {}
            if manifest_url:
                async with httpx.AsyncClient(timeout=60) as client:
                    response = await client.get(manifest_url)
                    if response.status_code == 200:
                        manifest = response.json()
                        logger.info(f"Downloaded manifest for device {device_id}")
            else:
                # 尝试从 tar 中提取 manifest（如果打包在一起）
                pass

            # 如果没有 manifest，使用默认配置
            if not manifest:
                manifest = {
                    "identity": {"device_id": device_id},
                    "container_config": {
                        "cpu": 2,
                        "memory": 4096,
                        "android": {"width": 720, "height": 1280, "dpi": 320, "fps": 60},
                    },
                }

            # 3. 恢复备份
            success = await self.device_manager.restore_backup(
                device_id,
                tar_path,
                manifest,
                timeout=timeout,
            )

            if success:
                logger.info(f"Backup restored: {backup_id}")

                # 发布恢复完成事件
                settings = get_settings()
                await self._bus.publish_event("restore", {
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

        finally:
            # 清理临时目录
            if temp_dir and os.path.exists(temp_dir):
                import shutil
                try:
                    shutil.rmtree(temp_dir, ignore_errors=True)
                except Exception:
                    pass

    # ==================== 流媒体命令 ====================

    async def _handle_stream_start(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """
        开始推流
        Stream Server 地址包含在命令中
        """
        device_id = data.get("device_id")
        stream_url = data.get("stream_url")  # ws://stream-server:8081/ws/agent/{agent_id}
        session_key = data.get("session_key")
        command_id = data.get("command_id", "unknown")
        fps = data.get("fps", 30)
        bitrate = data.get("bitrate", 4000000)

        logger.info(f"[STREAM_START] ====== 开始处理 stream.start 命令 ======")
        logger.info(f"[STREAM_START] device_id: {device_id}")
        logger.info(f"[STREAM_START] command_id: {command_id}")
        logger.info(f"[STREAM_START] session_key (前50字符): {session_key[:50] if session_key else 'None'}...")
        logger.info(f"[STREAM_START] stream_url: {stream_url}")
        logger.info(f"[STREAM_START] fps: {fps}, bitrate: {bitrate}")

        if not stream_url:
            logger.error(f"[STREAM_START] 缺少 stream_url")
            return {"success": False, "error": "No stream_url provided"}

        if not session_key:
            logger.error(f"[STREAM_START] 缺少 session_key")
            return {"success": False, "error": "No session_key provided"}

        try:
            await self.device_manager.start_stream(
                device_id,
                stream_url,
                session_key,
                fps=fps,
                bitrate=bitrate,
            )

            logger.info(f"[STREAM_START] ✓ stream.start 命令处理成功，device_id: {device_id}")
            return {
                "success": True,
                "device_id": device_id,
                "stream_url": stream_url,
                "command_id": command_id,
            }
        except Exception as e:
            logger.error(f"[STREAM_START] ✗ stream.start 命令处理失败: {e}")
            import traceback
            logger.error(f"[STREAM_START] 堆栈跟踪:\n{traceback.format_exc()}")
            return {"success": False, "error": str(e), "command_id": command_id}

    async def _handle_stream_stop(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """停止推流"""
        device_id = data.get("device_id")

        try:
            await self.device_manager.stop_stream(device_id)
            return {"success": True}
        except Exception as e:
            return {"success": False, "error": str(e)}

    async def _handle_stream_disconnect(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """用户主动断开远程，停止推流并清理资源"""
        device_id = data.get("device_id")

        try:
            await self.device_manager.stop_stream(device_id)
            return {"success": True}
        except Exception as e:
            return {"success": False, "error": str(e)}

    # ==================== 自动化命令 ====================

    async def _handle_automation_run(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """执行自动化脚本"""
        if not self.script_engine:
            return {"success": False, "error": "Script engine not available"}

        device_id = data.get("device_id")
        script_id = data.get("script_id")
        language = data.get("language", "visual")
        content = data.get("content", "")

        if not device_id:
            return {"success": False, "error": "device_id is required"}
        if not content:
            return {"success": False, "error": "script content is required"}

        try:
            task = await self.script_engine.run_script(
                device_id=device_id,
                script_id=script_id or "",
                language=language,
                content=content,
            )
            return {
                "success": True,
                "task_id": task.id,
                "status": task.status.value,
            }
        except Exception as e:
            logger.error(f"Automation run failed: {e}")
            return {"success": False, "error": str(e)}

    async def _handle_automation_cancel(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """取消自动化任务"""
        if not self.script_engine:
            return {"success": False, "error": "Script engine not available"}

        task_id = data.get("task_id")
        if not task_id:
            return {"success": False, "error": "task_id is required"}

        try:
            cancelled = await self.script_engine.cancel_task(task_id)
            if cancelled:
                return {"success": True, "task_id": task_id}
            else:
                return {"success": False, "error": "Task not found or already completed"}
        except Exception as e:
            logger.error(f"Automation cancel failed: {e}")
            return {"success": False, "error": str(e)}

    # ==================== 取色命令 ====================

    async def _handle_device_pick_color(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """取色 - 获取屏幕指定位置的像素颜色"""
        device_id = data.get("device_id")
        x = data.get("x")
        y = data.get("y")

        if device_id is None or x is None or y is None:
            return {"success": False, "error": "device_id, x, y are required"}

        try:
            ref_w, ref_h = 0, 0
            device = await self.device_manager.get_device(device_id)
            if device and device.config:
                ref_w, ref_h = device.config.width, device.config.height

            result = await self._image_matcher.pick_color(device_id, int(x), int(y), ref_w, ref_h)
            if result is None:
                logger.warning(f"pick_color returned None for device={device_id} x={x} y={y}")
                return {"success": False, "error": "Failed to pick color"}
            logger.info(f"pick_color result: {result}")
            return {"success": True, "color": result}
        except Exception as e:
            logger.error(f"pick_color failed: {e}")
            return {"success": False, "error": str(e)}

    async def _handle_device_pick_colors(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """多点取色 - 获取屏幕多个位置的像素颜色，生成 offset_colors"""
        device_id = data.get("device_id")
        points = data.get("points")

        if device_id is None or not points:
            return {"success": False, "error": "device_id and points are required"}

        try:
            ref_w, ref_h = 0, 0
            device = await self.device_manager.get_device(device_id)
            if device and device.config:
                ref_w, ref_h = device.config.width, device.config.height

            coord_list = [(int(p.get("x", 0)), int(p.get("y", 0))) for p in points]
            result = await self._image_matcher.pick_colors(device_id, coord_list, ref_w, ref_h)
            if not result:
                return {"success": False, "error": "Failed to pick colors"}
            return {"success": True, "data": result}
        except Exception as e:
            logger.error(f"pick_colors failed: {e}")
            return {"success": False, "error": str(e)}

    async def _handle_device_find_multi_color(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """多点找色 - 在屏幕中查找颜色组合"""
        device_id = data.get("device_id")
        first_color = data.get("first_color", "")
        offset_colors = data.get("offset_colors", "")
        region = data.get("region")
        threshold = data.get("threshold", 0.9)
        color_tolerance = data.get("color_tolerance", 10)
        similarity = data.get("similarity", 1)
        find_all = data.get("find_all", False)

        if not device_id or not first_color or not offset_colors:
            return {"success": False, "error": "device_id, first_color, offset_colors are required"}

        try:
            ref_w, ref_h = 0, 0
            device = await self.device_manager.get_device(device_id)
            if device and device.config:
                ref_w, ref_h = device.config.width, device.config.height

            result = await self._image_matcher.find_multi_color(
                device_id, first_color, offset_colors,
                region=region, threshold=threshold,
                color_tolerance=color_tolerance, similarity=similarity,
                find_all=find_all,
                ref_width=ref_w, ref_height=ref_h,
            )
            if result is None or (isinstance(result, list) and not result):
                return {"success": True, "found": False}
            if find_all:
                return {"success": True, "found": True, "positions": result}
            return {"success": True, "found": True, "x": result[0], "y": result[1]}
        except Exception as e:
            logger.error(f"find_multi_color failed: {e}")
            return {"success": False, "error": str(e)}

    async def _handle_device_cmp_color_ex(self, data: Dict[str, Any]) -> Dict[str, Any]:
        """多点比色 - 懒人精灵 cmpColorEx 兼容接口"""
        device_id = data.get("device_id")
        color_str = data.get("color_str", "")
        sim = data.get("sim", 0.9)
        region = data.get("region")
        color_tolerance = data.get("color_tolerance", 10)

        if not device_id or not color_str:
            return {"success": False, "error": "device_id and color_str are required"}

        try:
            ref_w, ref_h = 0, 0
            device = await self.device_manager.get_device(device_id)
            if device and device.config:
                ref_w, ref_h = device.config.width, device.config.height

            result = await self._image_matcher.cmp_color_ex(
                device_id, color_str, sim=sim,
                region=region, color_tolerance=color_tolerance,
                ref_width=ref_w, ref_height=ref_h,
            )
            if result is None:
                return {"success": True, "found": False}
            return {"success": True, "found": True, "x": result[0], "y": result[1]}
        except Exception as e:
            logger.error(f"cmp_color_ex failed: {e}")
            return {"success": False, "error": str(e)}
