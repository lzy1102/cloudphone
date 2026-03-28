"""
iOS VM Client

与 Swift VM Manager 的 HTTP 通信客户端
"""

import asyncio
import json
from dataclasses import dataclass
from enum import Enum
from typing import Optional

import aiohttp


class VMStatus(str, Enum):
    """虚拟机状态"""
    CREATING = "creating"
    RUNNING = "running"
    STOPPED = "stopped"
    ERROR = "error"


@dataclass
class Resolution:
    """分辨率"""
    width: int
    height: int

    @classmethod
    def from_dict(cls, data: dict) -> "Resolution":
        return cls(width=data["width"], height=data["height"])

    def to_dict(self) -> dict:
        return {"width": self.width, "height": self.height}


@dataclass
class VMInfo:
    """虚拟机信息"""
    id: str
    status: VMStatus
    resolution: Resolution
    created_at: str

    @classmethod
    def from_dict(cls, data: dict) -> "VMInfo":
        return cls(
            id=data["id"],
            status=VMStatus(data["status"]),
            resolution=Resolution.from_dict(data["resolution"]),
            created_at=data["createdAt"],
        )


@dataclass
class TouchEvent:
    """触控事件"""
    x: float
    y: float
    phase: str  # began, moved, ended, cancelled

    def to_dict(self) -> dict:
        return {"x": self.x, "y": self.y, "phase": self.phase}


@dataclass
class KeyEvent:
    """键盘事件"""
    key_code: int
    is_down: bool

    def to_dict(self) -> dict:
        return {"keyCode": self.key_code, "isDown": self.is_down}


class iOSVMError(Exception):
    """iOS VM 错误"""
    pass


class iOSVMClient:
    """
    iOS 虚拟机管理客户端

    通过 HTTP API 与 Swift VM Manager 通信

    用法:
        async with iOSVMClient("http://localhost:8090") as client:
            # 创建虚拟机
            vm = await client.create_vm(
                vm_id="ios-001",
                resolution=Resolution(1170, 2532)
            )

            # 获取屏幕截图
            screenshot = await client.capture_screen("ios-001")

            # 发送触控事件
            await client.send_touch("ios-001", 100, 200)
    """

    def __init__(self, base_url: str = "http://localhost:8090", timeout: float = 30.0):
        self.base_url = base_url.rstrip("/")
        self.timeout = aiohttp.ClientTimeout(total=timeout)
        self._session: Optional[aiohttp.ClientSession] = None

    async def __aenter__(self) -> "iOSVMClient":
        await self.connect()
        return self

    async def __aexit__(self, exc_type, exc_val, exc_tb):
        await self.close()

    async def connect(self):
        """建立连接"""
        if self._session is None:
            self._session = aiohttp.ClientSession(timeout=self.timeout)

    async def close(self):
        """关闭连接"""
        if self._session:
            await self._session.close()
            self._session = None

    async def _request(
        self,
        method: str,
        path: str,
        json_data: Optional[dict] = None,
        return_json: bool = True,
    ) -> any:
        """发送 HTTP 请求"""
        if self._session is None:
            await self.connect()

        url = f"{self.base_url}{path}"

        try:
            async with self._session.request(method, url, json=json_data) as resp:
                if resp.status >= 400:
                    error_data = await resp.json()
                    raise iOSVMError(error_data.get("error", f"HTTP {resp.status}"))

                if return_json:
                    return await resp.json()
                else:
                    return await resp.read()
        except aiohttp.ClientError as e:
            raise iOSVMError(f"Connection error: {e}")

    # ==================== VM 生命周期 ====================

    async def create_vm(
        self,
        vm_id: str,
        ipsw_path: Optional[str] = None,
        resolution: Optional[Resolution] = None,
        cpu_count: Optional[int] = None,
        memory_mb: Optional[int] = None,
    ) -> VMInfo:
        """
        创建并启动虚拟机

        Args:
            vm_id: 虚拟机 ID
            ipsw_path: iOS IPSW 文件路径
            resolution: 分辨率
            cpu_count: CPU 核心数
            memory_mb: 内存大小 (MB)

        Returns:
            VMInfo: 虚拟机信息
        """
        data = {"id": vm_id}

        if ipsw_path:
            data["ipswPath"] = ipsw_path
        if resolution:
            data["resolution"] = resolution.to_dict()
        if cpu_count:
            data["cpuCount"] = cpu_count
        if memory_mb:
            data["memoryMB"] = memory_mb

        result = await self._request("POST", "/vms", json_data=data)
        return VMInfo.from_dict(result)

    async def get_vm(self, vm_id: str) -> VMInfo:
        """获取虚拟机信息"""
        result = await self._request("GET", f"/vms/{vm_id}")
        return VMInfo.from_dict(result)

    async def list_vms(self) -> list[VMInfo]:
        """列出所有虚拟机"""
        result = await self._request("GET", "/vms")
        return [VMInfo.from_dict(vm) for vm in result]

    async def delete_vm(self, vm_id: str) -> None:
        """删除虚拟机"""
        await self._request("DELETE", f"/vms/{vm_id}")

    async def restart_vm(self, vm_id: str) -> VMInfo:
        """重启虚拟机"""
        result = await self._request("POST", f"/vms/{vm_id}/restart")
        return VMInfo.from_dict(result)

    # ==================== 屏幕采集 ====================

    async def capture_screen(self, vm_id: str) -> bytes:
        """
        获取屏幕截图

        Args:
            vm_id: 虚拟机 ID

        Returns:
            bytes: JPEG 图像数据
        """
        return await self._request("GET", f"/vms/{vm_id}/screen", return_json=False)

    async def start_screen_stream(self, vm_id: str) -> None:
        """
        启动屏幕流 (WebSocket)

        注意: 需要使用 WebSocket 连接
        """
        # TODO: 实现 WebSocket 连接
        pass

    # ==================== 输入控制 ====================

    async def send_touch(
        self,
        vm_id: str,
        x: float,
        y: float,
        phase: str = "ended",
    ) -> None:
        """
        发送触控事件

        Args:
            vm_id: 虚拟机 ID
            x: X 坐标
            y: Y 坐标
            phase: 触控阶段 (began, moved, ended, cancelled)
        """
        await self._request(
            "POST",
            f"/vms/{vm_id}/input",
            json_data={
                "type": "touch",
                "touch": TouchEvent(x=x, y=y, phase=phase).to_dict(),
            },
        )

    async def send_tap(self, vm_id: str, x: float, y: float) -> None:
        """发送点击事件 (简化版)"""
        # 先发送 began，再发送 ended
        await self.send_touch(vm_id, x, y, phase="began")
        await asyncio.sleep(0.01)  # 10ms
        await self.send_touch(vm_id, x, y, phase="ended")

    async def send_swipe(
        self,
        vm_id: str,
        start_x: float,
        start_y: float,
        end_x: float,
        end_y: float,
        duration_ms: int = 300,
    ) -> None:
        """
        发送滑动事件

        Args:
            vm_id: 虚拟机 ID
            start_x: 起始 X 坐标
            start_y: 起始 Y 坐标
            end_x: 结束 X 坐标
            end_y: 结束 Y 坐标
            duration_ms: 持续时间 (毫秒)
        """
        steps = 10
        delay = duration_ms / steps / 1000

        # 开始
        await self.send_touch(vm_id, start_x, start_y, phase="began")

        # 移动
        for i in range(1, steps):
            progress = i / steps
            x = start_x + (end_x - start_x) * progress
            y = start_y + (end_y - start_y) * progress
            await self.send_touch(vm_id, x, y, phase="moved")
            await asyncio.sleep(delay)

        # 结束
        await self.send_touch(vm_id, end_x, end_y, phase="ended")

    async def send_key(self, vm_id: str, key_code: int, is_down: bool = True) -> None:
        """
        发送键盘事件

        Args:
            vm_id: 虚拟机 ID
            key_code: HID 键码
            is_down: 是否按下
        """
        await self._request(
            "POST",
            f"/vms/{vm_id}/input",
            json_data={
                "type": "key",
                "key": KeyEvent(key_code=key_code, is_down=is_down).to_dict(),
            },
        )

    async def send_text(self, vm_id: str, text: str) -> None:
        """
        发送文本输入

        Args:
            vm_id: 虚拟机 ID
            text: 要输入的文本
        """
        await self._request(
            "POST",
            f"/vms/{vm_id}/input",
            json_data={"type": "text", "text": text},
        )

    # ==================== 健康检查 ====================

    async def health_check(self) -> bool:
        """检查 VM Manager 健康状态"""
        try:
            result = await self._request("GET", "/health")
            return result.get("status") == "ok"
        except iOSVMError:
            return False


