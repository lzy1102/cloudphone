"""
Agent 配置管理
Agent 作为边缘节点，只通过 NATS 进行外部通信
不暴露任何 HTTP 服务，纯后台进程
"""
import os
from functools import lru_cache
from typing import Optional, Dict, Any

from pydantic import Field
from pydantic_settings import BaseSettings, SettingsConfigDict


class NATSConfig(BaseSettings):
    """NATS 配置 - Agent 唯一的外部通信通道"""

    model_config = SettingsConfigDict(env_prefix="NATS_")

    url: str = Field(default="nats://localhost:4222", description="NATS URL")
    cluster_id: str = Field(default="cloudphone", description="集群 ID")
    client_id: str = Field(default="agent", description="客户端 ID")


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
    network: str = Field(default="cloudphone_cloudphone-network", description="Docker 网络")
    internal_network: bool = Field(default=True, description="使用内部网络模式 (不映射端口到宿主机)")
    # KVM 配置
    use_kvm: bool = Field(default=True, description="是否使用 KVM 硬件加速 (需要在 BIOS 中启用 VT-x/AMD-V)")
    kvm_auto_detect: bool = Field(default=True, description="自动检测 KVM 支持，如果不可用则自动禁用")
    # GPU 配置
    use_gpu: bool = Field(default=True, description="是否使用宿主机 GPU 加速 (需要 /dev/dri 设备)")
    gpu_auto_detect: bool = Field(default=True, description="自动检测 GPU 支持，如果不可用则回退到软件渲染")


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
    image: str = Field(default="ghcr.io/sagernet/sing-box:latest", description="代理引擎镜像")
    engine: str = Field(default="sing-box", description="代理引擎: sing-box / tun2socks")


class Settings(BaseSettings):
    """全局配置 - Agent 只通过 NATS 通信，无 HTTP 服务"""

    model_config = SettingsConfigDict(env_file=".env", env_file_encoding="utf-8", extra="ignore")

    # 环境标识
    env: str = Field(default="development", description="运行环境")

    # Agent 标识
    agent_id: str = Field(default="agent-001", description="Agent ID")
    agent_name: str = Field(default="", description="Agent 名称 (默认使用 agent_id)")
    agent_host: str = Field(default="", description="Agent 主机地址")
    agent_platform: str = Field(default="", description="Agent 平台类型 (android/ios), 留空自动检测")
    agent_labels: Dict[str, Any] = Field(default_factory=dict, description="Agent 额外标签")

    # 资源限制
    max_devices: int = Field(default=50, description="最大设备数")
    max_cpu_cores: int = Field(default=16, description="最大 CPU 核心数")
    max_memory_mb: int = Field(default=32768, description="最大内存 MB")

    # 版本
    version: str = Field(default="1.0.0", description="Agent 版本")

    # 子配置 - Agent 只通过 NATS 通信，存储使用预签名 URL
    nats: NATSConfig = Field(default_factory=NATSConfig)
    android: AndroidConfig = Field(default_factory=AndroidConfig)
    stream: StreamConfig = Field(default_factory=StreamConfig)
    control: ControlConfig = Field(default_factory=ControlConfig)
    log: LogConfig = Field(default_factory=LogConfig)
    proxy: ProxyConfig = Field(default_factory=ProxyConfig)

    def get_platform(self) -> str:
        """
        获取平台类型，优先级：
        1. agent_platform 环境变量
        2. 自动检测 (iOS VM Manager 或 Android)
        """
        if self.agent_platform:
            return self.agent_platform.lower()

        # 自动检测平台
        # iOS: 检查是否存在 iOS VM Manager
        ios_manager_url = os.environ.get("IOS_VM_MANAGER_URL", "http://localhost:8090")
        if self._check_ios_manager(ios_manager_url):
            return "ios"

        # 默认为 Android
        return "android"

    def _check_ios_manager(self, url: str) -> bool:
        """检查 iOS VM Manager 是否可用"""
        try:
            import requests
            resp = requests.get(f"{url}/health", timeout=2)
            return resp.status_code == 200
        except Exception:
            return False

    def get_labels(self) -> Dict[str, Any]:
        """
        获取完整标签，包含平台标签和 KVM 支持状态
        合并 platform 和用户自定义标签
        """
        labels = {
            "platform": self.get_platform(),
            "kvm_supported": self._check_kvm_support(),
        }
        # 合并用户自定义标签（允许覆盖 platform 和 kvm_supported）
        labels.update(self.agent_labels)
        return labels

    def _check_kvm_support(self) -> bool:
        """
        检查 KVM 是否可用
        1. 检查 /dev/kvm 是否存在
        2. 检查是否有读写权限
        3. 考虑 use_kvm 配置开关
        """
        # 如果配置明确禁用 KVM，直接返回 False
        if not self.android.use_kvm:
            return False

        # 检查 /dev/kvm 是否存在且有权限
        kvm_path = "/dev/kvm"
        if not os.path.exists(kvm_path):
            return False

        # 检查读写权限
        if not (os.access(kvm_path, os.R_OK) and os.access(kvm_path, os.W_OK)):
            return False

        return True


@lru_cache
def get_settings() -> Settings:
    """获取配置单例"""
    return Settings()
