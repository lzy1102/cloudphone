"""
Android 容器管理器
整合容器运行时、ADB 客户端和端口管理器
"""
import asyncio
import hashlib
import json
import os
import urllib.parse
import uuid
import subprocess
import tempfile
from typing import Any, Dict, List, Optional
from dataclasses import dataclass
from datetime import datetime
from enum import Enum

from loguru import logger

from .runtime import (
    ContainerRuntime,
    ContainerInfo,
    ContainerStatus,
    DockerRuntime,
    get_container_runtime,
)
from .port_manager import PortManager, PortType, get_port_manager
from .adb_client import ADBClient, DeviceState, get_adb_client


class AndroidDeviceStatus(str, Enum):
    """Android 设备状态"""
    CREATING = "creating"       # 创建中
    STARTING = "starting"       # 启动中
    RUNNING = "running"         # 运行中
    STOPPING = "stopping"       # 停止中
    STOPPED = "stopped"         # 已停止
    ERROR = "error"             # 错误
    UNKNOWN = "unknown"         # 未知


@dataclass
class AndroidDeviceConfig:
    """Android 设备配置"""
    name: str
    image: str = "budtmo/docker-android:emulator_11.0"
    cpu_cores: int = 2
    memory_mb: int = 4096
    storage_gb: int = 16
    resolution: str = "1080x1920"
    dpi: int = 320
    network: str = "cloudphone_cloudphone-network"
    internal_network: bool = True
    proxy_enabled: bool = False
    proxy_url: str = ""
    proxy_dns: str = "8.8.8.8"
    proxy_image: str = "ghcr.io/sagernet/sing-box:latest"
    proxy_engine: str = "sing-box"  # sing-box / tun2socks
    device_profile: str = ""
    timezone: str = "Asia/Shanghai"
    locale: str = "zh_CN"
    proxy_region: str = ""
    latitude: Optional[float] = None
    longitude: Optional[float] = None
    adb_keys: Optional[List[str]] = None  # 用户 ADB 公钥（secure 模式授权）


@dataclass
class AndroidDeviceInfo:
    """Android 设备信息"""
    id: str
    name: str
    status: AndroidDeviceStatus
    container_id: str
    image: str
    ports: Dict[str, int]
    adb_serial: str
    created_at: datetime
    config: AndroidDeviceConfig
    proxy_container_id: Optional[str] = None  # 代理容器 ID
    stats: Optional[Dict[str, Any]] = None
    error_message: Optional[str] = None


