"""
Scrcpy 屏幕捕获模块
使用 scrcpy 进行 Android 设备屏幕捕获和控制
支持控制通道用于发送输入事件
"""
import asyncio
import subprocess
import struct
import socket
import time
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


# scrcpy standalone server 协议常量
# Codec ID: 4 字节 big-endian uint32, ASCII 字符串打包
# "h264" -> 0x68323634, "h265" -> 0x68323635
CODEC_ID_H264 = 0x68323634
CODEC_ID_H265 = 0x68323635
CODEC_ID_MAP = {CODEC_ID_H264: ScrcpyCodec.H264, CODEC_ID_H265: ScrcpyCodec.H265}

# 帧头 pts_and_flags 中的标志位 (8 bytes big-endian int64)
PACKET_FLAG_CONFIG = 1 << 63       # 0x8000000000000000 — 编码器配置 (SPS/PPS)
PACKET_FLAG_KEY_FRAME = 1 << 62    # 0x4000000000000000 — 关键帧 (IDR)
PTS_MASK = 0x3FFFFFFFFFFFFFFF       # 低 62 位 = PTS (微秒)


@dataclass
class VideoFrame:
    """视频帧"""
    data: bytes
    width: int
    height: int
    codec: ScrcpyCodec
    pts: int  # Presentation timestamp (微秒)
    is_keyframe: bool = False
    is_config: bool = False  # 编码器配置帧 (SPS/PPS)


