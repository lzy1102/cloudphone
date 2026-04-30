"""
应用管理器
负责 Android 应用的安装、卸载和列表
支持单 APK、分包 APK (base + split apks)、.zip / .xapk 格式安装
"""
import os
import shutil
import zipfile
from typing import Any, Dict, List, Optional

from loguru import logger

from core.input_validator import sanitize_package_name, sanitize_path, sanitize_remote_path_for_shell


class AppManager:
    """应用管理器 - 安装/卸载/列表 APK"""

    def __init__(self, device_manager):
        self._dm = device_manager

    def _get_adb_client(self):
        from container.adb_client import get_adb_client
        return get_adb_client()

    async def _get_serial(self, device_id: str) -> Optional[str]:
        """获取设备 ADB serial"""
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

    def _extract_apk_from_archive(self, archive_path: str, extract_dir: str) -> List[str]:
        """
        从 .zip / .xapk 压缩包中提取所有 APK 文件

        Args:
            archive_path: 压缩包路径 (.zip 或 .xapk)
            extract_dir: 解压目标目录

        Returns:
            提取出的 APK 文件路径列表（已按 base + splits 排序）
        """
        apk_files = []
        try:
            with zipfile.ZipFile(archive_path, 'r') as zf:
                # 列出所有 APK 文件
                apk_names = [name for name in zf.namelist() if name.endswith('.apk')]
                if not apk_names:
                    logger.warning(f"[APP_INSTALL] No APK found in archive: {archive_path}")
                    return []

                # 解压所有 APK
                for apk_name in apk_names:
                    zf.extract(apk_name, extract_dir)
                    apk_path = os.path.join(extract_dir, apk_name)
                    if os.path.exists(apk_path):
                        apk_files.append(apk_path)
                        logger.info(f"[APP_INSTALL] Extracted APK: {apk_name}")

            # 排序: 主 APK 放最前面
            # 规则: 文件最大的 APK 是主 APK（base / com.xxx.apk）
            # split/config 通常只有几百 KB，主 APK 有几十 MB
            def sort_key(path: str) -> tuple:
                size = os.path.getsize(path)
                name = os.path.basename(path).lower()
                # 明确的 base 标记优先级最高
                if name == 'base.apk' or 'base' in name:
                    return (0, -size)
                # split/config 放最后
                if 'split' in name or 'config' in name:
                    return (2, -size)
                # 其他按大小倒序（大的在前）
                return (1, -size)

            apk_files.sort(key=sort_key)
            logger.info(f"[APP_INSTALL] Extracted {len(apk_files)} APKs from archive: {[(os.path.basename(p), os.path.getsize(p)) for p in apk_files]}")
            return apk_files

        except zipfile.BadZipFile:
            logger.error(f"[APP_INSTALL] Invalid zip/xapk file: {archive_path}")
            return []
        except Exception as e:
            logger.error(f"[APP_INSTALL] Extract error: {e}")
            return []

    async def install_app(
        self,
        device_id: str,
        apk_paths: List[str],
        reinstall: bool = False,
    ) -> Dict[str, Any]:
        """
        安装 APK，支持单 APK、多 APK 和压缩包安装

        Args:
            device_id: 设备 ID
            apk_paths: APK 路径列表（设备上的路径或本地路径）
            reinstall: 是否覆盖安装

        Returns:
            {"success": bool, "installed": [...], "failed": [...], "error": str}
        """
        serial = await self._get_serial(device_id)
        if not serial:
            return {"success": False, "error": "ADB not connected"}

        adb_client = self._get_adb_client()
        results: Dict[str, Any] = {"installed": [], "failed": []}

        # 处理压缩包 (.zip / .xapk)
        expanded_apks = []
        extract_dirs = []
        for path in apk_paths:
            if path.lower().endswith(('.zip', '.xapk')):
                extract_dir = os.path.join(os.path.dirname(path), f"_extracted_{os.path.basename(path)}")
                os.makedirs(extract_dir, exist_ok=True)
                extracted = self._extract_apk_from_archive(path, extract_dir)
                if extracted:
                    expanded_apks.extend(extracted)
                    extract_dirs.append(extract_dir)
                else:
                    results["failed"].append(path)
            else:
                expanded_apks.append(path)

        if not expanded_apks:
            # 清理解压目录
            for d in extract_dirs:
                shutil.rmtree(d, ignore_errors=True)
            return {"success": False, "error": "No valid APKs found", **results}

        # 单 APK: 直接用 adb install
        if len(expanded_apks) == 1:
            apk_path = expanded_apks[0]
            success = await adb_client.install_app(serial, apk_path, reinstall)
            if success:
                results["installed"].append(apk_path)
            else:
                results["failed"].append(apk_path)
            # 清理
            for d in extract_dirs:
                shutil.rmtree(d, ignore_errors=True)
            return {
                "success": len(results["failed"]) == 0,
                **results,
            }

        # 多 APK (分包): 使用 adb install-multiple
        remote_apks = []
        temp_dir = None
        try:
            local_apks = [p for p in expanded_apks if not p.startswith("/data/") and not p.startswith("/sdcard/")]
            remote_existing = [p for p in expanded_apks if p.startswith("/data/") or p.startswith("/sdcard/")]

            if local_apks:
                temp_dir = f"/data/local/tmp/app_install_{device_id}"
                safe_temp = sanitize_remote_path_for_shell(temp_dir)
                if not safe_temp:
                    return {"success": False, "error": "Invalid temp directory path"}
                await adb_client.shell(serial, f"mkdir -p {safe_temp}")

                for local_path in local_apks:
                    if not os.path.exists(local_path):
                        results["failed"].append(local_path)
                        continue
                    filename = os.path.basename(local_path)
                    remote_path = f"{temp_dir}/{filename}"
                    success = await adb_client.push(serial, local_path, remote_path)
                    if success:
                        remote_apks.append(remote_path)
                    else:
                        results["failed"].append(local_path)

            remote_apks.extend(remote_existing)

            if not remote_apks:
                for d in extract_dirs:
                    shutil.rmtree(d, ignore_errors=True)
                return {"success": False, "error": "No APKs available to install", **results}

            cmd = ["install-multiple"]
            if reinstall:
                cmd.append("-r")
            cmd.extend(remote_apks)

            exit_code, stdout, stderr = await adb_client._run_command(
                cmd, timeout=300, device_serial=serial
            )
            success = exit_code == 0 and "Success" in stdout

            if success:
                results["installed"].extend(expanded_apks)
            else:
                results["failed"].extend(expanded_apks)
                logger.error(f"install-multiple failed: {stdout or stderr}")

            if temp_dir:
                safe_temp = sanitize_remote_path_for_shell(temp_dir)
                if safe_temp:
                    await adb_client.shell(serial, f"rm -rf {safe_temp}")

            for d in extract_dirs:
                shutil.rmtree(d, ignore_errors=True)

            return {"success": len(results["failed"]) == 0, **results}

        except Exception as e:
            logger.error(f"install_app error: {e}", exc_info=True)
            if temp_dir:
                try:
                    safe_temp = sanitize_remote_path_for_shell(temp_dir)
                    if safe_temp:
                        await adb_client.shell(serial, f"rm -rf {safe_temp}")
                except Exception:
                    pass
            for d in extract_dirs:
                shutil.rmtree(d, ignore_errors=True)
            return {"success": False, "error": str(e), **results}

    async def install_from_url(
        self,
        device_id: str,
        download_url: str,
        file_name: str,
        reinstall: bool = False,
        timeout: int = 300,
    ) -> Dict[str, Any]:
        """
        从 URL 下载 APK / zip / xapk 并安装

        Args:
            device_id: 设备 ID
            download_url: 下载地址
            file_name: 文件名
            reinstall: 是否覆盖安装
            timeout: 下载超时

        Returns:
            {"success": bool, "installed": [...], "failed": [...]}
        """
        import tempfile

        logger.info(f"[APP_INSTALL] install_from_url called: device_id={device_id}, file_name={file_name}, reinstall={reinstall}")
        temp_file = None
        try:
            temp_dir = tempfile.mkdtemp(prefix=f"appinstall_{device_id}_")
            temp_file = os.path.join(temp_dir, file_name)

            logger.info(f"[APP_INSTALL] Downloading {file_name} from URL...")
            import httpx
            async with httpx.AsyncClient(timeout=timeout) as client:
                async with client.stream("GET", download_url) as resp:
                    if resp.status_code != 200:
                        logger.error(f"[APP_INSTALL] Download failed: HTTP {resp.status_code}")
                        return {"success": False, "error": f"Download failed: HTTP {resp.status_code}"}
                    with open(temp_file, "wb") as f:
                        async for chunk in resp.aiter_bytes(chunk_size=1024 * 1024):
                            f.write(chunk)

            file_size = os.path.getsize(temp_file)
            logger.info(f"[APP_INSTALL] Downloaded {file_name}, size: {file_size / (1024*1024):.2f} MB")

            # 如果是压缩包，先解压
            if file_name.lower().endswith(('.zip', '.xapk')):
                extract_dir = os.path.join(temp_dir, "extracted")
                apk_files = self._extract_apk_from_archive(temp_file, extract_dir)
                if not apk_files:
                    return {"success": False, "error": "No APK found in archive"}

                # push 所有 APK 到设备
                serial = await self._get_serial(device_id)
                if not serial:
                    return {"success": False, "error": "ADB not connected"}

                adb_client = self._get_adb_client()
                remote_temp = f"/data/local/tmp/app_install_{device_id}"
                safe_remote_temp = sanitize_remote_path_for_shell(remote_temp)
                if not safe_remote_temp:
                    return {"success": False, "error": "Invalid remote temp path"}
                await adb_client.shell(serial, f"mkdir -p {safe_remote_temp}")

                remote_apks = []
                for apk_path in apk_files:
                    filename = os.path.basename(apk_path)
                    remote_path = f"{remote_temp}/{filename}"
                    success = await adb_client.push(serial, apk_path, remote_path)
                    if success:
                        remote_apks.append(remote_path)

                if not remote_apks:
                    logger.error(f"[APP_INSTALL] Failed to push any APK to device {device_id}")
                    return {"success": False, "error": "Failed to push APKs to device"}

                # install-multiple
                logger.info(f"[APP_INSTALL] Running install-multiple for {len(remote_apks)} APKs on {device_id}")
                cmd = ["install-multiple"]
                if reinstall:
                    cmd.append("-r")
                cmd.extend(remote_apks)

                exit_code, stdout, stderr = await adb_client._run_command(
                    cmd, timeout=300, device_serial=serial
                )
                success = exit_code == 0 and "Success" in stdout

                safe_remote_temp = sanitize_remote_path_for_shell(remote_temp)
                if safe_remote_temp:
                    await adb_client.shell(serial, f"rm -rf {safe_remote_temp}")

                if success:
                    logger.info(f"[APP_INSTALL] install-multiple success: {len(apk_files)} APKs installed on {device_id}")
                    return {"success": True, "installed": apk_files, "failed": []}
                else:
                    logger.error(f"[APP_INSTALL] install-multiple failed: {stdout or stderr}")
                    return {"success": False, "error": stdout or stderr, "installed": [], "failed": apk_files}

            else:
                # 单 APK: 直接用本地路径 adb install（adb install 需要宿主机本地路径）
                logger.info(f"[APP_INSTALL] Single APK, using local path for adb install: {temp_file}")
                serial = await self._get_serial(device_id)
                if not serial:
                    logger.error(f"[APP_INSTALL] ADB not connected for device {device_id}")
                    return {"success": False, "error": "ADB not connected"}

                adb_client = self._get_adb_client()
                success = await adb_client.install_app(serial, temp_file, reinstall)

                if success:
                    logger.info(f"[APP_INSTALL] Single APK install success: {file_name} on {device_id}")
                    return {"success": True, "installed": [file_name], "failed": []}
                else:
                    logger.error(f"[APP_INSTALL] Single APK install failed: {file_name} on {device_id}")
                    return {"success": False, "error": "adb install failed", "installed": [], "failed": [file_name]}

        except Exception as e:
            logger.error(f"[APP_INSTALL] Error: {e}", exc_info=True)
            return {"success": False, "error": str(e)}
        finally:
            if temp_file and os.path.exists(temp_file):
                try:
                    shutil.rmtree(os.path.dirname(temp_file), ignore_errors=True)
                except Exception:
                    pass

    async def uninstall_app(self, device_id: str, package_name: str) -> bool:
        safe_name = sanitize_package_name(package_name)
        if not safe_name:
            logger.warning(f"uninstall_app: invalid package_name rejected: {package_name!r}")
            return False
        serial = await self._get_serial(device_id)
        if not serial:
            return False
        adb_client = self._get_adb_client()
        return await adb_client.uninstall_app(serial, safe_name)

    async def list_packages(self, device_id: str) -> List[str]:
        """列出已安装应用包名"""
        serial = await self._get_serial(device_id)
        if not serial:
            return []
        adb_client = self._get_adb_client()
        return await adb_client.list_packages(serial)

    async def get_package_info(self, device_id: str, package_name: str) -> Dict[str, Any]:
        safe_name = sanitize_package_name(package_name)
        if not safe_name:
            return {"success": False, "error": f"Invalid package name: {package_name}"}

        serial = await self._get_serial(device_id)
        if not serial:
            return {"success": False, "error": "ADB not connected"}

        adb_client = self._get_adb_client()
        try:
            exit_code, stdout = await adb_client.shell(
                serial, f"dumpsys package {safe_name}", timeout=10
            )
            if exit_code != 0:
                return {"success": False, "error": f"Package not found: {package_name}"}

            info = {"package_name": package_name, "raw": stdout}
            for line in stdout.split("\n"):
                if "versionName=" in line:
                    info["version"] = line.split("versionName=")[1].strip()
                if "versionCode=" in line:
                    info["version_code"] = line.split("versionCode=")[1].strip().split(" ")[0]

            return {"success": True, **info}
        except Exception as e:
            logger.error(f"get_package_info error: {e}")
            return {"success": False, "error": str(e)}
