"""
自动化脚本引擎
NATS-only 架构：不依赖 db/mq，通过 DeviceManager 执行操作
"""
import asyncio
import json
import tempfile
import os
import uuid
from datetime import datetime, timezone
from enum import Enum
from typing import Any, Callable, Dict, List, Optional

from loguru import logger

from automation.image_matcher import ImageMatcher


class ScriptLanguage(str, Enum):
    PYTHON = "python"
    JAVASCRIPT = "javascript"
    LUA = "lua"
    VISUAL = "visual"


class TaskStatus(str, Enum):
    PENDING = "pending"
    RUNNING = "running"
    COMPLETED = "completed"
    FAILED = "failed"
    CANCELLED = "cancelled"


class Task:
    def __init__(
        self,
        task_id: str,
        device_id: str,
        script_id: str,
        script_language: str,
        script_content: str,
    ):
        self.id = task_id
        self.device_id = device_id
        self.script_id = script_id
        self.script_language = script_language
        self.script_content = script_content
        self.status = TaskStatus.PENDING
        self.progress = 0.0
        self.result: Optional[str] = None
        self.error: Optional[str] = None
        self.started_at: Optional[datetime] = None
        self.completed_at: Optional[datetime] = None
        self.created_at = datetime.now(timezone.utc)


class ScriptEngine:
    def __init__(self, device_manager):
        self._device_manager = device_manager
        self._running_tasks: Dict[str, asyncio.Task] = {}
        self._tasks: Dict[str, Task] = {}
        self._handlers: Dict[str, Callable] = {}

    def register_handler(self, name: str, handler: Callable) -> None:
        self._handlers[name] = handler

    async def run_script(
        self,
        device_id: str,
        script_id: str,
        language: str,
        content: str,
    ) -> Task:
        task = Task(
            task_id=str(uuid.uuid4()),
            device_id=device_id,
            script_id=script_id,
            script_language=language,
            script_content=content,
        )
        self._tasks[task.id] = task

        async_task = asyncio.create_task(self._run_script(task))
        self._running_tasks[task.id] = async_task

        logger.info(f"Automation task started: {task.id}, script: {script_id}, device: {device_id}")
        return task

    async def _run_script(self, task: Task) -> None:
        try:
            task.status = TaskStatus.RUNNING
            task.started_at = datetime.now(timezone.utc)

            if task.script_language == ScriptLanguage.VISUAL:
                await self._execute_visual_script(task)
            else:
                await self._execute_code_script(task)

            task.status = TaskStatus.COMPLETED
            task.progress = 100.0
            task.completed_at = datetime.now(timezone.utc)
            logger.info(f"Automation task completed: {task.id}")

        except asyncio.CancelledError:
            task.status = TaskStatus.CANCELLED
            task.completed_at = datetime.now(timezone.utc)
            logger.info(f"Automation task cancelled: {task.id}")

        except Exception as e:
            task.status = TaskStatus.FAILED
            task.error = str(e)
            task.completed_at = datetime.now(timezone.utc)
            logger.error(f"Automation task failed: {task.id}, error: {e}")

        finally:
            self._running_tasks.pop(task.id, None)

    async def _execute_visual_script(self, task: Task) -> None:
        try:
            blocks = json.loads(task.script_content)
        except json.JSONDecodeError:
            raise ValueError("Invalid visual script format: expected JSON array")

        if not isinstance(blocks, list):
            raise ValueError("Visual script must be a JSON array of blocks")

        for i, block in enumerate(blocks):
            if task.status == TaskStatus.CANCELLED:
                return

            task.progress = (i + 1) / len(blocks) * 100
            await self._execute_block(task.device_id, block)

    async def _execute_block(self, device_id: str, block: Dict) -> None:
        block_type = block.get("type", "")
        params = block.get("params", block)

        handler = self._handlers.get(block_type)
        if handler:
            await handler(device_id, params)
        else:
            logger.warning(f"Unknown block type: {block_type}")

    async def _execute_code_script(self, task: Task) -> None:
        if task.script_language == ScriptLanguage.PYTHON:
            await self._execute_python_script(task)
        elif task.script_language == ScriptLanguage.JAVASCRIPT:
            await self._execute_javascript_script(task)
        elif task.script_language == ScriptLanguage.LUA:
            raise NotImplementedError("Lua script execution is not supported yet")
        else:
            raise ValueError(f"Unsupported script language: {task.script_language}")

    async def _execute_python_script(self, task: Task, timeout: int = 300) -> None:
        wrapper = _build_python_wrapper(task.device_id, task.script_content, self._device_manager)
        cmd = "python3"
        if os.name == "nt":
            cmd = "python"
        await self._run_subprocess(cmd, wrapper, task, timeout)

    async def _execute_javascript_script(self, task: Task, timeout: int = 300) -> None:
        wrapper = _build_javascript_wrapper(task.device_id, task.script_content)
        await self._run_subprocess("node", wrapper, task, timeout)

    async def _run_subprocess(self, cmd: str, code: str, task: Task, timeout: int) -> None:
        suffix = ".py" if "python" in cmd else ".js"
        with tempfile.NamedTemporaryFile(mode="w", suffix=suffix, delete=False, encoding="utf-8") as f:
            f.write(code)
            script_path = f.name

        try:
            proc = await asyncio.create_subprocess_exec(
                cmd, script_path,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )

            try:
                stdout, stderr = await asyncio.wait_for(proc.communicate(), timeout=timeout)
            except asyncio.TimeoutError:
                proc.kill()
                await proc.communicate()
                raise TimeoutError(f"Script execution timed out after {timeout}s")

            if proc.returncode != 0:
                error_msg = stderr.decode("utf-8", errors="replace").strip()
                if not error_msg:
                    error_msg = stdout.decode("utf-8", errors="replace").strip()
                raise RuntimeError(f"Script exited with code {proc.returncode}: {error_msg}")

            output = stdout.decode("utf-8", errors="replace").strip()
            if output:
                task.result = output

        finally:
            try:
                os.unlink(script_path)
            except OSError:
                pass

    async def cancel_task(self, task_id: str) -> bool:
        async_task = self._running_tasks.get(task_id)
        if async_task:
            async_task.cancel()
            return True

        task = self._tasks.get(task_id)
        if task and task.status in (TaskStatus.PENDING, TaskStatus.RUNNING):
            task.status = TaskStatus.CANCELLED
            task.completed_at = datetime.now(timezone.utc)
            return True

        return False

    def get_task(self, task_id: str) -> Optional[Task]:
        return self._tasks.get(task_id)

    @property
    def running_count(self) -> int:
        return len(self._running_tasks)


