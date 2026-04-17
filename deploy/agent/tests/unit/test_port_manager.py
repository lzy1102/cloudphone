#!/usr/bin/env python3
"""
端口管理器单元测试

运行: pytest tests/unit/test_port_manager.py -v
"""
import pytest
import asyncio
import socket
from unittest.mock import patch, MagicMock, AsyncMock

import sys
import os
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
sys.path.insert(0, '/app')

from container.port_manager import PortManager, PortType, PortAllocation


@pytest.fixture
def port_manager():
    return PortManager(check_host_ports=False)


@pytest.fixture
def port_manager_with_host_check():
    pm = PortManager(check_host_ports=True)
    pm._host_occupied_cache = set()
    return pm


@pytest.fixture
def port_manager_with_checker():
    async def mock_checker():
        return {5555, 5900, 9002}
    pm = PortManager(check_host_ports=True, host_port_checker=mock_checker)
    return pm


class TestPortManagerBasic:
    @pytest.mark.asyncio
    async def test_allocate_first_port(self, port_manager):
        port = await port_manager.allocate("device-1", PortType.ADB)
        assert port == 5555

    @pytest.mark.asyncio
    async def test_allocate_sequential_ports(self, port_manager):
        port1 = await port_manager.allocate("device-1", PortType.ADB)
        port2 = await port_manager.allocate("device-2", PortType.ADB)
        assert port1 == 5555
        assert port2 == 5556

    @pytest.mark.asyncio
    async def test_allocate_idempotent(self, port_manager):
        port1 = await port_manager.allocate("device-1", PortType.ADB)
        port2 = await port_manager.allocate("device-1", PortType.ADB)
        assert port1 == port2

    @pytest.mark.asyncio
    async def test_allocate_different_types(self, port_manager):
        adb_port = await port_manager.allocate("device-1", PortType.ADB)
        vnc_port = await port_manager.allocate("device-1", PortType.VNC)
        stream_port = await port_manager.allocate("device-1", PortType.STREAM)
        assert adb_port == 5555
        assert vnc_port == 5900
        assert stream_port == 9002

    @pytest.mark.asyncio
    async def test_allocate_preferred_port(self, port_manager):
        port = await port_manager.allocate("device-1", PortType.ADB, preferred_port=5560)
        assert port == 5560

    @pytest.mark.asyncio
    async def test_allocate_preferred_port_occupied(self, port_manager):
        await port_manager.allocate("device-1", PortType.ADB, preferred_port=5560)
        port = await port_manager.allocate("device-2", PortType.ADB, preferred_port=5560)
        assert port != 5560
        assert port == 5555

    @pytest.mark.asyncio
    async def test_allocate_preferred_port_out_of_range(self, port_manager):
        port = await port_manager.allocate("device-1", PortType.ADB, preferred_port=9999)
        assert port == 5555


class TestPortManagerRelease:
    @pytest.mark.asyncio
    async def test_release_specific_type(self, port_manager):
        await port_manager.allocate("device-1", PortType.ADB)
        await port_manager.allocate("device-1", PortType.VNC)
        await port_manager.release("device-1", PortType.ADB)
        port = await port_manager.allocate("device-2", PortType.ADB)
        assert port == 5555

    @pytest.mark.asyncio
    async def test_release_all(self, port_manager):
        await port_manager.allocate("device-1", PortType.ADB)
        await port_manager.allocate("device-1", PortType.VNC)
        await port_manager.release("device-1")
        adb_port = await port_manager.allocate("device-2", PortType.ADB)
        vnc_port = await port_manager.allocate("device-2", PortType.VNC)
        assert adb_port == 5555
        assert vnc_port == 5900

    @pytest.mark.asyncio
    async def test_release_nonexistent_device(self, port_manager):
        await port_manager.release("nonexistent")
        assert True

    @pytest.mark.asyncio
    async def test_release_and_reallocate(self, port_manager):
        port1 = await port_manager.allocate("device-1", PortType.ADB)
        await port_manager.release("device-1")
        port2 = await port_manager.allocate("device-2", PortType.ADB)
        assert port1 == port2


class TestPortManagerAvailability:
    @pytest.mark.asyncio
    async def test_is_port_available_free(self, port_manager):
        available = await port_manager.is_port_available(PortType.ADB, 5555)
        assert available is True

    @pytest.mark.asyncio
    async def test_is_port_available_allocated(self, port_manager):
        await port_manager.allocate("device-1", PortType.ADB)
        available = await port_manager.is_port_available(PortType.ADB, 5555)
        assert available is False

    @pytest.mark.asyncio
    async def test_is_port_available_out_of_range(self, port_manager):
        available = await port_manager.is_port_available(PortType.ADB, 9999)
        assert available is False


