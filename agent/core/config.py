"""
Agent 配置管理
Agent 作为边缘节点，只通过 NATS 进行外部通信
不直接连接 MongoDB、Redis 或 API Gateway
"""
from functools import lru_cache
from typing import Optional, Literal

from pydantic import Field
from pydantic_settings import BaseSettings, SettingsConfigDict


class ServerConfig(BaseSettings):
    """服务器配置"""

    model_config = SettingsConfigDict(env_prefix="SERVER_")

    host: str = Field(default="0.0.0.0", description="监听地址")
    port: int = Field(default=8080, description="监听端口")
    debug: bool = Field(default=False, description="调试模式")


class NATSConfig(BaseSettings):
    """NATS 配置 - Agent 唯一的外部通信通道"""

    model_config = SettingsConfigDict(env_prefix="NATS_")

    url: str = Field(default="nats://localhost:4222", description="NATS URL")
    cluster_id: str = Field(default="cloudphone", description="集群 ID")
    client_id: str = Field(default="agent", description="客户端 ID")


class MinIOConfig(BaseSettings):
    """MinIO 配置 - 用于备份存储"""

    model_config = SettingsConfigDict(env_prefix="MINIO_")

    endpoint: str = Field(default="localhost:9000", description="MinIO 端点")
    access_key: str = Field(default="minioadmin", description="访问密钥")
    secret_key: str = Field(default="minioadmin", description="秘密密钥")
    secure: bool = Field(default=False, description="使用 HTTPS")
    region: str = Field(default="us-east-1", description="区域")
    bucket: str = Field(default="cloudphone-backups", description="存储桶")


class AndroidConfig(BaseSettings):
    """Android 容器配置"""

    model_config = SettingsConfigDict(env_prefix="ANDROID_")

    emulator_path: str = Field(default="/opt/android/emulator", description="模拟器路径")
    adb_path: str = Field(default="/opt/android/platform-tools/adb", description="ADB 路径")
    container_runtime: str = Field(default="docker", description="容器运行时")
    base_image: str = Field(default="cloudphone/android:13", description="基础镜像")
    max_devices: int = Field(default=50, description="最大设备数")
    default_cpu: int = Field(default=2, description="默认 CPU 核心数")
    default_memory: int = Field(default=2048, description="默认内存 MB")
    default_storage: int = Field(default=8192, description="默认存储 MB")


class StreamConfig(BaseSettings):
    """流媒体配置"""

    model_config = SettingsConfigDict(env_prefix="STREAM_")

    fps: int = Field(default=30, description="帧率")
    quality: int = Field(default=80, description="画质 1-100")
    video_bitrate: int = Field(default=2000000, description="视频比特率")
    audio_bitrate: int = Field(default=128000, description="音频比特率")
    keyframe_interval: int = Field(default=30, description="关键帧间隔")
    screenshot_format: str = Field(default="jpeg", description="截图格式")
    use_real_capture: bool = Field(default=False, description="使用真实屏幕捕获")
    bitrate: int = Field(default=4, description="视频比特率 (Mbps)")
    scrcpy_server_path: str = Field(default="/usr/local/share/scrcpy/scrcpy-server", description="scrcpy server 路径")


class ControlConfig(BaseSettings):
    """控制配置"""

    model_config = SettingsConfigDict(env_prefix="CONTROL_")

    touch_sensitivity: float = Field(default=1.0, description="触摸灵敏度")
    swipe_duration: int = Field(default=300, description="滑动持续时间 ms")
    input_timeout: int = Field(default=5000, description="输入超时 ms")


class LogConfig(BaseSettings):
    """日志配置"""

    model_config = SettingsConfigDict(env_prefix="LOG_")

    level: str = Field(default="INFO", description="日志级别")
    format: str = Field(default="<green>{time:YYYY-MM-DD HH:mm:ss}</green> | <level>{level: <8}</level> | <cyan>{name}</cyan>:<cyan>{function}</cyan>:<cyan>{line}</cyan> - <level>{message}</level>")
    file: Optional[str] = Field(default=None, description="日志文件路径")
    rotation: str = Field(default="100 MB", description="日志轮转")
    retention: str = Field(default="7 days", description="日志保留")


class ProxyConfig(BaseSettings):
    """代理配置 - 用于 Android 容器网络代理"""

    model_config = SettingsConfigDict(env_prefix="PROXY_")

    enabled: bool = Field(default=False, description="是否启用代理")
    url: str = Field(default="", description="代理地址 (socks5://host:port 或 http://host:port)")
    dns: str = Field(default="8.8.8.8", description="DNS 服务器")
    image: str = Field(default="ghcr.io/xjasonlyu/tun2socks:latest", description="tun2socks 镜像")


class Settings(BaseSettings):
    """全局配置 - Agent 只通过 NATS 通信，不直接连接数据库"""

    model_config = SettingsConfigDict(env_file=".env", env_file_encoding="utf-8", extra="ignore")

    # 环境标识
    env: str = Field(default="development", description="运行环境")

    # Agent 标识
    agent_id: str = Field(default="agent-001", description="Agent ID")
    agent_name: str = Field(default="Agent Node 1", description="Agent 名称")
    agent_host: str = Field(default="", description="Agent 主机地址")
    agent_labels: dict = Field(default_factory=dict, description="Agent 标签")

    # 资源限制
    max_devices: int = Field(default=50, description="最大设备数")
    max_cpu_cores: int = Field(default=16, description="最大 CPU 核心数")
    max_memory_mb: int = Field(default=32768, description="最大内存 MB")

    # 版本
    version: str = Field(default="1.0.0", description="Agent 版本")

    # 子配置 - 只保留必要的配置
    server: ServerConfig = Field(default_factory=ServerConfig)
    nats: NATSConfig = Field(default_factory=NATSConfig)
    minio: MinIOConfig = Field(default_factory=MinIOConfig)
    android: AndroidConfig = Field(default_factory=AndroidConfig)
    stream: StreamConfig = Field(default_factory=StreamConfig)
    control: ControlConfig = Field(default_factory=ControlConfig)
    log: LogConfig = Field(default_factory=LogConfig)
    proxy: ProxyConfig = Field(default_factory=ProxyConfig)


@lru_cache
def get_settings() -> Settings:
    """获取配置单例"""
    return Settings()
