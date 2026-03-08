"""
自动化脚本引擎
"""
import asyncio
import json
import uuid
from datetime import datetime
from enum import Enum
from typing import Any, Callable, Dict, List, Optional

from pydantic import BaseModel, Field
from loguru import logger

from core import db, mq
from core.device_manager import Device, DeviceStatus


class ScriptLanguage(str, Enum):
    """脚本语言"""

    PYTHON = "python"
    JAVASCRIPT = "javascript"
    LUA = "lua"
    VISUAL = "visual"  # 可视化脚本


class TaskStatus(str, Enum):
    """任务状态"""

    PENDING = "pending"
    RUNNING = "running"
    PAUSED = "paused"
    COMPLETED = "completed"
    FAILED = "failed"
    CANCELLED = "cancelled"


class Script(BaseModel):
    """脚本模型"""

    id: str = Field(default_factory=lambda: str(uuid.uuid4()))
    user_id: str
    name: str
    description: str = ""
    language: ScriptLanguage = ScriptLanguage.PYTHON
    content: str
    created_at: datetime = Field(default_factory=datetime.utcnow)
    updated_at: datetime = Field(default_factory=datetime.utcnow)


class Task(BaseModel):
    """任务模型"""

    id: str = Field(default_factory=lambda: str(uuid.uuid4()))
    device_id: str
    script_id: str
    status: TaskStatus = TaskStatus.PENDING
    progress: float = 0.0
    result: Optional[str] = None
    error: Optional[str] = None
    started_at: Optional[datetime] = None
    completed_at: Optional[datetime] = None
    created_at: datetime = Field(default_factory=datetime.utcnow)


class ScriptEngine:
    """脚本引擎"""

    def __init__(self):
        self._running_tasks: Dict[str, asyncio.Task] = {}
        self._task_contexts: Dict[str, Dict] = {}
        self._handlers: Dict[str, Callable] = {}

    def register_handler(self, name: str, handler: Callable) -> None:
        """注册命令处理器"""
        self._handlers[name] = handler

    async def execute_script(self, device: Device, script: Script) -> Task:
        """执行脚本"""
        if device.status != DeviceStatus.RUNNING:
            raise ValueError("Device not running")

        task = Task(
            device_id=device.device_id,
            script_id=script.id,
            status=TaskStatus.PENDING,
        )

        # 保存任务
        await db.tasks.insert_one(task.model_dump())

        # 创建异步任务
        async_task = asyncio.create_task(self._run_script(device, script, task))
        self._running_tasks[task.id] = async_task

        logger.info(f"Task started: {task.id}")
        return task

    async def _run_script(self, device: Device, script: Script, task: Task) -> None:
        """运行脚本"""
        try:
            task.status = TaskStatus.RUNNING
            task.started_at = datetime.utcnow()
            await self._update_task(task)

            # 创建执行上下文
            context = {
                "device": device,
                "task": task,
                "log": [],
                "variables": {},
            }
            self._task_contexts[task.id] = context

            # 解析并执行脚本
            if script.language == ScriptLanguage.VISUAL:
                await self._execute_visual_script(device, script, task, context)
            else:
                await self._execute_code_script(device, script, task, context)

            task.status = TaskStatus.COMPLETED
            task.progress = 100.0
            task.completed_at = datetime.utcnow()

        except asyncio.CancelledError:
            task.status = TaskStatus.CANCELLED
            task.completed_at = datetime.utcnow()
            logger.info(f"Task cancelled: {task.id}")

        except Exception as e:
            task.status = TaskStatus.FAILED
            task.error = str(e)
            task.completed_at = datetime.utcnow()
            logger.error(f"Task failed: {task.id}, error: {e}")

        finally:
            await self._update_task(task)
            self._running_tasks.pop(task.id, None)
            self._task_contexts.pop(task.id, None)

    async def _execute_visual_script(
        self, device: Device, script: Script, task: Task, context: Dict
    ) -> None:
        """执行可视化脚本"""
        # 解析可视化脚本 (JSON 格式)
        try:
            blocks = json.loads(script.content)
        except json.JSONDecodeError:
            raise ValueError("Invalid visual script format")

        for i, block in enumerate(blocks):
            # 检查是否被取消
            if task.status == TaskStatus.CANCELLED:
                return

            # 更新进度
            task.progress = (i + 1) / len(blocks) * 100
            await self._update_task(task)

            # 执行块
            await self._execute_block(device, block, context)

            # 记录日志
            context["log"].append({
                "time": datetime.utcnow().isoformat(),
                "block": block.get("type"),
                "status": "completed",
            })

    async def _execute_block(self, device: Device, block: Dict, context: Dict) -> None:
        """执行单个脚本块"""
        block_type = block.get("type")
        params = block.get("params", {})

        handler = self._handlers.get(block_type)
        if handler:
            await handler(device, params, context)
        else:
            logger.warning(f"Unknown block type: {block_type}")

    async def _execute_code_script(
        self, device: Device, script: Script, task: Task, context: Dict
    ) -> None:
        """执行代码脚本"""
        # TODO: 实现安全的代码执行环境
        # 这里需要考虑安全性，可以使用沙箱执行
        raise NotImplementedError("Code script execution not implemented")

    async def _update_task(self, task: Task) -> None:
        """更新任务"""
        await db.tasks.update_one(
            {"id": task.id},
            {"$set": task.model_dump()},
        )

    async def cancel_task(self, task_id: str) -> bool:
        """取消任务"""
        async_task = self._running_tasks.get(task_id)
        if async_task:
            async_task.cancel()
            return True
        return False

    async def get_task(self, task_id: str) -> Optional[Task]:
        """获取任务"""
        doc = await db.tasks.find_one({"id": task_id})
        if doc:
            return Task(**doc)
        return None

    async def pause_task(self, task_id: str) -> bool:
        """暂停任务"""
        context = self._task_contexts.get(task_id)
        if context:
            context["paused"] = True
            return True
        return False

    async def resume_task(self, task_id: str) -> bool:
        """恢复任务"""
        context = self._task_contexts.get(task_id)
        if context:
            context["paused"] = False
            return True
        return False