@dataclass
class ScrcpyConfig:
    """Scrcpy 配置 - 优化低延迟版本"""
    max_size: int = 720  # 优化: 1080 -> 720 (减少数据量)
    bit_rate: int = 2_000_000  # 优化: 4Mbps -> 2Mbps (减少传输延迟)
    max_fps: int = 30  # guest 模式下 hwcomposer VSYNC 稀疏，30fps 更稳定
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
        self._receive_task: Optional[asyncio.Task] = None  # 帧接收协程（stop时必须取消，否则卡住回调变僵尸）
        self._device_serial: Optional[str] = None  # 当前采集的设备，用于空闲鉴别
        self._frame_callback: Optional[Callable[[VideoFrame], Any]] = None
        self._sps_pps_data: Optional[bytes] = None  # SPS/PPS (Annex B) 缓存

        # 控制协议
        self._control_protocol: Optional[ScrcpyControlProtocol] = None
        self._control_lock = asyncio.Lock()

        # 启动完成事件 - 用于等待视频流就绪
        self._start_event = asyncio.Event()
        self._start_error: Optional[str] = None
        self._server_ready = False

        # 设备屏幕尺寸 (从设备元数据获取)
        self._device_width = 1080
        self._device_height = 1920

    def _reset_state(self) -> None:
        """重置所有状态，确保干净启动"""
        self._sps_pps_data = None  # 清理 SPS/PPS 缓存
        self._start_event.clear()
        self._start_error = None
        self._server_ready = False
        self._device_width = 1080
        self._device_height = 1920
        self._control_protocol = None
        # 残留的接收协程不能带到新一轮（否则两份回调并发推流）
        if self._receive_task is not None and not self._receive_task.done():
            self._receive_task.cancel()
        self._receive_task = None
        logger.debug("[SCRCPY] State reset for fresh start")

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

                if ":" in device_serial:
                    cmd = [self.adb_path, "connect", device_serial]
                    process = await asyncio.create_subprocess_exec(
                        *cmd,
                        stdout=asyncio.subprocess.PIPE,
                        stderr=asyncio.subprocess.PIPE,
                    )
                    stdout, stderr = await process.communicate()
                    logger.info(f"[SCRCPY_ADB] 重新连接: {stdout.decode().strip()}")
                else:
                    cmd = [self.adb_path, "-s", device_serial, "reconnect"]
                    process = await asyncio.create_subprocess_exec(
                        *cmd,
                        stdout=asyncio.subprocess.PIPE,
                        stderr=asyncio.subprocess.PIPE,
                    )
                    await process.communicate()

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

        # 重置状态，确保干净启动
        self._reset_state()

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
            self._device_serial = device_serial
            logger.info(f"Scrcpy started for device {device_serial}")
            return True

        except Exception as e:
            logger.error(f"Failed to start scrcpy: {e}")
            await self.stop(device_serial, local_port)
            return False

    async def _push_server(self, device_serial: str) -> None:
        """推送 scrcpy server 到设备，如果文件不存在则重新推送"""
        import os

        # 先检查设备上是否已有 scrcpy-server.jar
        check_cmd = [
            self.adb_path, "-s", device_serial,
            "shell", "ls -la /data/local/tmp/scrcpy-server.jar 2>/dev/null && echo EXISTS || echo MISSING"
        ]
        check_process = await asyncio.create_subprocess_exec(
            *check_cmd,
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )
        check_stdout, _ = await check_process.communicate()
        check_result = check_stdout.decode().strip()

        if "EXISTS" in check_result:
            logger.info(f"[SCRCPY_PUSH] 设备上已存在 scrcpy-server.jar，跳过推送")
            return

        logger.warning(f"[SCRCPY_PUSH] 设备上 scrcpy-server.jar 不存在，重新推送...")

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
            err_msg = stderr.decode().strip()
            logger.error(f"[SCRCPY_PUSH] ✗ 推送 scrcpy-server.jar 失败: {err_msg}")
            raise RuntimeError(f"Failed to push scrcpy-server.jar: {err_msg}")

        logger.info(f"[SCRCPY_PUSH] ✓ scrcpy-server.jar 已推送到 {device_serial}")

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
            "3.3.4",  # scrcpy version
        ] + server_args

        self._process = await asyncio.create_subprocess_exec(
            *cmd,
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )

        # 启动 stderr drain 任务，防止 pipe buffer 满导致 server 阻塞
        asyncio.create_task(self._drain_process_output())

        # 等待 server 启动完成 - 通过检查 _start_event
        # _drain_process_output 会读取 stdout 并检测 "Device:" 字符串
        logger.info("[SCRCPY] 等待 scrcpy server 启动完成...")

        # 设置一个 server 就绪检测任务
        async def wait_for_server_ready():
            while self._process and self._process.returncode is None:
                await asyncio.sleep(0.5)
                if self._server_ready:
                    return True
            return False

        self._server_ready = False
        server_ready = await asyncio.wait_for(wait_for_server_ready(), timeout=30.0)
        
        if not server_ready:
            if self._process and self._process.returncode is not None:
                logger.error(f"[SCRCPY] ✗ scrcpy server 进程已退出, returncode={self._process.returncode}")
                raise RuntimeError(f"scrcpy server 进程异常退出 (code={self._process.returncode})")
            logger.warning("[SCRCPY] 等待 server 就绪超时，继续尝试连接...")

        # 额外等待确保 socket 已准备好
        await asyncio.sleep(0.5)

        # 连接到视频 socket (带重试)
        max_retries = 3
        for attempt in range(max_retries):
            try:
                await self._connect_socket(local_port)
                break
            except Exception as e:
                if attempt < max_retries - 1:
                    logger.warning(f"[SCRCPY_SOCKET] 连接失败 ({attempt+1}/{max_retries}), 重试...: {e}")
                    await asyncio.sleep(1.0)
                else:
                    raise

        # 启动帧接收任务（内部会在读 dummy byte 后连接控制 socket）
        # 重置启动事件
        self._start_event.clear()
        self._start_error = None
        receive_task = asyncio.create_task(self._receive_frames(local_port))
        self._receive_task = receive_task

        # 等待视频流初始化完成（最多等待 10 秒）
        logger.info("[SCRCPY] 等待视频流初始化完成...")
        try:
            await asyncio.wait_for(self._start_event.wait(), timeout=10.0)
            if self._start_error:
                logger.error(f"[SCRCPY] ✗ 视频流初始化失败: {self._start_error}")
                raise RuntimeError(f"视频流初始化失败: {self._start_error}")
            logger.info("[SCRCPY] ✓ 视频流初始化完成")
        except asyncio.TimeoutError:
            logger.error("[SCRCPY] ✗ 等待视频流初始化超时")
            receive_task.cancel()
            self._receive_task = None
            raise RuntimeError("视频流初始化超时")

    def _build_server_args(self) -> list[str]:
        """构建 scrcpy server 参数 (scrcpy 3.3.4) - 针对 redroid 软件渲染优化

        video_codec_options: 传递给 Android MediaFormat 的参数
          - i-frame-interval: 关键帧间隔（秒），0=所有帧都是关键帧，
            确保User连接后立即获得可解码的帧（guest模式下帧率低，带宽可控）
          - repeat-previous-frame-after:long: 屏幕静止时重复上一帧的间隔（微秒），
            2秒=2000000us，解决 redroid guest 模式下 hwcomposer VSYNC 稀疏导致
            scrcpy 不发帧的问题
        """
        args = [
            "log_level=info",
            f"max_size={self.config.max_size}",
            f"video_bit_rate={self.config.bit_rate}",
            f"max_fps={self.config.max_fps}",
            f"video_codec={self.config.codec.value}",
            "video_codec_options=i-frame-interval=0,repeat-previous-frame-after:long=2000000",
            "tunnel_forward=true",
            "send_device_meta=true",
            "send_frame_meta=true",
            "send_dummy_byte=true",
            "audio=false",
            f"control={str(self.config.control).lower()}",
            "cleanup=false",
            "power_off_on_close=false",
            "clipboard_autosync=false",
            "downsize_on_error=true",
            "capture_orientation=0",
            "display_id=0",
        ]

        if self.config.crop:
            args.append(f"crop={self.config.crop}")

        if self.config.lock_video_orientation is not None:
            args.append(f"capture_orientation={self.config.lock_video_orientation}")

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

    async def _receive_frames(self, local_port: int = None) -> None:
        """
        接收视频帧 (scrcpy 3.3.4 standalone server 协议)

        视频 socket 字节布局:
          [Dummy byte: 1 byte, 0x00]
          [Device name: 64 bytes, null-padded UTF-8]
          [Codec ID: 4 bytes, big-endian uint32]  (h264=0x68323634, h265=0x68323635)
          [Width: 4 bytes, big-endian uint32]
          [Height: 4 bytes, big-endian uint32]
          [帧循环...]
            [pts_and_flags: 8 bytes, big-endian int64]
              bit 63 = config packet (SPS/PPS)
              bit 62 = key frame (IDR)
              bits 0-61 = PTS in microseconds
            [packet_size: 4 bytes, big-endian int32]
            [frame_data: packet_size bytes]
        """
        try:
            logger.info("[SCRCPY_FRAME] 开始接收视频帧 (scrcpy 3.3.4)...")

            # 1. 读取 dummy byte (1 byte, 仅在 tunnel_forward 模式下存在)
            dummy = await self._recv_exact(1)
            if not dummy:
                logger.error("[SCRCPY_FRAME] 无法读取 dummy byte")
                self._start_error = "无法读取 dummy byte"
                self._start_event.set()
                return
            if dummy[0] != 0x00:
                logger.warning(f"[SCRCPY_FRAME] dummy byte 非零: 0x{dummy[0]:02x}")

            # 在读 dummy byte 后、device name 前连接控制 socket
            # 这是 scrcpy 协议要求的连接顺序
            if self.config.control and local_port:
                try:
                    await self._connect_control_socket(local_port)
                    self._control_protocol = ScrcpyControlProtocol(
                        self._device_width, self._device_height
                    )
                    logger.info("[SCRCPY_FRAME] ✓ 控制通道已连接")
                except Exception as e:
                    logger.error(f"[SCRCPY_FRAME] 控制通道连接失败: {e}")

            # 2. 读取设备名称 (64 bytes, null-padded UTF-8)
            device_meta = await self._recv_exact(64)
            if not device_meta:
                logger.error("[SCRCPY_FRAME] 无法读取设备名称")
                self._start_error = "无法读取设备名称"
                self._start_event.set()
                return
            device_name = device_meta.rstrip(b'\x00').decode('utf-8', errors='ignore')
            logger.info(f"[SCRCPY_FRAME] 设备: {device_name}")

            # 3. 读取 codec meta (12 bytes: codec_id u32 + width u32 + height u32)
            codec_meta = await self._recv_exact(12)
            if not codec_meta:
                logger.error("[SCRCPY_FRAME] 无法读取 codec meta")
                self._start_error = "无法读取 codec meta"
                self._start_event.set()
                return

            codec_id_raw = struct.unpack(">I", codec_meta[0:4])[0]
            meta_width = struct.unpack(">I", codec_meta[4:8])[0]
            meta_height = struct.unpack(">I", codec_meta[8:12])[0]

            # 解析 codec ID (ASCII 打包的 uint32)
            if codec_id_raw in CODEC_ID_MAP:
                self.config = ScrcpyConfig(
                    max_size=self.config.max_size,
                    bit_rate=self.config.bit_rate,
                    max_fps=self.config.max_fps,
                    codec=CODEC_ID_MAP[codec_id_raw],
                    crop=self.config.crop,
                    lock_video_orientation=self.config.lock_video_orientation,
                    control=self.config.control,
                    profile=self.config.profile,
                    level=self.config.level,
                    i_frame_interval=self.config.i_frame_interval,
                )
            else:
                # 回退到配置值
                logger.warning(f"[SCRCPY_FRAME] 未知 codec ID: 0x{codec_id_raw:08x}, 使用配置值: {self.config.codec.value}")

            # 更新设备尺寸
            if meta_width > 0 and meta_height > 0:
                self._device_width = meta_width
                self._device_height = meta_height

            logger.info(
                f"[SCRCPY_FRAME] Codec: {self.config.codec.value} (id=0x{codec_id_raw:08x}), "
                f"分辨率: {meta_width}x{meta_height}"
            )

            # 更新控制协议的屏幕尺寸
            if self._control_protocol:
                self._control_protocol.update_screen_size(self._device_width, self._device_height)

            # 标记启动成功
            logger.info("[SCRCPY_FRAME] ✓ 视频流初始化成功，通知启动完成")
            self._start_event.set()

            # 在进入帧循环前设置 _running = True
            # 不能依赖 start() 中 _start_server() 返回后才设置，
            # 因为 asyncio task 在 _start_event.set() 后会同步执行到 while self._running，
            # 此时 start() 还没机会把 _running 设为 True
            self._running = True

            logger.info("[SCRCPY_FRAME] ✓ 开始接收视频帧循环...")

            frame_count = 0
            no_frame_start = time.time()
            last_frame_ts = time.time()
            while self._running:
                header = await self._recv_exact(12)
                if not header:
                    if frame_count == 0:
                        elapsed = time.time() - no_frame_start
                        logger.error(
                            f"[SCRCPY_FRAME] 视频流初始化后 {elapsed:.1f}s 未收到任何帧，"
                            f"可能是 GPU/SurfaceFlinger 异常 (dequeueBuffer error)"
                        )
                        break
                    # 已出过帧后的静默：先鉴别是空闲还是真死。
                    # 静止画面本就无新帧（靠 repeat 心跳），进程活着就继续等，
                    # 画面一动自然恢复；进程没了才退出让上层重建。
                    # 注意：这里不设上限——退出无法自愈（monitor 默认不重建），
                    # 等待则总能恢复；用户重进会走新会话清理重建。
                    if await self._is_server_alive():
                        idle = time.time() - last_frame_ts
                        logger.info(
                            f"[SCRCPY_FRAME] {idle:.0f}s 无新帧但采集进程存活"
                            f"（静止画面），继续等待..."
                        )
                        continue
                    logger.warning("[SCRCPY_FRAME] 采集进程已退出，结束接收循环")
                    break

                pts_and_flags = struct.unpack(">q", header[0:8])[0]
                packet_size = struct.unpack(">i", header[8:12])[0]

                # 解析标志位
                is_config = bool(pts_and_flags & PACKET_FLAG_CONFIG)
                is_keyframe = bool(pts_and_flags & PACKET_FLAG_KEY_FRAME)
                pts = pts_and_flags & PTS_MASK

                frame_count += 1
                last_frame_ts = time.time()

                if frame_count <= 5 or frame_count % 500 == 0:
                    frame_desc = "config" if is_config else ("keyframe" if is_keyframe else "P帧")
                    logger.info(
                        f"[SCRCPY_FRAME] 帧 #{frame_count}: "
                        f"pts={pts}, size={packet_size}, type={frame_desc}"
                    )

                # 5. 读取帧数据
                if packet_size <= 0:
                    continue

                frame_data = await self._recv_exact(packet_size)
                if not frame_data:
                    logger.warning("[SCRCPY_FRAME] 无法读取帧数据，退出循环")
                    break

                # config 帧 (SPS/PPS) 是 AVCC 格式，需要转换为 Annex B
                # scrcpy 3.3.4 的 config packet 包含 csd-0 + csd-1 (AVCC)
                if is_config:
                    logger.info(f"[SCRCPY_FRAME] config 帧 hex: {frame_data.hex()}")
                    annex_b = self._avcc_to_annex_b(frame_data)
                    if annex_b:
                        self._sps_pps_data = annex_b
                        logger.info(f"[SCRCPY_FRAME] 缓存 SPS/PPS (AVCC→Annex B), 原始={len(frame_data)} bytes, 转换后={len(annex_b)} bytes")
                        logger.info(f"[SCRCPY_FRAME] Annex B hex: {annex_b.hex()}")
                    else:
                        # 如果已经是 Annex B 格式，直接使用
                        if frame_data[:4] == b'\x00\x00\x00\x01':
                            self._sps_pps_data = frame_data
                            logger.info(f"[SCRCPY_FRAME] 缓存 SPS/PPS (已是 Annex B), {len(frame_data)} bytes")
                        else:
                            logger.warning(f"[SCRCPY_FRAME] SPS/PPS 格式未知, 首字节=0x{frame_data[0]:02x}, hex={frame_data[:16].hex()}")
                    continue  # 不单独发送 config 帧

                # 第一个 keyframe 前拼接 SPS/PPS (Annex B)
                if is_keyframe and self._sps_pps_data:
                    frame_data = self._sps_pps_data + frame_data
                    logger.info(f"[SCRCPY_FRAME] keyframe 拼接 SPS/PPS, 总大小={len(frame_data)} bytes")

                # 创建视频帧
                frame = VideoFrame(
                    data=frame_data,
                    width=self._device_width,
                    height=self._device_height,
                    codec=self.config.codec,
                    pts=pts,
                    is_keyframe=is_keyframe,
                    is_config=False,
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

    async def _is_server_alive(self) -> bool:
        """检查设备端 scrcpy 进程是否还活着（静默鉴别用）.

        查不到/命令失败时返回 True（fail-open：监控失败不能成为
        杀采集的理由，只看 socket 是否还有数据）。
        """
        serial = self._device_serial
        if not serial:
            return True
        try:
            proc = await asyncio.create_subprocess_exec(
                self.adb_path, "-s", serial,
                "shell", "pidof app_process64; pidof app_process",
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )
            try:
                stdout, _ = await asyncio.wait_for(proc.communicate(), timeout=10)
            except asyncio.TimeoutError:
                try:
                    proc.kill()
                except ProcessLookupError:
                    pass
                return True
            return bool(stdout.decode().strip())
        except Exception:
            return True

    async def _recv_exact(self, size: int, timeout: float = 15.0) -> Optional[bytes]:
        """精确接收指定大小的数据 (带超时)"""
        if not self._video_socket:
            return None

        loop = asyncio.get_event_loop()
        data = b""

        while len(data) < size:
            try:
                chunk = await asyncio.wait_for(
                    loop.sock_recv(self._video_socket, size - len(data)),
                    timeout=timeout,
                )
                if not chunk:
                    return None
                data += chunk
            except asyncio.TimeoutError:
                logger.error(f"[SOCKET] recv timeout ({timeout}s), got {len(data)}/{size} bytes")
                return None
            except Exception as e:
                logger.error(f"[SOCKET] recv error: {e}")
                return None

        return data

    @staticmethod
    def _avcc_to_annex_b(avcc_data: bytes) -> Optional[bytes]:
        """将 AVCC 格式的 SPS/PPS 转换为 Annex B 格式

        AVCC 格式 (csd-0 + csd-1):
          [0x01][profile][compat][level][0xFF][num_sps(低5位)]
          [sps_len: 2 bytes][sps_data]
          [num_pps][pps_len: 2 bytes][pps_data]

        Annex B 格式:
          [00 00 00 01][sps_data]
          [00 00 00 01][pps_data]
        """
        try:
            if len(avcc_data) < 8 or avcc_data[0] != 0x01:
                logger.warning(f"[AVCC] 无效的 AVCC 数据, 长度={len(avcc_data)}, 首字节=0x{avcc_data[0]:02x}")
                return None

            num_sps = avcc_data[5] & 0x1F
            offset = 6
            result = b""

            # 提取 SPS
            for _ in range(num_sps):
                if offset + 2 > len(avcc_data):
                    break
                sps_len = (avcc_data[offset] << 8) | avcc_data[offset + 1]
                offset += 2
                if offset + sps_len > len(avcc_data):
                    break
                result += b"\x00\x00\x00\x01" + avcc_data[offset:offset + sps_len]
                offset += sps_len

            # 提取 PPS
            if offset < len(avcc_data):
                num_pps = avcc_data[offset]
                offset += 1
                for _ in range(num_pps):
                    if offset + 2 > len(avcc_data):
                        break
                    pps_len = (avcc_data[offset] << 8) | avcc_data[offset + 1]
                    offset += 2
                    if offset + pps_len > len(avcc_data):
                        break
                    result += b"\x00\x00\x00\x01" + avcc_data[offset:offset + pps_len]
                    offset += pps_len

            if result:
                return result
            logger.warning("[AVCC] 未能提取 SPS/PPS")
            return None
        except Exception as e:
            logger.error(f"[AVCC] 转换失败: {e}")
            return None

    async def _drain_process_output(self) -> None:
        """持续读取 scrcpy server 子进程的 stdout/stderr，防止 pipe buffer 满导致阻塞"""
        if not self._process:
            return

        async def read_stream(stream, name):
            try:
                while True:
                    line = await stream.readline()
                    if not line:
                        break
                    msg = line.decode("utf-8", errors="replace").rstrip()
                    if msg:
                        logger.info(f"[SCRCPY_SERVER:{name}] {msg}")
                        # 检测 server 就绪 — scrcpy 3.3.4 日志输出到 stderr
                        if "Device:" in msg or "INFO: Device:" in msg:
                            self._server_ready = True
                            logger.info("[SCRCPY] ✓ scrcpy server 已就绪")
            except Exception:
                pass

        await asyncio.gather(
            read_stream(self._process.stdout, "stdout"),
            read_stream(self._process.stderr, "stderr"),
            return_exceptions=True,
        )
        if self._process and self._process.returncode is not None:
            logger.warning(f"[SCRCPY_SERVER] 进程退出, returncode={self._process.returncode}")

    async def stop(
        self,
        device_serial: Optional[str] = None,
        local_port: Optional[int] = None,
    ) -> None:
        """停止屏幕捕获"""
        self._running = False

        # 设置启动事件，防止等待卡住
        if not self._start_event.is_set():
            self._start_error = "已停止"
            self._start_event.set()

        # 取消帧接收协程（关键：回调可能卡在 WS 发送上，只关 socket 唤不醒它）
        # wait_for 超时同样会取消该任务，不用 shield（否则超时后任务继续残留）
        receive_task, self._receive_task = self._receive_task, None
        if receive_task is not None and not receive_task.done():
            receive_task.cancel()
            try:
                await asyncio.wait_for(receive_task, timeout=5)
            except (asyncio.CancelledError, asyncio.TimeoutError):
                pass
            except Exception:
                pass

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
                if self._process.returncode is not None:
                    # 进程已退出，无需 terminate/kill
                    pass
                else:
                    self._process.terminate()
                    await asyncio.wait_for(self._process.wait(), timeout=5)
            except ProcessLookupError:
                # 进程已退出（竞态：在我们操作前就结束了）
                pass
            except Exception:
                try:
                    self._process.kill()
                except ProcessLookupError:
                    pass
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

        self._device_serial = None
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
                # 打印详细的错误信息用于调试
                logger.error(f"Failed to send control message: {e}")
                logger.debug(f"Message type: {type(message).__name__}, content: {message}")
                if hasattr(message, 'pointer_id'):
                    logger.debug(f"pointer_id: {message.pointer_id}")
                if hasattr(message, 'x') and hasattr(message, 'y'):
                    logger.debug(f"x: {message.x}, y: {message.y}, screen: {message.screen_width}x{message.screen_height}")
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

        msg = self._control_protocol.create_keycode_message(keycode, action, 0, metastate)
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

    async def send_set_clipboard(self, text: str, paste: bool = False) -> bool:
        """设置设备剪贴板"""
        from stream.scrcpy_control import SetClipboardMessage
        msg = SetClipboardMessage(text=text, sequence=0, paste=paste)
        return await self.send_control_message(msg)

    async def send_get_clipboard(self, sequence: int = 0) -> bool:
        """获取设备剪贴板"""
        from stream.scrcpy_control import GetClipboardMessage
        msg = GetClipboardMessage(sequence=sequence)
        return await self.send_control_message(msg)

    async def send_rotate(self) -> bool:
        """旋转设备屏幕"""
        from stream.scrcpy_control import RotateDeviceMessage
        msg = RotateDeviceMessage()
        return await self.send_control_message(msg)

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
                old_client = self._clients[device_id]
                if old_client.is_running:
                    logger.warning(f"[SCRCPY] 旧的 capture 仍在运行，先停止再重建: {device_id}")
                    await old_client.stop(device_serial)
                    del self._clients[device_id]
                else:
                    logger.warning(f"[SCRCPY] 清理残留的 client: {device_id}")
                    await old_client.stop(device_serial)
                    del self._clients[device_id]

            # 清理残留进程 - 每个设备独立清理，使用 device_serial 限定范围
            # _cleanup_stale_scrcpy 使用 adb -s device_serial，不会误杀其他设备
            if device_id not in self._clients:
                await self._cleanup_stale_scrcpy(device_serial)

            client = ScrcpyClient(
                adb_path=self.adb_path,
                config=config,
            )

            # 分配端口 - 使用确定性哈希避免进程重启后端口变化
            port = self._allocate_port(device_id)

            success = await client.start(device_serial, frame_callback, port)

            if success:
                self._clients[device_id] = client
            else:
                await client.stop(device_serial, port)

            return success

    async def _cleanup_stale_scrcpy(self, device_serial: str) -> None:
        """
        清理设备上残留的 scrcpy-server 进程和端口转发

        Args:
            device_serial: 设备序列号
        """
        # 1. 杀掉设备上残留的 scrcpy-server 进程（多轮清理确保彻底）
        for attempt in range(3):
            try:
                kill_cmd = [
                    self.adb_path, "-s", device_serial,
                    "shell", "pkill -9 -f 'com.genymobile.scrcpy.Server'"
                ]
                process = await asyncio.create_subprocess_exec(
                    *kill_cmd,
                    stdout=asyncio.subprocess.PIPE,
                    stderr=asyncio.subprocess.PIPE,
                )
                await process.communicate()

                # 验证进程是否真的被杀
                check_cmd = [
                    self.adb_path, "-s", device_serial,
                    "shell", "pgrep -f 'com.genymobile.scrcpy.Server'"
                ]
                check_process = await asyncio.create_subprocess_exec(
                    *check_cmd,
                    stdout=asyncio.subprocess.PIPE,
                    stderr=asyncio.subprocess.PIPE,
                )
                stdout, _ = await check_process.communicate()
                if not stdout.strip():
                    logger.info(f"[SCRCPY_CLEANUP] ✓ 已清理设备上的 scrcpy-server 残留进程 (第 {attempt+1} 轮)")
                    break
                else:
                    logger.warning(f"[SCRCPY_CLEANUP] scrcpy-server 进程仍存在，重试清理 (第 {attempt+1} 轮)")
                    await asyncio.sleep(0.5)
            except Exception as e:
                logger.debug(f"[SCRCPY_CLEANUP] 清理 scrcpy-server 进程失败 (非致命): {e}")
                break

        # 2. 仅移除本设备的残留端口转发 (tcp:27183~28182)
        # 注意: adb forward --list 可能显示所有设备的转发，必须按 device_serial 过滤
        try:
            list_cmd = [self.adb_path, "forward", "--list"]
            process = await asyncio.create_subprocess_exec(
                *list_cmd,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )
            stdout, _ = await process.communicate()
            output = stdout.decode().strip()
            for line in output.splitlines():
                # 只处理属于本设备的转发 (格式: device_serial tcp:PORT remote)
                if not line.startswith(device_serial):
                    continue
                if "tcp:27" in line and "localabstract:scrcpy" in line:
                    try:
                        port_str = line.split("tcp:")[1].split()[0]
                        logger.info(f"[SCRCPY_CLEANUP] 移除残留端口转发: {device_serial} tcp:{port_str}")
                        rm_cmd = [
                            self.adb_path, "-s", device_serial,
                            "forward", "--remove", f"tcp:{port_str}"
                        ]
                        rm_process = await asyncio.create_subprocess_exec(
                            *rm_cmd,
                            stdout=asyncio.subprocess.PIPE,
                            stderr=asyncio.subprocess.PIPE,
                        )
                        await rm_process.communicate()
                    except Exception:
                        pass
        except Exception as e:
            logger.debug(f"[SCRCPY_CLEANUP] 清理端口转发失败 (非致命): {e}")

        # 3. 等待进程和端口释放 - 轮询验证端口是否真正释放
        for attempt in range(10):
            await asyncio.sleep(0.2)
            try:
                test_sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
                test_sock.settimeout(1.0)
                result = test_sock.connect_ex(('127.0.0.1', self.DEFAULT_PORT))
                test_sock.close()
                if result != 0:  # 端口已释放
                    logger.info(f"[SCRCPY_CLEANUP] 端口已释放 (尝试 {attempt + 1})")
                    break
            except Exception:
                pass
        else:
            logger.warning(f"[SCRCPY_CLEANUP] 端口释放等待超时，继续执行")

    def _allocate_port(self, device_id: str) -> int:
        """分配端口 - 使用确定性哈希确保进程重启后相同设备获得相同端口"""
        # 使用 sum of ordinals 作为确定性哈希
        hash_val = sum(ord(c) for c in device_id)
        return self.DEFAULT_PORT + (hash_val % 1000)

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

    async def send_set_clipboard(self, device_id: str, text: str, paste: bool = False) -> bool:
        """设置设备剪贴板"""
        client = self._clients.get(device_id)
        if client:
            return await client.send_set_clipboard(text, paste)
        return False

    async def send_get_clipboard(self, device_id: str, sequence: int = 0) -> bool:
        """获取设备剪贴板"""
        client = self._clients.get(device_id)
        if client:
            return await client.send_get_clipboard(sequence)
        return False

    async def send_rotate(self, device_id: str) -> bool:
        """旋转设备屏幕"""
        client = self._clients.get(device_id)
        if client:
            return await client.send_rotate()
        return False


# 单例
_scrcpy_manager: Optional[ScrcpyManager] = None


def get_scrcpy_manager() -> ScrcpyManager:
    """获取 Scrcpy 管理器单例"""
    global _scrcpy_manager
    if _scrcpy_manager is None:
        _scrcpy_manager = ScrcpyManager()
    return _scrcpy_manager
