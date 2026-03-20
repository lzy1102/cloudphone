#!/usr/bin/env python3
"""
Pytest 配置和共享 fixtures
"""
import pytest
import asyncio
import sys
import os

# 添加项目路径
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
sys.path.insert(0, '/app')


@pytest.fixture(scope="session")
def event_loop():
    """创建事件循环"""
    loop = asyncio.get_event_loop_policy().new_event_loop()
    yield loop
    loop.close()


@pytest.fixture
def mock_settings():
    """Mock 配置"""
    from unittest.mock import MagicMock
    from core.config import Settings

    settings = Settings()
    settings.agent_id = "test-agent-001"
    settings.nats.url = "nats://localhost:4222"
    settings.nats.client_id = "test-client"
    settings.android.max_devices = 10
    settings.android.network = "cloudphone_cloudphone-network"
    settings.android.internal_network = True

    return settings


# 自动应用所有测试的路径
def pytest_configure(config):
    """Pytest 配置钩子"""
    # 注册自定义标记
    config.addinivalue_line("markers", "unit: 单元测试")
    config.addinivalue_line("markers", "integration: 集成测试")
    config.addinivalue_line("markers", "slow: 慢速测试")
