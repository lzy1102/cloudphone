"""
ADB 客户端封装
提供 Android 设备的 ADB 命令交互
"""
import asyncio
import re
import shutil
from typing import Any, Dict, List, Optional, Tuple
from dataclasses import dataclass
from enum import Enum

from loguru import logger


class DeviceState(str, Enum):
    """设备状态"""
    OFFLINE = "offline"
    DEVICE = "device"
    UNAUTHORIZED = "unauthorized"
    BOOTLOADER = "bootloader"
    UNKNOWN = "unknown"


@dataclass
class DeviceInfo:
    """设备信息"""
    serial: str
    state: DeviceState
    model: Optional[str] = None
    product: Optional[str] = None
    device: Optional[str] = None
    transport_id: Optional[int] = None


@dataclass
class ScreenInfo:
    """屏幕信息"""
    width: int
    height: int
    density: int
    fps: int = 60


@dataclass
class InputEvent:
    """输入事件"""
    device: str
    type: str
    code: str
    value: int


class ADBClient:
    """ADB 客户端"""

    def __init__(self, adb_path: str = "adb", default_timeout: int = 30):
        """
        初始化 ADB 客户端

        Args:
            adb_path: ADB 可执行文件路径
            default_timeout: 默认超时时间（秒）
        """
        self.adb_path = adb_path
        self.default_timeout = default_timeout
        self._available: Optional[bool] = None

    async def _run_command(
        self,
        args: List[str],
        timeout: Optional[int] = None,
        device_serial: Optional[str] = None,
    ) -> Tuple[int, str, str]:
        """
        执行 ADB 命令

        Args:
            args: 命令参数
            timeout: 超时时间
            device_serial: 设备序列号

        Returns:
            (exit_code, stdout, stderr)
        """
        if timeout is None:
            timeout = self.default_timeout

        # 构建完整命令
        cmd = [self.adb_path]
        if device_serial:
            cmd.extend(["-s", device_serial])
        cmd.extend(args)

        logger.debug(f"Running ADB command: {' '.join(cmd)}")

        try:
            process = await asyncio.create_subprocess_exec(
                *cmd,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )

            stdout, stderr = await asyncio.wait_for(
                process.communicate(),
                timeout=timeout
            )

            return (
                process.returncode or 0,
                stdout.decode('utf-8', errors='replace'),
                stderr.decode('utf-8', errors='replace')
            )
        except asyncio.TimeoutError:
            process.kill()
            raise TimeoutError(f"ADB command timed out: {' '.join(cmd)}")
        except FileNotFoundError:
            raise RuntimeError(f"ADB not found: {self.adb_path}")

    async def is_available(self) -> bool:
        """检查 ADB 是否可用"""
        if self._available is not None:
            return self._available

        try:
            # 检查 adb 是否在 PATH 中
            if not shutil.which(self.adb_path):
                self._available = False
                return False

            exit_code, _, _ = await self._run_command(["version"], timeout=5)
            self._available = exit_code == 0
        except Exception as e:
            logger.warning(f"ADB not available: {e}")
            self._available = False

        return self._available

    async def connect(self, host: str, port: int = 5555) -> bool:
        """
        连接到远程设备

        Args:
            host: 设备主机
            port: ADB 端口

        Returns:
            是否成功
        """
        try:
            exit_code, stdout, stderr = await self._run_command(
                ["connect", f"{host}:{port}"],
                timeout=10
            )

            if exit_code == 0 and "connected" in stdout.lower():
                logger.info(f"Connected to {host}:{port}")
                return True
            else:
                logger.warning(f"Failed to connect: {stdout or stderr}")
                return False
        except Exception as e:
            logger.error(f"Connect error: {e}")
            return False

    async def disconnect(self, host: str, port: int = 5555) -> bool:
        """断开与远程设备的连接"""
        try:
            await self._run_command(
                ["disconnect", f"{host}:{port}"],
                timeout=10
            )
            return True
        except Exception as e:
            logger.error(f"Disconnect error: {e}")
            return False

    async def devices(self) -> List[DeviceInfo]:
        """列出已连接的设备"""
        try:
            exit_code, stdout, _ = await self._run_command(
                ["devices", "-l"],
                timeout=10
            )

            if exit_code != 0:
                return []

            devices = []
            lines = stdout.strip().split('\n')[1:]  # 跳过标题行

            for line in lines:
                if not line.strip():
                    continue

                parts = line.split()
                if len(parts) < 2:
                    continue

                serial = parts[0]
                state_str = parts[1]

                state_map = {
                    "device": DeviceState.DEVICE,
                    "offline": DeviceState.OFFLINE,
                    "unauthorized": DeviceState.UNAUTHORIZED,
                    "bootloader": DeviceState.BOOTLOADER,
                }
                state = state_map.get(state_str, DeviceState.UNKNOWN)

                # 解析额外信息
                info = {"serial": serial, "state": state}
                for part in parts[2:]:
                    if ":" in part:
                        key, value = part.split(":", 1)
                        info[key] = value

                devices.append(DeviceInfo(
                    serial=serial,
                    state=state,
                    model=info.get("model"),
                    product=info.get("product"),
                    device=info.get("device"),
                    transport_id=int(info.get("transport_id", 0)) or None,
                ))

            return devices
        except Exception as e:
            logger.error(f"List devices error: {e}")
            return []

    async def shell(
        self,
        device_serial: str,
        command: str,
        timeout: Optional[int] = None,
    ) -> Tuple[int, str]:
        """
        在设备上执行 shell 命令

        Args:
            device_serial: 设备序列号
            command: Shell 命令
            timeout: 超时时间

        Returns:
            (exit_code, output)
        """
        exit_code, stdout, stderr = await self._run_command(
            ["shell", command],
            timeout=timeout,
            device_serial=device_serial,
        )
        return exit_code, stdout

    async def push(
        self,
        device_serial: str,
        local_path: str,
        remote_path: str,
    ) -> bool:
        """推送文件到设备"""
        try:
            exit_code, _, stderr = await self._run_command(
                ["push", local_path, remote_path],
                timeout=300,  # 5分钟
                device_serial=device_serial,
            )
            return exit_code == 0
        except Exception as e:
            logger.error(f"Push error: {e}")
            return False

    async def pull(
        self,
        device_serial: str,
        remote_path: str,
        local_path: str,
    ) -> bool:
        """从设备拉取文件"""
        try:
            exit_code, _, stderr = await self._run_command(
                ["pull", remote_path, local_path],
                timeout=300,  # 5分钟
                device_serial=device_serial,
            )
            return exit_code == 0
        except Exception as e:
            logger.error(f"Pull error: {e}")
            return False

    async def get_screen_info(self, device_serial: str) -> Optional[ScreenInfo]:
        """获取屏幕信息"""
        try:
            # 获取分辨率
            _, output = await self.shell(
                device_serial,
                "wm size",
                timeout=10
            )
            match = re.search(r"(\d+)x(\d+)", output)
            if match:
                width = int(match.group(1))
                height = int(match.group(2))
            else:
                return None

            # 获取密度
            _, output = await self.shell(
                device_serial,
                "wm density",
                timeout=10
            )
            match = re.search(r"(\d+)", output)
            density = int(match.group(1)) if match else 320

            return ScreenInfo(
                width=width,
                height=height,
                density=density,
            )
        except Exception as e:
            logger.error(f"Get screen info error: {e}")
            return None

    async def screencap(self, device_serial: str) -> Optional[bytes]:
        """截取屏幕"""
        try:
            if ":" in device_serial:
                parts = device_serial.rsplit(":", 1)
                if len(parts) == 2:
                    await self.connect(parts[0], int(parts[1]))

            cmd = [self.adb_path, "-s", device_serial, "exec-out", "screencap", "-p"]

            process = await asyncio.create_subprocess_exec(
                *cmd,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )

            stdout, _ = await asyncio.wait_for(
                process.communicate(),
                timeout=30
            )

            if process.returncode == 0:
                return stdout
            return None
        except Exception as e:
            logger.error(f"Screencap error: {e}")
            return None

    # ========== 输入控制 ==========

    async def tap(self, device_serial: str, x: int, y: int) -> bool:
        """点击屏幕"""
        try:
            exit_code, _ = await self.shell(
                device_serial,
                f"input tap {x} {y}",
                timeout=5
            )
            return exit_code == 0
        except Exception as e:
            logger.error(f"Tap error: {e}")
            return False

    async def swipe(
        self,
        device_serial: str,
        x1: int,
        y1: int,
        x2: int,
        y2: int,
        duration_ms: int = 300,
    ) -> bool:
        """滑动屏幕"""
        try:
            exit_code, _ = await self.shell(
                device_serial,
                f"input swipe {x1} {y1} {x2} {y2} {duration_ms}",
                timeout=5
            )
            return exit_code == 0
        except Exception as e:
            logger.error(f"Swipe error: {e}")
            return False

    async def long_press(
        self,
        device_serial: str,
        x: int,
        y: int,
        duration_ms: int = 1000,
    ) -> bool:
        """长按屏幕"""
        try:
            exit_code, _ = await self.shell(
                device_serial,
                f"input swipe {x} {y} {x} {y} {duration_ms}",
                timeout=5
            )
            return exit_code == 0
        except Exception as e:
            logger.error(f"Long press error: {e}")
            return False

    async def input_text(self, device_serial: str, text: str) -> bool:
        """输入文本"""
        try:
            # 转义特殊字符
            escaped = text.replace(" ", "%s").replace("&", "\\&")
            exit_code, _ = await self.shell(
                device_serial,
                f"input text {escaped}",
                timeout=10
            )
            return exit_code == 0
        except Exception as e:
            logger.error(f"Input text error: {e}")
            return False

    async def key_event(self, device_serial: str, keycode: int) -> bool:
        """发送按键事件"""
        try:
            exit_code, _ = await self.shell(
                device_serial,
                f"input keyevent {keycode}",
                timeout=5
            )
            return exit_code == 0
        except Exception as e:
            logger.error(f"Key event error: {e}")
            return False

    # 常用按键
    async def press_home(self, device_serial: str) -> bool:
        """按 HOME 键"""
        return await self.key_event(device_serial, 3)

    async def press_back(self, device_serial: str) -> bool:
        """按 BACK 键"""
        return await self.key_event(device_serial, 4)

    async def press_menu(self, device_serial: str) -> bool:
        """按 MENU 键"""
        return await self.key_event(device_serial, 82)

    async def press_power(self, device_serial: str) -> bool:
        """按电源键"""
        return await self.key_event(device_serial, 26)

    async def press_volume_up(self, device_serial: str) -> bool:
        """音量加"""
        return await self.key_event(device_serial, 24)

    async def press_volume_down(self, device_serial: str) -> bool:
        """音量减"""
        return await self.key_event(device_serial, 25)

    # ========== 应用管理 ==========

    async def install_app(
        self,
        device_serial: str,
        apk_path: str,
        reinstall: bool = False,
    ) -> bool:
        """安装应用"""
        try:
            args = ["install"]
            if reinstall:
                args.append("-r")
            args.append(apk_path)

            logger.info(f"[ADB_INSTALL] Starting install: {apk_path}, serial: {device_serial}, reinstall: {reinstall}")
            exit_code, stdout, stderr = await self._run_command(
                args,
                timeout=300,
                device_serial=device_serial,
            )

            logger.info(f"[ADB_INSTALL] exit_code: {exit_code}")
            logger.info(f"[ADB_INSTALL] stdout: {stdout[:500] if stdout else 'empty'}")
            logger.info(f"[ADB_INSTALL] stderr: {stderr[:500] if stderr else 'empty'}")

            if exit_code == 0 and "Success" in stdout:
                logger.info(f"[ADB_INSTALL] App installed successfully: {apk_path}")
                return True
            else:
                error_msg = stderr or stdout or f"exit_code={exit_code}"
                logger.error(f"[ADB_INSTALL] Install failed: {error_msg}")
                return False
        except Exception as e:
            logger.error(f"[ADB_INSTALL] Install error: {e}", exc_info=True)
            return False

    async def uninstall_app(
        self,
        device_serial: str,
        package_name: str,
    ) -> bool:
        """卸载应用"""
        try:
            exit_code, stdout, _ = await self._run_command(
                ["uninstall", package_name],
                timeout=60,
                device_serial=device_serial,
            )
            return exit_code == 0 and "Success" in stdout
        except Exception as e:
            logger.error(f"Uninstall error: {e}")
            return False

    async def start_app(
        self,
        device_serial: str,
        package_name: str,
        activity: Optional[str] = None,
    ) -> bool:
        """启动应用"""
        try:
            if activity:
                cmd = f"am start -n {package_name}/{activity}"
            else:
                cmd = f"monkey -p {package_name} -c android.intent.category.LAUNCHER 1"

            exit_code, _ = await self.shell(
                device_serial,
                cmd,
                timeout=10
            )
            return exit_code == 0
        except Exception as e:
            logger.error(f"Start app error: {e}")
            return False

    async def stop_app(self, device_serial: str, package_name: str) -> bool:
        """强制停止应用"""
        try:
            exit_code, _ = await self.shell(
                device_serial,
                f"am force-stop {package_name}",
                timeout=10
            )
            return exit_code == 0
        except Exception as e:
            logger.error(f"Stop app error: {e}")
            return False

    async def list_packages(self, device_serial: str) -> List[str]:
        """列出已安装的包"""
        try:
            _, output = await self.shell(
                device_serial,
                "pm list packages",
                timeout=30
            )
            packages = []
            for line in output.strip().split('\n'):
                if line.startswith("package:"):
                    packages.append(line[8:])
            return packages
        except Exception as e:
            logger.error(f"List packages error: {e}")
            return []

    # ========== 设备控制 ==========

    async def reboot(self, device_serial: str, mode: str = "normal") -> bool:
        """
        重启设备

        Args:
            device_serial: 设备序列号
            mode: 重启模式 (normal, bootloader, recovery)
        """
        try:
            if mode == "normal":
                cmd = "reboot"
            elif mode == "bootloader":
                cmd = "reboot bootloader"
            elif mode == "recovery":
                cmd = "reboot recovery"
            else:
                cmd = "reboot"

            exit_code, _ = await self.shell(
                device_serial,
                cmd,
                timeout=10
            )
            return exit_code == 0
        except Exception as e:
            logger.error(f"Reboot error: {e}")
            return False

    # ========== 备份恢复 ==========

    async def backup(
        self,
        device_serial: str,
        packages: Optional[List[str]] = None,
        include_apk: bool = False,
        include_shared: bool = False,
        include_all: bool = True,
        timeout: int = 300,
    ) -> Optional[bytes]:
        """
        创建 Android 备份

        注意: adb backup 需要用户在设备上确认，对于 redroid 容器可能不适用
        对于 redroid，建议使用 backup_data_partition 方法

        Args:
            device_serial: 设备序列号
            packages: 要备份的包名列表 (None 表示所有)
            include_apk: 是否包含 APK
            include_shared: 是否包含共享存储
            include_all: 是否备份所有应用
            timeout: 超时时间

        Returns:
            备份数据 (bytes) 或 None
        """
        try:
            args = ["backup"]
            if include_all:
                args.append("-all")
            if include_apk:
                args.append("-apk")
            if include_shared:
                args.append("-shared")
            if packages:
                args.extend(packages)

            # adb backup 输出到 stdout
            cmd = [self.adb_path, "-s", device_serial] + args

            logger.info(f"Starting ADB backup: {' '.join(args)}")

            process = await asyncio.create_subprocess_exec(
                *cmd,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
                stdin=asyncio.subprocess.PIPE,
            )

            # 发送空输入以尝试自动确认 (某些设备可能需要)
            stdout, stderr = await asyncio.wait_for(
                process.communicate(input=b"\n"),
                timeout=timeout
            )

            if process.returncode == 0 and stdout:
                logger.info(f"Backup completed, size: {len(stdout)} bytes")
                return stdout
            else:
                logger.warning(f"Backup failed or empty: {stderr.decode() if stderr else 'No output'}")
                return None
        except asyncio.TimeoutError:
            logger.error("Backup timed out")
            return None
        except Exception as e:
            logger.error(f"Backup error: {e}")
            return None

    async def backup_data_partition(
        self,
        device_serial: str,
        timeout: int = 600,
    ) -> Optional[bytes]:
        """
        备份 /data 分区 (适用于 root 设备或 redroid 容器)

        通过 tar 命令打包 /data 目录，返回 gzip 压缩的数据

        Args:
            device_serial: 设备序列号
            timeout: 超时时间

        Returns:
            备份数据 (bytes) 或 None
        """
        try:
            # 使用 tar 打包 /data 目录并通过 stdout 输出
            # 排除一些不必要的目录以减小备份大小
            tar_cmd = (
                "cd /data && "
                "tar czf - "
                "--exclude='*.log' "
                "--exclude='*.tmp' "
                "--exclude='dalvik-cache/*' "
                "--exclude='cache/*' "
                "--exclude='app_cache/*' "
                "data/ system/users/ system/packages.xml 2>/dev/null"
            )

            cmd = [self.adb_path, "-s", device_serial, "exec-out", "sh", "-c", tar_cmd]

            logger.info(f"Starting data partition backup for {device_serial}")

            process = await asyncio.create_subprocess_exec(
                *cmd,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )

            stdout, stderr = await asyncio.wait_for(
                process.communicate(),
                timeout=timeout
            )

            if process.returncode == 0 and stdout:
                logger.info(f"Data backup completed, size: {len(stdout)} bytes")
                return stdout
            else:
                err_msg = stderr.decode() if stderr else "Unknown error"
                logger.warning(f"Data backup failed: {err_msg}")
                # 尝试更简单的备份方式
                return await self._backup_simple(device_serial, timeout)
        except asyncio.TimeoutError:
            logger.error("Data backup timed out")
            return None
        except Exception as e:
            logger.error(f"Data backup error: {e}")
            return None

    async def _backup_simple(
        self,
        device_serial: str,
        timeout: int = 600,
    ) -> Optional[bytes]:
        """
        简单备份方式 - 备份关键数据

        Args:
            device_serial: 设备序列号
            timeout: 超时时间

        Returns:
            备份数据 (bytes) 或 None
        """
        try:
            # 备份应用数据目录
            tar_cmd = "tar czf - /data/data 2>/dev/null"

            cmd = [self.adb_path, "-s", device_serial, "exec-out", "sh", "-c", tar_cmd]

            logger.info(f"Starting simple backup for {device_serial}")

            process = await asyncio.create_subprocess_exec(
                *cmd,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )

            stdout, _ = await asyncio.wait_for(
                process.communicate(),
                timeout=timeout
            )

            if stdout:
                logger.info(f"Simple backup completed, size: {len(stdout)} bytes")
                return stdout
            return None
        except Exception as e:
            logger.error(f"Simple backup error: {e}")
            return None

    async def restore(
        self,
        device_serial: str,
        backup_data: bytes,
        timeout: int = 300,
    ) -> bool:
        """
        恢复 Android 备份 (标准 adb restore)

        Args:
            device_serial: 设备序列号
            backup_data: 备份数据
            timeout: 超时时间

        Returns:
            是否成功
        """
        try:
            # adb restore 从 stdin 读取备份数据
            cmd = [self.adb_path, "-s", device_serial, "restore"]

            logger.info(f"Starting ADB restore for {device_serial}")

            process = await asyncio.create_subprocess_exec(
                *cmd,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
                stdin=asyncio.subprocess.PIPE,
            )

            stdout, stderr = await asyncio.wait_for(
                process.communicate(input=backup_data),
                timeout=timeout
            )

            if process.returncode == 0:
                logger.info(f"Restore completed for {device_serial}")
                return True
            else:
                logger.error(f"Restore failed: {stderr.decode() if stderr else 'Unknown error'}")
                return False
        except asyncio.TimeoutError:
            logger.error("Restore timed out")
            return False
        except Exception as e:
            logger.error(f"Restore error: {e}")
            return False

    async def restore_data_partition(
        self,
        device_serial: str,
        backup_data: bytes,
        timeout: int = 600,
    ) -> bool:
        """
        恢复 /data 分区数据 (适用于 root 设备或 redroid 容器)

        Args:
            device_serial: 设备序列号
            backup_data: 备份数据 (tar.gz 格式)
            timeout: 超时时间

        Returns:
            是否成功
        """
        try:
            # 使用 tar 解压数据到 /data
            tar_cmd = "cd / && tar xzf - 2>/dev/null"

            cmd = [self.adb_path, "-s", device_serial, "exec-out", "sh", "-c", tar_cmd]

            # 注意: 这里需要用 exec-in 或 shell 来写入数据
            # 实际上应该用 shell 命令配合 stdin
            shell_cmd = [self.adb_path, "-s", device_serial, "shell", "cd / && tar xzf -"]

            logger.info(f"Starting data partition restore for {device_serial}")

            process = await asyncio.create_subprocess_exec(
                *shell_cmd,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
                stdin=asyncio.subprocess.PIPE,
            )

            stdout, stderr = await asyncio.wait_for(
                process.communicate(input=backup_data),
                timeout=timeout
            )

            if process.returncode == 0:
                logger.info(f"Data restore completed for {device_serial}")
                return True
            else:
                logger.error(f"Data restore failed: {stderr.decode() if stderr else 'Unknown error'}")
                return False
        except asyncio.TimeoutError:
            logger.error("Data restore timed out")
            return False
        except Exception as e:
            logger.error(f"Data restore error: {e}")
            return False


# 单例实例
_adb_client: Optional[ADBClient] = None


def get_adb_client() -> ADBClient:
    """获取 ADB 客户端单例"""
    global _adb_client
    if _adb_client is None:
        _adb_client = ADBClient()
    return _adb_client
