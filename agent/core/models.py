import uuid
from datetime import datetime
from enum import Enum
from typing import Any, Dict, List, Optional

from pydantic import BaseModel, Field


class DeviceStatus(str, Enum):
    CREATING = "creating"
    PENDING = "pending"
    STARTING = "starting"
    RUNNING = "running"
    STOPPING = "stopping"
    STOPPED = "stopped"
    ERROR = "error"
    DELETED = "deleted"


class DeviceConfig(BaseModel):
    cpu: int = Field(default=2, description="CPU 核心数")
    memory: int = Field(default=2048, description="内存 MB")
    storage: int = Field(default=8192, description="存储 MB")
    width: int = Field(default=1080, description="屏幕宽度")
    height: int = Field(default=2340, description="屏幕高度")
    dpi: int = Field(default=443, description="屏幕 DPI")
    fps: int = Field(default=30, description="帧率")
    android_version: str = Field(default="13", description="Android 版本")
    android_image: str = Field(default="", description="Android 镜像")
    locale: str = Field(default="zh_CN", description="语言区域")
    timezone: str = Field(default="Asia/Shanghai", description="时区")
    proxy_enabled: bool = Field(default=False, description="是否启用代理")
    proxy_url: Optional[str] = Field(default=None, description="代理地址")
    proxy_dns: str = Field(default="8.8.8.8", description="代理 DNS 服务器")
    proxy_region: str = Field(default="", description="代理出口地区 CN/US/...，用于四件套一致性校验")
    device_profile: str = Field(default="", description="设备伪装档案，为空则按device_id自动分配")
    latitude: Optional[float] = Field(default=None, description="初始GPS纬度")
    longitude: Optional[float] = Field(default=None, description="初始GPS经度")
    adb_keys: Optional[list] = Field(default=None, description="用户 ADB 公钥（secure 模式授权）")


class Device(BaseModel):
    id: str = Field(default_factory=lambda: str(uuid.uuid4()))
    device_id: str = Field(default_factory=lambda: f"D{uuid.uuid4().hex[:8].upper()}")
    user_id: str
    name: str
    config: DeviceConfig = Field(default_factory=DeviceConfig)
    status: DeviceStatus = Field(default=DeviceStatus.PENDING)
    container_id: Optional[str] = None
    proxy_container_id: Optional[str] = None
    adb_port: Optional[int] = None
    stream_port: Optional[int] = None
    agent_id: str = ""
    created_at: datetime = Field(default_factory=datetime.utcnow)
    updated_at: datetime = Field(default_factory=datetime.utcnow)
    last_active_at: Optional[datetime] = None
    error_message: Optional[str] = None
    tags: List[str] = Field(default_factory=list)
    metadata: Dict[str, Any] = Field(default_factory=dict)
