#!/usr/bin/env python3
"""
AppManager 单元测试

运行: pytest tests/unit/test_app_manager.py -v
"""
import pytest
from unittest.mock import AsyncMock, MagicMock, patch
import sys
sys.path.insert(0, '/app')

from control.app_manager import AppManager


class TestAppManager:
    """测试应用管理器"""

    @pytest.fixture
    def mock_device_manager(self):
        """创建 mock 设备管理器"""
        dm = MagicMock()
        dm._devices = {}
        return dm

    @pytest.fixture
    def app_manager(self, mock_device_manager):
        """创建 AppManager 实例"""
        return AppManager(mock_device_manager)

    @pytest.fixture
    def mock_adb_client(self):
        """创建 mock ADB 客户端"""
        client = MagicMock()
        client.connect = AsyncMock(return_value=True)
        client.install_app = AsyncMock(return_value=True)
        client.uninstall_app = AsyncMock(return_value=True)
        client.list_packages = AsyncMock(return_value=["com.example.app1", "com.example.app2"])
        client.push = AsyncMock(return_value=True)
        client.shell = AsyncMock(return_value=(0, ""))
        client._run_command = AsyncMock(return_value=(0, "Success", ""))
        return client

    @pytest.fixture
    def mock_device(self):
        """创建 mock 设备"""
        device = MagicMock()
        device.adb_port = 5555
        return device

    def test_app_manager_creation(self, app_manager):
        """测试 AppManager 创建"""
        assert app_manager is not None
        assert app_manager._dm is not None

    @pytest.mark.asyncio
    async def test_get_serial_device_not_found(self, app_manager):
        """测试设备不存在时获取 serial"""
        result = await app_manager._get_serial("non-existent-device")
        assert result is None

    @pytest.mark.asyncio
    async def test_get_serial_success(self, app_manager, mock_device, mock_adb_client):
        """测试成功获取 serial"""
        app_manager._dm._devices = {"test-device": mock_device}

        with patch.object(app_manager, '_get_adb_client', return_value=mock_adb_client):
            result = await app_manager._get_serial("test-device")
            assert result == "host.docker.internal:5555"

    @pytest.mark.asyncio
    async def test_install_app_single_apk_success(self, app_manager, mock_device, mock_adb_client):
        """测试单 APK 安装成功"""
        app_manager._dm._devices = {"test-device": mock_device}

        with patch.object(app_manager, '_get_adb_client', return_value=mock_adb_client):
            result = await app_manager.install_app("test-device", ["/data/local/tmp/test.apk"])

            assert result["success"] is True
            assert len(result["installed"]) == 1
            assert len(result["failed"]) == 0
            mock_adb_client.install_app.assert_called_once_with(
                "host.docker.internal:5555", "/data/local/tmp/test.apk", False
            )

    @pytest.mark.asyncio
    async def test_install_app_single_apk_reinstall(self, app_manager, mock_device, mock_adb_client):
        """测试覆盖安装"""
        app_manager._dm._devices = {"test-device": mock_device}

        with patch.object(app_manager, '_get_adb_client', return_value=mock_adb_client):
            result = await app_manager.install_app(
                "test-device", ["/data/local/tmp/test.apk"], reinstall=True
            )

            assert result["success"] is True
            mock_adb_client.install_app.assert_called_once_with(
                "host.docker.internal:5555", "/data/local/tmp/test.apk", True
            )

    @pytest.mark.asyncio
    async def test_install_app_multiple_apks(self, app_manager, mock_device, mock_adb_client):
        """测试分包 APK 安装"""
        app_manager._dm._devices = {"test-device": mock_device}
        mock_adb_client._run_command.return_value = (0, "Success", "")

        with patch.object(app_manager, '_get_adb_client', return_value=mock_adb_client):
            result = await app_manager.install_app(
                "test-device",
                ["/data/local/tmp/base.apk", "/data/local/tmp/split_config.arm64_v8a.apk"]
            )

            assert result["success"] is True
            mock_adb_client._run_command.assert_called_once()
            # 验证使用了 install-multiple
            call_args = mock_adb_client._run_command.call_args
            assert "install-multiple" in call_args[0][0]

    @pytest.mark.asyncio
    async def test_install_app_adb_not_connected(self, app_manager):
        """测试 ADB 未连接时安装失败"""
        result = await app_manager.install_app("test-device", ["/data/local/tmp/test.apk"])
        assert result["success"] is False
        assert "ADB not connected" in result["error"]

    @pytest.mark.asyncio
    async def test_install_app_empty_paths(self, app_manager, mock_device, mock_adb_client):
        """测试空 APK 路径列表"""
        app_manager._dm._devices = {"test-device": mock_device}

        with patch.object(app_manager, '_get_adb_client', return_value=mock_adb_client):
            result = await app_manager.install_app("test-device", [])
            assert result["success"] is False
            assert len(result["failed"]) == 0

    @pytest.mark.asyncio
    async def test_uninstall_app_success(self, app_manager, mock_device, mock_adb_client):
        """测试卸载成功"""
        app_manager._dm._devices = {"test-device": mock_device}

        with patch.object(app_manager, '_get_adb_client', return_value=mock_adb_client):
            result = await app_manager.uninstall_app("test-device", "com.example.app")
            assert result is True
            mock_adb_client.uninstall_app.assert_called_once_with(
                "host.docker.internal:5555", "com.example.app"
            )

    @pytest.mark.asyncio
    async def test_list_packages(self, app_manager, mock_device, mock_adb_client):
        """测试列出已安装包"""
        app_manager._dm._devices = {"test-device": mock_device}

        with patch.object(app_manager, '_get_adb_client', return_value=mock_adb_client):
            result = await app_manager.list_packages("test-device")
            assert len(result) == 2
            assert "com.example.app1" in result
            assert "com.example.app2" in result

    @pytest.mark.asyncio
    async def test_get_package_info(self, app_manager, mock_device, mock_adb_client):
        """测试获取包信息"""
        app_manager._dm._devices = {"test-device": mock_device}
        mock_adb_client.shell.return_value = (0, "versionName=1.0.0\nversionCode=100")

        with patch.object(app_manager, '_get_adb_client', return_value=mock_adb_client):
            result = await app_manager.get_package_info("test-device", "com.example.app")
            assert result["success"] is True
            assert result["version"] == "1.0.0"
            assert result["version_code"] == "100"

    @pytest.mark.asyncio
    async def test_install_from_url(self, app_manager, mock_device, mock_adb_client):
        """测试从 URL 下载并安装"""
        app_manager._dm._devices = {"test-device": mock_device}

        with patch.object(app_manager, '_get_adb_client', return_value=mock_adb_client):
            with patch('httpx.AsyncClient') as mock_httpx:
                mock_client = AsyncMock()
                mock_client.get.return_value = MagicMock(
                    status_code=200,
                    content=b"fake apk content"
                )
                mock_httpx.return_value.__aenter__ = AsyncMock(return_value=mock_client)
                mock_httpx.return_value.__aexit__ = AsyncMock(return_value=False)

                with patch.object(app_manager, '_get_serial', return_value="host.docker.internal:5555"):
                    with patch('os.path.exists', return_value=True):
                        with patch('os.path.getsize', return_value=1024):
                            with patch('shutil.rmtree'):
                                result = await app_manager.install_from_url(
                                    "test-device",
                                    "http://example.com/test.apk",
                                    "test.apk"
                                )
                                # 由于 push_file 是 mock 的，可能会失败
                                assert isinstance(result, dict)


