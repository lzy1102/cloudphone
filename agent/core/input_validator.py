"""
输入校验工具
防止 ADB shell 命令注入
"""
import re
from typing import Optional


def sanitize_path(path: str) -> Optional[str]:
    """
    校验并清理文件路径，防止 shell 命令注入

    允许: /sdcard/xxx, /data/local/tmp/xxx, /storage/xxx 等合法 Android 路径
    拒绝: 包含 ; | & $ ` ' " \\n 等特殊字符的路径
    """
    if not path:
        return None

    dangerous_chars = [';', '|', '&', '$', '`', '\'', '"', '\\', '\n', '\r', '<', '>', '(', ')', '{', '}']
    for ch in dangerous_chars:
        if ch in path:
            return None

    if '..' in path:
        return None

    allowed_prefixes = ['/sdcard/', '/data/local/tmp/', '/storage/', '/mnt/', '/system/', '/vendor/', '/data/app/']
    if not any(path.startswith(prefix) for prefix in allowed_prefixes):
        if not path.startswith('/'):
            return None

    return path


def sanitize_package_name(name: str) -> Optional[str]:
    """
    校验 Android 包名格式

    合法格式: com.example.app, org.foo.bar.baz
    """
    if not name:
        return None

    pattern = r'^[a-zA-Z][a-zA-Z0-9]*(\.[a-zA-Z][a-zA-Z0-9]*)+$'
    if not re.match(pattern, name):
        return None

    if len(name) > 255:
        return None

    return name


def sanitize_remote_path_for_shell(path: str) -> Optional[str]:
    """
    为 ADB shell 命令中的路径做安全转义

    先校验路径合法性，再对空格等字符转义
    """
    sanitized = sanitize_path(path)
    if sanitized is None:
        return None

    sanitized = sanitized.replace(' ', '\\ ')
    sanitized = sanitized.replace('(', '\\(')
    sanitized = sanitized.replace(')', '\\)')

    return sanitized


def validate_latitude(lat: float) -> bool:
    return -90.0 <= lat <= 90.0


def validate_longitude(lng: float) -> bool:
    return -180.0 <= lng <= 180.0


def validate_port(port: int) -> bool:
    return 1 <= port <= 65535