# 脚本块处理器
class BlockHandlers:
    """脚本块处理器"""

    @staticmethod
    async def tap(device: Device, params: Dict, context: Dict) -> None:
        """点击"""
        from control import input_manager

        x = params.get("x", 0)
        y = params.get("y", 0)
        await input_manager.touch(device, x, y, "tap")

        # 等待
        if delay := params.get("delay"):
            await asyncio.sleep(delay / 1000)

    @staticmethod
    async def swipe(device: Device, params: Dict, context: Dict) -> None:
        """滑动"""
        from control import input_manager

        start_x = params.get("start_x", 0)
        start_y = params.get("start_y", 0)
        end_x = params.get("end_x", 0)
        end_y = params.get("end_y", 0)
        duration = params.get("duration", 300)

        await input_manager.swipe(device, start_x, start_y, end_x, end_y, duration)

    @staticmethod
    async def wait(device: Device, params: Dict, context: Dict) -> None:
        """等待"""
        duration = params.get("duration", 1000)
        await asyncio.sleep(duration / 1000)

    @staticmethod
    async def key(device: Device, params: Dict, context: Dict) -> None:
        """按键"""
        from control import input_manager

        keycode = params.get("keycode", 0)
        await input_manager.key(device, keycode)

    @staticmethod
    async def text(device: Device, params: Dict, context: Dict) -> None:
        """输入文本"""
        from control import input_manager

        text = params.get("text", "")
        await input_manager.text(device, text)

    @staticmethod
    async def loop(device: Device, params: Dict, context: Dict) -> None:
        """循环"""
        count = params.get("count", 1)
        blocks = params.get("blocks", [])

        engine = script_engine
        for _ in range(count):
            for block in blocks:
                await engine._execute_block(device, block, context)

    @staticmethod
    async def condition(device: Device, params: Dict, context: Dict) -> None:
        """条件判断"""
        # TODO: 实现条件判断逻辑
        pass


# 全局实例
script_engine = ScriptEngine()

# 注册处理器
script_engine.register_handler("tap", BlockHandlers.tap)
script_engine.register_handler("swipe", BlockHandlers.swipe)
script_engine.register_handler("wait", BlockHandlers.wait)
script_engine.register_handler("key", BlockHandlers.key)
script_engine.register_handler("text", BlockHandlers.text)
script_engine.register_handler("loop", BlockHandlers.loop)
script_engine.register_handler("condition", BlockHandlers.condition)


async def get_script_engine() -> ScriptEngine:
    """获取脚本引擎"""
    return script_engine
