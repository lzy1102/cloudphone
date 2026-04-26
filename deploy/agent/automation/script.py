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
from typing import Any, Callable, Dict, List, Optional, Tuple

from loguru import logger

from automation.image_matcher import ImageMatcher


class ScriptLanguage(str, Enum):
    PYTHON = "python"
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

        await self._execute_blocks(task, blocks)

    async def _execute_blocks(self, task: Task, blocks: list) -> None:
        for i, block in enumerate(blocks):
            if task.status == TaskStatus.CANCELLED:
                return

            block_type = block.get("type", "")
            params = block.get("params", block)
            children = block.get("children", [])

            if block_type == "if_image":
                await self._execute_if_image(task, params, children)
            elif block_type == "if_color":
                await self._execute_if_color(task, params, children)
            elif block_type == "loop":
                await self._execute_loop(task, params, children)
            elif block_type == "loop_wait":
                await self._execute_loop_wait(task, params)
            else:
                task.progress = (i + 1) / len(blocks) * 100
                await self._execute_block(task.device_id, block)

    async def _execute_if_image(self, task: Task, params: Dict, children: list) -> None:
        import base64
        template_data = params.get("template", b"")
        if isinstance(template_data, str) and template_data:
            template_data = base64.b64decode(template_data)
        threshold = params.get("threshold")
        timeout = params.get("timeout", 5)

        matcher = ImageMatcher(self._device_manager)
        pos = await matcher.find_image(task.device_id, template_data, threshold)
        if pos is not None:
            logger.info(f"[ScriptEngine] if_image: found at {pos}, executing {len(children)} children")
            await self._execute_blocks(task, children)
        else:
            logger.info(f"[ScriptEngine] if_image: not found, skipping {len(children)} children")

    async def _execute_if_color(self, task: Task, params: Dict, children: list) -> None:
        first_color = params.get("first_color", "")
        offset_colors = params.get("offset_colors", "")
        threshold = params.get("threshold", 0.9)

        matcher = ImageMatcher(self._device_manager)
        pos = await matcher.find_multi_color(task.device_id, first_color, offset_colors, None, threshold)
        if pos is not None:
            logger.info(f"[ScriptEngine] if_color: found at {pos}, executing {len(children)} children")
            await self._execute_blocks(task, children)
        else:
            logger.info(f"[ScriptEngine] if_color: not found, skipping {len(children)} children")

    async def _execute_loop(self, task: Task, params: Dict, children: list) -> None:
        loop_type = params.get("loop_type", "count")
        interval = params.get("interval", 500) / 1000

        if loop_type == "count":
            count = params.get("count", 1)
            for i in range(count):
                if task.status == TaskStatus.CANCELLED:
                    return
                logger.info(f"[ScriptEngine] loop count {i + 1}/{count}")
                await self._execute_blocks(task, children)
                if interval > 0 and i < count - 1:
                    await asyncio.sleep(interval)

        elif loop_type == "until_image":
            import base64
            template_data = params.get("template", b"")
            if isinstance(template_data, str) and template_data:
                template_data = base64.b64decode(template_data)
            threshold = params.get("threshold")
            timeout = params.get("timeout", 30)
            matcher = ImageMatcher(self._device_manager)
            start = asyncio.get_event_loop().time()
            iteration = 0
            while True:
                if task.status == TaskStatus.CANCELLED:
                    return
                elapsed = asyncio.get_event_loop().time() - start
                if elapsed > timeout:
                    logger.info(f"[ScriptEngine] loop until_image: timed out after {timeout}s")
                    break
                pos = await matcher.find_image(task.device_id, template_data, threshold)
                if pos is not None:
                    logger.info(f"[ScriptEngine] loop until_image: found at {pos}, exiting loop")
                    break
                logger.info(f"[ScriptEngine] loop until_image iteration {iteration + 1}: not found")
                await self._execute_blocks(task, children)
                if interval > 0:
                    await asyncio.sleep(interval)
                iteration += 1

        elif loop_type == "until_color":
            first_color = params.get("first_color", "")
            offset_colors = params.get("offset_colors", "")
            threshold = params.get("threshold", 0.9)
            timeout = params.get("timeout", 30)
            matcher = ImageMatcher(self._device_manager)
            start = asyncio.get_event_loop().time()
            iteration = 0
            while True:
                if task.status == TaskStatus.CANCELLED:
                    return
                elapsed = asyncio.get_event_loop().time() - start
                if elapsed > timeout:
                    logger.info(f"[ScriptEngine] loop until_color: timed out after {timeout}s")
                    break
                pos = await matcher.find_multi_color(task.device_id, first_color, offset_colors, None, threshold)
                if pos is not None:
                    logger.info(f"[ScriptEngine] loop until_color: found at {pos}, exiting loop")
                    break
                logger.info(f"[ScriptEngine] loop until_color iteration {iteration + 1}: not found")
                await self._execute_blocks(task, children)
                if interval > 0:
                    await asyncio.sleep(interval)
                iteration += 1

    async def _execute_loop_wait(self, task: Task, params: Dict) -> None:
        wait_type = params.get("wait_type", "image")
        timeout = params.get("timeout", 30)
        interval = params.get("interval", 1000) / 1000
        matcher = ImageMatcher(self._device_manager)

        if wait_type == "image":
            import base64
            template_data = params.get("template", b"")
            if isinstance(template_data, str) and template_data:
                template_data = base64.b64decode(template_data)
            threshold = params.get("threshold")
            pos = await matcher.wait_image(task.device_id, template_data, threshold, timeout, interval)
            if pos is None:
                raise TimeoutError(f"Image not found within {timeout}s")
            logger.info(f"[ScriptEngine] loop_wait image: found at {pos}")

        elif wait_type == "color":
            first_color = params.get("first_color", "")
            offset_colors = params.get("offset_colors", "")
            threshold = params.get("threshold", 0.9)
            pos = await matcher.find_multi_color_loop(
                task.device_id, first_color, offset_colors, None, threshold, timeout, interval
            )
            if pos is None:
                raise TimeoutError(f"Color pattern not found within {timeout}s")
            logger.info(f"[ScriptEngine] loop_wait color: found at {pos}")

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
        else:
            raise ValueError(f"Unsupported script language: {task.script_language}")

    async def _execute_python_script(self, task: Task, timeout: int = 300) -> None:
        wrapper = _build_python_wrapper(task.device_id, task.script_content, self._device_manager)
        cmd = "python3"
        if os.name == "nt":
            cmd = "python"
        await self._run_subprocess(cmd, wrapper, task, timeout)

    async def _run_subprocess(self, cmd: str, code: str, task: Task, timeout: int) -> None:
        suffix = ".py"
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

    async def find_multi_color(device_id: str, params: Dict) -> Optional[Tuple[int, int]]:
        first_color = params.get("first_color", "")
        offset_colors = params.get("offset_colors", "")
        region = params.get("region")
        threshold = params.get("threshold", 0.9)
        pos = await matcher.find_multi_color(device_id, first_color, offset_colors, region, threshold)
        if pos is None:
            raise ValueError("Multi-color pattern not found on screen")
        return pos

    async def find_multi_color_loop(device_id: str, params: Dict) -> Optional[Tuple[int, int]]:
        first_color = params.get("first_color", "")
        offset_colors = params.get("offset_colors", "")
        region = params.get("region")
        threshold = params.get("threshold", 0.9)
        timeout = params.get("timeout", 0)
        interval = params.get("interval", 0.5)
        pos = await matcher.find_multi_color_loop(
            device_id, first_color, offset_colors, region, threshold, timeout, interval
        )
        if pos is None:
            raise TimeoutError("Multi-color pattern not found within timeout")
        return pos

    async def tap_multi_color(device_id: str, params: Dict) -> None:
        first_color = params.get("first_color", "")
        offset_colors = params.get("offset_colors", "")
        region = params.get("region")
        threshold = params.get("threshold", 0.9)
        timeout = params.get("timeout", 10.0)
        interval = params.get("interval", 0.5)
        found = await matcher.find_multi_color_and_tap(
            device_id, first_color, offset_colors, region, threshold, timeout, interval
        )
        if not found:
            raise TimeoutError(f"Multi-color pattern not found within {timeout}s, cannot tap")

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
        "find_multi_color": find_multi_color,
        "find_multi_color_loop": find_multi_color_loop,
        "tap_multi_color": tap_multi_color,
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
import base64

