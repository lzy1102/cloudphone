import pytest
import subprocess
import sys
import os
import tempfile

from automation.script import _build_python_wrapper, PYTHON_WRAPPER


class TestBuildPythonWrapperDeviceIdValidation:
    def test_valid_device_id(self):
        code = _build_python_wrapper("device-123", "result = 1", None)
        assert 'device-123' in code

    def test_valid_device_id_alphanumeric(self):
        code = _build_python_wrapper("abc123", "result = 1", None)
        assert 'abc123' in code

    def test_valid_device_id_with_underscores(self):
        code = _build_python_wrapper("device_123", "result = 1", None)
        assert 'device_123' in code

    def test_invalid_device_id_semicolon(self):
        with pytest.raises(ValueError, match="Invalid device_id"):
            _build_python_wrapper("; rm -rf /", "result = 1", None)

    def test_invalid_device_id_command_substitution(self):
        with pytest.raises(ValueError, match="Invalid device_id"):
            _build_python_wrapper("$(whoami)", "result = 1", None)

    def test_invalid_device_id_pipe(self):
        with pytest.raises(ValueError, match="Invalid device_id"):
            _build_python_wrapper("id | cat", "result = 1", None)

    def test_invalid_device_id_backticks(self):
        with pytest.raises(ValueError, match="Invalid device_id"):
            _build_python_wrapper("`whoami`", "result = 1", None)

    def test_invalid_device_id_spaces(self):
        with pytest.raises(ValueError, match="Invalid device_id"):
            _build_python_wrapper("device id", "result = 1", None)


class TestSandboxModuleBlocking:
    def _run_sandbox_code(self, user_code: str, timeout: int = 10) -> subprocess.CompletedProcess:
        wrapper = _build_python_wrapper("test-device", user_code, None)
        with tempfile.NamedTemporaryFile(
            mode="w", suffix=".py", delete=False, encoding="utf-8"
        ) as f:
            f.write(wrapper)
            script_path = f.name
        try:
            result = subprocess.run(
                [sys.executable, script_path],
                capture_output=True,
                text=True,
                timeout=timeout,
            )
            return result
        finally:
            os.unlink(script_path)

    def test_blocked_os_module(self):
        result = self._run_sandbox_code("import os\nresult = os.listdir('.')")
        assert result.returncode != 0
        assert "not allowed" in result.stderr or "ImportError" in result.stderr

    def test_blocked_subprocess_module(self):
        result = self._run_sandbox_code("import subprocess\nresult = subprocess.run(['echo', 'test'])")
        assert result.returncode != 0
        assert "not allowed" in result.stderr or "ImportError" in result.stderr

    def test_blocked_shutil_module(self):
        result = self._run_sandbox_code("import shutil")
        assert result.returncode != 0
        assert "not allowed" in result.stderr or "ImportError" in result.stderr

    def test_blocked_sys_module(self):
        result = self._run_sandbox_code("import sys\nresult = sys.exit(1)")
        assert result.returncode != 0

    def test_allowed_math_module(self):
        result = self._run_sandbox_code("import math\nresult = math.sqrt(4)")
        assert result.returncode == 0

    def test_allowed_json_module(self):
        result = self._run_sandbox_code("import json\nresult = json.dumps({'key': 'value'})")
        assert result.returncode == 0

    def test_allowed_time_module(self):
        result = self._run_sandbox_code("import time\nresult = time.time()")
        assert result.returncode == 0


class TestPythonWrapperStructure:
    def test_wrapper_contains_restricted_import(self):
        assert "_restricted_import" in PYTHON_WRAPPER

    def test_wrapper_contains_blocked_modules(self):
        assert "_BLOCKED_MODULES" in PYTHON_WRAPPER
        assert "'os'" in PYTHON_WRAPPER
        assert "'subprocess'" in PYTHON_WRAPPER
        assert "'shutil'" in PYTHON_WRAPPER

    def test_wrapper_replaces_builtin_import(self):
        assert "__builtins__.__import__ = _restricted_import" in PYTHON_WRAPPER

    def test_wrapper_has_async_main(self):
        assert "async def main():" in PYTHON_WRAPPER
        assert "asyncio.run(main())" in PYTHON_WRAPPER
