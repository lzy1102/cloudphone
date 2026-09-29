"""sing-box 代理配置生成测试"""
from unittest.mock import patch

import pytest

from container.android_manager import AndroidContainerManager


FAKE_PROXY_URL = (
    "socks5h://user%40zone:pass%3Aword@brd.superproxy.io:22228"
)


def _fake_getaddrinfo(host, port, family=0, type=0, proto=0, flags=0):
    return [
        (family, type, proto, "", ("198.18.0.85", port)),
        (family, type, proto, "", ("198.18.0.86", port)),
    ]


class TestParseProxyUrl:
    def test_socks5h_normalized_with_decoding(self):
        p = AndroidContainerManager._parse_proxy_url(FAKE_PROXY_URL)
        assert p["scheme"] == "socks5"
        assert p["username"] == "user@zone"
        assert p["password"] == "pass:word"
        assert p["host"] == "brd.superproxy.io"
        assert p["port"] == 22228

    def test_plain_socks5(self):
        p = AndroidContainerManager._parse_proxy_url("socks5://u:p@h:1080")
        assert p == {
            "scheme": "socks5", "username": "u", "password": "p",
            "host": "h", "port": 1080,
        }

    def test_no_host_raises(self):
        with pytest.raises(ValueError):
            AndroidContainerManager._parse_proxy_url("socks5://:1080")


class TestBuildSingboxConfig:
    @patch("container.android_manager.socket.getaddrinfo", _fake_getaddrinfo)
    def test_structure(self):
        cfg = AndroidContainerManager._build_singbox_config(FAKE_PROXY_URL)

        # 出站：IP 字面量 + 认证 + socks5
        proxy = cfg["outbounds"][0]
        assert proxy["type"] == "socks"
        assert proxy["server"] == "198.18.0.85"
        assert proxy["server_port"] == 22228
        assert proxy["version"] == "5"
        assert proxy["username"] == "user@zone"
        assert proxy["password"] == "pass:word"
        assert cfg["outbounds"][1] == {"type": "direct", "tag": "direct"}

        # TUN：CGNAT 网段 + 排除全部代理入口 IP（防自环）
        tun = cfg["inbounds"][0]
        assert tun["type"] == "tun"
        assert tun["address"] == AndroidContainerManager.SINGBOX_TUN_ADDRESS
        assert not tun["address"].startswith("198.18.")
        assert tun["route_exclude_address"] == ["198.18.0.85/32", "198.18.0.86/32"]

        # DNS：DoH（BrightData 禁 UDP relay 和 53 端口直连）
        dns_server = cfg["dns"]["servers"][0]
        assert dns_server["type"] == "https"
        assert dns_server["detour"] == "proxy"

        # 路由：sniff + hijack-dns 拦截全部 DNS
        actions = [r.get("action") for r in cfg["route"]["rules"]]
        assert actions == ["sniff", "hijack-dns"]
        assert cfg["route"]["final"] == "proxy"

    def test_unresolvable_host_raises(self):
        import socket as _socket

        with patch(
            "container.android_manager.socket.getaddrinfo",
            side_effect=_socket.gaierror("no resolve"),
        ):
            with pytest.raises(ValueError):
                AndroidContainerManager._build_singbox_config(FAKE_PROXY_URL)

    def test_http_scheme(self):
        with patch(
            "container.android_manager.socket.getaddrinfo", _fake_getaddrinfo
        ):
            cfg = AndroidContainerManager._build_singbox_config(
                "http://u:p@h:8080"
            )
            assert cfg["outbounds"][0]["type"] == "http"
            assert "version" not in cfg["outbounds"][0]


class TestParseResolution:
    def test_valid(self):
        assert AndroidContainerManager._parse_resolution("720x1280") == ("720", "1280")

    def test_zero_falls_back(self):
        # 页面创建的 Android 设备宽高为 0，必须兜底，否则 redroid 0x0 启动黑屏
        assert AndroidContainerManager._parse_resolution("0x0") == ("720", "1280")

    def test_invalid_falls_back(self):
        assert AndroidContainerManager._parse_resolution("") == ("720", "1280")
        assert AndroidContainerManager._parse_resolution("abc") == ("720", "1280")
        assert AndroidContainerManager._parse_resolution("720x-1") == ("720", "1280")
