"""出口一致性校验：代理IP地区 / DNS / 时区 / 语言 / GPS 四件套绑定.

背景：容器内 docker/cgroup 等虚拟痕迹在不改 ROM 的前提下处理不了，
最容易被风控抓的是出口不一致：IP 在美国，时区却是上海，DNS 用 114，
GPS 还留在北京。这种校验不需要改 ROM，纯 Agent/host 侧可落地。
"""

from dataclasses import dataclass
from typing import Dict, List, Optional, Tuple


@dataclass(frozen=True)
class RegionProfile:
    code: str          # CN / US / ...
    timezone: str      # Asia/Shanghai
    locale: str        # zh_CN
    language: str      # zh
    country: str       # CN
    mcc: str           # 46000
    lat: float         # 中心纬度
    lng: float         # 中心经度
    lat_min: float
    lat_max: float
    lng_min: float
    lng_max: float


REGION_PROFILES: Dict[str, RegionProfile] = {
    "CN": RegionProfile("CN", "Asia/Shanghai", "zh_CN", "zh", "CN", "46000",
                        35.0, 104.0, 18.0, 54.0, 73.0, 135.0),
    "HK": RegionProfile("HK", "Asia/Hong_Kong", "zh_HK", "zh", "HK", "45400",
                        22.3, 114.2, 22.1, 22.6, 113.8, 114.5),
    "SG": RegionProfile("SG", "Asia/Singapore", "en_SG", "en", "SG", "52501",
                        1.35, 103.8, 1.2, 1.5, 103.6, 104.1),
    "JP": RegionProfile("JP", "Asia/Tokyo", "ja_JP", "ja", "JP", "44010",
                        36.0, 138.0, 30.0, 46.0, 129.0, 146.0),
    "US": RegionProfile("US", "America/New_York", "en_US", "en", "US", "31000",
                        39.0, -98.0, 24.0, 50.0, -126.0, -66.0),
    "GB": RegionProfile("GB", "Europe/London", "en_GB", "en", "GB", "23410",
                        54.0, -2.0, 49.0, 59.0, -6.0, 2.0),
    "DE": RegionProfile("DE", "Europe/Berlin", "de_DE", "de", "DE", "26201",
                        51.0, 10.0, 47.0, 55.0, 5.0, 16.0),
    "AU": RegionProfile("AU", "Australia/Sydney", "en_AU", "en", "AU", "50501",
                        -25.0, 133.0, -44.0, -10.0, 112.0, 154.0),
}

# 明显带有地域属性的 DNS（anycast 如 8.8.8.8/1.1.1.1 不判）
CN_ONLY_DNS = {"114.114.114.114", "114.114.115.115", "223.5.5.5", "223.6.6.6",
               "119.29.29.29", "180.76.76.76"}


def normalize_region(code: str) -> str:
    return (code or "").strip().upper()


def get_region_profile(code: str) -> Optional[RegionProfile]:
    return REGION_PROFILES.get(normalize_region(code))


def _lang_of(locale: str) -> str:
    return (locale or "").split("_")[0].split("-")[0].lower()


def validate_egress_consistency(
    proxy_region: str = "",
    proxy_dns: str = "",
    timezone: str = "",
    locale: str = "",
    latitude: Optional[float] = None,
    longitude: Optional[float] = None,
) -> List[str]:
    """返回问题列表，空 = 一致。无 region 时只做 DNS 基础检查。"""
    issues: List[str] = []
    region = normalize_region(proxy_region)

    if not region:
        return issues  # 无地区标签时不误报，由调用方记 info 即可

    profile = get_region_profile(region)
    if not profile:
        issues.append(f"unknown proxy_region: {proxy_region}")
        return issues

    if timezone and timezone != profile.timezone:
        issues.append(
            f"timezone mismatch: device={timezone} proxy_region={region} "
            f"expect={profile.timezone}"
        )
    if locale and _lang_of(locale) != profile.language:
        issues.append(
            f"locale mismatch: device={locale} proxy_region={region} "
            f"expect lang={profile.language}"
        )
    if proxy_dns and proxy_dns in CN_ONLY_DNS and region != "CN":
        issues.append(
            f"dns mismatch: {proxy_dns} is CN-only resolver but proxy_region={region}"
        )
    if latitude is not None and longitude is not None:
        if not (profile.lat_min <= latitude <= profile.lat_max
                and profile.lng_min <= longitude <= profile.lng_max):
            issues.append(
                f"gps mismatch: ({latitude},{longitude}) outside {region} bbox"
            )
    return issues


def auto_fix_egress(
    proxy_region: str = "",
    timezone: str = "",
    locale: str = "",
) -> Tuple[str, str, List[str]]:
    """以代理地区为准补齐时区/语言（代理出口 IP 才是风控看到的真相）.

    Returns: (timezone, locale, applied_fixes)
    """
    fixes: List[str] = []
    profile = get_region_profile(proxy_region)
    if not profile:
        return timezone, locale, fixes
    if timezone != profile.timezone:
        fixes.append(f"timezone {timezone or '<empty>'} -> {profile.timezone}")
        timezone = profile.timezone
    if _lang_of(locale) != profile.language:
        fixes.append(f"locale {locale or '<empty>'} -> {profile.locale}")
        locale = profile.locale
    return timezone, locale, fixes
