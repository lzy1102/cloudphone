"""
Scrcpy 屏幕捕获模块
使用 scrcpy 进行 Android 设备屏幕捕获和控制
支持控制通道用于发送输入事件
"""
import asyncio
import subprocess
import struct
import socket
from typing import Optional, Callable, Any
from dataclasses import dataclass
from enum import Enum

from loguru import logger

from stream.scrcpy_control import (
    ScrcpyControlProtocol,
    ControlMessage,
    KeyEventAction,
    TouchAction,
    AndroidKeyCode,
    MetaState,
)


class ScrcpyCodec(str, Enum):
    """视频编码格式"""
    H264 = "h264"
    H265 = "h265"


@dataclass
class VideoFrame:
    """视频帧"""
    data: bytes
    width: int
    height: int
    codec: ScrcpyCodec
    pts: int  # Presentation timestamp
    is_keyframe: bool = False


@dataclass
class ScrcpyConfig:
    """Scrcpy 配置 - 优化低延迟版本"""
    max_size: int = 720  # 优化: 1080 -> 720 (减少数据量)
    bit_rate: int = 2_000_000  # 优化: 4Mbps -> 2Mbps (减少传输延迟)
    max_fps: int = 60  # 优化: 30 -> 60 (更流畅)
    codec: ScrcpyCodec = ScrcpyCodec.H264
    crop: Optional[str] = None  # "width:height:x:y"
    lock_video_orientation: Optional[int] = None  # 0-3
    control: bool = True  # 启用控制通道

    # 新增低延迟优化参数
    profile: str = "baseline"  # H.264 profile (baseline 最快)
    level: str = "3.1"  # H.264 level
    i_frame_interval: int = 15  # 关键帧间隔 (优化: 60 -> 15)


