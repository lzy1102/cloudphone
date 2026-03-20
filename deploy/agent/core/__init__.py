"""
Core 模块
Agent 作为边缘节点，只通过 NATS 进行外部通信
不直接连接 MongoDB、Redis 或 API Gateway
"""
from core.config import Settings, get_settings

__all__ = [
    "Settings",
    "get_settings",
]