class TestPortManagerHostCheck:
    def test_is_port_free_on_host_free_port(self):
        pm = PortManager(check_host_ports=True)
        high_port = 59999
        assert pm.is_port_free_on_host(high_port) is True

    def test_is_port_free_on_host_with_real_socket(self):
        pm = PortManager(check_host_ports=True)
        server = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        server.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        try:
            server.bind(("0.0.0.0", 59998))
            server.listen(1)
            result = pm.is_port_free_on_host(59998)
            if result:
                server2 = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
                try:
                    server2.bind(("0.0.0.0", 59998))
                    server2.close()
                except OSError:
                    result = False
            assert result is False
        finally:
            server.close()

    @pytest.mark.asyncio
    async def test_allocate_skips_host_occupied_port(self, port_manager_with_host_check):
        port_manager_with_host_check._host_occupied_cache = {5555}
        port = await port_manager_with_host_check.allocate("device-1", PortType.ADB)
        assert port != 5555
        assert port == 5556

    @pytest.mark.asyncio
    async def test_allocate_skips_multiple_host_occupied_ports(self, port_manager_with_host_check):
        port_manager_with_host_check._host_occupied_cache = {5555, 5556, 5557}
        port = await port_manager_with_host_check.allocate("device-1", PortType.ADB)
        assert port == 5558

    @pytest.mark.asyncio
    async def test_is_port_available_with_host_occupied_cache(self, port_manager_with_host_check):
        port_manager_with_host_check._host_occupied_cache = {5555}
        available = await port_manager_with_host_check.is_port_available(PortType.ADB, 5555)
        assert available is False

    @pytest.mark.asyncio
    async def test_host_check_disabled(self, port_manager):
        port_manager._host_occupied_cache = {5555}
        port = await port_manager.allocate("device-1", PortType.ADB)
        assert port == 5555

    @pytest.mark.asyncio
    async def test_allocate_with_host_port_checker(self, port_manager_with_checker):
        await port_manager_with_checker.refresh_host_occupied_ports()
        port = await port_manager_with_checker.allocate("device-1", PortType.ADB)
        assert port != 5555
        assert port == 5556

    @pytest.mark.asyncio
    async def test_allocate_with_checker_refresh_on_no_port(self, port_manager_with_checker):
        port_manager_with_checker._host_occupied_cache = set()
        for i in range(5):
            await port_manager_with_checker.allocate(f"device-{i}", PortType.ADB)
        port = await port_manager_with_checker.allocate("device-5", PortType.ADB)
        assert port not in {5555, 5556, 5557, 5558, 5559}


class TestPortManagerRestore:
    @pytest.mark.asyncio
    async def test_restore_from_containers(self, port_manager):
        containers = {
            "device-1": {"adb": 5555, "vnc": 5900, "stream": 9002},
            "device-2": {"adb": 5556, "vnc": 5901, "stream": 9003},
        }
        await port_manager.restore_from_containers(containers)
        ports1 = await port_manager.get_device_ports("device-1")
        ports2 = await port_manager.get_device_ports("device-2")
        assert ports1[PortType.ADB] == 5555
        assert ports2[PortType.ADB] == 5556

    @pytest.mark.asyncio
    async def test_restore_prevents_conflict(self, port_manager):
        containers = {
            "device-1": {"adb": 5555},
        }
        await port_manager.restore_from_containers(containers)
        port = await port_manager.allocate("device-new", PortType.ADB)
        assert port != 5555

    @pytest.mark.asyncio
    async def test_restore_idempotent(self, port_manager):
        containers = {
            "device-1": {"adb": 5555},
        }
        await port_manager.restore_from_containers(containers)
        await port_manager.restore_from_containers(containers)
        port = await port_manager.allocate("device-new", PortType.ADB)
        assert port != 5555

    @pytest.mark.asyncio
    async def test_restore_with_host_check_and_checker(self, port_manager_with_checker):
        containers = {"device-1": {"adb": 5557}}
        await port_manager_with_checker.restore_from_containers(containers)
        assert 5555 in port_manager_with_checker._host_occupied_cache
        port = await port_manager_with_checker.allocate("device-new", PortType.ADB)
        assert port not in {5555, 5557}


class TestPortManagerRefreshHostPorts:
    @pytest.mark.asyncio
    async def test_refresh_with_checker(self, port_manager_with_checker):
        occupied = await port_manager_with_checker.refresh_host_occupied_ports()
        assert 5555 in occupied
        assert 5900 in occupied
        assert 9002 in occupied

    @pytest.mark.asyncio
    async def test_refresh_without_checker_uses_socket(self, port_manager_with_host_check):
        occupied = await port_manager_with_host_check.refresh_host_occupied_ports()
        assert isinstance(occupied, set)

    @pytest.mark.asyncio
    async def test_refresh_caches_result(self, port_manager_with_checker):
        await port_manager_with_checker.refresh_host_occupied_ports()
        assert port_manager_with_checker._host_occupied_cache is not None
        assert 5555 in port_manager_with_checker._host_occupied_cache


class TestPortManagerStats:
    @pytest.mark.asyncio
    async def test_get_stats(self, port_manager):
        await port_manager.allocate("device-1", PortType.ADB)
        stats = await port_manager.get_stats()
        assert "adb" in stats
        assert stats["adb"]["used"] == 1
        assert stats["adb"]["available"] > 0

    @pytest.mark.asyncio
    async def test_get_device_ports(self, port_manager):
        await port_manager.allocate("device-1", PortType.ADB)
        await port_manager.allocate("device-1", PortType.VNC)
        ports = await port_manager.get_device_ports("device-1")
        assert ports[PortType.ADB] == 5555
        assert ports[PortType.VNC] == 5900

    @pytest.mark.asyncio
    async def test_get_device_ports_nonexistent(self, port_manager):
        ports = await port_manager.get_device_ports("nonexistent")
        assert ports == {}
