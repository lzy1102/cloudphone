import pytest
from core.input_validator import (
    sanitize_path,
    sanitize_package_name,
    sanitize_remote_path_for_shell,
    validate_latitude,
    validate_longitude,
    validate_port,
)


class TestSanitizePath:
    def test_valid_sdcard_path(self):
        assert sanitize_path("/sdcard/Download/test.apk") == "/sdcard/Download/test.apk"

    def test_valid_data_local_tmp(self):
        assert sanitize_path("/data/local/tmp/file.txt") == "/data/local/tmp/file.txt"

    def test_valid_storage_path(self):
        assert sanitize_path("/storage/emulated/0/file") == "/storage/emulated/0/file"

    def test_valid_mnt_path(self):
        assert sanitize_path("/mnt/sdcard/file") == "/mnt/sdcard/file"

    def test_valid_system_path(self):
        assert sanitize_path("/system/app/App.apk") == "/system/app/App.apk"

    def test_valid_vendor_path(self):
        assert sanitize_path("/vendor/lib/lib.so") == "/vendor/lib/lib.so"

    def test_valid_data_app_path(self):
        assert sanitize_path("/data/app/com.example/base.apk") == "/data/app/com.example/base.apk"

    def test_valid_absolute_path_without_prefix(self):
        assert sanitize_path("/custom/path/file") == "/custom/path/file"

    def test_empty_path(self):
        assert sanitize_path("") is None

    def test_none_path(self):
        assert sanitize_path(None) is None

    def test_semicolon_injection(self):
        assert sanitize_path("/sdcard/;rm -rf /") is None

    def test_pipe_injection(self):
        assert sanitize_path("/sdcard/|cat /etc/passwd") is None

    def test_ampersand_injection(self):
        assert sanitize_path("/sdcard/&malicious") is None

    def test_dollar_injection(self):
        assert sanitize_path("/sdcard/$VAR") is None

    def test_backtick_injection(self):
        assert sanitize_path("/sdcard/`whoami`") is None

    def test_single_quote_injection(self):
        assert sanitize_path("/sdcard/'inject") is None

    def test_double_quote_injection(self):
        assert sanitize_path('/sdcard/"inject') is None

    def test_backslash_injection(self):
        assert sanitize_path("/sdcard/\\inject") is None

    def test_newline_injection(self):
        assert sanitize_path("/sdcard/\nmalicious") is None

    def test_carriage_return_injection(self):
        assert sanitize_path("/sdcard/\rmalicious") is None

    def test_angle_bracket_injection(self):
        assert sanitize_path("/sdcard/>file") is None

    def test_parenthesis_injection(self):
        assert sanitize_path("/sdcard/(dangerous)") is None

    def test_curly_brace_injection(self):
        assert sanitize_path("/sdcard/{dangerous}") is None

    def test_path_traversal(self):
        assert sanitize_path("/sdcard/../../../etc/passwd") is None

    def test_relative_path(self):
        assert sanitize_path("relative/path") is None


class TestSanitizePackageName:
    def test_valid_package(self):
        assert sanitize_package_name("com.example.app") == "com.example.app"

    def test_valid_package_long(self):
        assert sanitize_package_name("com.google.android.apps.maps") == "com.google.android.apps.maps"

    def test_valid_package_with_numbers(self):
        assert sanitize_package_name("com.example.app2") == "com.example.app2"

    def test_empty_name(self):
        assert sanitize_package_name("") is None

    def test_none_name(self):
        assert sanitize_package_name(None) is None

    def test_single_segment(self):
        assert sanitize_package_name("app") is None

    def test_starts_with_number(self):
        assert sanitize_package_name("com.2app.test") is None

    def test_segment_starts_with_number(self):
        assert sanitize_package_name("com.2app") is None

    def test_contains_hyphen(self):
        assert sanitize_package_name("com.example-app.test") is None

    def test_contains_underscore(self):
        assert sanitize_package_name("com.example_app.test") is None

    def test_contains_space(self):
        assert sanitize_package_name("com.example app.test") is None

    def test_too_long(self):
        long_name = "a." + "b" * 254
        assert sanitize_package_name(long_name) is None


class TestSanitizeRemotePathForShell:
    def test_valid_path(self):
        assert sanitize_remote_path_for_shell("/sdcard/Download/test.apk") == "/sdcard/Download/test.apk"

    def test_path_with_spaces(self):
        assert sanitize_remote_path_for_shell("/sdcard/My Files/test.apk") == "/sdcard/My\\ Files/test.apk"

    def test_path_with_parentheses_rejected(self):
        assert sanitize_remote_path_for_shell("/sdcard/test(1).apk") is None

    def test_invalid_path(self):
        assert sanitize_remote_path_for_shell("/sdcard/;rm -rf /") is None

    def test_empty_path(self):
        assert sanitize_remote_path_for_shell("") is None


class TestValidateCoordinates:
    def test_valid_latitude(self):
        assert validate_latitude(0.0) is True
        assert validate_latitude(45.0) is True
        assert validate_latitude(-45.0) is True
        assert validate_latitude(90.0) is True
        assert validate_latitude(-90.0) is True

    def test_invalid_latitude(self):
        assert validate_latitude(91.0) is False
        assert validate_latitude(-91.0) is False
        assert validate_latitude(180.0) is False

    def test_valid_longitude(self):
        assert validate_longitude(0.0) is True
        assert validate_longitude(90.0) is True
        assert validate_longitude(-90.0) is True
        assert validate_longitude(180.0) is True
        assert validate_longitude(-180.0) is True

    def test_invalid_longitude(self):
        assert validate_longitude(181.0) is False
        assert validate_longitude(-181.0) is False


class TestValidatePort:
    def test_valid_ports(self):
        assert validate_port(1) is True
        assert validate_port(80) is True
        assert validate_port(443) is True
        assert validate_port(8080) is True
        assert validate_port(65535) is True

    def test_invalid_ports(self):
        assert validate_port(0) is False
        assert validate_port(-1) is False
        assert validate_port(65536) is False