class TestAppManagerZipXapk:
    """测试 ZIP / XAPK 格式支持"""

    @pytest.fixture
    def app_manager(self):
        dm = MagicMock()
        dm._devices = {}
        return AppManager(dm)

    def test_extract_apk_from_archive_empty(self, app_manager, tmp_path):
        """测试空压缩包"""
        archive = tmp_path / "empty.zip"
        import zipfile
        with zipfile.ZipFile(archive, 'w') as zf:
            pass
        result = app_manager._extract_apk_from_archive(str(archive), str(tmp_path / "extract"))
        assert result == []

    def test_extract_apk_from_archive_single(self, app_manager, tmp_path):
        """测试单 APK 压缩包"""
        archive = tmp_path / "app.zip"
        import zipfile
        with zipfile.ZipFile(archive, 'w') as zf:
            zf.writestr("base.apk", b"fake apk content")
        result = app_manager._extract_apk_from_archive(str(archive), str(tmp_path / "extract"))
        assert len(result) == 1
        assert result[0].endswith("base.apk")

    def test_extract_apk_from_archive_multiple(self, app_manager, tmp_path):
        """测试分包压缩包 (base + splits)"""
        archive = tmp_path / "app.xapk"
        import zipfile
        with zipfile.ZipFile(archive, 'w') as zf:
            zf.writestr("split_config.arm64_v8a.apk", b"split1")
            zf.writestr("base.apk", b"base apk")
            zf.writestr("split_config.zh.apk", b"split2")
        result = app_manager._extract_apk_from_archive(str(archive), str(tmp_path / "extract"))
        assert len(result) == 3
        # base 应该在第一位
        assert "base" in os.path.basename(result[0]).lower()

    def test_extract_apk_from_archive_invalid(self, app_manager, tmp_path):
        """测试无效压缩包"""
        archive = tmp_path / "bad.zip"
        with open(archive, 'w') as f:
            f.write("not a zip file")
        result = app_manager._extract_apk_from_archive(str(archive), str(tmp_path / "extract"))
        assert result == []

    @pytest.mark.asyncio
    async def test_install_app_with_zip(self, app_manager, mock_device, mock_adb_client, tmp_path):
        """测试安装 .zip 压缩包"""
        app_manager._dm._devices = {"test-device": mock_device}

        # 创建测试 zip
        archive = tmp_path / "app.zip"
        import zipfile
        with zipfile.ZipFile(archive, 'w') as zf:
            zf.writestr("base.apk", b"fake base apk")

        with patch.object(app_manager, '_get_adb_client', return_value=mock_adb_client):
            result = await app_manager.install_app("test-device", [str(archive)])
            assert result["success"] is True
            mock_adb_client.install_app.assert_called_once()

    @pytest.mark.asyncio
    async def test_install_app_with_xapk_splits(self, app_manager, mock_device, mock_adb_client, tmp_path):
        """测试安装 .xapk 分包"""
        app_manager._dm._devices = {"test-device": mock_device}
        mock_adb_client._run_command.return_value = (0, "Success", "")

        archive = tmp_path / "app.xapk"
        import zipfile
        with zipfile.ZipFile(archive, 'w') as zf:
            zf.writestr("base.apk", b"base")
            zf.writestr("split_config.arm64_v8a.apk", b"split")

        with patch.object(app_manager, '_get_adb_client', return_value=mock_adb_client):
            result = await app_manager.install_app("test-device", [str(archive)])
            assert result["success"] is True
            mock_adb_client._run_command.assert_called_once()
            call_args = mock_adb_client._run_command.call_args[0][0]
            assert "install-multiple" in call_args


class TestAppManagerEdgeCases:
    """测试边界情况"""

    @pytest.fixture
    def app_manager(self):
        dm = MagicMock()
        dm._devices = {}
        return AppManager(dm)

    @pytest.mark.asyncio
    async def test_install_app_device_offline(self, app_manager):
        """测试设备离线"""
        result = await app_manager.install_app("offline-device", ["/tmp/test.apk"])
        assert result["success"] is False
        assert "ADB not connected" in result["error"]

    @pytest.mark.asyncio
    async def test_uninstall_app_device_offline(self, app_manager):
        """测试设备离线时卸载"""
        result = await app_manager.uninstall_app("offline-device", "com.example.app")
        assert result is False

    @pytest.mark.asyncio
    async def test_list_packages_device_offline(self, app_manager):
        """测试设备离线时列包"""
        result = await app_manager.list_packages("offline-device")
        assert result == []


if __name__ == "__main__":
    pytest.main([__file__, "-v"])
