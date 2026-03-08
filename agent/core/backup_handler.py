"""
备份处理器 - 处理 Agent 端的备份和恢复任务
通过 NATS 接收任务和上报结果
"""
import asyncio
import hashlib
import tempfile
from pathlib import Path
from datetime import datetime
from typing import Optional, Dict, Any

from loguru import logger

from core.config import get_settings
from core.nats_client import nats_client


class BackupHandler:
    """备份处理器"""

    def __init__(self):
        self._temp_dir = Path(tempfile.gettempdir()) / "cloudphone_backups"
        self._temp_dir.mkdir(parents=True, exist_ok=True)

    async def handle_create_backup(self, msg_data: Dict[str, Any]) -> Dict[str, Any]:
        """
        处理创建备份任务

        Args:
            msg_data: 消息数据，包含 backup_id, device_id, storage_path, bucket 等

        Returns:
            处理结果
        """
        backup_id = msg_data["backup_id"]
        device_id = msg_data["device_id"]
        storage_path = msg_data["storage_path"]
        bucket = msg_data.get("bucket", "backups")

        logger.info(f"Creating backup: {backup_id} for device: {device_id}")

        try:
            # 1. 暂停设备（确保一致性）
            await self._pause_device(device_id)

            # 2. 创建备份文件
            temp_file = self._temp_dir / f"{backup_id}.tar.gz"
            size = await self._create_backup_file(device_id, temp_file)

            # 3. 计算校验和
            checksum = await self._calculate_checksum(temp_file)

            # 4. 上传到 MinIO
            await self._upload_to_minio(bucket, storage_path, temp_file)

            # 5. 清理临时文件
            temp_file.unlink(missing_ok=True)

            # 6. 恢复设备
            await self._resume_device(device_id)

            logger.info(f"Backup completed: {backup_id}, size: {size}, checksum: {checksum}")

            return {
                "backup_id": backup_id,
                "device_id": device_id,
                "status": "completed",
                "size": size,
                "checksum": checksum,
            }

        except Exception as e:
            logger.error(f"Backup failed: {backup_id}, error: {e}")

            # 尝试恢复设备
            try:
                await self._resume_device(device_id)
            except Exception:
                pass

            return {
                "backup_id": backup_id,
                "device_id": device_id,
                "status": "failed",
                "error": str(e),
            }

    async def handle_restore_backup(self, msg_data: Dict[str, Any]) -> Dict[str, Any]:
        """
        处理恢复备份任务

        Args:
            msg_data: 消息数据

        Returns:
            处理结果
        """
        backup_id = msg_data["backup_id"]
        device_id = msg_data["device_id"]
        storage_path = msg_data["storage_path"]
        bucket = msg_data.get("bucket", "backups")

        logger.info(f"Restoring backup: {backup_id} to device: {device_id}")

        try:
            # 1. 下载备份文件
            temp_file = self._temp_dir / f"{backup_id}_restore.tar.gz"
            await self._download_from_minio(bucket, storage_path, temp_file)

            # 2. 停止设备
            await self._stop_device(device_id)

            # 3. 恢复数据
            await self._restore_backup_file(device_id, temp_file)

            # 4. 清理临时文件
            temp_file.unlink(missing_ok=True)

            # 5. 启动设备
            await self._start_device(device_id)

            logger.info(f"Restore completed: {backup_id}")

            return {
                "backup_id": backup_id,
                "device_id": device_id,
                "status": "completed",
            }

        except Exception as e:
            logger.error(f"Restore failed: {backup_id}, error: {e}")

            return {
                "backup_id": backup_id,
                "device_id": device_id,
                "status": "failed",
                "error": str(e),
            }

    async def _create_backup_file(self, device_id: str, output_path: Path) -> int:
        """创建备份文件"""
        container_id = await self._get_container_id(device_id)
        if not container_id:
            raise Exception(f"Container not found for device: {device_id}")

        # 使用 docker commit + save 创建备份
        image_name = f"backup:{device_id}"

        # 1. 提交容器状态为镜像
        proc = await asyncio.create_subprocess_exec(
            "docker", "commit", container_id, image_name,
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )
        _, stderr = await proc.communicate()
        if proc.returncode != 0:
            raise Exception(f"docker commit failed: {stderr.decode()}")

        # 2. 保存镜像为文件
        proc = await asyncio.create_subprocess_exec(
            "docker", "save", "-o", str(output_path), image_name,
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )
        _, stderr = await proc.communicate()
        if proc.returncode != 0:
            raise Exception(f"docker save failed: {stderr.decode()}")

        # 3. 清理临时镜像
        proc = await asyncio.create_subprocess_exec(
            "docker", "rmi", image_name,
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )
        await proc.wait()

        # 4. 返回文件大小
        return output_path.stat().st_size

    async def _restore_backup_file(self, device_id: str, backup_path: Path) -> None:
        """恢复备份文件"""
        container_id = await self._get_container_id(device_id)
        if not container_id:
            raise Exception(f"Container not found for device: {device_id}")

        # 1. 加载镜像
        proc = await asyncio.create_subprocess_exec(
            "docker", "load", "-i", str(backup_path),
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )
        _, stderr = await proc.communicate()
        if proc.returncode != 0:
            raise Exception(f"docker load failed: {stderr.decode()}")

    async def _upload_to_minio(self, bucket: str, path: str, file_path: Path) -> None:
        """上传到 MinIO"""
        from core.storage import storage

        if storage is None:
            logger.warning("Storage not configured, skipping upload")
            return

        storage.upload_file(bucket, path, str(file_path))

    async def _download_from_minio(self, bucket: str, path: str, file_path: Path) -> None:
        """从 MinIO 下载"""
        from core.storage import storage

        if storage is None:
            raise Exception("Storage not configured")

        storage.download_file(bucket, path, str(file_path))

    async def _calculate_checksum(self, file_path: Path) -> str:
        """计算校验和"""
        sha256 = hashlib.sha256()

        def read_file():
            with open(file_path, "rb") as f:
                while chunk := f.read(8192):
                    sha256.update(chunk)

        await asyncio.to_thread(read_file)
        return sha256.hexdigest()

    async def _pause_device(self, device_id: str) -> None:
        """暂停设备"""
        container_id = await self._get_container_id(device_id)
        if container_id:
            proc = await asyncio.create_subprocess_exec(
                "docker", "pause", container_id,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )
            await proc.wait()

    async def _resume_device(self, device_id: str) -> None:
        """恢复设备"""
        container_id = await self._get_container_id(device_id)
        if container_id:
            proc = await asyncio.create_subprocess_exec(
                "docker", "unpause", container_id,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )
            await proc.wait()

    async def _stop_device(self, device_id: str) -> None:
        """停止设备"""
        container_id = await self._get_container_id(device_id)
        if container_id:
            proc = await asyncio.create_subprocess_exec(
                "docker", "stop", container_id,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )
            await proc.wait()

    async def _start_device(self, device_id: str) -> None:
        """启动设备"""
        container_id = await self._get_container_id(device_id)
        if container_id:
            proc = await asyncio.create_subprocess_exec(
                "docker", "start", container_id,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )
            await proc.wait()

    async def _get_container_id(self, device_id: str) -> Optional[str]:
        """获取容器 ID"""
        try:
            from core.device_manager import device_manager
            device = await device_manager.get_device(device_id)
            return device.container_id if device else None
        except Exception:
            return None


