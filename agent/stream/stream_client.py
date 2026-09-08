"""
Stream Server Client
Agent connects to Stream Server to forward video frames using scrcpy
"""
import asyncio
import json
import time
from typing import Dict, Optional, Callable
from dataclasses import dataclass, field

from loguru import logger
import aiohttp

from stream.scrcpy import (
    ScrcpyManager,
    ScrcpyConfig,
    ScrcpyCodec,
    VideoFrame,
    get_scrcpy_manager,
)
from stream.scrcpy_control import TouchAction
from core.nats_client import nats_client
from core.config import get_settings


# 拥塞自适应参数：发送延迟 EWMA 超过阈值则收紧背压，恢复后放开
CONGESTION_SLOW_SEND_S = 0.066  # 单帧发送耗时超过 66ms 记一次 slow（约 2 帧@30fps）
CONGESTION_ENTER_COUNT = 5       # 连续 slow 5 次进入拥塞
CONGESTION_EXIT_COUNT = 30       # 连续正常 30 次退出拥塞
CONGESTION_EWMA_ALPHA = 0.2
BASE_MAX_PENDING = 5             # 正常背压阈值
CONGESTED_MAX_PENDING = 2        # 拥塞背压阈值（更早丢 P 帧追延迟）
SEND_TIMEOUT_S = 5.0             # 单帧 WS 发送超时（防半开连接无限卡死采集循环）


def _apply_congestion_sample(conn, latency_s: float) -> None:
    """按单帧发送耗时更新拥塞状态（纯逻辑，可单测）.

    关键帧永不丢是发送侧保证的，这里只调背压阈值：拥塞时更早丢 P 帧，
    把带宽让给后面的关键帧，避免越积越卡。
    """
    ewma = conn._send_latency_ewma
    conn._send_latency_ewma = (
        latency_s if ewma <= 0
        else (1 - CONGESTION_EWMA_ALPHA) * ewma + CONGESTION_EWMA_ALPHA * latency_s
    )
    if latency_s > CONGESTION_SLOW_SEND_S:
        conn._consec_slow += 1
        conn._consec_fast = 0
    else:
        conn._consec_fast += 1
        conn._consec_slow = 0
    if not conn._congested and conn._consec_slow >= CONGESTION_ENTER_COUNT:
        conn._congested = True
        conn._effective_max_pending = CONGESTED_MAX_PENDING
        logger.warning(
            f"[CONGESTION] 设备 {conn.device_id} 进入拥塞 "
            f"(发送延迟EWMA={conn._send_latency_ewma * 1000:.1f}ms)，"
            f"背压阈值 {BASE_MAX_PENDING}->{CONGESTED_MAX_PENDING}"
        )
    elif conn._congested and conn._consec_fast >= CONGESTION_EXIT_COUNT:
        conn._congested = False
        conn._effective_max_pending = BASE_MAX_PENDING
        logger.info(
            f"[CONGESTION] 设备 {conn.device_id} 拥塞恢复 "
            f"(发送延迟EWMA={conn._send_latency_ewma * 1000:.1f}ms)，"
            f"背压阈值恢复 {BASE_MAX_PENDING}"
        )


async def _send_frame(conn, message: bytes) -> bool:
    """单帧 WS 发送（带超时），返回是否成功.

    超时说明连接已半开/对端停读：wait_for 会取消卡住的发送，
    调用方必须关闭连接走重建（半截帧不可继续复用该连接），
    缓存的关键帧保证重连后快速恢复。
    超时按最坏延迟 feeding 拥塞统计。
    """
    try:
        send_start = time.monotonic()
        await asyncio.wait_for(
            conn.websocket.send_bytes(message), timeout=SEND_TIMEOUT_S
        )
        _apply_congestion_sample(conn, time.monotonic() - send_start)
        return True
    except asyncio.TimeoutError:
        _apply_congestion_sample(conn, SEND_TIMEOUT_S)
        return False


@dataclass
class StreamConnection:
    """Stream connection state - 低延迟优化版本"""
    device_id: str
    stream_url: str
    session_key: str
    websocket: Optional[aiohttp.ClientWebSocketResponse] = None
    fps: int = 60  # 优化: 30 -> 60fps
    bitrate: int = 2000000  # 优化: 4Mbps -> 2Mbps
    connected: bool = False
    frames_sent: int = 0
    bytes_sent: int = 0
    last_frame_time: float = 0
    _task: Optional[asyncio.Task] = None
    _stop_event: asyncio.Event = field(default_factory=asyncio.Event)
    _scrcpy_started: bool = False

    # 新增低延迟优化参数
    max_latency_ms: int = 50  # 最大可接受延迟
    drop_late_frames: bool = True  # 是否丢弃延迟帧

    # 背压控制参数
    max_pending_frames: int = 5  # 最大待发送帧数 (背压阈值)
    _pending_frame_count: int = 0  # 当前待发送帧计数
    _pending_lock: asyncio.Lock = field(default_factory=asyncio.Lock)
    _dropped_frames: int = 0  # 统计丢弃的帧数

    # 拥塞自适应状态（见 _apply_congestion_sample）
    _send_latency_ewma: float = 0.0  # 单帧发送耗时 EWMA（秒）
    _congested: bool = False
    _consec_slow: int = 0
    _consec_fast: int = 0
    _effective_max_pending: int = 5  # 动态背压阈值（拥塞时收紧到 2）

    # 重连参数
    _retry_count: int = 0  # 当前重试次数
    _reconnect_enabled: bool = True  # 是否允许重连（scrcpy 停止后设为 False）
    _monitor_task: Optional[asyncio.Task] = None  # 连接监控任务
    _receive_task: Optional[asyncio.Task] = None  # 控制消息接收任务

    # 关键帧缓存 — User连接时立即发送，避免黑屏等待
    _last_keyframe: Optional[bytes] = None  # 缓存最近的关键帧（含SPS/PPS的完整二进制消息）
    _last_keyframe_time: float = 0