class ScrcpyClient:
    """
    Scrcpy 客户端
    通过 scrcpy server 获取设备屏幕流并发送控制命令
    """

    # Scrcpy server 默认端口
    DEFAULT_PORT = 27183
    SOCKET_NAME = "scrcpy"

    def __init__(
        self,
        adb_path: str = "adb",
        scrcpy_server_path: str = "/usr/local/share/scrcpy/scrcpy-server.jar",
        config: Optional[ScrcpyConfig] = None,
    ):
        """
        初始化 Scrcpy 客户端

        Args:
            adb_path: ADB 可执行文件路径
            scrcpy_server_path: scrcpy server 文件路径
            config: 配置选项
        """
        self.adb_path = adb_path
        self.scrcpy_server_path = scrcpy_server_path
        self.config = config or ScrcpyConfig()

        self._process: Optional[subprocess.Popen] = None
        self._video_socket: Optional[socket.socket] = None  # 视频流 socket
        self._control_socket: Optional[socket.socket] = None  # 控制命令 socket
        self._running = False
        self._frame_callback: Optional[Callable[[VideoFrame], Any]] = None

        # 控制协议
        self._control_protocol: Optional[ScrcpyControlProtocol] = None
        self._control_lock = asyncio.Lock()

        # 设备屏幕尺寸 (从设备元数据获取)
        self._device_width = 1080
        self._device_height = 1920

    async def _ensure_device_online(self, device_serial: str, max_retries: int = 3) -> bool:
        """
        确保设备在线，如果离线则尝试重连

        Args:
            device_serial: 设备序列号
            max_retries: 最大重试次数

        Returns:
            设备是否在线
        """
        for attempt in range(max_retries):
            try:
                # 检查设备状态
                cmd = [self.adb_path, "-s", device_serial, "get-state"]
                process = await asyncio.create_subprocess_exec(
                    *cmd,
                    stdout=asyncio.subprocess.PIPE,
                    stderr=asyncio.subprocess.PIPE,
                )
                stdout, stderr = await process.communicate()
                state = stdout.decode().strip()

                if state == "device":
                    logger.info(f"[SCRCPY_ADB] ✓ 设备 {device_serial} 在线")
                    return True

                logger.warning(f"[SCRCPY_ADB] 设备状态: {state}, 尝试重连 ({attempt + 1}/{max_retries})...")

                # 断开连接
                cmd = [self.adb_path, "-s", device_serial, "disconnect"]
                process = await asyncio.create_subprocess_exec(
                    *cmd,
                    stdout=asyncio.subprocess.PIPE,
                    stderr=asyncio.subprocess.PIPE,
                )
                await process.communicate()

                # 重新连接
                if ":" in device_serial:
                    # 网络设备 (host:port)
                    cmd = [self.adb_path, "connect", device_serial]
                    process = await asyncio.create_subprocess_exec(
                        *cmd,
                        stdout=asyncio.subprocess.PIPE,
                        stderr=asyncio.subprocess.PIPE,
                    )
                    stdout, stderr = await process.communicate()
                    logger.info(f"[SCRCPY_ADB] 重新连接: {stdout.decode().strip()}")

                await asyncio.sleep(1)

            except Exception as e:
                logger.error(f"[SCRCPY_ADB] 检查设备状态失败: {e}")

        return False

    async def start(
        self,
        device_serial: str,
        frame_callback: Callable[[VideoFrame], Any],
        local_port: Optional[int] = None,
    ) -> bool:
        """
        启动屏幕捕获

        Args:
            device_serial: 设备序列号
            frame_callback: 视频帧回调函数
            local_port: 本地端口（用于端口转发）

        Returns:
            是否成功启动
        """
        if self._running:
            logger.warning("Scrcpy already running")
            return True

        self._frame_callback = frame_callback
        local_port = local_port or self.DEFAULT_PORT
        logger.info(f"[SCRCPY] start() called with device_serial={device_serial}, local_port={local_port}")

        try:
            # 0. 确保设备在线
            logger.info(f"[SCRCPY] 检查设备连接状态...")
            if not await self._ensure_device_online(device_serial):
                logger.error(f"[SCRCPY] ✗ 设备 {device_serial} 无法连接")
                return False

            # 1. 推送 scrcpy server 到设备
            logger.info(f"[SCRCPY] 推送 scrcpy server...")
            await self._push_server(device_serial)

            # 2. 设置端口转发
            logger.info(f"[SCRCPY] 设置端口转发 tcp:{local_port} -> localabstract:scrcpy")
            await self._setup_port_forward(device_serial, local_port)

            # 3. 启动 scrcpy server
            logger.info(f"[SCRCPY] 启动 scrcpy server...")
            await self._start_server(device_serial, local_port)

            self._running = True
            logger.info(f"Scrcpy started for device {device_serial}")
            return True

        except Exception as e:
            logger.error(f"Failed to start scrcpy: {e}")
            await self.stop(device_serial, local_port)
            return False

    async def _push_server(self, device_serial: str) -> None:
        """推送 scrcpy server 到设备"""
        cmd = [
            self.adb_path, "-s", device_serial,
            "push", self.scrcpy_server_path,
            "/data/local/tmp/scrcpy-server.jar"
        ]

        process = await asyncio.create_subprocess_exec(
            *cmd,
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )

        stdout, stderr = await process.communicate()

        if process.returncode != 0:
            # 可能已经存在，忽略错误
            logger.debug(f"Push server output: {stderr.decode()}")

    async def _setup_port_forward(self, device_serial: str, local_port: int) -> None:
        """设置端口转发"""
        cmd = [
            self.adb_path, "-s", device_serial,
            "forward", f"tcp:{local_port}",
            f"localabstract:{self.SOCKET_NAME}"
        ]

        logger.info(f"[SCRCPY_FORWARD] 执行: {' '.join(cmd)}")

        process = await asyncio.create_subprocess_exec(
            *cmd,
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )

        stdout, stderr = await process.communicate()

        if process.returncode != 0:
            logger.error(f"[SCRCPY_FORWARD] ✗ 失败: {stderr.decode()}")
            raise RuntimeError(f"Port forward failed: {stderr.decode()}")

        logger.info(f"[SCRCPY_FORWARD] ✓ 端口转发设置成功: tcp:{local_port} -> localabstract:{self.SOCKET_NAME}")

    async def _start_server(self, device_serial: str, local_port: int) -> None:
        """启动 scrcpy server 并开始接收视频流"""
        # 构建 server 命令参数
        server_args = self._build_server_args()

        # 在设备上启动 server
        cmd = [
            self.adb_path, "-s", device_serial,
            "shell",
            "CLASSPATH=/data/local/tmp/scrcpy-server.jar",
            "app_process", "/", "com.genymobile.scrcpy.Server",
            "2.4",  # scrcpy version
        ] + server_args

        self._process = await asyncio.create_subprocess_exec(
            *cmd,
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )

        # 等待 server 启动
        await asyncio.sleep(0.5)

        # 连接到视频 socket
        await self._connect_socket(local_port)

        # 如果启用控制通道，连接控制 socket
        # scrcpy 在启用控制时会在同一个端口上复用连接
        if self.config.control:
            await self._connect_control_socket(local_port)
            # 初始化控制协议
            self._control_protocol = ScrcpyControlProtocol(
                self._device_width, self._device_height
            )

        # 启动帧接收任务
        asyncio.create_task(self._receive_frames())

    def _build_server_args(self) -> list[str]:
        """构建 scrcpy server参数 (兼容 scrcpy 2.4+)"""
        args = [
            "log_level=info",
            f"max_size={self.config.max_size}",
            f"video_bit_rate={self.config.bit_rate}",  # 优化后: 2Mbps
            f"max_fps={self.config.max_fps}",  # 优化后: 60fps
            f"video_codec={self.config.codec.value}",
            "tunnel_forward=true",
            "send_device_meta=true",
            "send_frame_meta=true",
            "send_dummy_byte=true",
            "send_codec_meta=true",
            "audio=false",
            f"control={str(self.config.control).lower()}",
            "cleanup=true",
            "power_off_on_close=false",
            "clipboard_autosync=false",
            "downsize_on_error=true",
            # 低延迟优化参数
            "lock_video_orientation=0",  # 锁定方向减少编码开销
            "display_id=0",  # 使用主显示器
        ]

        # scrcpy 2.4+ 不直接支持关键帧间隔参数配置
        # 关键帧间隔由编码器自动控制 (通常为 15-30 帧)
        # 如需自定义，可考虑修改 scrcpy server 源码或使用不同版本
        logger.debug(f"[SCRCPY] 关键帧间隔: 自动 (约 {self.config.i_frame_interval} 帧)")

        if self.config.crop:
            args.append(f"crop={self.config.crop}")

        if self.config.lock_video_orientation is not None:
            args.append(f"lock_video_orientation={self.config.lock_video_orientation}")

        return args

    async def _connect_socket(self, local_port: int) -> None:
        """连接到 scrcpy socket (视频流)"""
        logger.info(f"[SCRCPY_SOCKET] 创建 socket 连接到 127.0.0.1:{local_port}")
        self._video_socket = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        self._video_socket.setblocking(False)

        # 异步连接
        loop = asyncio.get_event_loop()
        try:
            await asyncio.wait_for(
                loop.sock_connect(self._video_socket, ('127.0.0.1', local_port)),
                timeout=10.0
            )
            logger.info(f"[SCRCPY_SOCKET] ✓ 已连接到 scrcpy video socket: 127.0.0.1:{local_port}")
        except asyncio.TimeoutError:
            logger.error(f"[SCRCPY_SOCKET] ✗ 连接超时: 127.0.0.1:{local_port}")
            raise
        except Exception as e:
            logger.error(f"[SCRCPY_SOCKET] ✗ 连接失败: {e}")
            raise

    async def _connect_control_socket(self, local_port: int) -> None:
        """连接到 scrcpy 控制 socket"""
        if not self.config.control:
            logger.debug("Control channel disabled, skipping control socket")
            return

        self._control_socket = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        self._control_socket.setblocking(False)

        # 异步连接
        loop = asyncio.get_event_loop()
        await loop.sock_connect(self._control_socket, ('127.0.0.1', local_port))

        logger.debug(f"Connected to scrcpy control socket on port {local_port}")

    async def _receive_frames(self) -> None:
        """接收视频帧"""
        loop = asyncio.get_event_loop()
        buffer = b""

        try:
            logger.info(f"[SCRCPY_FRAME] 开始接收视频帧...")

            # 读取设备元数据 (72 bytes for scrcpy 2.4)
            # 格式: [name:64][width:4][height:4]
            logger.info(f"[SCRCPY_FRAME] 读取设备元数据 (72 bytes)...")
            device_meta = await self._recv_exact(72)
            if device_meta:
                # 调试：打印原始字节
                logger.info(f"[SCRCPY_FRAME] Raw device_meta hex: {device_meta.hex()}")
                logger.info(f"[SCRCPY_FRAME] device_meta length: {len(device_meta)}")

                # 解析设备名称 (64 bytes, 以 null 结尾)
                device_name = device_meta[:64].rstrip(b'\x00').decode('utf-8', errors='ignore')
                # 解析屏幕尺寸 (big-endian uint32)
                self._device_width = struct.unpack(">I", device_meta[64:68])[0]
                self._device_height = struct.unpack(">I", device_meta[68:72])[0]

                logger.info(f"[SCRCPY_FRAME] bytes[64:68] hex: {device_meta[64:68].hex()}")
                logger.info(f"[SCRCPY_FRAME] bytes[68:72] hex: {device_meta[68:72].hex() if len(device_meta) >= 72 else 'N/A'}")

                # 更新控制协议的屏幕尺寸
                if self._control_protocol:
                    self._control_protocol.update_screen_size(self._device_width, self._device_height)

                logger.info(f"[SCRCPY_FRAME] ✓ 设备元数据: name={device_name}, width={self._device_width}, height={self._device_height}")
            else:
                logger.error(f"[SCRCPY_FRAME] ✗ 无法读取设备元数据")
                return

            # 读取 dummy byte
            logger.info(f"[SCRCPY_FRAME] 读取 dummy byte...")
            dummy = await self._recv_exact(1)
            if dummy:
                logger.info(f"[SCRCPY_FRAME] ✓ dummy byte: {dummy.hex()}")
            else:
                logger.error(f"[SCRCPY_FRAME] ✗ 无法读取 dummy byte")
                return

            # 读取 codec meta (4 bytes)
            logger.info(f"[SCRCPY_FRAME] 读取 codec meta (4 bytes)...")
            codec_meta = await self._recv_exact(4)
            if codec_meta:
                codec_id = struct.unpack(">I", codec_meta)[0]
                codec = ScrcpyCodec.H265 if codec_id == 0x48457643 else ScrcpyCodec.H264
                logger.info(f"[SCRCPY_FRAME] ✓ Codec: {codec.value} (id=0x{codec_id:08X})")
            else:
                logger.error(f"[SCRCPY_FRAME] ✗ 无法读取 codec meta")
                return

            logger.info(f"[SCRCPY_FRAME] ✓ 开始接收视频帧循环...")

            frame_count = 0
            while self._running:
                # 读取帧头 (12 bytes: PTS + size)
                header = await self._recv_exact(12)
                if not header:
                    logger.warning(f"[SCRCPY_FRAME] 无法读取帧头，退出循环")
                    break

                # 调试：打印帧头原始字节
                if frame_count < 3:
                    logger.info(f"[SCRCPY_FRAME] Frame header hex: {header.hex()}")

                pts, size = struct.unpack(">QI", header)
                frame_count += 1

                if frame_count <= 5 or frame_count % 100 == 0:
                    logger.info(f"[SCRCPY_FRAME] 收到帧 #{frame_count}: pts={pts}, size={size}")

                # 读取帧数据
                frame_data = await self._recv_exact(size)
                if not frame_data:
                    logger.warning(f"[SCRCPY_FRAME] 无法读取帧数据，退出循环")
                    break

                # 解析帧元数据
                # 前4字节是帧格式，如果是0x00则是关键帧
                is_keyframe = len(frame_data) > 4 and frame_data[4] & 0x20 == 0

                if frame_count <= 5:
                    logger.info(f"[SCRCPY_FRAME] 帧 #{frame_count} 解析完成: is_keyframe={is_keyframe}, data_size={len(frame_data)}")

                # 创建视频帧
                frame = VideoFrame(
                    data=frame_data,
                    width=self._device_width,
                    height=self._device_height,
                    codec=self.config.codec,
                    pts=pts,
                    is_keyframe=is_keyframe,
                )

                # 调用回调
                if self._frame_callback:
                    try:
                        result = self._frame_callback(frame)
                        if asyncio.iscoroutine(result):
                            await result
                    except Exception as e:
                        logger.error(f"[SCRCPY_FRAME] 帧回调错误: {e}")

        except asyncio.CancelledError:
            pass
        except Exception as e:
            logger.error(f"Frame receive error: {e}")
        finally:
            self._running = False

    async def _recv_exact(self, size: int) -> Optional[bytes]:
        """精确接收指定大小的数据"""
        if not self._video_socket:
            return None

        loop = asyncio.get_event_loop()
        data = b""

        while len(data) < size:
            try:
                chunk = await loop.sock_recv(self._video_socket, size - len(data))
                if not chunk:
                    return None
                data += chunk
            except Exception as e:
                logger.error(f"Socket recv error: {e}")
                return None

        return data

    async def stop(
        self,
        device_serial: Optional[str] = None,
        local_port: Optional[int] = None,
    ) -> None:
        """停止屏幕捕获"""
        self._running = False

        # 关闭控制 socket
        if self._control_socket:
            try:
                self._control_socket.close()
            except Exception:
                pass
            self._control_socket = None

        # 关闭视频 socket
        if self._video_socket:
            try:
                self._video_socket.close()
            except Exception:
                pass
            self._video_socket = None

        # 终止进程
        if self._process:
            try:
                self._process.terminate()
                await asyncio.wait_for(self._process.wait(), timeout=5)
            except Exception:
                self._process.kill()
            self._process = None

        # 移除端口转发
        if device_serial and local_port:
            try:
                cmd = [
                    self.adb_path, "-s", device_serial,
                    "forward", "--remove", f"tcp:{local_port}"
                ]
                process = await asyncio.create_subprocess_exec(
                    *cmd,
                    stdout=asyncio.subprocess.PIPE,
                    stderr=asyncio.subprocess.PIPE,
                )
                await process.communicate()
            except Exception as e:
                logger.warning(f"Failed to remove port forward: {e}")

        logger.info("Scrcpy stopped")

    # ========== 控制消息发送方法 ==========

    async def send_control_message(self, message: ControlMessage) -> bool:
        """
        发送控制消息

        Args:
            message: 控制消息

        Returns:
            是否成功
        """
        if not self._control_socket:
            logger.warning("Control socket not connected")
            return False

        async with self._control_lock:
            try:
                loop = asyncio.get_event_loop()
                data = message.serialize()
                await loop.sock_sendall(self._control_socket, data)
                return True
            except Exception as e:
                logger.error(f"Failed to send control message: {e}")
                return False

    async def send_raw_control(self, data: bytes) -> bool:
        """
        发送原始控制数据

        Args:
            data: 原始字节数据

        Returns:
            是否成功
        """
        if not self._control_socket:
            logger.warning("Control socket not connected")
            return False

        async with self._control_lock:
            try:
                loop = asyncio.get_event_loop()
                await loop.sock_sendall(self._control_socket, data)
                return True
            except Exception as e:
                logger.error(f"Failed to send raw control data: {e}")
                return False

    # ========== 高级控制 API ==========

    async def send_keycode(
        self,
        keycode: int,
        action: KeyEventAction = KeyEventAction.DOWN,
        metastate: int = MetaState.NONE,
    ) -> bool:
        """
        发送按键码

        Args:
            keycode: Android 按键码
            action: 动作 (DOWN 或 UP)
            metastate: Meta 键状态

        Returns:
            是否成功
        """
        if not self._control_protocol:
            logger.warning("Control protocol not initialized")
            return False

        msg = self._control_protocol.create_keycode_message(keycode, action, metastate)
        return await self.send_control_message(msg)

    async def send_key_press(self, keycode: int, metastate: int = MetaState.NONE) -> bool:
        """
        发送按键按下和抬起

        Args:
            keycode: Android 按键码
            metastate: Meta 键状态

        Returns:
            是否成功
        """
        # 发送 DOWN
        if not await self.send_keycode(keycode, KeyEventAction.DOWN, metastate):
            return False

        # 发送 UP
        return await self.send_keycode(keycode, KeyEventAction.UP, metastate)

    async def send_text(self, text: str) -> bool:
        """
        发送文本

        Args:
            text: 要输入的文本

        Returns:
            是否成功
        """
        if not self._control_protocol:
            logger.warning("Control protocol not initialized")
            return False

        msg = self._control_protocol.create_text_message(text)
        return await self.send_control_message(msg)

    async def send_touch(
        self,
        x: int,
        y: int,
        action: TouchAction,
        pointer_id: int = 0,
        pressure: float = 1.0,
    ) -> bool:
        """
        发送触摸事件

        Args:
            x: X 坐标
            y: Y 坐标
            action: 动作 (DOWN, UP, MOVE)
            pointer_id: 指针 ID (多点触控)
            pressure: 压力值 (0.0-1.0)

        Returns:
            是否成功
        """
        if not self._control_protocol:
            logger.warning("Control protocol not initialized")
            return False

        # 更新屏幕尺寸
        self._control_protocol.update_screen_size(self._device_width, self._device_height)

        msg = self._control_protocol.create_touch_message(x, y, action, pointer_id, pressure)
        return await self.send_control_message(msg)

    async def send_tap(self, x: int, y: int) -> bool:
        """
        发送点击事件 (DOWN + UP)

        Args:
            x: X 坐标
            y: Y 坐标

        Returns:
            是否成功
        """
        # 发送 DOWN
        if not await self.send_touch(x, y, TouchAction.DOWN):
            return False

        # 短暂延迟
        await asyncio.sleep(0.01)

        # 发送 UP
        return await self.send_touch(x, y, TouchAction.UP)

    async def send_long_press(
        self,
        x: int,
        y: int,
        duration_ms: int = 500,
    ) -> bool:
        """
        发送长按事件

        Args:
            x: X 坐标
            y: Y 坐标
            duration_ms: 持续时间 (毫秒)

        Returns:
            是否成功
        """
        # 发送 DOWN
        if not await self.send_touch(x, y, TouchAction.DOWN):
            return False

        # 等待
        await asyncio.sleep(duration_ms / 1000)

        # 发送 UP
        return await self.send_touch(x, y, TouchAction.UP)

    async def send_swipe(
        self,
        start_x: int,
        start_y: int,
        end_x: int,
        end_y: int,
        duration_ms: int = 300,
    ) -> bool:
        """
        发送滑动事件

        Args:
            start_x: 起始 X 坐标
            start_y: 起始 Y 坐标
            end_x: 结束 X 坐标
            end_y: 结束 Y 坐标
            duration_ms: 持续时间 (毫秒)

        Returns:
            是否成功
        """
        # 计算 steps
        steps = max(2, duration_ms // 16)  # 约 60fps

        # 发送 DOWN
        if not await self.send_touch(start_x, start_y, TouchAction.DOWN):
            return False

        # 发送 MOVE 事件
        step_delay = duration_ms / 1000 / steps
        for i in range(1, steps + 1):
            progress = i / steps
            x = int(start_x + (end_x - start_x) * progress)
            y = int(start_y + (end_y - start_y) * progress)

            if not await self.send_touch(x, y, TouchAction.MOVE):
                return False

            await asyncio.sleep(step_delay)

        # 发送 UP
        return await self.send_touch(end_x, end_y, TouchAction.UP)

    async def send_scroll(
        self,
        x: int,
        y: int,
        dx: float,
        dy: float,
    ) -> bool:
        """
        发送滚动事件

        Args:
            x: X 坐标
            y: Y 坐标
            dx: 水平滚动距离
            dy: 垂直滚动距离

        Returns:
            是否成功
        """
        if not self._control_protocol:
            logger.warning("Control protocol not initialized")
            return False

        # 更新屏幕尺寸
        self._control_protocol.update_screen_size(self._device_width, self._device_height)

        msg = self._control_protocol.create_scroll_message(x, y, dx, dy)
        return await self.send_control_message(msg)

    async def send_back(self) -> bool:
        """发送返回键"""
        return await self.send_key_press(AndroidKeyCode.BACK)

    async def send_home(self) -> bool:
        """发送 Home 键"""
        return await self.send_key_press(AndroidKeyCode.HOME)

    async def send_menu(self) -> bool:
        """发送菜单键"""
        return await self.send_key_press(AndroidKeyCode.MENU)

    async def send_power(self) -> bool:
        """发送电源键"""
        return await self.send_key_press(AndroidKeyCode.POWER)

    async def send_volume_up(self) -> bool:
        """发送音量加键"""
        return await self.send_key_press(AndroidKeyCode.VOLUME_UP)

    async def send_volume_down(self) -> bool:
        """发送音量减键"""
        return await self.send_key_press(AndroidKeyCode.VOLUME_DOWN)

    async def send_app_switch(self) -> bool:
        """发送最近任务键"""
        return await self.send_key_press(AndroidKeyCode.APP_SWITCH)

    async def send_enter(self) -> bool:
        """发送回车键"""
        return await self.send_key_press(AndroidKeyCode.ENTER)

    async def send_delete(self) -> bool:
        """发送删除键"""
        return await self.send_key_press(AndroidKeyCode.DEL)

    # ========== 多点触控 API ==========

    async def send_multi_touch(
        self,
        points: list[tuple[int, int, int, float]],  # (x, y, pointer_id, pressure)
        action: TouchAction,
    ) -> bool:
        """
        发送多点触控事件

        Args:
            points: 触摸点列表 [(x, y, pointer_id, pressure), ...]
            action: 动作 (DOWN, UP, MOVE)

        Returns:
            是否成功
        """
        success = True
        for x, y, pointer_id, pressure in points:
            if not await self.send_touch(x, y, action, pointer_id, pressure):
                success = False
        return success

    async def send_pinch(
        self,
        center_x: int,
        center_y: int,
        start_distance: float,
        end_distance: float,
        duration_ms: int = 300,
    ) -> bool:
        """
        发送捏合手势 (缩放)

        Args:
            center_x: 中心 X 坐标
            center_y: 中心 Y 坐标
            start_distance: 起始距离
            end_distance: 结束距离
            duration_ms: 持续时间 (毫秒)

        Returns:
            是否成功
        """
        # 计算两个手指的起始位置
        # 手指1: 左上方向
        # 手指2: 右下方向
        angle1 = 0.75  # 约 135 度
        angle2 = -0.25  # 约 -45 度

        import math

        # 起始位置
        finger1_start_x = int(center_x + start_distance * math.cos(angle1 * math.pi))
        finger1_start_y = int(center_y + start_distance * math.sin(angle1 * math.pi))
        finger2_start_x = int(center_x + start_distance * math.cos(angle2 * math.pi))
        finger2_start_y = int(center_y + start_distance * math.sin(angle2 * math.pi))

        # 结束位置
        finger1_end_x = int(center_x + end_distance * math.cos(angle1 * math.pi))
        finger1_end_y = int(center_y + end_distance * math.sin(angle1 * math.pi))
        finger2_end_x = int(center_x + end_distance * math.cos(angle2 * math.pi))
        finger2_end_y = int(center_y + end_distance * math.sin(angle2 * math.pi))

        # 计算 steps
        steps = max(2, duration_ms // 16)
        step_delay = duration_ms / 1000 / steps

        # 发送两个手指的 DOWN
        if not await self.send_touch(finger1_start_x, finger1_start_y, TouchAction.DOWN, pointer_id=0):
            return False
        if not await self.send_touch(finger2_start_x, finger2_start_y, TouchAction.DOWN, pointer_id=1):
            # 回滚第一个手指
            await self.send_touch(finger1_start_x, finger1_start_y, TouchAction.UP, pointer_id=0)
            return False

        # 发送 MOVE 事件
        for i in range(1, steps + 1):
            progress = i / steps

            # 手指1位置
            f1_x = int(finger1_start_x + (finger1_end_x - finger1_start_x) * progress)
            f1_y = int(finger1_start_y + (finger1_end_y - finger1_start_y) * progress)

            # 手指2位置
            f2_x = int(finger2_start_x + (finger2_end_x - finger2_start_x) * progress)
            f2_y = int(finger2_start_y + (finger2_end_y - finger2_start_y) * progress)

            # 发送两个手指的 MOVE
            if not await self.send_touch(f1_x, f1_y, TouchAction.MOVE, pointer_id=0):
                return False
            if not await self.send_touch(f2_x, f2_y, TouchAction.MOVE, pointer_id=1):
                return False

            await asyncio.sleep(step_delay)

        # 发送两个手指的 UP
        if not await self.send_touch(finger1_end_x, finger1_end_y, TouchAction.UP, pointer_id=0):
            return False
        if not await self.send_touch(finger2_end_x, finger2_end_y, TouchAction.UP, pointer_id=1):
            return False

        return True

    @property
    def is_running(self) -> bool:
        """是否正在运行"""
        return self._running

    @property
    def has_control(self) -> bool:
        """是否有控制通道"""
        return self._control_socket is not None

    @property
    def screen_size(self) -> tuple[int, int]:
        """获取屏幕尺寸"""
        return (self._device_width, self._device_height)


class ScrcpyManager:
    """
    Scrcpy 管理器
    管理多个设备的屏幕捕获
    """

    # 默认端口基址
    DEFAULT_PORT = 27183

    def __init__(self, adb_path: str = "adb"):
        self.adb_path = adb_path
        self._clients: dict[str, ScrcpyClient] = {}
        self._lock = asyncio.Lock()

    async def start_capture(
        self,
        device_id: str,
        device_serial: str,
        frame_callback: Callable[[VideoFrame], Any],
        config: Optional[ScrcpyConfig] = None,
    ) -> bool:
        """
        启动设备屏幕捕获

        Args:
            device_id: 设备ID
            device_serial: 设备序列号（ADB）
            frame_callback: 帧回调
            config: 配置

        Returns:
            是否成功
        """
        async with self._lock:
            if device_id in self._clients:
                logger.warning(f"Capture already running for {device_id}")
                return True

            client = ScrcpyClient(
                adb_path=self.adb_path,
                config=config,
            )

            # 分配端口
            port = self.DEFAULT_PORT + hash(device_id) % 1000

            success = await client.start(device_serial, frame_callback, port)

            if success:
                self._clients[device_id] = client
            else:
                await client.stop(device_serial, port)

            return success

    async def stop_capture(self, device_id: str, device_serial: str) -> None:
        """停止设备屏幕捕获"""
        async with self._lock:
            client = self._clients.pop(device_id, None)
            if client:
                await client.stop(device_serial)

    async def stop_all(self) -> None:
        """停止所有捕获"""
        async with self._lock:
            for device_id, client in list(self._clients.items()):
                await client.stop()
            self._clients.clear()

    def is_capturing(self, device_id: str) -> bool:
        """检查设备是否正在捕获"""
        client = self._clients.get(device_id)
        return client is not None and client.is_running

    def get_client(self, device_id: str) -> Optional[ScrcpyClient]:
        """
        获取设备的 ScrcpyClient

        Args:
            device_id: 设备 ID

        Returns:
            ScrcpyClient 实例，如果不存在则返回 None
        """
        return self._clients.get(device_id)

    def has_control(self, device_id: str) -> bool:
        """检查设备是否有控制通道"""
        client = self._clients.get(device_id)
        return client is not None and client.has_control

    # ========== 控制代理方法 ==========

    async def send_tap(self, device_id: str, x: int, y: int) -> bool:
        """发送点击事件"""
        client = self._clients.get(device_id)
        if client:
            return await client.send_tap(x, y)
        return False

    async def send_swipe(
        self,
        device_id: str,
        start_x: int,
        start_y: int,
        end_x: int,
        end_y: int,
        duration_ms: int = 300,
    ) -> bool:
        """发送滑动事件"""
        client = self._clients.get(device_id)
        if client:
            return await client.send_swipe(start_x, start_y, end_x, end_y, duration_ms)
        return False

    async def send_key_press(self, device_id: str, keycode: int) -> bool:
        """发送按键事件"""
        client = self._clients.get(device_id)
        if client:
            return await client.send_key_press(keycode)
        return False

    async def send_text(self, device_id: str, text: str) -> bool:
        """发送文本"""
        client = self._clients.get(device_id)
        if client:
            return await client.send_text(text)
        return False

    async def send_long_press(
        self,
        device_id: str,
        x: int,
        y: int,
        duration_ms: int = 500,
    ) -> bool:
        """发送长按事件"""
        client = self._clients.get(device_id)
        if client:
            return await client.send_long_press(x, y, duration_ms)
        return False

    async def send_scroll(
        self,
        device_id: str,
        x: int,
        y: int,
        dx: float,
        dy: float,
    ) -> bool:
        """发送滚动事件"""
        client = self._clients.get(device_id)
        if client:
            return await client.send_scroll(x, y, dx, dy)
        return False

    async def send_pinch(
        self,
        device_id: str,
        center_x: int,
        center_y: int,
        start_distance: float,
        end_distance: float,
        duration_ms: int = 300,
    ) -> bool:
        """发送捏合手势"""
        client = self._clients.get(device_id)
        if client:
            return await client.send_pinch(
                center_x, center_y, start_distance, end_distance, duration_ms
            )
        return False


# 单例
_scrcpy_manager: Optional[ScrcpyManager] = None


def get_scrcpy_manager() -> ScrcpyManager:
    """获取 Scrcpy 管理器单例"""
    global _scrcpy_manager
    if _scrcpy_manager is None:
        _scrcpy_manager = ScrcpyManager()
    return _scrcpy_manager