# HID 键码常量
class KeyCode:
    """HID 键码常量"""

    # 字母键
    A = 0x04
    B = 0x05
    C = 0x06
    D = 0x07
    E = 0x08
    F = 0x09
    G = 0x0A
    H = 0x0B
    I = 0x0C
    J = 0x0D
    K = 0x0E
    L = 0x0F
    M = 0x10
    N = 0x11
    O = 0x12
    P = 0x13
    Q = 0x14
    R = 0x15
    S = 0x16
    T = 0x17
    U = 0x18
    V = 0x19
    W = 0x1A
    X = 0x1B
    Y = 0x1C
    Z = 0x1D

    # 数字键
    NUM_1 = 0x1E
    NUM_2 = 0x1F
    NUM_3 = 0x20
    NUM_4 = 0x21
    NUM_5 = 0x22
    NUM_6 = 0x23
    NUM_7 = 0x24
    NUM_8 = 0x25
    NUM_9 = 0x26
    NUM_0 = 0x27

    # 特殊键
    ENTER = 0x28
    ESCAPE = 0x29
    BACKSPACE = 0x2A
    TAB = 0x2B
    SPACE = 0x2C
    MINUS = 0x2D
    EQUAL = 0x2E

    # 方向键
    RIGHT = 0x4F
    LEFT = 0x50
    DOWN = 0x51
    UP = 0x52

    # 修饰键
    LEFT_CONTROL = 0xE0
    LEFT_SHIFT = 0xE1
    LEFT_ALT = 0xE2
    LEFT_GUI = 0xE3  # Command on Mac
    RIGHT_CONTROL = 0xE4
    RIGHT_SHIFT = 0xE5
    RIGHT_ALT = 0xE6
    RIGHT_GUI = 0xE7