class AndroidContainerManager:
    """Android 容器管理器"""

    # 默认 Android 镜像
    DEFAULT_IMAGE = "redroid/redroid:12.0.0_64only-latest"

    # 代理引擎镜像
    SINGBOX_IMAGE = "ghcr.io/sagernet/sing-box:latest"
    TUN2SOCKS_IMAGE = "ghcr.io/xjasonlyu/tun2socks:latest"

    # sing-box TUN 网段（CGNAT，避开 docker 网桥 172.17/18/20，
    # 也避开 198.18.0.0/15：代理入口 IP 可能落在这个段，撞网段会导致自环）
    SINGBOX_TUN_ADDRESS = "100.89.0.1/30"
    SINGBOX_TUN_SUBNET = "100.89.0.0/30"
    # sing-box 自用直连 DNS（只给代理域名解析用，应用 DNS 全部劫持走 DoH）。
    # 用 1.1.1.1 而不用 8.8.8.8：redroid 的 DNS 就是 8.8.8.8/8.8.4.4，
    # 排除 8.8.8.8 会导致应用 DNS 一半直连泄漏。
    SINGBOX_DIRECT_DNS = "1.1.1.1"
    # 自建策略路由表（busybox ip 只认 0-255 的数字表，netd 占用 97-99/1002，取 200）
    SINGBOX_RT_TABLE = "250"
    SINGBOX_RULE_PREF = "9000"  # 必须在 netd 规则（10000+）之前
    # docker 网段直通（ADB 回程、宿主机网关访问不能进隧道）
    SINGBOX_DOCKER_BYPASS = "172.16.0.0/12"

    DEVICE_PROFILES = {
        "xiaomi_10": {
            "manufacturer": "Xiaomi",
            "brand": "Xiaomi",
            "model": "Mi 10",
            "device": "umi",
            "product": "umi",
            "board": "kona",
            "hardware": "qcom",
            "fingerprint": "Xiaomi/umi/umi:12/SKQ1.211006.001/V14.0.4.0.TJACNXM:user/release-keys",
            "android_version": "12",
            "build_id": "SKQ1.211006.001",
            "build_display": "SKQ1.211006.001 test-keys",
        },
        "samsung_s21": {
            "manufacturer": "samsung",
            "brand": "samsung",
            "model": "SM-G9910",
            "device": "o1s",
            "product": "o1szhc",
            "board": "s5e9925",
            "hardware": "qcom",
            "fingerprint": "samsung/o1szhc/o1s:13/TP1A.220624.014/G9910ZHS5FWK1:user/release-keys",
            "android_version": "13",
            "build_id": "TP1A.220624.014",
            "build_display": "TP1A.220624.014",
        },
        "pixel_6": {
            "manufacturer": "Google",
            "brand": "google",
            "model": "Pixel 6",
            "device": "oriole",
            "product": "oriole",
            "board": "oriole",
            "hardware": "oriole",
            "fingerprint": "google/oriole/oriole:13/TQ3A.230901.001/10750268:user/release-keys",
            "android_version": "13",
            "build_id": "TQ3A.230901.001",
            "build_display": "TQ3A.230901.001",
        },
        "huawei_p40": {
            "manufacturer": "HUAWEI",
            "brand": "HUAWEI",
            "model": "ANA-AL00",
            "device": "ANA",
            "product": "ANA-AL00",
            "board": "kirin990",
            "hardware": "kirin990",
            "fingerprint": "HUAWEI/ANA-AL00/HWANA:12/HUAWEIANA-AL00/102.0.0.230:user/release-keys",
            "android_version": "12",
            "build_id": "HUAWEIANA-AL00",
            "build_display": "102.0.0.230",
        },
        "oppo_find_x3": {
            "manufacturer": "OPPO",
            "brand": "OPPO",
            "model": "PEDM00",
            "device": "OP4ED1",
            "product": "PEDM00",
            "board": "qcom",
            "hardware": "qcom",
            "fingerprint": "OPPO/PEDM00/OP4ED1:13/TP1A.220905.004/PEDM00_11_C.22:user/release-keys",
            "android_version": "13",
            "build_id": "TP1A.220905.004",
            "build_display": "PEDM00_11_C.22",
        },
    }

    # 设备标签
    LABEL_PREFIX = "cloudphone"
    LABEL_DEVICE_ID = f"{LABEL_PREFIX}.device-id"
    LABEL_DEVICE_NAME = f"{LABEL_PREFIX}.device-name"
    LABEL_TYPE = f"{LABEL_PREFIX}.type"

    # Android版本 -> SDK映射（用于指纹一致性）
    ANDROID_SDK = {"12": "31", "12L": "32", "13": "33", "14": "34"}

    @staticmethod
    def _gen_serial() -> str:
        """生成真机风格serial：12位大写字母数字（去掉CP前缀，避免固定特征）"""
        import random
        import string

        alphabet = string.ascii_uppercase + string.digits
        # 首字符用字母，更接近真机
        return random.choice(string.ascii_uppercase) + "".join(
            random.choice(alphabet) for _ in range(11)
        )

    def _get_or_create_identity(self, device_id: str) -> Dict[str, str]:
        """每设备唯一的伪装身份（boot参数与开机后setprop共用，避免两次随机不一致）"""
        if not hasattr(self, "_device_identities"):
            self._device_identities: Dict[str, Dict[str, str]] = {}
        ident = self._device_identities.get(device_id)
        if not ident:
            ident = {
                "serial": self._gen_serial(),
                "android_id": uuid.uuid4().hex[:16],
            }
            self._device_identities[device_id] = ident
        return ident

    def audit_spoof_consistency(self, profile_name: str) -> List[str]:
        """检查profile指纹一致性，返回问题列表（空=通过）"""
        issues = []
        p = self.DEVICE_PROFILES.get(profile_name)
        if not p:
            return [f"unknown profile: {profile_name}"]
        fp = p.get("fingerprint", "")
        # 指纹格式 brand/product/device:version/id/display:user/release-keys
        for key in ("manufacturer", "brand", "model", "device", "product"):
            if not p.get(key):
                issues.append(f"missing {key}")
        if p.get("brand", "").lower() not in fp.lower() and p.get("device", "").lower() not in fp.lower():
            issues.append("fingerprint brand/device mismatch")
        if p.get("android_version", "") not in fp:
            issues.append("fingerprint android_version mismatch")
        return issues

    def _build_spoof_params(
        self,
        profile_name: str,
        device_id: str = "",
        timezone: str = "Asia/Shanghai",
        locale: str = "zh_CN",
    ) -> list:
        if not profile_name or profile_name not in self.DEVICE_PROFILES:
            return []
        p = self.DEVICE_PROFILES[profile_name]
        issues = self.audit_spoof_consistency(profile_name)
        if issues:
            logger.warning(f"Spoof profile {profile_name} issues: {issues}")
        if device_id:
            serial = self._get_or_create_identity(device_id)["serial"]
        else:
            serial = self._gen_serial()
        sdk = self.ANDROID_SDK.get(p["android_version"], "31")
        language = (locale or "zh_CN").split("_")[0] or "zh"
        country = (locale or "zh_CN").split("_")[1] if "_" in (locale or "") else "CN"
        return [
            f"ro.product.manufacturer={p['manufacturer']}",
            f"ro.product.brand={p['brand']}",
            f"ro.product.model={p['model']}",
            f"ro.product.device={p['device']}",
            f"ro.product.name={p['product']}",
            f"ro.product.board={p['board']}",
            # 注意：不要覆盖 ro.hardware / ro.boot.hardware / ro.board.platform，
            # 它们决定 HAL（hwcomposer/gralloc）选型，改成 qcom/kirin990 等
            # 会让 surfaceflinger 起不来然后 zygote 连带被杀，开机卡死。
            # 要伪装 SoC 请改 redroid 底包，不要改这三个属性。
            f"ro.build.fingerprint={p['fingerprint']}",
            f"ro.build.id={p['build_id']}",
            f"ro.build.display.id={p['build_display']}",
            f"ro.build.version.release={p['android_version']}",
            f"ro.build.version.sdk={sdk}",
            "ro.build.type=user",
            "ro.build.tags=release-keys",
            # 注意：不要加 ro.debuggable=0 / ro.kernel.qemu=0！
            # 前者在 userdebug 底包上会导致开机完成后 adbd 被停掉（adb 永久 offline）；
            # 后者与 redroid entrypoint 的 qemu=1 矛盾，会扰乱 USB/adb 路径。
            f"persist.sys.timezone={timezone}",
            f"persist.sys.language={language}",
            f"persist.sys.country={country}",
            f"persist.sys.locale={locale}",
            f"ro.serialno={serial}",
            f"ro.ril.devicename={p['model']}",
            "ro.telephony.default_network=10",
            "gsm.operator.numeric=46000",
            "gsm.operator.alpha=China Mobile",
            "gsm.sim.operator.numeric=46000",
            "gsm.sim.operator.alpha=China Mobile",
            "gsm.numeric=46000",
            "gsm.version.ril-impl=android qualcomm RIL 1.0",
            "ro.ril.hsxda=1",
            "ro.ril.gprsclass=12",
            "ro.ril.enable.3g.prefix=1",
            "ro.ril.vmail.46000=10086",
            "ro.com.google.gmsversion=12_r7",
            "ro.setupwizard.mode=OPTIONAL",
            "ro.com.android.dataroaming=false",
        ]

    async def _apply_spoof_after_boot(self, device_id: str, profile_name: str) -> None:
        if not profile_name or profile_name not in self.DEVICE_PROFILES:
            return
        try:
            device = self._devices.get(device_id)
            if not device:
                return

            p = self.DEVICE_PROFILES[profile_name]
            ident = self._get_or_create_identity(device_id)
            serial = ident["serial"]
            android_id = ident["android_id"]

            adb_host = os.environ.get('ADB_HOST', 'host.docker.internal')
            adb_serial = f"{adb_host}:{device.ports.get(PortType.ADB, 5555)}"

            cfg = device.config
            tz = getattr(cfg, "timezone", "Asia/Shanghai") or "Asia/Shanghai"
            adb_cmds = [
                f"settings put global device_name {p['model']}",
                f"settings put secure android_id {android_id}",
                "settings put system screen_brightness 128",
                "settings put system screen_off_timeout 600000",
                "settings put global wifi_on 1",
                "settings put global wifi_scan_always_enabled 0",
                "dumpsys battery set ac 1",
                "dumpsys battery set level 85",
                "dumpsys battery set status 3",
                "settings put global bluetooth_on 1",
                "settings put global airplane_mode_on 0",
                "settings put global auto_time 1",
                # 时区跟随出口地区：关闭自动时区后写入 persist 时区，下次重启生效，
                # 本次先生效 settings 层
                "settings put global auto_time_zone 0",
                f"setprop persist.sys.timezone {tz}",
                f"setprop ro.serialno {serial}",
                "settings put global package_verifier_enable 1",
                "settings put global verifier_verify_adb_installs 1",
            ]

            for cmd in adb_cmds:
                try:
                    await self.adb_client.shell(adb_serial, cmd)
                except Exception as e:
                    logger.debug(f"Spoof cmd skipped: {cmd[:50]}... ({e})")

            # GPS 跟随出口地区：创建时带了初始坐标则直接 mock，保证 IP/GPS 同地区
            lat = getattr(cfg, "latitude", None)
            lng = getattr(cfg, "longitude", None)
            if lat is not None and lng is not None:
                try:
                    await self.adb_client.shell(adb_serial, "settings put secure mock_location 1")
                    await self.adb_client.shell(adb_serial, f"emu geo fix {lng} {lat}")
                    logger.info(f"Applied initial mock location for {device_id}: {lat},{lng}")
                except Exception as e:
                    logger.debug(f"Initial mock location skipped: {e}")

            logger.info(f"Applied post-boot spoof for profile: {profile_name}")
        except Exception as e:
            logger.warning(f"Failed to apply post-boot spoof: {e}")

    def __init__(
        self,
        runtime: Optional[ContainerRuntime] = None,
        port_manager: Optional[PortManager] = None,
        adb_client: Optional[ADBClient] = None,
    ):
        """
        初始化 Android 容器管理器

        Args:
            runtime: 容器运行时
            port_manager: 端口管理器
            adb_client: ADB 客户端
        """
        self.runtime = runtime
        self.port_manager = port_manager
        self.adb_client = adb_client

        # 设备缓存
        self._devices: Dict[str, AndroidDeviceInfo] = {}

        # 初始化标志
        self._initialized = False

        # KVM 支持缓存
        self._kvm_supported: Optional[bool] = None
        # GPU 支持缓存
        self._gpu_supported: Optional[bool] = None
        # Binder 设备映射缓存
        self._binder_mappings: Optional[list] = None

    @staticmethod
    async def _run_subprocess(cmd: list, timeout: int = 30) -> subprocess.CompletedProcess:
        return await asyncio.to_thread(
            subprocess.run, cmd, capture_output=True, text=True, timeout=timeout
        )

    @staticmethod
    def check_kvm_support() -> bool:
        """检查系统是否支持 KVM 硬件加速

        Returns:
            True 如果 /dev/kvm 存在且可访问
        """
        kvm_path = "/dev/kvm"
        if not os.path.exists(kvm_path):
            logger.info("KVM not supported: /dev/kvm does not exist")
            return False

        try:
            # 检查是否可读写
            if os.access(kvm_path, os.R_OK | os.W_OK):
                logger.info("KVM supported: /dev/kvm is accessible")
                return True
            else:
                logger.info("KVM not supported: /dev/kvm exists but not accessible")
                return False
        except Exception as e:
            logger.warning(f"KVM check failed: {e}")
            return False

    @staticmethod
    def _check_gpu_support() -> bool:
        """检查宿主机是否有 GPU 设备可供 redroid 使用

        优先检测 NVIDIA GPU (renderD129+)，其次检测 Intel GPU (renderD128)。
        需要宿主机安装了 GPU 驱动。

        Returns:
            True 如果存在可用的 GPU 设备
        """
        for dri_path in ["/dev/dri/renderD129", "/dev/dri/renderD128"]:
            if os.path.exists(dri_path):
                try:
                    if os.access(dri_path, os.R_OK):
                        logger.info(f"GPU available: {dri_path} is readable")
                        return True
                    else:
                        logger.info(f"GPU not available: {dri_path} exists but not readable")
                except Exception as e:
                    logger.warning(f"GPU check failed for {dri_path}: {e}")

        logger.info("GPU not available: no usable /dev/dri/renderD* device found")
        return False

    @staticmethod
    def _detect_gpu_type() -> str:
        """检测 GPU 类型

        通过读取 /sys/class/drm/renderD{N}/device/vendor 来判断 GPU 厂商。
        NVIDIA vendor ID = 0x10de, Intel vendor ID = 0x8086。
        ARM Mali GPU (如 RK3588) 的 vendor ID 不是标准 x86 厂商。

        Returns:
            "nvidia" | "intel" | "mali" | "unknown" | "none"
        """
        NVIDIA_VENDOR_ID = "0x10de"
        INTEL_VENDOR_ID = "0x8086"
        for i in range(128, 256):
            dev_path = f"/dev/dri/renderD{i}"
            if not os.path.exists(dev_path):
                continue
            vendor_path = f"/sys/class/drm/renderD{i}/device/vendor"
            try:
                with open(vendor_path, "r") as f:
                    vendor_id = f.read().strip().lower()
                if vendor_id == NVIDIA_VENDOR_ID:
                    logger.info(f"Detected NVIDIA GPU at {dev_path} (vendor={vendor_id})")
                    return "nvidia"
                elif vendor_id == INTEL_VENDOR_ID:
                    logger.info(f"Detected Intel GPU at {dev_path} (vendor={vendor_id})")
                    return "intel"
                else:
                    driver_link = f"/sys/class/drm/renderD{i}/device/driver"
                    try:
                        driver_real = os.path.realpath(driver_link)
                        driver_name = os.path.basename(driver_real)
                        if "rockchip" in driver_name or "mali" in driver_name or "panfrost" in driver_name:
                            logger.info(f"Detected ARM Mali GPU at {dev_path} (driver={driver_name}, vendor={vendor_id})")
                            return "mali"
                    except Exception:
                        pass
                    logger.debug(f"renderD{i} vendor={vendor_id} (unknown)")
                    return "unknown"
            except Exception:
                pass
        logger.info("No GPU detected via /sys/class/drm/")
        return "none"

    @staticmethod
    def _detect_binder_devices() -> list:
        """检测 binder 设备配置

        某些内核（如 RK3588 的 5.10 内核）配置了 CONFIG_ANDROID_BINDERFS=n，
        只创建编号式 binder 设备（/dev/binder1, /dev/binder2, ...），
        而不是标准的 /dev/binder, /dev/hwbinder, /dev/vndbinder。

        redroid 容器需要标准的 binder 设备名，因此需要通过 --device 参数
        将编号设备映射为标准名称。

        Returns:
            设备映射列表，如 ["/dev/binder1:/dev/binder", "/dev/binder2:/dev/hwbinder", "/dev/binder3:/dev/vndbinder"]
            如果已有标准设备，返回空列表
        """
        if os.path.exists("/dev/binder") and not os.path.islink("/dev/binder"):
            try:
                if os.access("/dev/binder", os.R_OK | os.W_OK):
                    logger.info("Standard /dev/binder device exists, no mapping needed")
                    return []
            except Exception:
                pass

        binder1 = "/dev/binder1"
        if not os.path.exists(binder1):
            logger.info("No /dev/binder1 found, no binder device mapping needed")
            return []

        mappings = []
        mapping_config = [
            ("/dev/binder1", "/dev/binder"),
            ("/dev/binder2", "/dev/hwbinder"),
            ("/dev/binder3", "/dev/vndbinder"),
        ]
        for host_dev, container_dev in mapping_config:
            if os.path.exists(host_dev):
                mappings.append(f"{host_dev}:{container_dev}")
                logger.info(f"Binder device mapping: {host_dev} -> {container_dev}")
            else:
                logger.warning(f"Binder device {host_dev} not found, skipping mapping for {container_dev}")

        if mappings:
            logger.info(f"Kernel uses numbered binder devices, adding {len(mappings)} device mappings")
        return mappings

    @staticmethod
    def _is_nouveau_driver() -> bool:
        """检测是否使用 nouveau 开源驱动

        nouveau 驱动支持 GBM gralloc，可以让 redroid 使用 GPU host 模式。
        nvidia 闭源驱动的 nvidia-drm 不支持 GBM，只能用 guest 模式。

        优先使用 lsmod，不可用时回退到 /proc/modules。

        Returns:
            True 如果 NVIDIA GPU 使用 nouveau 驱动
        """
        modules_text = ""
        try:
            result = subprocess.run(
                ["lsmod"], capture_output=True, text=True, timeout=5
            )
            if result.returncode == 0:
                modules_text = result.stdout
            else:
                with open("/proc/modules", "r") as f:
                    modules_text = f.read()
        except (FileNotFoundError, subprocess.TimeoutExpired):
            try:
                with open("/proc/modules", "r") as f:
                    modules_text = f.read()
            except Exception as e:
                logger.warning(f"Failed to detect GPU driver: {e}")
                return False
        except Exception as e:
            logger.warning(f"Failed to detect GPU driver: {e}")
            return False

        has_nouveau = "nouveau" in modules_text
        has_nvidia_drm = "nvidia_drm" in modules_text
        if has_nouveau and not has_nvidia_drm:
            logger.info("Detected nouveau driver (no nvidia_drm), GPU host mode available")
            return True
        elif has_nvidia_drm:
            logger.info("Detected nvidia proprietary driver (nvidia_drm), GPU host mode NOT available")
            return False
        else:
            logger.info("No NVIDIA GPU driver loaded (neither nouveau nor nvidia_drm)")
            return False

    @staticmethod
    def _find_nvidia_render_node() -> str:
        """查找 NVIDIA GPU 的 renderD 节点路径

        Returns:
            renderD 节点路径，如 "/dev/dri/renderD129"，找不到返回空字符串
        """
        NVIDIA_VENDOR_ID = "0x10de"
        for i in range(128, 256):
            vendor_path = f"/sys/class/drm/renderD{i}/device/vendor"
            try:
                with open(vendor_path, "r") as f:
                    vendor_id = f.read().strip().lower()
                if vendor_id == NVIDIA_VENDOR_ID:
                    node = f"/dev/dri/renderD{i}"
                    logger.info(f"Found NVIDIA GPU render node: {node}")
                    return node
            except Exception:
                pass
        logger.warning("NVIDIA GPU render node not found")
        return ""

    async def initialize(self):
        """初始化管理器"""
        if self._initialized:
            return

        # 获取运行时
        if self.runtime is None:
            self.runtime = get_container_runtime()

        # 检查运行时是否可用
        if not await self.runtime.is_available():
            raise RuntimeError("Container runtime is not available")

        # 获取端口管理器
        if self.port_manager is None:
            self.port_manager = get_port_manager()

        # 获取 ADB 客户端
        if self.adb_client is None:
            self.adb_client = get_adb_client()

        # 检查 ADB 是否可用（不强制要求）
        if not await self.adb_client.is_available():
            logger.warning("ADB is not available, some features will be limited")

        # 检查 KVM 支持 - 考虑配置开关
        from core.config import get_settings
        settings = get_settings()

        if not settings.android.use_kvm:
            # 配置明确禁用 KVM
            self._kvm_supported = False
            # 通过 Docker socket 在宿主机上禁用 /dev/kvm
            await self._disable_kvm_on_host()
            logger.info("KVM disabled by configuration (ANDROID_USE_KVM=false)")
        elif settings.android.kvm_auto_detect:
            # 自动检测 KVM 支持
            self._kvm_supported = self.check_kvm_support()
            if not self._kvm_supported:
                logger.warning(
                    "KVM not supported or not accessible! Android containers will run in QEMU emulation mode. "
                    "This is VERY slow and may have network connectivity issues. "
                    "For production, enable VT-x/AMD-V in BIOS and ensure /dev/kvm is accessible."
                )
        else:
            # 不自动检测，直接使用配置值
            self._kvm_supported = settings.android.use_kvm
            logger.info(f"KVM support set by configuration: {self._kvm_supported}")

        # 检查 GPU 支持
        if not settings.android.use_gpu:
            self._gpu_supported = False
            logger.info("GPU disabled by configuration (ANDROID_USE_GPU=false)")
        elif settings.android.gpu_auto_detect:
            self._gpu_supported = self._check_gpu_support()
            if self._gpu_supported:
                logger.info("GPU acceleration available (/dev/dri detected)")
            else:
                logger.warning("GPU not available, using software rendering (gpu_mode=guest)")
        else:
            self._gpu_supported = settings.android.use_gpu
            logger.info(f"GPU support set by configuration: {self._gpu_supported}")

        self._initialized = True
        self._binder_mappings = self._detect_binder_devices()
        logger.info(f"Android container manager initialized (KVM: {self._kvm_supported}, GPU: {self._gpu_supported}, Binder mappings: {len(self._binder_mappings or [])})")

    async def _disable_kvm_on_host(self):
        """通过 Docker socket 在宿主机上禁用 /dev/kvm，防止 --privileged 容器访问导致崩溃"""
        import subprocess
        try:
            # 使用 docker run --rm --privileged 在宿主机命名空间执行 chmod
            # 这会真正修改宿主机的 /dev/kvm 权限
            result = await self._run_subprocess(
                ["docker", "run", "--rm", "--privileged",
                 "--pid=host", "alpine:3.18",
                 "nsenter", "-t", "1", "-m", "-u", "-i", "-n",
                 "chmod", "000", "/dev/kvm"], timeout=30
            )
            if result.returncode == 0:
                logger.info("Disabled /dev/kvm on host via Docker nsenter")
            else:
                # alpine 镜像可能不存在，尝试直接用 chmod（在 privileged 容器中可能生效）
                logger.warning(f"nsenter method failed: {result.stderr}, trying direct chmod")
                try:
                    result2 = await self._run_subprocess(
                ["chmod", "000", "/dev/kvm"], timeout=5
            )
                    if result2.returncode == 0:
                        logger.info("Disabled /dev/kvm via direct chmod")
                    else:
                        logger.warning(f"Direct chmod failed: {result2.stderr}")
                except Exception as e:
                    logger.warning(f"Direct chmod error: {e}")
        except FileNotFoundError:
            logger.warning("docker command not found, cannot disable /dev/kvm on host")
        except subprocess.TimeoutExpired:
            logger.warning("Timeout while trying to disable /dev/kvm on host")
        except Exception as e:
            logger.warning(f"Failed to disable /dev/kvm on host: {e}")

        # 验证宿主机 /dev/kvm 是否真正被禁用
        try:
            result = await self._run_subprocess(
                ["docker", "run", "--rm", "--privileged", "--pid=host",
                 "alpine:3.18", "ls", "-la", "/dev/kvm"], timeout=15
            )
            logger.info(f"[KVM_CHECK] Host /dev/kvm after nsenter: {result.stdout.strip()}")
        except Exception as e:
            logger.warning(f"[KVM_CHECK] Failed to verify: {e}")

    async def create_device(
        self,
        device_id: str,
        config: AndroidDeviceConfig,
    ) -> AndroidDeviceInfo:
        """
        创建 Android 设备容器

        Args:
            device_id: 设备ID
            config: 设备配置

        Returns:
            设备信息
        """
        await self.initialize()

        logger.info(f"Creating Android device: {device_id}, proxy_enabled={config.proxy_enabled}")

        # 网络模式: 统一使用 cloudphone 网络 + 端口映射
        # - Agent 和 redroid 在同一 Docker 网络，通过容器名互相访问
        # - host 网络模式 + --privileged 在无 KVM 环境下会导致内核崩溃
        if config.internal_network:
            config.internal_network = False

        # 分配端口 - 只需要 ADB 端口（视频走 scrcpy + WebSocket，不暴露 VNC）
        adb_port = await self.port_manager.allocate(device_id, PortType.ADB)
        ports = {
            PortType.ADB: adb_port,
        }

        proxy_container_id = None

        try:
            # 如果启用代理，先创建代理容器
            if config.proxy_enabled and config.proxy_url:
                proxy_container_id = await self._create_proxy_container(
                    device_id, config
                )
                logger.info(f"Proxy container created: {proxy_container_id}")

            # 检查镜像
            if not await self.runtime.image_exists(config.image):
                logger.info(f"Pulling image: {config.image}")
                if not await self.runtime.pull_image(config.image):
                    raise RuntimeError(f"Failed to pull image: {config.image}")

            # 构建 redroid 启动参数 (command)
            # redroid entrypoint: ["/init", "qemu=1", "androidboot.hardware=redroid"]
            # command 参数会追加到 entrypoint 后面，与 vm 项目保持一致
            # 解析分辨率，无效值时使用默认值 720x1280
            width, height = self._parse_resolution(config.resolution)
            logger.info(f"Device resolution: {width}x{height}")
            container_command = [
                f"androidboot.redroid_width={width}",
                f"androidboot.redroid_height={height}",
                f"androidboot.redroid_dpi={config.dpi or 320}",
                "androidboot.redroid_fps=30",
                "androidboot.redroid_net_dns1=8.8.8.8",
                "androidboot.redroid_net_dns2=8.8.4.4",
                "androidboot.redroid_gpu_mode=guest",
                "ro.adb.secure=1",
                "service.adb.tcp.port=5555",
                "persist.adb.tcp.port=5555",
            ]

            spoof_params = self._build_spoof_params(
                config.device_profile, device_id,
                timezone=config.timezone, locale=config.locale,
            )
            if spoof_params:
                container_command.extend(spoof_params)
                logger.info(f"Applied device profile: {config.device_profile}")
                prof = self.DEVICE_PROFILES.get(config.device_profile, {})
                if prof.get("android_version", "12") != "12":
                    logger.warning(
                        f"Profile {config.device_profile} targets Android "
                        f"{prof.get('android_version')} but redroid base is 12; "
                        f"boot may fail, prefer 12-based profiles"
                    )
            elif config.device_profile:
                logger.warning(f"Unknown device_profile={config.device_profile}, no spoof applied")

            # GPU 模式自动检测:
            # NVIDIA GPU 与 redroid 不兼容（Linux 驱动不支持 Android GBM gralloc），
            # Intel 集显在多容器下 GBM 也会失败。因此默认使用 guest 模式（软件渲染）。
            # ARM Mali GPU（如 RK3588）的 host 模式也不兼容（EGL 配置不匹配）。
            # 可通过环境变量 ANDROID_GPU_MODE 强制覆盖为 host/auto
            gpu_mode_env = os.environ.get("ANDROID_GPU_MODE", "")
            gpu_node = ""
            is_nouveau = self._is_nouveau_driver()
            nvidia_node = self._find_nvidia_render_node() if is_nouveau else ""
            gpu_type = self._detect_gpu_type()
            if gpu_mode_env:
                gpu_mode = gpu_mode_env
                logger.info(f"GPU mode overridden by ANDROID_GPU_MODE={gpu_mode} for device {device_id}")
                if gpu_mode in ("host", "auto") and nvidia_node:
                    gpu_node = nvidia_node
                    logger.info(f"NVIDIA GPU with nouveau detected, setting gpu_node={gpu_node}")
            else:
                if nvidia_node:
                    gpu_mode = "host"
                    gpu_node = nvidia_node
                    logger.info(f"Using GPU host mode for device {device_id} (NVIDIA GPU with nouveau driver, gpu_node={gpu_node})")
                elif gpu_type == "intel":
                    gpu_mode = "host"
                    logger.info(f"Using GPU host mode for device {device_id} (Intel GPU)")
                elif gpu_type == "mali":
                    gpu_mode = "guest"
                    logger.info(f"Using GPU guest mode for device {device_id} (ARM Mali GPU - host mode EGL incompatible)")
                elif gpu_type == "nvidia":
                    gpu_mode = "guest"
                    logger.info(f"Using GPU guest mode for device {device_id} (NVIDIA GPU with proprietary driver)")
                else:
                    gpu_mode = "guest"
                    logger.info(f"Using GPU guest mode for device {device_id} (gpu_type={gpu_type})")
            container_command = [
                cmd if "redroid_gpu_mode" not in cmd
                else f"androidboot.redroid_gpu_mode={gpu_mode}"
                for cmd in container_command
            ]
            if gpu_node:
                container_command.append(f"androidboot.redroid_gpu_node={gpu_node}")

            # 构建环境变量
            environment = {
                "DEVICE": config.name,
                "VNC_PASSWORD": "",
            }

            # 端口映射 - 仅在非内部网络模式下映射到宿主机
            port_mappings = None
            if config.internal_network:
                # 内部网络模式 - 不映射端口到宿主机
                # ADB 连接将使用容器名:端口
                logger.info(f"Using internal network mode for device {device_id}")
            else:
                # 传统模式 - 只映射 ADB 端口到宿主机
                port_mappings = {
                    "5555/tcp": ports[PortType.ADB],
                }

            # 标签
            labels = {
                self.LABEL_TYPE: "android",
                self.LABEL_DEVICE_ID: device_id,
                self.LABEL_DEVICE_NAME: config.name,
            }

            # 创建容器
            # 如果有代理容器，使用 network_mode: service:proxy_container
            if proxy_container_id:
                # 使用代理容器的网络命名空间
                container_id = await self._create_android_with_proxy(
                    device_id=device_id,
                    config=config,
                    environment=environment,
                    labels=labels,
                    proxy_container_id=proxy_container_id,
                )
            else:
                # 无代理，直接创建
                # 使用 cloudphone 网络（与 Agent 同网络，确保容器名解析）
                # + 端口映射到宿主机（供外部访问）
                # host 网络模式 + --privileged 在无 KVM 环境下会导致内核崩溃
                container_network = "cloudphone"
                container_ports = port_mappings
                logger.info(f"Using cloudphone network with port mapping for device {device_id}")

                # 数据卷 - 与 vm 项目保持一致，持久化 Android 数据
                data_dir = os.path.join("/data", f"android-{device_id}")
                container_volumes = {data_dir: "/data"}

                # 准备设备列表 - KVM 支持时添加 /dev/kvm
                # GPU guest 模式不挂载 GPU 设备（软件渲染）
                # GPU host/auto 模式仅在 ANDROID_GPU_MODE 强制覆盖时使用
                container_devices = []
                if self._kvm_supported:
                    container_devices.append("/dev/kvm")
                    logger.info(f"Adding KVM device for device {device_id}")
                if self._gpu_supported and gpu_mode in ("host", "auto"):
                    container_devices.append("/dev/dri:/dev/dri")
                    logger.info(f"Adding GPU device /dev/dri for device {device_id} (gpu_mode={gpu_mode})")
                else:
                    # guest 软件渲染：不挂载 /dev/dri（否则 redroid 可能走
                    # VirGL/host 路径，在 NVIDIA 闭源驱动宿主机上 hwcomposer
                    # 退出导致 surfaceflinger 崩溃循环）
                    logger.info(f"GPU guest mode: not mounting /dev/dri for device {device_id}")

                # Binder 设备映射 - 某些内核只创建编号式 binder 设备
                if self._binder_mappings:
                    container_devices.extend(self._binder_mappings)
                    logger.info(f"Added {len(self._binder_mappings)} binder device mappings for device {device_id}")

                cpu_cores = config.cpu_cores if config.cpu_cores > 0 else 2
                # 注意：redroid 需要 privileged + 大量线程 + GPU 设备直通，
                # 不要加 no-new-privileges / pids-limit（曾导致开机卡死），
                # guest 软件渲染模式下不要挂载 /dev/dri（NVIDIA 宿主机上
                # VirGL 会让 hwcomposer 退出进而 surfaceflinger 崩溃循环）。
                # 隔离收紧需逐项在测试机验证后再上。
                container_id = await self.runtime.create_container(
                    name=f"cloudphone-{device_id}",
                    image=config.image,
                    command=container_command,
                    environment=environment,
                    ports=container_ports,
                    volumes=container_volumes,
                    cpu_quota=cpu_cores * 100000,
                    memory_limit=config.memory_mb,
                    labels=labels,
                    network=container_network,
                    privileged=True,
                    devices=container_devices if container_devices else None,
                    stdin_open=True,
                    tty=True,
                )

            # 修复 GPU 设备权限 — host/auto 模式下需要
            if self._gpu_supported and gpu_mode in ("host", "auto"):
                try:
                    import subprocess
                    result = await self._run_subprocess(
                        ["docker", "exec", container_id, "chmod", "-R", "666", "/dev/dri"], timeout=10
                    )
                    if result.returncode == 0:
                        logger.info(f"Fixed GPU device permissions in container {container_id}")
                    else:
                        logger.warning(f"Failed to fix GPU permissions: {result.stderr}")
                except Exception as e:
                    logger.warning(f"GPU permission fix failed: {e}")

            # 推送 scrcpy-server.jar 到设备 (guest 和 host 模式都需要)
            try:
                import subprocess
                scrcpy_server_path = "/usr/local/share/scrcpy/scrcpy-server.jar"
                _adb_host = os.environ.get('ADB_HOST', 'host.docker.internal')
                _adb_port = ports[PortType.ADB]
                if os.path.exists(scrcpy_server_path):
                    result = await self._run_subprocess(
                        ["docker", "exec", "agent-001", "adb", "-s", f"{_adb_host}:{_adb_port}",
                         "push", scrcpy_server_path, "/data/local/tmp/scrcpy-server.jar"], timeout=30
                    )
                    if result.returncode == 0:
                        logger.info(f"Pushed scrcpy-server.jar to device {device_id}")
                    else:
                        logger.warning(f"Failed to push scrcpy-server.jar: {result.stderr}")
            except Exception as e:
                logger.warning(f"scrcpy-server.jar push failed: {e}")

            # 确定 ADB 连接地址
            # redroid adbd 只绑定 IPv6 :::5555，Docker bridge 网络无法直接转发 IPv4→IPv6
            # 必须通过宿主机端口映射 (docker-proxy) 来连接 ADB
            # Agent 通过 host.docker.internal 访问映射到宿主机的端口
            adb_host = os.environ.get('ADB_HOST', 'host.docker.internal')
            adb_port = ports[PortType.ADB]
            logger.info(f"ADB will connect via host port mapping: {adb_host}:{adb_port}")

            # 创建设备信息
            device_info = AndroidDeviceInfo(
                id=device_id,
                name=config.name,
                status=AndroidDeviceStatus.CREATING,
                container_id=container_id,
                image=config.image,
                ports=ports,
                adb_serial=f"{adb_host}:{adb_port}",
                created_at=datetime.now(),
                config=config,
                proxy_container_id=proxy_container_id,
            )

            self._devices[device_id] = device_info
            logger.info(f"Android device created: {device_id}, ports={ports}, stored in _devices")

            return device_info

        except Exception as e:
            # 清理代理容器
            if proxy_container_id:
                try:
                    await self.runtime.remove_container(proxy_container_id, force=True)
                except Exception:
                    pass
            # 释放端口
            await self.port_manager.release(device_id)
            logger.error(f"Failed to create device: {e}")
            raise

    @staticmethod
    def _parse_resolution(resolution: str) -> tuple:
        """
        解析分辨率，无效/零值时回退 720x1280。

        页面创建 Android 设备时前端不下发宽高（DB 里 width/height/dpi
        全 0，resolution 拼出来是 "0x0"），redroid 以 0x0 启动会导致
        MediaCodec 配不起来、视频流全黑。两条创建路径必须共用这个兜底。
        """
        width, height = "720", "1280"
        try:
            if resolution and "x" in resolution:
                w, h = (int(x) for x in resolution.split("x"))
                if w > 0 and h > 0:
                    width, height = str(w), str(h)
        except (ValueError, TypeError):
            pass
        return width, height

    @staticmethod
    def _parse_proxy_url(proxy_url: str) -> Dict[str, Any]:
        """
        解析代理 URL，返回 {scheme, username, password, host, port}

        用户名/密码做 URL 解码（BrightData 用户名含 `-` 等特殊形式，
        添加代理时后端已做 URL 编码）。
        """
        parsed = urllib.parse.urlparse(proxy_url)
        scheme = (parsed.scheme or "socks5").lower()
        if scheme == "socks5h":
            # 远端 DNS 语义由 TUN/DNS 劫持覆盖，统一按 socks5 处理
            scheme = "socks5"
        username = urllib.parse.unquote(parsed.username or "")
        password = urllib.parse.unquote(parsed.password or "")
        host = parsed.hostname or ""
        port = parsed.port or 1080
        if not host:
            raise ValueError(f"Invalid proxy URL (no host): {proxy_url}")
        return {
            "scheme": scheme,
            "username": username,
            "password": password,
            "host": host,
            "port": port,
        }

    @classmethod
    def _build_singbox_config(cls, proxy_url: str) -> Dict[str, Any]:
        """
        生成 sing-box 透明代理配置（TUN 入站 + SOCKS 出站）。

        出站填代理域名字面量（不用创建时解析的 IP——BrightData 入口 IP
        会轮换，硬编码几天就失效），配合分流 DNS/路由走直连：
        - 代理域名解析走 direct-dns（UDP 直连 8.8.8.8，TUN 里排除该 IP）
        - 代理域名 TCP 走 direct 出站（default_domain_resolver + route 规则）
        - 其余 DNS 一律 hijack-dns 到 DoH（经代理）

        关键点（线上实测结论）：
        1. TUN 网段用 100.89.0.1/30，不能用 198.18.0.0/15——代理入口 IP
           可能落在这个段，撞网段会导致流量自环。
        2. DNS 用 DoH（8.8.8.8:443）+ hijack-dns 拦截全部 53 端口：
           BrightData 出站规则拒绝 UDP ASSOCIATE（code=7）且禁 53 端口
           直连（code=2），UDP/TCP 明文 DNS 都走不通。
        3. sing-box 进程必须在 Android netd 稳定后才启动（见 start_proxy_engine），
           否则 netd 开机时清掉 TUN 策略路由，流量全部直出。
        """
        proxy = cls._parse_proxy_url(proxy_url)
        if proxy["scheme"] not in ("socks5", "socks", "http", "https"):
            raise ValueError(f"Unsupported proxy scheme for sing-box: {proxy['scheme']}")

        outbound: Dict[str, Any] = {
            "type": "socks" if proxy["scheme"] in ("socks5", "socks") else "http",
            "tag": "proxy",
            "server": proxy["host"],
            "server_port": proxy["port"],
        }
        if proxy["username"]:
            outbound["username"] = proxy["username"]
            outbound["password"] = proxy["password"]
        if outbound["type"] == "socks":
            outbound["version"] = "5"

        return {
            "log": {"level": "info"},
            "dns": {
                "servers": [
                    {"type": "https", "tag": "proxy-dns",
                     "server": "8.8.8.8", "detour": "proxy"},
                    {"type": "udp", "tag": "direct-dns",
                     "server": cls.SINGBOX_DIRECT_DNS},
                ],
                "rules": [
                    {"domain": [proxy["host"]],
                     "server": "direct-dns", "action": "route"},
                ],
                "final": "proxy-dns",
            },
            "inbounds": [
                {
                    "type": "tun",
                    "tag": "tun-in",
                    "interface_name": "tun0",
                    "address": cls.SINGBOX_TUN_ADDRESS,
                    "mtu": 1500,
                    # 不用 auto_route：netd 接管 netns，sing-box 自动装的路由装不上
                    # （set routes: network is unreachable）。路由由 Agent 手工装
                    # （见 _setup_proxy_routes），走 pref 9000 的自建表。
                    "auto_route": False,
                },
            ],
            "outbounds": [
                outbound,
                {"type": "direct", "tag": "direct"},
            ],
            "route": {
                "final": "proxy",
                "auto_detect_interface": True,
                # 出站域名（代理入口）解析走直连 DNS，避免隧道未建时的死锁
                "default_domain_resolver": "direct-dns",
                "rules": [
                    {"action": "sniff"},
                    {"protocol": "dns", "action": "hijack-dns"},
                    # BrightData 拒绝 UDP（QUIC 建连会卡几十秒才回退 TCP），
                    # 直接 reject 让客户端秒回退到 TCP
                    {"network": "udp", "port": 443, "action": "reject"},
                    {"domain": [proxy["host"]], "outbound": "direct"},
                ],
            },
        }

    async def _create_proxy_container(
        self,
        device_id: str,
        config: AndroidDeviceConfig,
    ) -> str:
        """创建代理容器，按 proxy_engine 分发（默认 sing-box）"""
        engine = (config.proxy_engine or "sing-box").strip().lower()
        if engine == "tun2socks":
            return await self._create_proxy_container_tun2socks(device_id, config)
        return await self._create_proxy_container_singbox(device_id, config)

    async def _create_proxy_container_singbox(
        self,
        device_id: str,
        config: AndroidDeviceConfig,
    ) -> str:
        """
        创建 sing-box 代理容器（TUN 透明网关）。

        官方镜像是 scratch 底、没有 /etc/sing-box 目录也没有 shell，
        所以配置走 `docker cp` 写入 /tmp/sb-config.json，
        再用 command 覆盖 `run -c /tmp/sb-config.json` 启动。
        """
        image = config.proxy_image or self.SINGBOX_IMAGE

        # 检查代理镜像
        if not await self.runtime.image_exists(image):
            logger.info(f"Pulling proxy image: {image}")
            if not await self.runtime.pull_image(image):
                raise RuntimeError(f"Failed to pull proxy image: {image}")

        singbox_config = self._build_singbox_config(config.proxy_url)

        # 代理容器配置
        proxy_name = f"cloudphone-proxy-{device_id}"
        proxy_labels = {
            self.LABEL_TYPE: "proxy",
            self.LABEL_DEVICE_ID: device_id,
            self.LABEL_DEVICE_NAME: f"proxy-{config.name}",
        }

        # 分配端口给代理容器 (用于 ADB 等端口映射)
        ports = await self.port_manager.get_device_ports(device_id)
        port_mappings = {
            "5555/tcp": ports.get(PortType.ADB, 5555),
        }

        # 配置先落到 Agent 本地临时文件，create 后 docker cp 进容器
        # （Agent 与代理容器是宿主机上的兄弟容器，-v 挂载走宿主机路径不可行）
        tmp_path = f"/tmp/singbox-{device_id}.json"
        with open(tmp_path, "w", encoding="utf-8") as f:
            json.dump(singbox_config, f, indent=2)

        proxy_container_id = ""
        try:
            # sing-box 进程延迟到 Android netd 稳定后才启动（见 start_proxy_engine）：
            # netd 开机时会清掉 TUN 策略路由和主表默认路由，启动早了流量全部直出。
            # 容器先跑 sh 等待循环（端口映射照常生效，不影响 ADB/视频），
            # Agent 在开机完成后 docker exec touch 触发文件，循环内再起 sing-box。
            # 注意：绝不能重启 proxy 容器（stop/start 会换 netns，与 android 裂脑），
            # 崩溃自愈靠循环内的重启，容器层面只创建/删除。
            wait_loop = (
                "while [ ! -f /tmp/singbox-go ]; do sleep 2; done; "
                "while true; do sing-box run -c /tmp/sb-config.json; "
                "echo 'sing-box exited, restarting in 5s'; sleep 5; done"
            )
            proxy_container_id = await self.runtime.create_container(
                name=proxy_name,
                image=image,
                entrypoint="sh",
                command=["-c", wait_loop],
                ports=port_mappings,
                labels=proxy_labels,
                privileged=True,
                devices=["/dev/net/tun:/dev/net/tun"],
                cap_add=["NET_ADMIN"],  # TUN 需要 NET_ADMIN 权限
            )

            cp = await asyncio.create_subprocess_exec(
                "docker", "cp", tmp_path,
                f"{proxy_container_id}:/tmp/sb-config.json",
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )
            _, cp_stderr = await cp.communicate()
            if cp.returncode != 0:
                raise RuntimeError(
                    f"Failed to copy sing-box config: "
                    f"{cp_stderr.decode().strip()}"
                )

            # 启动代理容器（此时只跑 sh 等待循环，sing-box 等开机后触发）
            await self.runtime.start_container(proxy_container_id)
            logger.info(
                f"sing-box proxy container started (waiting for trigger): "
                f"{proxy_container_id} "
                f"(server={singbox_config['outbounds'][0]['server']}:"
                f"{singbox_config['outbounds'][0]['server_port']})"
            )
            return proxy_container_id
        except Exception:
            if proxy_container_id:
                try:
                    await self.runtime.remove_container(proxy_container_id, force=True)
                except Exception:
                    pass
            raise
        finally:
            try:
                os.remove(tmp_path)
            except OSError:
                pass

    async def _create_proxy_container_tun2socks(
        self,
        device_id: str,
        config: AndroidDeviceConfig,
    ) -> str:
        """
        创建代理容器 (tun2socks，备用引擎)

        Args:
            device_id: 设备ID
            config: 设备配置

        Returns:
            代理容器ID
        """
        # 检查代理镜像
        if not await self.runtime.image_exists(config.proxy_image):
            logger.info(f"Pulling proxy image: {config.proxy_image}")
            if not await self.runtime.pull_image(config.proxy_image):
                raise RuntimeError(f"Failed to pull proxy image: {config.proxy_image}")

        # 代理容器配置
        proxy_name = f"cloudphone-proxy-{device_id}"
        proxy_labels = {
            self.LABEL_TYPE: "proxy",
            self.LABEL_DEVICE_ID: device_id,
            self.LABEL_DEVICE_NAME: f"proxy-{config.name}",
        }

        # 分配端口给代理容器 (用于 ADB 等端口映射)
        ports = await self.port_manager.get_device_ports(device_id)
        port_mappings = {
            "5555/tcp": ports.get(PortType.ADB, 5555),
        }

        # 创建代理容器
        # tun2socks 不支持 socks5h scheme（远端 DNS 由其自身的 DNS 劫持处理），
        # 统一归一化为 socks5，后端 TestProxy 也是同样做法
        proxy_url = config.proxy_url
        if proxy_url.startswith("socks5h:"):
            proxy_url = "socks5:" + proxy_url[len("socks5h:"):]
        proxy_container_id = await self.runtime.create_container(
            name=proxy_name,
            image=config.proxy_image,
            environment={
                "PROXY": proxy_url,
                "DNS": config.proxy_dns,
            },
            ports=port_mappings,
            labels=proxy_labels,
            privileged=True,
            devices=["/dev/net/tun:/dev/net/tun"],
            cap_add=["NET_ADMIN"],  # 代理需要 NET_ADMIN 权限
        )

        # 启动代理容器
        await self.runtime.start_container(proxy_container_id)
        logger.info(f"Proxy container started: {proxy_container_id}")

        return proxy_container_id

    async def _proxy_exec(
        self, proxy_container_id: str, *args: str,
    ) -> tuple:
        """在 proxy 容器内执行命令（busybox ash），返回 (rc, stdout, stderr)"""
        proc = await asyncio.create_subprocess_exec(
            "docker", "exec", proxy_container_id, *args,
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )
        stdout, stderr = await proc.communicate()
        return (
            proc.returncode,
            stdout.decode(errors="replace").strip(),
            stderr.decode(errors="replace").strip(),
        )

    async def _get_proxy_gateway(self, proxy_container_id: str) -> str:
        """从 docker inspect 拿 proxy 容器的网关（通常是 bridge 的 .1）"""
        proc = await asyncio.create_subprocess_exec(
            "docker", "inspect", proxy_container_id,
            "--format",
            "{{range $k,$v := .NetworkSettings.Networks}}{{$v.Gateway}}{{end}}",
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )
        stdout, _ = await proc.communicate()
        gateway = stdout.decode(errors="replace").strip()
        if not gateway:
            gateway = "172.17.0.1"
            logger.warning(
                f"Proxy gateway not found, fallback to {gateway}"
            )
        return gateway

    async def _setup_proxy_routes(self, proxy_container_id: str) -> bool:
        """
        在 proxy netns 里手工装 sing-box 所需路由。

        背景：Android netd 接管共用的 netns，开机清掉外来策略路由和主表
        默认路由，且它的 fwmark 规则（10000+）屏蔽了主表，所以：
        - 自建表 sbtable（id 200，busybox ip 只认 <256）+ pref 9000 规则
          （必须在 netd 规则之前）；
        - sbtable 内：默认走 tun0，直连 DNS/代理网关/docker 网段走 eth0；
        - 主表默认路由保持走 eth0（sing-box 接口探测和 auto_detect 绑定用，
          绝不能指到 tun0，否则 sing-box 自己连代理都进隧道自环）。
        """
        gateway = await self._get_proxy_gateway(proxy_container_id)
        direct_dns = self.SINGBOX_DIRECT_DNS
        table = self.SINGBOX_RT_TABLE

        # 等 tun0 出现（sing-box 启动后才有，最多等 30 秒）
        for _ in range(15):
            rc, out, _ = await self._proxy_exec(
                proxy_container_id, "ip", "link", "show", "tun0",
            )
            if rc == 0 and "tun0" in out:
                break
            await asyncio.sleep(2)
        else:
            logger.warning("tun0 not ready, proxy routes may fail")

        commands = [
            ["ip", "rule", "add", "pref", self.SINGBOX_RULE_PREF,
             "from", "all", "table", table],
            ["ip", "route", "add", "default", "dev", "tun0",
             "table", table],
            ["ip", "route", "add", f"{direct_dns}/32",
             "via", gateway, "dev", "eth0", "table", table],
            ["ip", "route", "add", self.SINGBOX_TUN_SUBNET,
             "dev", "tun0", "table", table],
            ["ip", "route", "add", self.SINGBOX_DOCKER_BYPASS,
             "via", gateway, "dev", "eth0", "table", table],
            # 主表默认路由必须走 eth0（netd 开机时把它删了，这里补回来）
            ["ip", "route", "replace", "default",
             "via", gateway, "dev", "eth0"],
        ]
        ok = True
        for cmd in commands:
            rc, _, err = await self._proxy_exec(proxy_container_id, *cmd)
            if rc != 0 and "File exists" not in err:
                logger.warning(f"Proxy route failed {' '.join(cmd)}: {err}")
                ok = False
        if ok:
            logger.info(
                f"Proxy routes ready (table {table}, pref "
                f"{self.SINGBOX_RULE_PREF}, gw {gateway})"
            )
        return ok

    async def _reconcile_proxy_routes(
        self, proxy_container_id: str, device_id: str,
    ) -> None:
        """
        常驻对账：netd 会删走 tun0 的路由（保留规则和走 eth0 的路由），
        每 60 秒检查一次，丢了就补回来。设备删除（内存中消失）即退出。
        """
        try:
            await asyncio.sleep(90)
            while device_id in self._devices:
                rc, out, _ = await self._proxy_exec(
                    proxy_container_id, "ip", "rule", "list",
                )
                need_fix = rc != 0 or f"lookup {self.SINGBOX_RT_TABLE}" not in out
                if not need_fix:
                    rc, routes, _ = await self._proxy_exec(
                        proxy_container_id,
                        "ip", "route", "list", "table", self.SINGBOX_RT_TABLE,
                    )
                    # 默认走 tun0 是隧道命脉，没了就全直出
                    if rc != 0 or "default dev tun0" not in routes:
                        need_fix = True
                if need_fix:
                    logger.warning(
                        f"Proxy routes damaged for {device_id}, re-adding"
                    )
                    await self._setup_proxy_routes(proxy_container_id)
                else:
                    logger.debug(f"Proxy routes verified for {device_id}")
                await asyncio.sleep(60)
        except asyncio.CancelledError:
            raise
        except Exception as e:
            logger.warning(f"Proxy route reconcile failed: {e}")

    async def start_proxy_engine(self, device_id: str) -> bool:
        """
        触发 proxy 容器内的 sing-box 启动。

        必须在 Android 开机完成（netd 稳定）后调用：netd 开机时会清掉
        TUN 策略路由和主表默认路由，sing-box 启动早了流量全部直出，且
        事后无法补救（绝不能重启 proxy 容器——stop/start 会换 netns，
        与 android 容器裂脑，只能删了重建）。

        触发是幂等的（touch 已存在的文件无副作用），stop/start 流程可重复调用。
        tun2socks 引擎不需要触发（随容器启动），直接返回 True。
        """
        await self.initialize()

        device = self._devices.get(device_id)
        proxy_container_id = device.proxy_container_id if device else None
        if not proxy_container_id:
            # 内存中没有（Agent 重启过），按确定性名称兜底
            proxy_container_id = f"cloudphone-proxy-{device_id}"

        # 非 sing-box 引擎无需触发
        engine = (device.config.proxy_engine or "sing-box").strip().lower() \
            if device and device.config else "sing-box"
        if engine == "tun2socks":
            return True

        try:
            # 先装路由（tun0 出现后才装得上，内部会等），再触发 sing-box。
            # 注意顺序反不得：路由引用 tun0，sing-box 启动才建 tun0——
            # 所以这里 touch 触发在前、装路由在后，由 _setup_proxy_routes 等 tun0。
            proc = await asyncio.create_subprocess_exec(
                "docker", "exec", proxy_container_id,
                "touch", "/tmp/singbox-go",
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )
            _, stderr = await proc.communicate()
            if proc.returncode != 0:
                logger.warning(
                    f"Failed to trigger sing-box for {device_id}: "
                    f"{stderr.decode().strip()}"
                )
                return False
            logger.info(f"sing-box triggered for device {device_id}")

            if not await self._setup_proxy_routes(proxy_container_id):
                logger.warning(
                    f"Proxy routes incomplete for {device_id}, "
                    f"egress may be direct"
                )
            # 延迟复查一次，netd 偶发重写规则集时补回来
            asyncio.create_task(
                self._reconcile_proxy_routes(proxy_container_id, device_id)
            )
            return True
        except Exception as e:
            logger.warning(f"Failed to trigger sing-box for {device_id}: {e}")
            return False

    async def _ensure_proxy_running(
        self, device_id: str, device: "AndroidDeviceInfo",
    ) -> bool:
        """
        确保 proxy 容器在运行。返回 True 表示本次刚启动过（netns 是新的，
        调用方需要把 android 重起进新 netns）。

        proxy 容器丢了（被删）则抛错——此时只能删设备重建，静默继续只会
        留下一个没网又连不上的半残设备。
        """
        proxy_id = device.proxy_container_id
        try:
            proxy_info = await self.runtime.get_container_info(proxy_id)
        except Exception:
            proxy_info = None

        if proxy_info is None:
            # ID 可能过期（容器重建过），按确定性名称兜底
            try:
                by_name = await self.runtime.get_container_info(
                    f"cloudphone-proxy-{device_id}"
                )
            except Exception:
                by_name = None
            if by_name is not None:
                if device.proxy_container_id != by_name.id:
                    logger.info(
                        f"Proxy container id updated for {device_id}: "
                        f"{by_name.id[:12]}"
                    )
                    device.proxy_container_id = by_name.id
                proxy_info = by_name

        if proxy_info is None:
            raise RuntimeError(
                f"Proxy container missing for device {device_id}, "
                f"please delete and recreate the device"
            )

        if proxy_info.status == ContainerStatus.RUNNING:
            return False

        logger.info(f"Starting proxy container for device {device_id}")
        await self.runtime.start_container(proxy_info.id)
        await asyncio.sleep(3)
        return True

    async def _wait_boot_completed(
        self, adb_serial: str, timeout: int = 300, interval: int = 5,
    ) -> bool:
        """等待 sys.boot_completed=1（netd 稳定是触发 sing-box 的前提）"""
        import time
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            try:
                exit_code, stdout = await self.adb_client.shell(
                    adb_serial, "getprop sys.boot_completed", timeout=15,
                )
                if exit_code == 0 and stdout.strip() == "1":
                    return True
            except Exception as e:
                logger.debug(f"boot check failed: {e}")
            await asyncio.sleep(interval)
        logger.warning(f"Boot completed timeout after {timeout}s: {adb_serial}")
        return False

    async def _create_android_with_proxy(
        self,
        device_id: str,
        config: AndroidDeviceConfig,
        environment: Dict[str, str],
        labels: Dict[str, str],
        proxy_container_id: str,
    ) -> str:
        """
        创建使用代理的 Android 容器

        Args:
            device_id: 设备ID
            config: 设备配置
            environment: 环境变量
            labels: 标签
            proxy_container_id: 代理容器ID

        Returns:
            Android 容器ID
        """
        # 获取代理容器名称
        proxy_info = await self.runtime.get_container_info(proxy_container_id)
        if not proxy_info:
            raise RuntimeError(f"Proxy container not found: {proxy_container_id}")

        # 使用 Docker 的 network_mode: service:proxy_container
        # 这需要直接调用 docker 命令，因为当前运行时抽象不完整支持
        import asyncio

        cmd = [
            "docker", "create",
            "--name", f"cloudphone-{device_id}",
            "--network", f"container:{proxy_info.name}",
            "--label", f"{self.LABEL_TYPE}=android",
            "--label", f"{self.LABEL_DEVICE_ID}={device_id}",
            "--label", f"{self.LABEL_DEVICE_NAME}={config.name}",
        ]

        # 统一使用 --privileged，QEMU TCG 需要完整权限
        cmd.append("--privileged")
        cmd.append("--interactive")
        cmd.append("--tty")
        if self._kvm_supported:
            cmd.extend(["--device", "/dev/kvm"])
            logger.info(f"Adding KVM device for device {device_id} (proxy mode)")
        else:
            logger.info(f"Using QEMU TCG mode for device {device_id} (no KVM, proxy mode)")
        if self._gpu_supported:
            gpu_mode_env = os.environ.get("ANDROID_GPU_MODE", "")
            use_host_gpu = gpu_mode_env in ("host", "auto")
            if use_host_gpu:
                cmd.extend(["--device", "/dev/dri:/dev/dri"])
                logger.info(f"Adding GPU device /dev/dri for device {device_id} (proxy mode, gpu_mode={gpu_mode_env})")
            else:
                logger.info(f"GPU guest mode: not mounting /dev/dri for device {device_id} (proxy mode)")

        binder_mappings = self._binder_mappings or []
        for mapping in binder_mappings:
            cmd.extend(["--device", mapping])
        if binder_mappings:
            logger.info(f"Added {len(binder_mappings)} binder device mappings for device {device_id} (proxy mode)")

        cpu_cores = config.cpu_cores if config.cpu_cores > 0 else 2
        cmd.extend(["--cpu-quota", str(cpu_cores * 100000)])
        cmd.extend(["--cpu-period", "100000"])

        # 内存限制
        cmd.extend(["-m", f"{config.memory_mb}m"])

        # 环境变量
        for key, value in environment.items():
            cmd.extend(["-e", f"{key}={value}"])

        # 镜像和 command（与 vm 项目保持一致）
        cmd.append(config.image)
        width, height = self._parse_resolution(config.resolution)
        logger.info(f"Device resolution: {width}x{height} (proxy mode)")
        cmd.extend([
            f"androidboot.redroid_width={width}",
            f"androidboot.redroid_height={height}",
            f"androidboot.redroid_dpi={config.dpi or 320}",
            "androidboot.redroid_fps=30",
            "androidboot.redroid_net_dns1=8.8.8.8",
            "androidboot.redroid_net_dns2=8.8.4.4",
            f"androidboot.redroid_gpu_mode={gpu_mode_env if use_host_gpu else 'guest'}",
            "ro.adb.secure=1",
            "service.adb.tcp.port=5555",
            "persist.adb.tcp.port=5555",
        ])

        spoof_params = self._build_spoof_params(
            config.device_profile, device_id,
            timezone=config.timezone, locale=config.locale,
        )
        if spoof_params:
            cmd.extend(spoof_params)
            logger.info(f"Applied device profile: {config.device_profile} (proxy mode)")

        logger.debug(f"Creating Android container with proxy: {' '.join(cmd)}")

        process = await asyncio.create_subprocess_exec(
            *cmd,
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )

        stdout, stderr = await process.communicate()

        if process.returncode != 0:
            raise RuntimeError(f"Failed to create Android container: {stderr.decode()}")

        container_id = stdout.decode().strip()
        logger.info(f"Android container created with proxy: {container_id[:12]}")

        # 修复 GPU 设备权限（代理模式）— host/auto 模式下需要
        if self._gpu_supported and use_host_gpu:
            try:
                result = await asyncio.create_subprocess_exec(
                    "docker", "exec", container_id, "chmod", "-R", "666", "/dev/dri",
                    stdout=asyncio.subprocess.PIPE, stderr=asyncio.subprocess.PIPE
                )
                await result.communicate()
                if result.returncode == 0:
                    logger.info(f"Fixed GPU device permissions in container {container_id[:12]}")
                else:
                    logger.warning(f"Failed to fix GPU permissions (proxy mode)")
            except Exception as e:
                logger.warning(f"GPU permission fix failed: {e}")

        return container_id

    async def start_device(self, device_id: str) -> bool:
        """
        启动 Android 设备

        Args:
            device_id: 设备ID

        Returns:
            是否成功
        """
        await self.initialize()

        logger.info(f"Looking for device {device_id} in cache, available devices: {list(self._devices.keys())}")
        device = self._devices.get(device_id)
        if not device:
            raise ValueError(f"Device not found: {device_id}")

        logger.info(f"Starting Android device: {device_id}")
        device.status = AndroidDeviceStatus.STARTING

        try:
            # 代理设备：必须先起 proxy 容器再起 android。
            # android 用 --network container: 共享 proxy 的 netns，
            # proxy 没起时 android 根本起不来；宿主机重启后两个都是
            # stopped，点启动必须按这个顺序（Docker 不保证顺序）。
            # 注意：绝不能在 android 运行时重启 proxy（裂脑），只 stop→start。
            proxy_freshly_started = False
            if device.proxy_container_id:
                proxy_freshly_started = await self._ensure_proxy_running(
                    device_id, device
                )

            try:
                container_info = await self.runtime.get_container_info(device.container_id)
                is_running = container_info is not None and container_info.status == ContainerStatus.RUNNING
            except Exception:
                is_running = False

            if is_running:
                if proxy_freshly_started:
                    # proxy 刚起过（新 netns），android 还连着旧的——必须重起
                    # android 进新 netns，否则 ADB 端口映射和隧道全是错位的
                    logger.warning(
                        f"Proxy was restarted for {device_id}, "
                        f"restarting android into fresh netns"
                    )
                    await self.runtime.stop_container(device.container_id, 30)
                    is_running = False
                else:
                    logger.info(f"Container {device.container_id} already running, skipping start")
            else:
                await self.runtime.start_container(device.container_id)
                await asyncio.sleep(5)

            # ADB 密钥认证（ro.adb.secure=1）：容器刚起、ADB 等待之前，
            # 先把 Agent 公钥（+ 建设备时给的用户公钥）装进设备并重启 adbd。
            # 不装的话连 Agent 自己都连不上。走 docker exec，不依赖 ADB 通道。
            try:
                from container.adb_keys import install_boot_keys
                user_keys = None
                if device.config is not None:
                    user_keys = getattr(device.config, "adb_keys", None)
                await install_boot_keys(device.container_id, user_keys)
                # 给 adbd 一点重生时间
                await asyncio.sleep(3)
            except Exception as key_err:
                logger.warning(f"ADB keys install failed for {device_id}: {key_err}")

            adb_host = os.environ.get('ADB_HOST', 'host.docker.internal')
            host = adb_host
            port = device.ports[PortType.ADB]
            logger.info(f"Device ports: {device.ports}, connecting to {host}:{port}")

            for attempt in range(40):
                if await self.adb_client.connect(host, port):
                    logger.info(f"ADB connected: {host}:{port} (attempt {attempt + 1})")
                    break
                logger.info(f"ADB not ready, retrying in 10s... (attempt {attempt + 1}/40)")
                await asyncio.sleep(10)
            else:
                logger.warning(f"ADB connection timeout after 400s, but container is running")

            # ADB就绪后应用开机后伪装（android_id/电池/网络状态等）
            # 之前该函数定义了但从未被调用，导致伪装只有boot参数一半生效
            try:
                profile = device.config.device_profile if device.config else ""
                if profile:
                    await self._apply_spoof_after_boot(device_id, profile)
            except Exception as spoof_err:
                logger.warning(f"Post-boot spoof failed for {device_id}: {spoof_err}")

            # 代理设备：等开机完成且 netd 稳定后再启动隧道。
            # proxy 容器启动时只跑 sh 等待循环（端口映射不受影响），
            # 这里 touch 触发文件，循环内再起 sing-box（日志进 docker logs）。
            if device.proxy_container_id:
                adb_serial = device.adb_serial
                if await self._wait_boot_completed(adb_serial):
                    # netd 开机瞬间会重配路由，多等一会让它彻底稳定
                    await asyncio.sleep(15)
                    await self.start_proxy_engine(device_id)
                else:
                    logger.warning(
                        f"Device {device_id} boot timeout, "
                        f"proxy engine not triggered (egress will be direct)"
                    )

            device.status = AndroidDeviceStatus.RUNNING
            logger.info(f"Android device started: {device_id}")
            return True

        except Exception as e:
            device.status = AndroidDeviceStatus.ERROR
            device.error_message = str(e)
            logger.error(f"Failed to start device: {e}")
            return False

    async def stop_device(self, device_id: str, timeout: int = 30) -> bool:
        """
        停止 Android 设备

        Args:
            device_id: 设备ID
            timeout: 超时时间

        Returns:
            是否成功
        """
        await self.initialize()

        device = self._devices.get(device_id)
        if not device:
            raise ValueError(f"Device not found: {device_id}")

        logger.info(f"Stopping Android device: {device_id}")
        device.status = AndroidDeviceStatus.STOPPING

        try:
            host = os.environ.get("ADB_HOST", "host.docker.internal")
            port = device.ports.get(PortType.ADB, 5555)
            await self.adb_client.disconnect(host, port)

            try:
                container_info = await self.runtime.get_container_info(device.container_id)
                is_running = container_info is not None and container_info.status == ContainerStatus.RUNNING
            except Exception:
                is_running = True

            if is_running:
                await self.runtime.stop_container(device.container_id, timeout)
            else:
                logger.info(f"Container {device.container_id} already stopped, skipping")

            device.status = AndroidDeviceStatus.STOPPED
            logger.info(f"Android device stopped: {device_id}")
            return True

        except Exception as e:
            device.status = AndroidDeviceStatus.ERROR
            device.error_message = str(e)
            logger.error(f"Failed to stop device: {e}")
            return False

    async def remove_orphan_containers(self, device_id: str) -> None:
        """
        按确定性名称清理残留容器（兜底）

        Agent 重启会丢失内存中的 container_id 关联，导致按 ID 删除时
        够不着残留的代理容器。容器名是确定性的，直接按名清理。
        """
        for name in (f"cloudphone-{device_id}", f"cloudphone-proxy-{device_id}"):
            try:
                info = await self.runtime.get_container_info(name)
                if info is None:
                    continue
                await self.runtime.remove_container(info.id, force=True)
                logger.info(f"Orphan container removed: {name}")
            except Exception as e:
                logger.warning(f"Failed to remove orphan container {name}: {e}")

    async def remove_device(self, device_id: str, force: bool = False) -> bool:
        """
        删除 Android 设备

        Args:
            device_id: 设备ID
            force: 是否强制删除

        Returns:
            是否成功
        """
        await self.initialize()

        device = self._devices.get(device_id)
        if not device:
            raise ValueError(f"Device not found: {device_id}")

        logger.info(f"Removing Android device: {device_id}")

        try:
            # 先停止
            if device.status == AndroidDeviceStatus.RUNNING:
                await self.stop_device(device_id)

            # 删除 Android 容器
            await self.runtime.remove_container(device.container_id, force)

            # 删除代理容器 (如果存在)
            if device.proxy_container_id:
                try:
                    await self.runtime.remove_container(device.proxy_container_id, force)
                    logger.info(f"Proxy container removed: {device.proxy_container_id[:12]}")
                except Exception as e:
                    logger.warning(f"Failed to remove proxy container: {e}")

            # 兜底：按确定性名称再扫一遍，防止 ID 关联丢失时泄漏
            await self.remove_orphan_containers(device_id)

            # 释放端口
            await self.port_manager.release(device_id)

            # 移除缓存
            del self._devices[device_id]

            logger.info(f"Android device removed: {device_id}")
            return True

        except Exception as e:
            logger.error(f"Failed to remove device: {e}")
            return False

    async def get_device(self, device_id: str) -> Optional[AndroidDeviceInfo]:
        """
        获取设备信息

        Args:
            device_id: 设备ID

        Returns:
            设备信息
        """
        await self.initialize()

        device = self._devices.get(device_id)
        if not device:
            return None

        # 更新容器状态
        container_info = await self.runtime.get_container_info(device.container_id)
        if container_info:
            status_map = {
                ContainerStatus.RUNNING: AndroidDeviceStatus.RUNNING,
                ContainerStatus.STOPPED: AndroidDeviceStatus.STOPPED,
                ContainerStatus.PAUSED: AndroidDeviceStatus.STOPPED,
                ContainerStatus.CREATED: AndroidDeviceStatus.STOPPED,
            }
            device.status = status_map.get(
                container_info.status,
                AndroidDeviceStatus.UNKNOWN
            )

            # 获取资源统计
            stats = await self.runtime.get_container_stats(device.container_id)
            if stats:
                device.stats = {
                    "cpu_percent": stats.cpu_percent,
                    "memory_usage": stats.memory_usage,
                    "memory_limit": stats.memory_limit,
                    "memory_percent": stats.memory_percent,
                }

        return device

    async def list_devices(self) -> List[AndroidDeviceInfo]:
        """
        列出所有设备

        Returns:
            设备列表
        """
        await self.initialize()

        # 从容器列表同步设备
        containers = await self.runtime.list_containers(
            all=True,
            filters={"label": f"{self.LABEL_TYPE}=android"},
        )

        # 更新缓存
        container_map = {c.id: c for c in containers}
        for container in containers:
            device_id = container.labels.get(self.LABEL_DEVICE_ID)
            if not device_id:
                continue

            if device_id not in self._devices:
                # 重建设备信息
                try:
                    ports = await self.port_manager.get_device_ports(device_id)
                    logger.debug(f"[LIST_DEVICES] Device {device_id}: ports from manager = {ports} (type: {type(ports)})")
                except Exception as e:
                    logger.warning(f"[LIST_DEVICES] Failed to get ports for {device_id}: {e}")
                    ports = {}

                if not ports:
                    # 尝试从容器端口推断
                    ports = {}
                    # 代理模式：端口映射打在兄弟 proxy 容器上（android 容器
                    # 用 --network container: 共享 netns，自身没有端口绑定）。
                    # Agent 重启后内存分配丢失，不找这里恢复出来的 adb_port
                    # 就是 None，后续文件/控制命令全挂。
                    try:
                        proxy_info = await self.runtime.get_container_info(
                            f"cloudphone-proxy-{device_id}"
                        )
                        if proxy_info is not None and isinstance(proxy_info.ports, dict):
                            for port_spec, host_port in proxy_info.ports.items():
                                if "5555" in port_spec:
                                    ports[PortType.ADB] = host_port
                                elif "6080" in port_spec:
                                    ports[PortType.VNC] = host_port
                            if ports:
                                logger.info(
                                    f"[LIST_DEVICES] Device {device_id}: ports restored "
                                    f"from proxy container: {ports}"
                                )
                    except Exception as e:
                        logger.debug(f"[LIST_DEVICES] Proxy container lookup failed: {e}")
                    logger.debug(f"[LIST_DEVICES] Container ports for {device_id}: {container.ports} (type: {type(container.ports)})")
                    if not ports and isinstance(container.ports, dict):
                        for port_spec, host_port in container.ports.items():
                            if "5555" in port_spec:
                                ports[PortType.ADB] = host_port
                            elif "6080" in port_spec:
                                ports[PortType.VNC] = host_port

                    if not ports:
                        logger.warning(
                            f"[LIST_DEVICES] No ports resolved for {device_id}: "
                            f"container.ports={container.ports}"
                        )

                # 安全获取 labels - 处理多种格式
                raw_labels = container.labels
                if isinstance(raw_labels, dict):
                    labels = raw_labels
                elif isinstance(raw_labels, str):
                    # 解析逗号分隔的 key=value 格式
                    labels = {}
                    if raw_labels:
                        for pair in raw_labels.split(","):
                            if "=" in pair:
                                key, value = pair.split("=", 1)
                                labels[key.strip()] = value.strip()
                else:
                    labels = {}
                    logger.warning(f"[LIST_DEVICES] Unknown labels type: {type(raw_labels)}, using empty dict")

                config = AndroidDeviceConfig(
                    name=labels.get(self.LABEL_DEVICE_NAME, container.name),
                    image=container.image,
                )

                # 判断是否为内部网络模式: 如果没有端口映射到宿主机，则使用内部网络
                is_internal_network = not ports or not isinstance(ports, dict) or len(ports) == 0
                config.internal_network = is_internal_network

                # ADB 连接: 统一使用宿主机端口映射 (docker-proxy 处理 IPv4→IPv6)
                if is_internal_network:
                    # 无端口映射的遗留容器: 使用容器名
                    adb_host = f"cloudphone-{device_id}"
                    adb_port = 5555
                else:
                    # 有端口映射: 使用 host.docker.internal + 映射端口
                    try:
                        adb_port = ports.get(PortType.ADB, 5555) if isinstance(ports, dict) else 5555
                    except Exception as e:
                        logger.warning(f"[LIST_DEVICES] Failed to get ADB port for {device_id}: {e}, using default 5555")
                        adb_port = 5555
                    adb_host = os.environ.get('ADB_HOST', 'host.docker.internal')

                self._devices[device_id] = AndroidDeviceInfo(
                    id=device_id,
                    name=config.name,
                    status=AndroidDeviceStatus.UNKNOWN,
                    container_id=container.id,
                    image=container.image,
                    ports=ports if isinstance(ports, dict) else {},
                    adb_serial=f"{adb_host}:{adb_port}",
                    created_at=container.created,
                    config=config,
                )

        # 更新状态
        for device_id, device in self._devices.items():
            if device.container_id in container_map:
                container = container_map[device.container_id]
                status_map = {
                    ContainerStatus.RUNNING: AndroidDeviceStatus.RUNNING,
                    ContainerStatus.STOPPED: AndroidDeviceStatus.STOPPED,
                    ContainerStatus.PAUSED: AndroidDeviceStatus.STOPPED,
                }
                device.status = status_map.get(
                    container.status,
                    AndroidDeviceStatus.UNKNOWN
                )

        return list(self._devices.values())

    # ========== 设备操作 ==========

    async def tap(self, device_id: str, x: int, y: int) -> bool:
        """点击屏幕"""
        device = await self.get_device(device_id)
        if not device or device.status != AndroidDeviceStatus.RUNNING:
            return False

        return await self.adb_client.tap(device.adb_serial, x, y)

    async def swipe(
        self,
        device_id: str,
        x1: int,
        y1: int,
        x2: int,
        y2: int,
        duration_ms: int = 300,
    ) -> bool:
        """滑动屏幕"""
        device = await self.get_device(device_id)
        if not device or device.status != AndroidDeviceStatus.RUNNING:
            return False

        return await self.adb_client.swipe(
            device.adb_serial, x1, y1, x2, y2, duration_ms
        )

    async def input_text(self, device_id: str, text: str) -> bool:
        """输入文本"""
        device = await self.get_device(device_id)
        if not device or device.status != AndroidDeviceStatus.RUNNING:
            return False

        return await self.adb_client.input_text(device.adb_serial, text)

    async def key_event(self, device_id: str, keycode: int) -> bool:
        """发送按键事件"""
        device = await self.get_device(device_id)
        if not device or device.status != AndroidDeviceStatus.RUNNING:
            return False

        return await self.adb_client.key_event(device.adb_serial, keycode)

    async def screencap(self, device_id: str) -> Optional[bytes]:
        """截取屏幕"""
        device = await self.get_device(device_id)
        if not device or device.status != AndroidDeviceStatus.RUNNING:
            return None

        return await self.adb_client.screencap(device.adb_serial)

    async def shell(
        self,
        device_id: str,
        command: str,
        timeout: int = 30,
    ) -> tuple[int, str]:
        """执行 Shell 命令"""
        device = await self.get_device(device_id)
        if not device or device.status != AndroidDeviceStatus.RUNNING:
            return -1, "Device not running"

        return await self.adb_client.shell(device.adb_serial, command, timeout)

    # ========== 备份恢复 (Docker commit + save 方案) ==========

    # 备份镜像名称前缀
    BACKUP_IMAGE_PREFIX = "cloudphone-backup"

    async def create_backup(
        self,
        device_id: str,
        output_dir: str,
        timeout: int = 600,
    ) -> Optional[Dict[str, Any]]:
        """
        创建设备备份 (Docker commit + save 方案)

        流程：
        1. docker commit 将容器保存为镜像
        2. docker save 将镜像导出为 tar 文件
        3. 生成 manifest.json
        4. 返回备份信息（由调用者上传到 MinIO）

        Args:
            device_id: 设备 ID
            output_dir: 输出目录
            timeout: 超时时间 (秒)

        Returns:
            备份信息字典，包含 tar_path, manifest 等；失败返回 None
        """
        device = await self.get_device(device_id)
        if not device:
            logger.error(f"Device not found: {device_id}")
            return None

        if device.status != AndroidDeviceStatus.RUNNING:
            logger.error(f"Device not running: {device_id}, status: {device.status}")
            return None

        logger.info(f"Creating backup for device {device_id} using commit+save")

        import json
        import os

        # 备份镜像名称
        image_name = f"{self.BACKUP_IMAGE_PREFIX}:{device_id}"
        tar_path = os.path.join(output_dir, f"{device_id}.tar")
        manifest_path = os.path.join(output_dir, f"{device_id}.json")

        try:
            # 1. docker commit (自动 pause 保证一致性)
            logger.info(f"Committing container {device.container_id} to image {image_name}")
            if not await self.runtime.commit_container(
                device.container_id,
                image_name,
                message=f"Backup of device {device_id} at {datetime.now().isoformat()}",
                timeout=timeout,
            ):
                logger.error(f"Failed to commit container for device {device_id}")
                return None

            # 2. docker save
            logger.info(f"Saving image {image_name} to {tar_path}")
            if not await self.runtime.save_image(image_name, tar_path, timeout=timeout):
                logger.error(f"Failed to save image for device {device_id}")
                # 清理镜像
                await self.runtime.remove_image(image_name, force=True)
                return None

            # 3. 获取镜像大小
            image_size = await self.runtime.get_image_size(image_name)
            tar_size = os.path.getsize(tar_path) if os.path.exists(tar_path) else 0

            # 4. 生成 manifest.json
            manifest = {
                "version": "1.0",
                "identity": {
                    "backup_id": f"bkp_{int(datetime.now().timestamp() * 1000000)}",
                    "device_id": device_id,
                    "device_name": device.name,
                    "created_at": datetime.now().isoformat(),
                },
                "image": {
                    "name": image_name,
                    "size": tar_size,
                    "original_image": device.image,
                },
                "container_config": {
                    "cpu": device.config.cpu_cores if device.config else 2,
                    "memory": device.config.memory_mb if device.config else 4096,
                    "network": device.config.network if device.config else None,
                    "android": {
                        "resolution": device.config.resolution if device.config else "720x1280",
                        "dpi": device.config.dpi if device.config else 320,
                    },
                    "ports": {
                        "adb": device.ports.get("adb", 5555) if device.ports else 5555,
                        "stream": device.ports.get("stream", 27183) if device.ports else 27183,
                    },
                },
                "original_agent_id": os.environ.get("AGENT_ID", "unknown"),
            }

            # 保存 manifest
            with open(manifest_path, "w") as f:
                json.dump(manifest, f, indent=2)

            logger.info(f"Backup created: tar={tar_path}, manifest={manifest_path}, size={tar_size / (1024*1024):.2f} MB")

            return {
                "tar_path": tar_path,
                "manifest_path": manifest_path,
                "manifest": manifest,
                "image_name": image_name,
                "size": tar_size,
            }

        except Exception as e:
            logger.error(f"Failed to create backup for device {device_id}: {e}")
            # 清理
            if os.path.exists(tar_path):
                os.unlink(tar_path)
            if os.path.exists(manifest_path):
                os.unlink(manifest_path)
            await self.runtime.remove_image(image_name, force=True)
            return None

    async def cleanup_after_backup(
        self,
        device_id: str,
        image_name: str,
        tar_path: Optional[str] = None,
    ) -> bool:
        """
        备份上传完成后清理本地资源

        Args:
            device_id: 设备 ID
            image_name: 备份镜像名称
            tar_path: tar 文件路径（可选）

        Returns:
            是否成功
        """
        import os

        logger.info(f"Cleaning up after backup for device {device_id}")

        success = True

        # 1. 删除容器
        device = await self.get_device(device_id)
        if device:
            logger.info(f"Removing container {device.container_id}")
            if not await self.runtime.remove_container(device.container_id, force=True):
                logger.warning(f"Failed to remove container {device.container_id}")
                success = False
            else:
                # 从内存中移除设备
                del self._devices[device_id]
                logger.info(f"Device {device_id} removed from memory")

        # 2. 删除镜像
        if image_name:
            logger.info(f"Removing image {image_name}")
            if not await self.runtime.remove_image(image_name, force=True):
                logger.warning(f"Failed to remove image {image_name}")

        # 3. 删除 tar 文件
        if tar_path and os.path.exists(tar_path):
            logger.info(f"Removing tar file {tar_path}")
            os.unlink(tar_path)

        return success

    async def restore_backup(
        self,
        device_id: str,
        tar_path: str,
        manifest: Dict[str, Any],
        timeout: int = 600,
    ) -> bool:
        """
        从备份恢复设备 (Docker load + run 方案)

        流程：
        1. docker load 加载镜像
        2. 根据 manifest 配置创建容器
        3. 启动容器
        4. 清理 tar 文件

        Args:
            device_id: 设备 ID
            tar_path: 备份 tar 文件路径
            manifest: 备份 manifest 信息
            timeout: 超时时间 (秒)

        Returns:
            是否成功
        """
        import os

        logger.info(f"Restoring backup for device {device_id} from {tar_path}")

        if not os.path.exists(tar_path):
            logger.error(f"Backup file not found: {tar_path}")
            return False

        try:
            # 1. 检查设备是否已存在（如果存在则删除）
            existing_device = await self.get_device(device_id)
            if existing_device:
                logger.info(f"Removing existing device {device_id}")
                await self.runtime.remove_container(existing_device.container_id, force=True)
                del self._devices[device_id]

            # 2. docker load 加载镜像
            logger.info(f"Loading image from {tar_path}")
            image_name = await self.runtime.load_image(tar_path, timeout=timeout)
            if not image_name:
                logger.error(f"Failed to load image from {tar_path}")
                return False

            logger.info(f"Image loaded: {image_name}")

            # 3. 从 manifest 获取配置
            config = manifest.get("container_config", {})
            identity = manifest.get("identity", {})
            image_info = manifest.get("image", {})

            # 使用加载的镜像名（可能与 manifest 中的不同）
            actual_image = image_name

            # 4. 创建容器配置
            from .android_manager import AndroidDeviceConfig

            # 获取分辨率，支持旧格式 (width/height) 和新格式 (resolution)
            android_config = config.get("android", {})
            if "resolution" in android_config:
                resolution = android_config["resolution"]
            elif "width" in android_config and "height" in android_config:
                resolution = f"{android_config['width']}x{android_config['height']}"
            else:
                resolution = "720x1280"

            # 获取网络配置，如果 manifest 中没有则使用默认值
            network = config.get("network")
            if not network:
                network = "cloudphone_cloudphone-network"
                logger.info(f"No network in manifest, using default: {network}")

            restore_config = AndroidDeviceConfig(
                name=identity.get("device_name", device_id),
                image=actual_image,
                cpu_cores=config.get("cpu", 2),
                memory_mb=config.get("memory", 4096),
                resolution=resolution,
                dpi=android_config.get("dpi", 320),
                network=network,
            )

            # 5. 创建设备（使用恢复的配置）
            logger.info(f"Creating device {device_id} from backup with config:")
            logger.info(f"  - image: {restore_config.image}")
            logger.info(f"  - network: {restore_config.network}")
            logger.info(f"  - internal_network: {restore_config.internal_network}")
            logger.info(f"  - cpu_cores: {restore_config.cpu_cores}")
            logger.info(f"  - memory_mb: {restore_config.memory_mb}")
            logger.info(f"  - resolution: {restore_config.resolution}")
            device_info = await self.create_device(device_id, restore_config)

            if not device_info:
                logger.error(f"Failed to create device from backup")
                return False

            # 6. 启动设备
            logger.info(f"Starting restored device {device_id}")
            if not await self.start_device(device_id):
                logger.error(f"Failed to start restored device {device_id}")
                return False

            # 7. 等待 ADB 就绪
            logger.info(f"Waiting for ADB ready on device {device_id}")
            await asyncio.sleep(10)

            for attempt in range(30):
                device = await self.get_device(device_id)
                if device:
                    adb_host = device.adb_serial.split(":")[0]
                    adb_port = int(device.adb_serial.split(":")[1]) if ":" in device.adb_serial else 5555
                    if await self.adb_client.connect(adb_host, adb_port):
                        logger.info(f"Device {device_id} ADB ready after restore")
                        break
                await asyncio.sleep(2)
            else:
                logger.warning(f"Device {device_id} ADB not ready after 60s")

            logger.info(f"Backup restored successfully for device {device_id}")

            # 8. 清理 tar 文件
            if os.path.exists(tar_path):
                os.unlink(tar_path)
                logger.info(f"Cleaned up tar file: {tar_path}")

            return True

        except Exception as e:
            logger.error(f"Failed to restore backup for device {device_id}: {e}")
            return False


# 单例实例
_android_manager: Optional[AndroidContainerManager] = None


def get_android_manager() -> AndroidContainerManager:
    """获取 Android 容器管理器单例"""
    global _android_manager
    if _android_manager is None:
        _android_manager = AndroidContainerManager()
    return _android_manager
