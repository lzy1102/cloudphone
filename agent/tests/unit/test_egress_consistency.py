import sys

sys.path.insert(0, "/app")

from control.egress_consistency import (
    validate_egress_consistency,
    auto_fix_egress,
    get_region_profile,
)


class TestRegionProfiles:
    def test_known_regions(self):
        for code in ["CN", "US", "SG", "JP", "HK", "GB", "DE", "AU"]:
            assert get_region_profile(code) is not None

    def test_unknown_region(self):
        assert get_region_profile("XX") is None


class TestValidate:
    def test_consistent_cn(self):
        issues = validate_egress_consistency(
            "CN", "114.114.114.114", "Asia/Shanghai", "zh_CN", 31.2, 121.5
        )
        assert issues == []

    def test_timezone_mismatch(self):
        issues = validate_egress_consistency("US", "", "Asia/Shanghai", "en_US")
        assert any("timezone" in i for i in issues)

    def test_locale_mismatch(self):
        issues = validate_egress_consistency("US", "", "America/New_York", "zh_CN")
        assert any("locale" in i for i in issues)

    def test_dns_mismatch(self):
        issues = validate_egress_consistency("US", "114.114.114.114",
                                             "America/New_York", "en_US")
        assert any("dns" in i for i in issues)

    def test_anycast_dns_ok(self):
        issues = validate_egress_consistency("US", "8.8.8.8",
                                             "America/New_York", "en_US",
                                             40.7, -74.0)
        assert issues == []

    def test_gps_mismatch(self):
        issues = validate_egress_consistency("US", "", "America/New_York", "en_US",
                                             31.2, 121.5)
        assert any("gps" in i for i in issues)

    def test_no_region_no_false_positive(self):
        assert validate_egress_consistency("", "8.8.8.8", "Asia/Shanghai", "zh_CN") == []


class TestAutoFix:
    def test_fix_to_proxy_region(self):
        tz, locale, fixes = auto_fix_egress("US", "Asia/Shanghai", "zh_CN")
        assert tz == "America/New_York"
        assert locale == "en_US"
        assert len(fixes) == 2

    def test_no_fix_when_consistent(self):
        tz, locale, fixes = auto_fix_egress("CN", "Asia/Shanghai", "zh_CN")
        assert fixes == []

    def test_unknown_region_noop(self):
        tz, locale, fixes = auto_fix_egress("XX", "Asia/Shanghai", "zh_CN")
        assert fixes == []
        assert tz == "Asia/Shanghai"