class StreamServerClient:
    """
    Stream Server Client
    Connects Agent to Stream Server and forwards video frames using scrcpy
    """

    def __init__(self):
        self._connections: Dict[str, StreamConnection] = {}
        self._session: Optional[aiohttp.ClientSession] = None
        self._lock = asyncio.Lock()
        self._scrcpy_manager: Optional[ScrcpyManager] = None

        # 自动重连配置
        self._reconnect_enabled: bool = True
        self._max_retries: int = 5
        self._base_retry_delay: float = 1.0  # 基础重试延迟(秒)
        self._max_retry_delay: float = 30.0  # 最大重试延迟(秒)
        self._reconnect_tasks: Dict[str, asyncio.Task] = {}

    async def _ensure_session(self) -> aiohttp.ClientSession:
        """Ensure aiohttp session exists"""
        if self._session is None or self._session.closed:
            self._session = aiohttp.ClientSession(
                timeout=aiohttp.ClientTimeout(total=60),
            )
        return self._session

    def _get_scrcpy_manager(self) -> ScrcpyManager:
        """Get or create scrcpy manager"""
        if self._scrcpy_manager is None:
            self._scrcpy_manager = get_scrcpy_manager()
        return self._scrcpy_manager

    async def connect(
        self,
        device_id: str,
        stream_url: str,
        session_key: str,
        fps: int = 30,
        bitrate: int = 4000000,
    ) -> bool:
        """
        Connect to Stream Server

        Args:
            device_id: Device ID
            stream_url: Stream Server WebSocket URL (e.g., ws://host:8081/ws/agent)
            session_key: JWT session key for authentication
            fps: Target frame rate
            bitrate: Target bitrate

        Returns:
            Whether connection was successful
        """
        logger.info(f"[WS_CONNECT] ====== 开始连接 Stream Server ======")
        logger.info(f"[WS_CONNECT] device_id: {device_id}")
        logger.info(f"[WS_CONNECT] stream_url: {stream_url}")
        logger.info(f"[WS_CONNECT] session_key (前50字符): {session_key[:50] if session_key else 'None'}...")
        logger.info(f"[WS_CONNECT] fps: {fps}, bitrate: {bitrate}")

        async with self._lock:
            if device_id in self._connections:
                conn = self._connections[device_id]
                scrcpy_alive = conn._scrcpy_started and self._scrcpy_manager and self._scrcpy_manager.is_capturing(device_id)
                ws_alive = conn.connected and conn.websocket and not conn.websocket.closed
                task_running = conn._task and not conn._task.done()
                session_key_changed = conn.session_key and session_key and conn.session_key != session_key
                logger.info(f"[WS_CONNECT] 设备 {device_id} 已有连接: ws_alive={ws_alive}, scrcpy_alive={scrcpy_alive}, conn.connected={conn.connected}, stop_event={conn._stop_event.is_set()}, task_running={task_running}, session_key_changed={session_key_changed}")

                if session_key_changed:
                    logger.warning(f"[WS_CONNECT] 设备 {device_id} session_key 已变更，必须断开旧连接重连")
                    if scrcpy_alive and not ws_alive:
                        pass
                    elif scrcpy_alive and ws_alive:
                        try:
                            old_ws = conn.websocket
                            if old_ws and not old_ws.closed:
                                await old_ws.close()
                        except Exception:
                            pass

                        try:
                            if conn._monitor_task and not conn._monitor_task.done():
                                conn._monitor_task.cancel()
                            if conn._receive_task and not conn._receive_task.done():
                                conn._receive_task.cancel()

                            session = await self._ensure_session()
                            websocket = await session.ws_connect(
                                stream_url,
                                max_msg_size=10 * 1024 * 1024,
                                heartbeat=30,
                            )
                            conn.websocket = websocket
                            conn.stream_url = stream_url
                            conn.session_key = session_key
                            conn.connected = True
                            conn._stop_event.clear()
                            conn._retry_count = 0

                            monitor_task = asyncio.create_task(self._monitor_connection(conn, fps, bitrate))
                            conn._monitor_task = monitor_task
                            receive_task = asyncio.create_task(self._receive_control_messages(conn))
                            conn._receive_task = receive_task

                            logger.info(f"[WS_CONNECT] ✓ session_key 变更，WebSocket 重建成功，scrcpy 继续推流")

                            # 发送缓存的关键帧 — 新User连接时立即显示画面，避免黑屏
                            if conn._last_keyframe:
                                try:
                                    await conn.websocket.send_bytes(conn._last_keyframe)
                                    logger.info(f"[WS_CONNECT] 已发送缓存关键帧 ({len(conn._last_keyframe)} bytes, "
                                               f"缓存于 {time.time() - conn._last_keyframe_time:.1f}s 前)")
                                except Exception as e:
                                    logger.warning(f"[WS_CONNECT] 发送缓存关键帧失败: {e}")

                            return True
                        except Exception as e:
                            logger.error(f"[WS_CONNECT] ✗ session_key 变更，WebSocket 重建失败: {e}，将完全重建连接")
                            await self._cleanup_connection(device_id)
                    else:
                        await self._cleanup_connection(device_id)
                elif ws_alive and scrcpy_alive:
                    logger.warning(f"[WS_CONNECT] 设备 {device_id} 已连接且 scrcpy 正常，跳过重复连接")
                    return True
                elif task_running and not conn._stop_event.is_set() and ws_alive:
                    logger.warning(f"[WS_CONNECT] 设备 {device_id} 连接任务仍在运行中且 WebSocket 正常，跳过重复连接")
                    return True

                if scrcpy_alive and not ws_alive:
                    logger.warning(f"[WS_CONNECT] 设备 {device_id} scrcpy 正常但 WebSocket 已断开，只重建 WebSocket")
                    try:
                        old_ws = conn.websocket
                        if old_ws and not old_ws.closed:
                            await old_ws.close()
                    except Exception:
                        pass

                    try:
                        if conn._monitor_task and not conn._monitor_task.done():
                            conn._monitor_task.cancel()
                        if conn._receive_task and not conn._receive_task.done():
                            conn._receive_task.cancel()

                        session = await self._ensure_session()
                        websocket = await session.ws_connect(
                            stream_url,
                            max_msg_size=10 * 1024 * 1024,
                            heartbeat=30,
                        )
                        conn.websocket = websocket
                        conn.stream_url = stream_url
                        conn.session_key = session_key
                        conn.connected = True
                        conn._stop_event.clear()
                        conn._retry_count = 0

                        monitor_task = asyncio.create_task(self._monitor_connection(conn, fps, bitrate))
                        conn._monitor_task = monitor_task
                        receive_task = asyncio.create_task(self._receive_control_messages(conn))
                        conn._receive_task = receive_task

                        logger.info(f"[WS_CONNECT] ✓ WebSocket 重建成功，scrcpy 继续推流")

                        # 发送缓存的关键帧 — 新User连接时立即显示画面，避免黑屏
                        if conn._last_keyframe:
                            try:
                                await conn.websocket.send_bytes(conn._last_keyframe)
                                logger.info(f"[WS_CONNECT] 已发送缓存关键帧 ({len(conn._last_keyframe)} bytes, "
                                           f"缓存于 {time.time() - conn._last_keyframe_time:.1f}s 前)")
                            except Exception as e:
                                logger.warning(f"[WS_CONNECT] 发送缓存关键帧失败: {e}")

                        return True
                    except Exception as e:
                        logger.error(f"[WS_CONNECT] ✗ WebSocket 重建失败: {e}，将完全重建连接")
                        await self._cleanup_connection(device_id)

                logger.warning(f"[WS_CONNECT] 清理旧连接: {device_id}, connected={conn.connected}, scrcpy_alive={scrcpy_alive}")
                await self._cleanup_connection(device_id)

            # Build WebSocket URL
            # stream_url from API Gateway already contains session_key
            ws_url = stream_url
            logger.info(f"[WS_CONNECT] WebSocket URL: {ws_url[:150]}...")

            try:
                session = await self._ensure_session()
                logger.info(f"[WS_CONNECT] 正在连接 WebSocket...")
                websocket = await session.ws_connect(
                    ws_url,
                    max_msg_size=10 * 1024 * 1024,  # 10MB
                    heartbeat=30,  # Ping every 30 seconds
                )

                logger.info(f"[WS_CONNECT] ✓ WebSocket 连接成功！")

                # Create connection state
                conn = StreamConnection(
                    device_id=device_id,
                    stream_url=stream_url,
                    session_key=session_key,
                    websocket=websocket,
                    fps=fps,
                    bitrate=bitrate,
                    connected=True,
                )
                self._connections[device_id] = conn

                logger.info(f"[WS_CONNECT] ✓ 已创建连接状态，device_id: {device_id}")

                # Start scrcpy capture
                logger.info(f"[WS_CONNECT] 启动 scrcpy 视频采集任务...")
                capture_task = asyncio.create_task(self._start_scrcpy_capture(conn, fps, bitrate))
                conn._task = capture_task

                # 启动连接监控任务
                monitor_task = asyncio.create_task(self._monitor_connection(conn, fps, bitrate))
                # 将监控任务保存到连接对象
                conn._monitor_task = monitor_task

                # 启动控制消息接收任务 (从 Stream Server 接收用户控制命令)
                receive_task = asyncio.create_task(self._receive_control_messages(conn))
                conn._receive_task = receive_task

                logger.info(f"[WS_CONNECT] ====== Stream Server 连接完成 ======")
                return True

            except Exception as e:
                logger.error(f"[WS_CONNECT] ✗ WebSocket 连接失败: {e}")
                import traceback
                logger.error(f"[WS_CONNECT] 堆栈跟踪:\n{traceback.format_exc()}")
                return False

    async def _start_scrcpy_capture(
        self,
        conn: StreamConnection,
        fps: int,
        bitrate: int,
    ) -> None:
        """Start scrcpy capture and forward frames to Stream Server"""
        from core.config import get_settings
        from container import get_android_manager

        logger.info(f"[SCRCPY] ====== 开始 scrcpy 视频采集 ======")
        logger.info(f"[SCRCPY] device_id: {conn.device_id}")
        logger.info(f"[SCRCPY] fps: {fps}, bitrate: {bitrate}")

        settings = get_settings()
        android_manager = get_android_manager()
        scrcpy_manager = self._get_scrcpy_manager()

        # Wait for device to be ready
        logger.info(f"[SCRCPY] 等待设备就绪...")
        max_wait = 30
        adb_serial = None

        for i in range(max_wait):
            device_info = await android_manager.get_device(conn.device_id)
            logger.debug(f"[SCRCPY] 设备信息 ({i+1}s): {device_info}")
            if device_info and device_info.status.value == "running":
                adb_serial = device_info.adb_serial
                logger.info(f"[SCRCPY] ✓ 设备就绪，adb_serial={adb_serial}")
                break
            else:
                logger.info(f"[SCRCPY] 设备未就绪，等待中... ({i+1}s)")
                await asyncio.sleep(1)

        if not adb_serial:
            logger.error(f"[SCRCPY] ✗ 设备 {max_wait} 秒后仍未就绪")
            conn.connected = False
            return

        # Create scrcpy config - redroid 兼容配置
        # 注意: max_size=480 会导致 scrcpy 不推帧，必须用 720
        # redroid 虚拟显示在低分辨率下有 bug (dequeueBuffer error -32)
        # 使用 720 + 自动重启机制来保持视频流稳定
        config = ScrcpyConfig(
            max_size=720,
            bit_rate=min(bitrate, 4000000),
            max_fps=min(fps, 30),
            codec=ScrcpyCodec.H264,
            control=True,
        )
        logger.info(f"[SCRCPY] 配置: max_size=720, bit_rate={config.bit_rate}, max_fps={config.max_fps}, codec=H264")

        # Define frame callback - 低延迟优化版本 + 背压控制
        frame_count = 0
        dropped_frames = 0
        backpressure_drops = 0  # 因背压丢弃的帧数

        async def frame_callback(frame: VideoFrame):
            """Handle video frame from scrcpy with latency optimization and backpressure control"""
            nonlocal frame_count, dropped_frames, backpressure_drops
            if not conn.connected or not conn.websocket or conn.websocket.closed:
                if frame_count <= 5 or frame_count % 100 == 0:
                    logger.info(f"[FRAME] WebSocket 断开，停止 scrcpy 采集: conn.connected={conn.connected}, ws_closed={conn.websocket.closed if conn.websocket else 'no_ws'}, device={conn.device_id}")
                conn.connected = False
                if self._scrcpy_manager and self._scrcpy_manager.is_capturing(conn.device_id):
                    asyncio.create_task(self._scrcpy_manager.stop_capture(conn.device_id, adb_serial))
                return

            try:
                # 背压控制：检查待发送帧数（拥塞时阈值自动收紧）
                # drop_late_frames=False 时关闭主动丢帧（保画质，延迟会涨）
                pending_limit = (
                    conn._effective_max_pending if conn.drop_late_frames
                    else 10 ** 9
                )
                async with conn._pending_lock:
                    if conn._pending_frame_count >= pending_limit:
                        # 队列已满，丢弃非关键帧 (config帧和keyframe不丢弃)
                        if not frame.is_keyframe and not frame.is_config:
                            backpressure_drops += 1
                            conn._dropped_frames += 1
                            if backpressure_drops <= 5 or backpressure_drops % 50 == 0:
                                logger.warning(f"[BACKPRESSURE] 背压丢帧 #{backpressure_drops} "
                                             f"(队列深度: {conn._pending_frame_count}, "
                                             f"阈值: {pending_limit}, "
                                             f"拥塞: {conn._congested})")
                            return
                        # 关键帧必须发送，但清空部分队列
                        elif conn._pending_frame_count > pending_limit * 2:
                            logger.warning(f"[BACKPRESSURE] 队列过深 ({conn._pending_frame_count}), "
                                         f"强制清空非关键帧位置")
                            # 等待队列排空
                            for _ in range(min(conn._pending_frame_count // 2, 10)):
                                await asyncio.sleep(0.001)

                    # 增加待发送计数
                    conn._pending_frame_count += 1

                current_time = time.time()
                frame_count += 1

                # 降低日志频率
                if frame_count <= 5 or frame_count % 500 == 0:
                    logger.info(f"[FRAME] 设备 {conn.device_id} 帧 #{frame_count}: "
                               f"类型={'关键帧' if frame.is_keyframe else 'P帧'}, "
                               f"大小={len(frame.data)} bytes, "
                               f"丢帧={dropped_frames + backpressure_drops}, "
                               f"ws_alive={not conn.websocket.closed if conn.websocket else False}")

                # Build frame header - 添加时间戳用于延迟跟踪
                header = {
                    "type": "video_frame",
                    "frame_type": "keyframe" if frame.is_keyframe else "delta",
                    "timestamp": current_time,  # 使用当前时间作为服务器时间戳
                    "codec": frame.codec.value,
                    "size": len(frame.data),
                    "width": frame.width,
                    "height": frame.height,
                    "pts": frame.pts,
                }
                header_bytes = json.dumps(header).encode() + b"\n"
                header_len = len(header_bytes).to_bytes(4, "big")

                # Send: [header_len(4)][header][frame_data]
                message = header_len + header_bytes + frame.data

                # 缓存关键帧 — User连接时立即发送，避免黑屏等待
                if frame.is_keyframe:
                    conn._last_keyframe = message
                    conn._last_keyframe_time = current_time

                # 非阻塞发送（5s 超时防半开连接卡死采集循环；
                # 超时后连接不可信，直接关闭走重连，缓存关键帧保证快速恢复）
                sent = await _send_frame(conn, message)

                # 发送成功，减少待发送计数
                async with conn._pending_lock:
                    conn._pending_frame_count = max(0, conn._pending_frame_count - 1)

                if not sent:
                    logger.warning(
                        f"[FRAME] 设备 {conn.device_id} 发送超时({SEND_TIMEOUT_S}s)，"
                        f"关闭连接走重建"
                    )
                    conn._dropped_frames += 1
                    if not frame.is_keyframe:
                        backpressure_drops += 1
                    conn.connected = False
                    try:
                        await conn.websocket.close()
                    except Exception:
                        pass
                    return

                conn.frames_sent += 1
                conn.bytes_sent += len(message)
                conn.last_frame_time = current_time

            except aiohttp.ClientError as e:
                logger.error(f"[FRAME] WebSocket 错误: {e}")
                conn.connected = False
                # 发送失败，减少待发送计数
                async with conn._pending_lock:
                    conn._pending_frame_count = max(0, conn._pending_frame_count - 1)
            except Exception as e:
                logger.error(f"[FRAME] 帧发送错误: {e}")
                dropped_frames += 1
                async with conn._pending_lock:
                    conn._pending_frame_count = max(0, conn._pending_frame_count - 1)

        # Start scrcpy capture
        try:
            logger.info(f"[SCRCPY] 启动 scrcpy capture...")
            success = await scrcpy_manager.start_capture(
                device_id=conn.device_id,
                device_serial=adb_serial,
                frame_callback=frame_callback,
                config=config,
            )

            if success:
                conn._scrcpy_started = True
                logger.info(f"[SCRCPY] ✓ scrcpy 视频采集已启动，device_id: {conn.device_id}")

                # Wait for connection to close or scrcpy to stop
                logger.info(f"[SCRCPY] 开始推流循环，等待连接关闭...")
                startup_grace_period = True
                scrcpy_restart_count = 0
                max_consecutive_failures = 5
                consecutive_failures = 0
                ws_disconnect_time = None
                ws_reconnect_timeout = 10
                scrcpy_base_delay = 2.0
                scrcpy_max_delay = 60.0
                container_restart_threshold = 3

                while not conn._stop_event.is_set():
                    if not conn.connected:
                        if ws_disconnect_time is None:
                            ws_disconnect_time = time.time()
                            logger.info(f"[SCRCPY_LOOP] 设备 {conn.device_id} WebSocket 断开，等待重连 (最多 {ws_reconnect_timeout}s)")
                        
                        elapsed = time.time() - ws_disconnect_time
                        if elapsed > ws_reconnect_timeout:
                            logger.warning(f"[SCRCPY_LOOP] 设备 {conn.device_id} WebSocket 重连超时 ({elapsed:.1f}s)，退出推流循环")
                            break
                        
                        await asyncio.sleep(0.5)
                        continue
                    else:
                        if ws_disconnect_time is not None:
                            logger.info(f"[SCRCPY_LOOP] 设备 {conn.device_id} WebSocket 已恢复，继续推流")
                            ws_disconnect_time = None

                    if self._scrcpy_manager and not self._scrcpy_manager.is_capturing(conn.device_id):
                        if startup_grace_period:
                            startup_grace_period = False
                            await asyncio.sleep(1)
                            if self._scrcpy_manager and self._scrcpy_manager.is_capturing(conn.device_id):
                                continue

                        # scrcpy 停止后不再重启，直接退出推流循环
                        # 原因：scrcpy 停止通常是因为 WebSocket 断开导致帧无处发送
                        # 重启 scrcpy 只会重复同样的超时问题
                        # 让 MONITOR 或新的 stream.start 命令来重新建立连接
                        logger.info(f"[SCRCPY_LOOP] 设备 {conn.device_id} scrcpy 已停止，退出推流循环 "
                                   f"(connected={conn.connected}, ws_alive={conn.websocket and not conn.websocket.closed})")
                        conn.connected = False
                        conn._reconnect_enabled = False
                        break

                    if startup_grace_period:
                        await asyncio.sleep(0.2)
                    else:
                        await asyncio.sleep(0.5)

                logger.info(f"[SCRCPY] 推流循环结束，connected={conn.connected}")
            else:
                logger.error(f"[SCRCPY] ✗ scrcpy 启动失败")
                conn.connected = False

        except Exception as e:
            logger.error(f"[SCRCPY] ✗ scrcpy 采集错误: {e}")
            import traceback
            logger.error(f"[SCRCPY] 堆栈跟踪:\n{traceback.format_exc()}")
            conn.connected = False
        finally:
            # Stop scrcpy capture - 但要检查是否有新的连接已经启动
            if conn._scrcpy_started:
                # 检查当前是否有新的 scrcpy client (由新连接创建)
                has_new_client = self._scrcpy_manager and self._scrcpy_manager.is_capturing(conn.device_id)
                
                if has_new_client:
                    # 有新连接在使用,不要停止它
                    logger.info(f"[SCRCPY] 设备 {conn.device_id} 已有新的 scrcpy client,跳过清理")
                else:
                    # 没有新连接,安全清理
                    logger.info(f"[SCRCPY] 停止 scrcpy 采集...")
                    await scrcpy_manager.stop_capture(conn.device_id, adb_serial)
                
                conn._scrcpy_started = False
                logger.info(f"[SCRCPY] ✓ scrcpy 已停止")
            logger.info(f"[SCRCPY] ====== scrcpy 采集结束 ======")

    async def _check_gpu_health(self, adb_serial: str) -> bool:
        """
        检查设备 GPU/SurfaceFlinger 健康状态
        通过 logcat 检测 dequeueBuffer 错误，判断 GPU 是否损坏

        Returns:
            True = GPU 健康, False = GPU 异常
        """
        try:
            scrcpy_manager = self._get_scrcpy_manager()
            adb_path = scrcpy_manager.adb_path if scrcpy_manager else "adb"

            cmd = [
                adb_path, "-s", adb_serial,
                "shell", "logcat -d -t 50 -s CompositionEngine:E 2>/dev/null | grep -c dequeueBuffer"
            ]
            process = await asyncio.create_subprocess_exec(
                *cmd,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )
            stdout, _ = await asyncio.wait_for(process.communicate(), timeout=5.0)
            count_str = stdout.decode().strip()
            count = int(count_str) if count_str.isdigit() else 0

            if count > 5:
                logger.error(f"[GPU_HEALTH] 设备 {adb_serial} dequeueBuffer 错误计数: {count}，GPU 状态异常")
                return False
            elif count > 0:
                logger.warning(f"[GPU_HEALTH] 设备 {adb_serial} dequeueBuffer 错误计数: {count}，GPU 状态不稳定")
                return True

            return True
        except asyncio.TimeoutError:
            logger.warning(f"[GPU_HEALTH] 检查超时，假定 GPU 正常")
            return True
        except Exception as e:
            logger.warning(f"[GPU_HEALTH] 检查失败: {e}，假定 GPU 正常")
            return True

    async def _restart_device_container(self, device_id: str, android_manager) -> bool:
        """
        重启设备的 redroid 容器以恢复 GPU 状态

        Args:
            device_id: 设备 ID
            android_manager: Android 管理器实例

        Returns:
            是否成功重启
        """
        try:
            logger.warning(f"[CONTAINER_RESTART] 正在重启设备 {device_id} 的容器...")
            container_info = await android_manager.get_device(device_id)
            if not container_info:
                logger.error(f"[CONTAINER_RESTART] 找不到设备 {device_id}")
                return False

            container_name = f"cloudphone-{device_id}"

            process = await asyncio.create_subprocess_exec(
                "docker", "restart", container_name,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )
            stdout, stderr = await asyncio.wait_for(process.communicate(), timeout=60.0)
            if process.returncode == 0:
                logger.info(f"[CONTAINER_RESTART] ✓ 容器 {container_name} 重启成功")
                return True
            else:
                error_msg = stderr.decode().strip()
                logger.error(f"[CONTAINER_RESTART] ✗ 容器重启失败: {error_msg}")
                return False
        except asyncio.TimeoutError:
            logger.error(f"[CONTAINER_RESTART] ✗ 重启容器超时")
            return False
        except Exception as e:
            logger.error(f"[CONTAINER_RESTART] ✗ 重启容器异常: {e}")
            return False

    async def _monitor_connection(
        self,
        conn: StreamConnection,
        fps: int,
        bitrate: int,
    ) -> None:
        """
        监控 WebSocket 连接状态，断线时自动重连

        Args:
            conn: 连接对象
            fps: 目标帧率
            bitrate: 目标码率
        """
        device_id = conn.device_id
        logger.info(f"[MONITOR] 开始监控设备 {device_id} 的连接状态")

        try:
            while not conn._stop_event.is_set():
                await asyncio.sleep(2)  # 每2秒检查一次

                # 检查连接是否仍然有效
                if not conn.connected:
                    logger.warning(f"[MONITOR] 检测到设备 {device_id} 连接断开")
                    break

                if conn.websocket and conn.websocket.closed:
                    logger.warning(f"[MONITOR] 设备 {device_id} 的 WebSocket 已关闭")
                    conn.connected = False
                    break

                # 检查是否有超时未收到帧
                if conn.last_frame_time > 0:
                    idle_time = time.time() - conn.last_frame_time
                    if idle_time > 10:  # 10秒无帧
                        logger.warning(f"[MONITOR] 设备 {device_id} 超过 {idle_time:.1f}s 未收到帧")
                        # 这里不立即断开，可能是设备静止

        except asyncio.CancelledError:
            logger.info(f"[MONITOR] 设备 {device_id} 监控任务被取消")
            return

        if conn._stop_event.is_set():
            logger.info(f"[MONITOR] 设备 {device_id} 已停止（用户主动断开），不重连")
            return

        scrcpy_alive = conn._scrcpy_started and self._scrcpy_manager and self._scrcpy_manager.is_capturing(device_id)
        if scrcpy_alive:
            logger.info(f"[MONITOR] 设备 {device_id} scrcpy 仍在工作，等待外部重建 WebSocket (最多 10s)")
            for _ in range(20):
                if conn.connected or conn._stop_event.is_set():
                    return
                if not (conn._scrcpy_started and self._scrcpy_manager and self._scrcpy_manager.is_capturing(device_id)):
                    logger.info(f"[MONITOR] 设备 {device_id} scrcpy 已停止，不再等待")
                    break
                await asyncio.sleep(0.5)
            if conn.connected:
                return
            logger.warning(f"[MONITOR] 设备 {device_id} 等待 WebSocket 重建超时，触发重连")

        if conn._reconnect_enabled and self._reconnect_enabled:
            logger.info(f"[MONITOR] 启动设备 {device_id} 的自动重连")
            await self._reconnect(conn, fps, bitrate)
        else:
            logger.info(f"[MONITOR] 设备 {device_id} 不重连（conn._reconnect_enabled={conn._reconnect_enabled}, self._reconnect_enabled={self._reconnect_enabled}）")

    async def _request_new_session_key(self, device_id: str) -> Optional[dict]:
        """
        通过 NATS 向 API Gateway 请求新的 session_key 和 stream_url
        
        Args:
            device_id: 设备 ID
            
        Returns:
            包含 session_key 和 stream_url 的字典,或 None
        """
        try:
            settings = get_settings()
            subject = f"stream.session.request.{settings.agent_id}"
            
            logger.info(f"[RECONNECT] 通过 NATS 请求新的 session_key,device_id={device_id}")
            
            response = await nats_client.request(
                subject,
                {
                    "device_id": device_id,
                    "agent_id": settings.agent_id,
                    "action": "create_session"
                },
                timeout=10.0,
            )
            
            if response and response.get("success"):
                new_session_key = response.get("agent_token") or response.get("session_key")
                new_stream_url = response.get("stream_url")
                if new_session_key:
                    result = {"session_key": new_session_key}
                    if new_stream_url:
                        result["stream_url"] = new_stream_url
                    logger.info(f"[RECONNECT] ✓ 成功获取新的 session_key")
                    return result
                else:
                    logger.error(f"[RECONNECT] ✗ NATS 响应中没有 session_key")
                    return None
            else:
                error_msg = response.get("error", "unknown error") if response else "no response"
                logger.error(f"[RECONNECT] ✗ 获取 session_key 失败: {error_msg}")
                return None
                
        except Exception as e:
            logger.error(f"[RECONNECT] ✗ 请求 session_key 时发生异常: {e}")
            return None

    async def _reconnect(
        self,
        conn: StreamConnection,
        fps: int,
        bitrate: int,
    ) -> None:
        """
        自动重连逻辑（指数退避）- 改进版：获取新 session_key 和 stream_url

        Args:
            conn: 连接对象
            fps: 目标帧率
            bitrate: 目标码率
        """
        device_id = conn.device_id
        original_conn_id = id(conn)  # 记录原始连接对象 ID
        retry_count = 0

        while retry_count < self._max_retries and not conn._stop_event.is_set():
            retry_count += 1
            conn._retry_count = retry_count

            # 计算退避延迟：指数增长，但不超过最大值
            delay = min(
                self._base_retry_delay * (2 ** (retry_count - 1)),
                self._max_retry_delay
            )

            logger.info(f"[RECONNECT] 设备 {device_id} 第 {retry_count}/{self._max_retries} 次重连 "
                       f"将在 {delay:.1f}s 后尝试...")

            await asyncio.sleep(delay)

            # 检查是否已有新连接（由新的 stream.start 命令创建）
            # 必须在 _cleanup_connection 之前检查，避免清理新连接
            if device_id in self._connections:
                existing_conn = self._connections[device_id]
                # 如果是新的连接对象，取消重连
                if id(existing_conn) != original_conn_id:
                    logger.info(f"[RECONNECT] 设备 {device_id} 已有新连接（ID: {id(existing_conn)} vs 原始: {original_conn_id}），取消重连")
                    return
                else:
                    logger.info(f"[RECONNECT] 设备 {device_id} 仍是旧连接，继续重连流程")

            # 复用现有的 session_key 和 stream_url，不请求新的
            # 请求新 session_key 会触发 GenerateSessionTokens → 发送 stream.start → 重复连接
            session_key_to_use = conn.session_key
            stream_url_to_use = conn.stream_url
            
            if not session_key_to_use or not stream_url_to_use:
                logger.warning(f"[RECONNECT] 设备 {device_id} 没有可用的 session_key/stream_url，尝试请求新的")
                session_info = await self._request_new_session_key(device_id)
                if not session_info:
                    logger.warning(f"[RECONNECT] 无法获取新的 session_key，重连失败")
                    continue
                session_key_to_use = session_info["session_key"]
                stream_url_to_use = session_info.get("stream_url")
                if not stream_url_to_use:
                    base_url = conn.stream_url.split("?")[0] if "?" in conn.stream_url else conn.stream_url
                    if not base_url or "ws://" not in base_url:
                        settings = get_settings()
                        base_url = f"ws://{settings.stream_host}:8081/ws/agent"
                    stream_url_to_use = f"{base_url}?session_key={session_key_to_use}"
            
            logger.info(f"[RECONNECT] 使用现有 session_key 进行重连")

            # 清理旧连接
            await self._cleanup_connection(device_id)

            # 再次检查是否有新连接（可能在 _cleanup_connection 期间创建）
            if device_id in self._connections:
                logger.info(f"[RECONNECT] 设备 {device_id} 在清理期间收到新连接，取消重连")
                return

            # 最后一次检查是否有新连接
            if device_id in self._connections:
                logger.info(f"[RECONNECT] 设备 {device_id} 在请求 session_key 期间收到新连接，取消重连")
                return

            # 尝试重新连接
            logger.info(f"[RECONNECT] 设备 {device_id} 开始重连...")
            success = await self.connect(
                device_id=device_id,
                stream_url=stream_url_to_use,
                session_key=session_key_to_use,
                fps=fps,
                bitrate=bitrate,
            )

            if success:
                logger.info(f"[RECONNECT] ✓ 设备 {device_id} 重连成功！")
                # 更新连接对象中的 session_key 和 stream_url
                new_conn = self._connections.get(device_id)
                if new_conn:
                    new_conn.session_key = session_key_to_use
                    new_conn.stream_url = stream_url_to_use
                    new_conn._retry_count = 0
                return
            else:
                logger.warning(f"[RECONNECT] ✗ 设备 {device_id} 第 {retry_count} 次重连失败")

        # 所有重试都失败
        logger.error(f"[RECONNECT] 设备 {device_id} 重连失败，已达最大重试次数 ({self._max_retries})")

    async def disconnect(self, device_id: str) -> None:
        """Disconnect from Stream Server"""
        async with self._lock:
            await self._cleanup_connection(device_id)

    async def _cleanup_connection(self, device_id: str) -> None:
        """Clean up connection resources"""
        conn = self._connections.pop(device_id, None)
        if conn is None:
            return

        # Signal stop
        conn._stop_event.set()
        conn.connected = False

        # 取消监控任务
        if conn._monitor_task and not conn._monitor_task.done():
            conn._monitor_task.cancel()
            try:
                await conn._monitor_task
            except asyncio.CancelledError:
                pass

        # 取消控制消息接收任务
        if conn._receive_task and not conn._receive_task.done():
            conn._receive_task.cancel()
            try:
                await conn._receive_task
            except asyncio.CancelledError:
                pass

        # Stop scrcpy capture - 先停止 scrcpy，再关闭 WebSocket
        # 同时检查 conn._scrcpy_started 和 ScrcpyManager._clients，防止状态不一致
        scrcpy_manager = self._get_scrcpy_manager()
        if conn._scrcpy_started or device_id in scrcpy_manager._clients:
            if not conn._scrcpy_started:
                logger.warning(f"[CLEANUP] conn._scrcpy_started=False 但 scrcpy_manager 有残留 client: {device_id}")
            from container import get_android_manager
            android_manager = get_android_manager()
            device_info = await android_manager.get_device(device_id)
            if device_info:
                await scrcpy_manager.stop_capture(device_id, device_info.adb_serial)
            # 强制清理 scrcpy_manager 中的残留 client
            if device_id in scrcpy_manager._clients:
                logger.warning(f"[CLEANUP] 强制清理残留 scrcpy client: {device_id}")
                del scrcpy_manager._clients[device_id]
            conn._scrcpy_started = False

        # 给 scrcpy 进程一点时间退出 - 轮询验证确保真正停止
        for attempt in range(15):
            await asyncio.sleep(0.2)
            scrcpy_stopped = not scrcpy_manager.is_capturing(device_id)
            if scrcpy_stopped:
                logger.info(f"[CLEANUP] scrcpy 已停止 (等待 {attempt + 1} 次)")
                break
        else:
            logger.warning(f"[CLEANUP] scrcpy 停止等待超时，强制继续")

        # Close WebSocket
        if conn.websocket and not conn.websocket.closed:
            await conn.websocket.close()

        logger.info(
            f"Disconnected from Stream Server for device {device_id}, "
            f"frames_sent={conn.frames_sent}, bytes_sent={conn.bytes_sent}, "
            f"dropped_frames={conn._dropped_frames}"
        )

    async def _receive_control_messages(self, conn: StreamConnection) -> None:
        """
        接收 Stream Server 转发的用户控制消息，转发到 scrcpy 控制通道。

        控制路径: 用户 → 前端 WS → Stream Server → Agent WS → scrcpy
        """
        device_id = conn.device_id
        logger.info(f"[CONTROL] 启动控制消息接收器, device_id: {device_id}")

        try:
            async for msg in conn.websocket:
                if not conn.connected:
                    break

                if msg.type == aiohttp.WSMsgType.TEXT:
                    try:
                        data = json.loads(msg.data)
                        msg_type = data.get("type")

                        # 记录所有收到的控制消息
                        logger.info(f"[CONTROL] 收到消息: type={msg_type}, device_id={device_id}, data={data}")

                        if msg_type == "touch":
                            await self.send_input(device_id, "touch", data)
                        elif msg_type == "key":
                            await self.send_input(device_id, "key", data)
                        elif msg_type == "text":
                            await self.send_input(device_id, "text", data)
                        elif msg_type == "scroll":
                            await self.send_input(device_id, "scroll", data)
                        elif msg_type == "ping":
                            await conn.websocket.send_json({"type": "pong"})
                        elif msg_type == "connect":
                            logger.debug(f"[CONTROL] Connect acknowledged for {device_id}")
                        elif msg_type == "request_key_frame":
                            if conn._last_keyframe:
                                try:
                                    await conn.websocket.send_bytes(conn._last_keyframe)
                                    logger.info(f"[CONTROL] Sent cached keyframe ({len(conn._last_keyframe)} bytes) on request")
                                except Exception as e:
                                    logger.warning(f"[CONTROL] Failed to send keyframe: {e}")
                        elif msg_type == "user_disconnected":
                            logger.info(f"[CONTROL] 用户主动断开设备 {device_id} 的连接")
                            # 用户主动断开，设置停止事件以防止自动重连
                            conn._stop_event.set()
                            conn.connected = False
                            # 取消监控任务（防止触发重连）
                            if conn._monitor_task and not conn._monitor_task.done():
                                conn._monitor_task.cancel()
                            # 注意：不能在这里调用 _cleanup_connection！
                            # _cleanup_connection 会 cancel _receive_task（即当前任务自身），
                            # 导致 CancelledError 在清理 scrcpy 和关闭 WebSocket 之前就中断。
                            # scrcpy 的清理由 _start_scrcpy_capture 的 finally 块负责。
                            # WebSocket 关闭由 Stream Server 端（DisconnectAgent）负责。
                            break
                        # 忽略其他消息类型 (video_frame 是二进制，不在这里处理)

                    except json.JSONDecodeError:
                        logger.warning(f"[CONTROL] 无效 JSON, device_id: {device_id}")
                    except Exception as e:
                        logger.error(f"[CONTROL] 处理控制消息失败, device_id: {device_id}, error: {e}")

                elif msg.type in (aiohttp.WSMsgType.ERROR, aiohttp.WSMsgType.CLOSED):
                    logger.info(f"[CONTROL] WebSocket 已关闭, device_id: {device_id}")
                    conn.connected = False  # 通知 scrcpy 推流循环退出
                    break

        except asyncio.CancelledError:
            logger.debug(f"[CONTROL] 接收任务已取消, device_id: {device_id}")
        except Exception as e:
            logger.error(f"[CONTROL] 接收控制消息异常, device_id: {device_id}, error: {e}")
        finally:
            if conn._stop_event.is_set():
                # 主动断开：用户主动断开或外部调用 disconnect，不触发重连
                logger.info(f"[CONTROL] 控制消息接收器已停止 (主动断开，不触发重连), device_id: {device_id}")
            else:
                # 意外断开：WebSocket 异常断开，需要触发重连
                conn.connected = False
                logger.info(f"[CONTROL] 控制消息接收器已停止 (意外断开，将触发重连), device_id: {device_id}")

    async def send_input(self, device_id: str, input_type: str, data: dict) -> bool:
        """
        Send input command to device via scrcpy control channel

        Args:
            device_id: Device ID
            input_type: Input type (tap, swipe, key, text)
            data: Input data

        Returns:
            Whether command was sent successfully
        """
        scrcpy_manager = self._get_scrcpy_manager()

        try:
            if input_type == "touch":
                action = data.get("action", "tap")
                x_raw = data.get("x", 0)
                y_raw = data.get("y", 0)

                if x_raw is None or y_raw is None:
                    logger.warning(f"[INPUT] touch with None coords, skipping: x={x_raw}, y={y_raw}, device_id={device_id}")
                    return False

                client = scrcpy_manager.get_client(device_id)
                x = int(x_raw)
                y = int(y_raw)
                if client:
                    vw, vh = client.screen_size
                    if vw > 0 and vh > 0 and (x <= 10000 or y <= 10000):
                        x = int(x_raw * vw / 10000)
                        y = int(y_raw * vh / 10000)

                logger.info(f"[INPUT] touch: action={action}, x_raw={x_raw}, y_raw={y_raw}, x={x}, y={y}, client={client is not None}, screen={client.screen_size if client else 'N/A'}, device_id={device_id}")

                if action == "tap":
                    return await scrcpy_manager.send_tap(device_id, x, y)
                elif action == "long_press":
                    duration = data.get("duration", 500)
                    return await scrcpy_manager.send_long_press(device_id, x, y, duration)
                elif action == "down":
                    if client:
                        return await client.send_touch(x, y, TouchAction.DOWN)
                elif action == "up":
                    if client:
                        return await client.send_touch(x, y, TouchAction.UP)
                elif action == "move":
                    if client:
                        return await client.send_touch(x, y, TouchAction.MOVE)

            elif input_type == "swipe":
                x1_raw = int(data.get("x1", 0))
                y1_raw = int(data.get("y1", 0))
                x2_raw = int(data.get("x2", 0))
                y2_raw = int(data.get("y2", 0))
                duration = data.get("duration", 300)

                # 归一化坐标转换为像素
                client = scrcpy_manager.get_client(device_id)
                if client:
                    vw, vh = client.screen_size
                    if vw > 0 and vh > 0 and (x1_raw <= 10000 or y1_raw <= 10000):
                        x1 = int(x1_raw * vw / 10000)
                        y1 = int(y1_raw * vh / 10000)
                        x2 = int(x2_raw * vw / 10000)
                        y2 = int(y2_raw * vh / 10000)
                    else:
                        x1, y1, x2, y2 = x1_raw, y1_raw, x2_raw, y2_raw
                else:
                    x1, y1, x2, y2 = x1_raw, y1_raw, x2_raw, y2_raw

                return await scrcpy_manager.send_swipe(device_id, x1, y1, x2, y2, duration)

            elif input_type == "key":
                keycode = data.get("keycode", 0)
                logger.info(f"[INPUT] key: keycode={keycode}, device_id={device_id}")
                result = await scrcpy_manager.send_key_press(device_id, keycode)
                logger.info(f"[INPUT] key result: {result}")
                return result

            elif input_type == "text":
                text = data.get("text", "")
                return await scrcpy_manager.send_text(device_id, text)

            elif input_type == "scroll":
                x_raw = int(data.get("x", 0))
                y_raw = int(data.get("y", 0))
                dx = data.get("dx", 0)
                dy = data.get("dy", 0)

                # 归一化坐标转换为像素
                client = scrcpy_manager.get_client(device_id)
                x, y = x_raw, y_raw
                if client:
                    vw, vh = client.screen_size
                    if vw > 0 and vh > 0 and (x_raw <= 10000 or y_raw <= 10000):
                        x = int(x_raw * vw / 10000)
                        y = int(y_raw * vh / 10000)

                hscroll = max(-1.0, min(float(dx), 1.0))
                vscroll = max(-1.0, min(float(dy), 1.0))

                return await scrcpy_manager.send_scroll(device_id, x, y, hscroll, vscroll)

            elif input_type == "pinch":
                center_x = data.get("center_x", 0)
                center_y = data.get("center_y", 0)
                start_distance = data.get("start_distance", 100)
                end_distance = data.get("end_distance", 50)
                duration = data.get("duration", 300)
                return await scrcpy_manager.send_pinch(
                    device_id, center_x, center_y, start_distance, end_distance, duration
                )

            else:
                logger.warning(f"Unknown input type: {input_type}")
                return False

        except Exception as e:
            logger.error(f"Failed to send input command: {e}")
            return False

        return False

    async def send_input_ack(self, device_id: str, message: dict) -> bool:
        """Send acknowledgment for input events"""
        conn = self._connections.get(device_id)
        if not conn or not conn.connected or not conn.websocket:
            return False

        try:
            await conn.websocket.send_json(message)
            return True
        except Exception as e:
            logger.error(f"Failed to send input ack: {e}")
            return False

    def is_connected(self, device_id: str) -> bool:
        """Check if connected for a device"""
        conn = self._connections.get(device_id)
        return conn.connected if conn else False

    def get_stats(self, device_id: str = None) -> dict:
        """Get connection statistics"""
        if device_id:
            conn = self._connections.get(device_id)
            if conn:
                return {
                    "device_id": device_id,
                    "connected": conn.connected,
                    "frames_sent": conn.frames_sent,
                    "bytes_sent": conn.bytes_sent,
                    "fps": conn.fps,
                    "bitrate": conn.bitrate,
                    "last_frame_time": conn.last_frame_time,
                    "scrcpy_started": conn._scrcpy_started,
                    # 新增背压统计
                    "pending_frames": conn._pending_frame_count,
                    "dropped_frames": conn._dropped_frames,
                    # 拥塞自适应状态
                    "congested": conn._congested,
                    "send_latency_ms": round(conn._send_latency_ewma * 1000, 1),
                    "effective_max_pending": conn._effective_max_pending,
                }
            return {"device_id": device_id, "connected": False}

        return {
            "total_connections": len(self._connections),
            "connections": [
                self.get_stats(device_id)
                for device_id in self._connections
            ],
        }

    async def close_all(self) -> None:
        """Close all connections"""
        device_ids = list(self._connections.keys())
        for device_id in device_ids:
            await self.disconnect(device_id)

        # Close aiohttp session
        if self._session and not self._session.closed:
            await self._session.close()
            self._session = None

        # Stop all scrcpy captures
        if self._scrcpy_manager:
            await self._scrcpy_manager.stop_all()


# Global instance
stream_client = StreamServerClient()