# 注入自动化 API
_device_id = "{device_id}"
_device_manager = None
_image_matcher = None

async def _init_api():
    global _device_manager, _image_matcher
    if _device_manager is None:
        import sys
        sys.path.insert(0, "{agent_path}")
        from core.device_manager import get_device_manager
        from automation.image_matcher import ImageMatcher
        _device_manager = get_device_manager()
        _image_matcher = ImageMatcher(_device_manager)

async def tap(x, y):
    await _init_api()
    await _device_manager.tap(_device_id, x, y)

async def swipe(x1, y1, x2, y2, duration=300):
    await _init_api()
    await _device_manager.swipe(_device_id, x1, y1, x2, y2, duration)

async def wait(duration):
    await asyncio.sleep(duration / 1000)

async def key(keycode):
    await _init_api()
    await _device_manager.key_event(_device_id, keycode)

async def text(text_value):
    await _init_api()
    await _device_manager.input_text(_device_id, text_value)

async def long_press(x, y, duration=500):
    await _init_api()
    await _device_manager.long_press(_device_id, x, y, duration)

async def find_image(template_b64, threshold=None):
    await _init_api()
    template_data = base64.b64decode(template_b64)
    pos = await _image_matcher.find_image(_device_id, template_data, threshold)
    if pos is None:
        raise ValueError("Image not found on screen")
    return pos