# 全局实例
backup_handler = BackupHandler()


async def setup_backup_handlers():
    """设置备份处理器 - 通过 NATS 订阅任务"""
    settings = get_settings()

    # 订阅备份创建任务
    async def handle_create(msg):
        import json
        data = json.loads(msg.data)
        result = await backup_handler.handle_create_backup(data)

        # 通过 NATS 发布结果
        await nats_client.publish_event(
            "backup.task.completed" if result["status"] == "completed" else "backup.task.failed",
            result,
        )
        await msg.ack()

    async def handle_restore(msg):
        import json
        data = json.loads(msg.data)
        result = await backup_handler.handle_restore_backup(data)

        # 通过 NATS 发布结果
        await nats_client.publish_event(
            "backup.restore.completed" if result["status"] == "completed" else "backup.restore.failed",
            result,
        )
        await msg.ack()

    # 订阅消息
    await nats_client.subscribe_jetstream(
        f"command.{settings.agent_id}.backup.create",
        handle_create,
        durable=f"backup-create-{settings.agent_id}",
    )
    await nats_client.subscribe_jetstream(
        f"command.{settings.agent_id}.backup.restore",
        handle_restore,
        durable=f"backup-restore-{settings.agent_id}",
    )

    logger.info("Backup handlers setup completed")