def _create_block_handlers(device_manager) -> Dict[str, Callable]:
    async def tap(device_id: str, params: Dict) -> None:
        x = int(params.get("x", 0))
        y = int(params.get("y", 0))
        await device_manager.tap(device_id, x, y)
        delay = params.get("delay")
        if delay:
            await asyncio.sleep(delay / 1000)

    async def swipe(device_id: str, params: Dict) -> None:
        await device_manager.swipe(
            device_id,
            int(params.get("start_x", params.get("x1", 0))),
            int(params.get("start_y", params.get("y1", 0))),
            int(params.get("end_x", params.get("x2", 0))),
            int(params.get("end_y", params.get("y2", 0))),
            params.get("duration", 300),
        )

    async def wait(device_id: str, params: Dict) -> None:
        duration = params.get("duration", 1000)
        await asyncio.sleep(duration / 1000)

    async def key(device_id: str, params: Dict) -> None:
        keycode = int(params.get("keycode", 0))
        await device_manager.key_event(device_id, keycode)

    async def text(device_id: str, params: Dict) -> None:
        text_value = params.get("text", "")
        await device_manager.input_text(device_id, text_value)

    async def long_press(device_id: str, params: Dict) -> None:
        x = int(params.get("x", 0))
        y = int(params.get("y", 0))
        duration = params.get("duration", 500)
        await device_manager.long_press(device_id, x, y, duration)

    matcher = ImageMatcher(device_manager)

    async def find_image(device_id: str, params: Dict) -> None:
        template_data = params.get("template", b"")
        if isinstance(template_data, str):
            import base64
            template_data = base64.b64decode(template_data)
        threshold = params.get("threshold")
        pos = await matcher.find_image(device_id, template_data, threshold)
        if pos is None:
            raise ValueError("Image not found on screen")

    async def wait_for_image(device_id: str, params: Dict) -> None:
        template_data = params.get("template", b"")
        if isinstance(template_data, str):
            import base64
            template_data = base64.b64decode(template_data)
        threshold = params.get("threshold")
        timeout = params.get("timeout", 30.0)
        interval = params.get("interval", 1.0)
        pos = await matcher.wait_image(device_id, template_data, threshold, timeout, interval)
        if pos is None:
            raise TimeoutError(f"Image not found within {timeout}s")

    async def tap_image(device_id: str, params: Dict) -> None:
        template_data = params.get("template", b"")
        if isinstance(template_data, str):
            import base64
            template_data = base64.b64decode(template_data)
        threshold = params.get("threshold")
        timeout = params.get("timeout", 10.0)
        found = await matcher.find_and_tap(device_id, template_data, threshold, timeout)
        if not found:
            raise TimeoutError(f"Image not found within {timeout}s, cannot tap")

    return {
        "tap": tap,
        "swipe": swipe,
        "wait": wait,
        "key": key,
        "text": text,
        "long_press": long_press,
        "find_image": find_image,
        "wait_for_image": wait_for_image,
        "tap_image": tap_image,
    }


def create_script_engine(device_manager) -> ScriptEngine:
    engine = ScriptEngine(device_manager)
    for name, handler in _create_block_handlers(device_manager).items():
        engine.register_handler(name, handler)
    return engine


PYTHON_WRAPPER = '''\
import asyncio
import sys
import json

async def main():
{body}

asyncio.run(main())
'''

JAVASCRIPT_WRAPPER = '''\
(async () => {{
{body}
}})();
'''


def _build_python_wrapper(device_id: str, user_code: str, device_manager) -> str:
    indented = "\n".join("    " + line for line in user_code.strip().split("\n"))
    return PYTHON_WRAPPER.format(body=indented)


def _build_javascript_wrapper(device_id: str, user_code: str) -> str:
    indented = "\n".join("  " + line for line in user_code.strip().split("\n"))
    return JAVASCRIPT_WRAPPER.format(body=indented)