async def wait_for_image(template_b64, threshold=None, timeout=30.0, interval=1.0):
    await _init_api()
    template_data = base64.b64decode(template_b64)
    pos = await _image_matcher.wait_image(_device_id, template_data, threshold, timeout, interval)
    if pos is None:
        raise TimeoutError(f"Image not found within {{timeout}}s")
    return pos

async def tap_image(template_b64, threshold=None, timeout=10.0):
    await _init_api()
    template_data = base64.b64decode(template_b64)
    found = await _image_matcher.find_and_tap(_device_id, template_data, threshold, timeout)
    if not found:
        raise TimeoutError(f"Image not found within {{timeout}}s, cannot tap")

async def find_multi_color(first_color, offset_colors, region=None, threshold=0.9):
    await _init_api()
    pos = await _image_matcher.find_multi_color(_device_id, first_color, offset_colors, region, threshold)
    if pos is None:
        raise ValueError("Multi-color pattern not found on screen")
    return pos

async def find_multi_color_loop(first_color, offset_colors, region=None, threshold=0.9, timeout=0, interval=0.5):
    await _init_api()
    pos = await _image_matcher.find_multi_color_loop(_device_id, first_color, offset_colors, region, threshold, timeout, interval)
    if pos is None:
        raise TimeoutError("Multi-color pattern not found within timeout")
    return pos

async def tap_multi_color(first_color, offset_colors, region=None, threshold=0.9, timeout=10.0, interval=0.5):
    await _init_api()
    found = await _image_matcher.find_multi_color_and_tap(_device_id, first_color, offset_colors, region, threshold, timeout, interval)
    if not found:
        raise TimeoutError(f"Multi-color pattern not found within {{timeout}}s, cannot tap")

async def main():
{body}

asyncio.run(main())
'''

def _build_python_wrapper(device_id: str, user_code: str, device_manager) -> str:
    import os
    agent_path = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    indented = "\n".join("    " + line for line in user_code.strip().split("\n"))
    return PYTHON_WRAPPER.format(
        device_id=device_id,
        agent_path=agent_path,
        body=indented,
    )
