from typing import Any, Dict, Optional

from loguru import logger

from core.input_validator import sanitize_path, sanitize_remote_path_for_shell


class FileManager:
    def __init__(self, device_manager):
        self._dm = device_manager

    def _get_adb_client(self):
        from container.adb_client import get_adb_client
        return get_adb_client()

    async def _get_serial(self, device_id: str) -> Optional[str]:
        device = self._dm._devices.get(device_id)
        if not device:
            return None
        port = device.adb_port
        if not port:
            return None

        adb_client = self._get_adb_client()
        host = "host.docker.internal"
        connected = await adb_client.connect(host, port)
        if not connected:
            host = "localhost"
            connected = await adb_client.connect(host, port)
            if not connected:
                return None
        return f"{host}:{port}"

    async def push_file(self, device_id: str, local_path: str, remote_path: str) -> bool:
        device = self._dm._devices.get(device_id)
        if not device:
            logger.error(f"Device {device_id} not found")
            return False

        adb_client = self._get_adb_client()
        serial = await self._get_serial(device_id)
        if not serial:
            logger.error(f"Cannot connect to ADB for device {device_id}")
            return False

        try:
            result = await adb_client.push(serial, local_path, remote_path)
            if result:
                logger.info(f"Pushed {local_path} -> {remote_path} on device {device_id}")
            else:
                logger.error(f"Push failed for device {device_id}")
            return result
        except Exception as e:
            logger.error(f"push_file error: {e}", exc_info=True)
            return False

    async def scan_media(self, device_id: str, file_path: str) -> bool:
        safe_path = sanitize_path(file_path)
        if not safe_path:
            logger.warning(f"scan_media: invalid file_path rejected: {file_path!r}")
            return False

        adb_client = self._get_adb_client()
        serial = await self._get_serial(device_id)
        if not serial:
            return False

        try:
            exit_code, _ = await adb_client.shell(
                serial,
                f"am broadcast -a android.intent.action.MEDIA_SCANNER_SCAN_FILE -d file://{safe_path}",
            )
            if exit_code != 0:
                exit_code, _ = await adb_client.shell(
                    serial,
                    "content call --uri content://media --method scan_volume --arg external",
                )
            return exit_code == 0
        except Exception as e:
            logger.warning(f"scan_media error (non-fatal): {e}")
            return False

    async def list_files(self, device_id: str, remote_path: str) -> Dict[str, Any]:
        safe_path = sanitize_path(remote_path)
        if not safe_path:
            return {"success": False, "error": f"Invalid path: {remote_path}"}

        device = self._dm._devices.get(device_id)
        if not device:
            return {"success": False, "error": f"Device {device_id} not found"}
        if not device.adb_port:
            return {"success": False, "error": f"Device {device_id} has no ADB port"}

        adb_client = self._get_adb_client()
        serial = await self._get_serial(device_id)
        if not serial:
            return {"success": False, "error": f"Cannot connect to ADB for device {device_id}"}

        try:
            if not safe_path.endswith("/"):
                safe_path += "/"

            exit_code, output = await adb_client.shell(serial, f"ls -l {sanitize_remote_path_for_shell(safe_path)}", timeout=30)
            if exit_code != 0:
                return {"success": False, "error": f"ls failed: {output}"}

            files = []
            for line in output.strip().split("\n"):
                line = line.strip()
                if not line or line.startswith("total"):
                    continue
                parts = line.split(None, 7)
                if len(parts) < 7:
                    continue
                perms = parts[0]
                is_dir = perms.startswith("d")
                name = parts[7] if len(parts) >= 8 else parts[6]
                if name in (".", ".."):
                    continue
                try:
                    size = int(parts[4])
                except ValueError:
                    size = 0
                file_path = remote_path + name
                files.append({
                    "name": name,
                    "path": file_path,
                    "is_dir": is_dir,
                    "size": size,
                    "permissions": perms,
                    "mod_time": f"{parts[5]} {parts[6] if len(parts) > 6 else ''}",
                })

            return {"success": True, "files": files, "path": remote_path}
        except Exception as e:
            logger.error(f"list_files error: {e}", exc_info=True)
            return {"success": False, "error": str(e)}

    async def delete_file(self, device_id: str, file_path: str) -> Dict[str, Any]:
        safe_path = sanitize_remote_path_for_shell(file_path)
        if not safe_path:
            return {"success": False, "error": f"Invalid path: {file_path}"}

        device = self._dm._devices.get(device_id)
        if not device:
            return {"success": False, "error": f"Device {device_id} not found"}
        if not device.adb_port:
            return {"success": False, "error": f"Device {device_id} has no ADB port"}

        adb_client = self._get_adb_client()
        serial = await self._get_serial(device_id)
        if not serial:
            return {"success": False, "error": f"Cannot connect to ADB for device {device_id}"}

        try:
            exit_code, output = await adb_client.shell(serial, f"rm -rf {safe_path}", timeout=30)
            if exit_code != 0:
                return {"success": False, "error": f"rm failed: {output}"}

            logger.info(f"Deleted {file_path} on device {device_id}")
            return {"success": True, "path": file_path}
        except Exception as e:
            logger.error(f"delete_file error: {e}", exc_info=True)
            return {"success": False, "error": str(e)}
