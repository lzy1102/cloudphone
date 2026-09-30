"""sing-box 代理配置生成测试"""
from unittest.mock import patch

import pytest

from container.android_manager import AndroidContainerManager


FAKE_PROXY_URL = (
    "socks5h://user%40zone:pass%3Aword@brd.superproxy.io:22228"
)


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
    def test_structure(self):
        # 出站填域名字面量（入口 IP 会轮换，不硬编码），分流走直连
        cfg = AndroidContainerManager._build_singbox_config(FAKE_PROXY_URL)

        proxy = cfg["outbounds"][0]
        assert proxy["type"] == "socks"
        assert proxy["server"] == "brd.superproxy.io"
        assert proxy["server_port"] == 22228
        assert proxy["version"] == "5"
        assert proxy["username"] == "user@zone"
        assert proxy["password"] == "pass:word"
        assert cfg["outbounds"][1] == {"type": "direct", "tag": "direct"}

        # TUN：CGNAT 网段（避开 198.18.0.0/15 碰撞），不用 auto_route
        # （netd 接管 netns，自动装的路由装不上，路由由 Agent 手工装）
        tun = cfg["inbounds"][0]
        assert tun["type"] == "tun"
        assert tun["address"] == AndroidContainerManager.SINGBOX_TUN_ADDRESS
        assert not tun["address"].startswith("198.18.")
        assert tun.get("auto_route") is False
        assert "route_exclude_address" not in tun

        # DNS：DoH 经代理为主，代理域名走直连 UDP（BrightData 禁 UDP relay 和 53 直连）。
        # 直连 DNS 用 1.1.1.1（redroid 自带 8.8.8.8，不能排除它否则应用 DNS 泄漏）
        servers = {s["tag"]: s for s in cfg["dns"]["servers"]}
        assert servers["proxy-dns"]["type"] == "https"
        assert servers["proxy-dns"]["detour"] == "proxy"
        assert servers["direct-dns"]["type"] == "udp"
        assert servers["direct-dns"]["server"] == "1.1.1.1"
        assert "detour" not in servers["direct-dns"]
        assert cfg["dns"]["final"] == "proxy-dns"
        dns_rule = cfg["dns"]["rules"][0]
        assert dns_rule["domain"] == ["brd.superproxy.io"]
        assert dns_rule["server"] == "direct-dns"

        # 路由：sniff + hijack-dns 拦截全部 DNS，QUIC 直接拒掉（秒回退 TCP），
        # 代理域名 TCP 直连
        rules = cfg["route"]["rules"]
        assert rules[0] == {"action": "sniff"}
        assert rules[1] == {"protocol": "dns", "action": "hijack-dns"}
        assert rules[2] == {"network": "udp", "port": 443, "action": "reject"}
        assert rules[3] == {"domain": ["brd.superproxy.io"], "outbound": "direct"}
        assert cfg["route"]["final"] == "proxy"
        assert cfg["route"]["default_domain_resolver"] == "direct-dns"

    def test_invalid_scheme_raises(self):
        with pytest.raises(ValueError):
            AndroidContainerManager._build_singbox_config(
                "ftp://u:p@h:21"
            )

    def test_http_scheme(self):
        cfg = AndroidContainerManager._build_singbox_config("http://u:p@h:8080")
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
