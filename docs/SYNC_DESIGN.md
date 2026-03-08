# 多设备同步操作设计文档

## 1. 功能概述

多设备同步操作允许用户选择一台设备作为"主控设备"（Leader），其他选中的设备作为"从设备"（Follower）。用户在主控设备上的所有操作（点击、滑动、按键等）会实时同步到所有从设备上执行。

## 2. 核心概念

### 2.1 同步会话 (SyncSession)

同步会话是管理多设备同步的核心实体，包含：
- 会话 ID
- 主控设备 ID
- 从设备 ID 列表
- 同步状态
- 创建时间

### 2.2 操作事件 (OperationEvent)

操作事件记录用户的每一次操作，包含：
- 事件类型（touch/swipe/key/text）
- 操作坐标/参数
- 时间戳
- 序列号（保证顺序）

### 2.3 坐标映射

不同设备可能有不同的分辨率，需要进行坐标映射：
- 主控设备坐标 → 标准化坐标 → 从设备坐标

## 3. 数据模型

### 3.1 同步会话模型

```go
// SyncSession 同步会话
type SyncSession struct {
    ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
    SessionID   string             `bson:"session_id" json:"session_id"`
    UserID      primitive.ObjectID `bson:"user_id" json:"user_id"`
    LeaderDeviceID string          `bson:"leader_device_id" json:"leader_device_id"`
    FollowerDeviceIDs []string     `bson:"follower_device_ids" json:"follower_device_ids"`
    Status      string             `bson:"status" json:"status"` // active, paused, stopped
    Config      *SyncConfig        `bson:"config" json:"config"`
    Statistics  *SyncStatistics    `bson:"statistics" json:"statistics"`
    CreatedAt   time.Time          `bson:"created_at" json:"created_at"`
    UpdatedAt   time.Time          `bson:"updated_at" json:"updated_at"`
    EndedAt     *time.Time         `bson:"ended_at,omitempty" json:"ended_at,omitempty"`
}

// SyncConfig 同步配置
type SyncConfig struct {
    SyncTouches    bool `json:"sync_touches"`     // 同步触摸
    SyncKeys       bool `json:"sync_keys"`        // 同步按键
    SyncText       bool `json:"sync_text"`        // 同步文本
    SyncGestures   bool `json:"sync_gestures"`    // 同步手势
    CoordinateMode string `json:"coordinate_mode"` // absolute, relative
    DelayMs        int  `json:"delay_ms"`         // 延迟执行（毫秒）
}

// SyncStatistics 同步统计
type SyncStatistics struct {
    TotalOperations  int64 `json:"total_operations"`
    SuccessCount     int64 `json:"success_count"`
    FailedCount      int64 `json:"failed_count"`
    AvgLatencyMs     int64 `json:"avg_latency_ms"`
}
```

### 3.2 操作事件模型

```go
// OperationEvent 操作事件
type OperationEvent struct {
    ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
    SessionID string             `bson:"session_id" json:"session_id"`
    DeviceID  string             `bson:"device_id" json:"device_id"`
    Type      string             `bson:"type" json:"type"` // touch, swipe, key, text, gesture
    Data      *OperationData     `bson:"data" json:"data"`
    SeqNum    int64              `bson:"seq_num" json:"seq_num"`
    Timestamp int64              `bson:"timestamp" json:"timestamp"` // 毫秒时间戳
    Status    string             `bson:"status" json:"status"`       // pending, executed, failed
    Error     string             `bson:"error,omitempty" json:"error,omitempty"`
}

// OperationData 操作数据
type OperationData struct {
    // 触摸数据
    X         float64 `json:"x,omitempty"`
    Y         float64 `json:"y,omitempty"`
    Action    string  `json:"action,omitempty"` // down, up, move
    Pressure  float64 `json:"pressure,omitempty"`

    // 滑动数据
    StartX    float64 `json:"start_x,omitempty"`
    StartY    float64 `json:"start_y,omitempty"`
    EndX      float64 `json:"end_x,omitempty"`
    EndY      float64 `json:"end_y,omitempty"`
    Duration  int     `json:"duration,omitempty"`

    // 按键数据
    KeyCode   int     `json:"keycode,omitempty"`

    // 文本数据
    Text      string  `json:"text,omitempty"`

    // 手势数据
    Points    []Point `json:"points,omitempty"`
}

// Point 触摸点
type Point struct {
    X     float64 `json:"x"`
    Y     float64 `json:"y"`
    Delay int     `json:"delay"` // 相对于上一个点的延迟
}
```

## 4. API 接口设计

### 4.1 同步会话管理

```yaml
# 创建同步会话
POST /api/v1/sync-sessions
Request:
  leader_device_id: string        # 主控设备ID
  follower_device_ids: string[]   # 从设备ID列表
  config:                         # 同步配置（可选）
    sync_touches: true
    sync_keys: true
    sync_text: true
    coordinate_mode: "relative"
    delay_ms: 0
Response:
  session_id: string
  status: "active"

# 获取同步会话
GET /api/v1/sync-sessions/{session_id}

# 更新同步会话配置
PUT /api/v1/sync-sessions/{session_id}
Request:
  config: ...
  add_followers: string[]         # 添加从设备
  remove_followers: string[]      # 移除从设备

# 暂停/恢复同步
POST /api/v1/sync-sessions/{session_id}/pause
POST /api/v1/sync-sessions/{session_id}/resume

# 结束同步会话
DELETE /api/v1/sync-sessions/{session_id}

# 获取用户的所有同步会话
GET /api/v1/sync-sessions

# 获取同步会话统计
GET /api/v1/sync-sessions/{session_id}/statistics
```

### 4.2 操作事件

```yaml
# 发送操作事件（主控设备）
POST /api/v1/sync-sessions/{session_id}/operations
Request:
  type: "touch" | "swipe" | "key" | "text" | "gesture"
  data: ...
Response:
  event_id: string
  seq_num: int

# 获取操作历史
GET /api/v1/sync-sessions/{session_id}/operations
Query:
  page: int
  page_size: int
  start_time: timestamp
  end_time: timestamp
```

### 4.3 WebSocket 实时通信

```yaml
# 连接 WebSocket
WS /ws/sync/{session_id}

# 客户端发送消息
{
  "type": "operation",
  "data": {
    "type": "touch",
    "x": 100,
    "y": 200,
    "action": "tap"
  },
  "timestamp": 1234567890123
}

# 服务端推送消息
{
  "type": "operation_broadcast",
  "session_id": "xxx",
  "leader_device_id": "device_001",
  "event": {
    "type": "touch",
    "data": {...},
    "seq_num": 123
  },
  "followers_status": {
    "device_002": {"status": "executing", "latency_ms": 10},
    "device_003": {"status": "success", "latency_ms": 15}
  }
}

# 设备状态更新
{
  "type": "device_status",
  "device_id": "device_002",
  "status": "synced",
  "last_seq_num": 123
}

# 错误通知
{
  "type": "sync_error",
  "device_id": "device_003",
  "error": "coordinate_out_of_bounds"
}
```

## 5. 实现流程

### 5.1 创建同步会话流程

```
1. 用户选择主控设备
2. 用户选择多个从设备
3. 前端发送创建同步会话请求
4. API Gateway 验证：
   - 所有设备属于当前用户
   - 所有设备状态为 running
   - 设备数量不超过限制
5. 创建同步会话记录
6. 通过 NATS 通知所有相关 Agent
7. Agent 准备同步环境
8. 返回会话 ID 给前端
9. 前端建立 WebSocket 连接
10. 开始同步操作
```

### 5.2 操作同步流程

```
1. 用户在主控设备上执行操作（点击/滑动等）
2. 前端捕获操作事件
3. 前端通过 WebSocket 发送到 API Gateway
4. API Gateway:
   a. 分配序列号
   b. 记录操作事件
   c. 发布到 NATS (sync_session.{session_id}.operations)
5. 所有从设备的 Agent 订阅该主题
6. Agent 收到操作事件后:
   a. 坐标转换（如果需要）
   b. 执行操作
   c. 返回执行结果
7. API Gateway 收集所有从设备的执行结果
8. 通过 WebSocket 推送状态给前端
```

### 5.3 坐标映射算法

```python
def map_coordinates(source_x, source_y, source_width, source_height,
                    target_width, target_height, mode='relative'):
    """
    坐标映射

    Args:
        source_x, source_y: 源坐标
        source_width, source_height: 源设备分辨率
        target_width, target_height: 目标设备分辨率
        mode: 'relative' 相对坐标, 'absolute' 绝对坐标

    Returns:
        target_x, target_y: 目标坐标
    """
    if mode == 'absolute':
        # 绝对坐标模式：直接使用原坐标（可能导致位置偏移）
        return source_x, source_y

    # 相对坐标模式：按比例映射
    ratio_x = target_width / source_width
    ratio_y = target_height / source_height

    target_x = source_x * ratio_x
    target_y = source_y * ratio_y

    # 边界检查
    target_x = max(0, min(target_x, target_width - 1))
    target_y = max(0, min(target_y, target_height - 1))

    return int(target_x), int(target_y)
```

## 6. 代码实现

### 6.1 Go - 同步会话服务

```go
// internal/service/sync_service.go

package service

import (
    "context"
    "time"

    "github.com/cloudphone/api-gateway/internal/model"
    "github.com/cloudphone/api-gateway/internal/repository"
    "github.com/google/uuid"
    "go.mongodb.org/mongo-driver/bson/primitive"
)

type SyncService struct {
    sessionRepo  *repository.SyncSessionRepository
    eventRepo    *repository.OperationEventRepository
    deviceRepo   *repository.DeviceRepository
    mq           *MessageQueue
}

// CreateSession 创建同步会话
func (s *SyncService) CreateSession(ctx context.Context, userID primitive.ObjectID, req *CreateSyncSessionRequest) (*model.SyncSession, error) {
    // 验证主控设备
    leaderDevice, err := s.deviceRepo.FindByIDAndUserID(ctx, req.LeaderDeviceID, userID)
    if err != nil {
        return nil, ErrDeviceNotFound
    }
    if leaderDevice.Status != model.DeviceStatusRunning {
        return nil, ErrDeviceNotRunning
    }

    // 验证从设备
    for _, followerID := range req.FollowerDeviceIDs {
        device, err := s.deviceRepo.FindByIDAndUserID(ctx, followerID, userID)
        if err != nil {
            return nil, ErrDeviceNotFound
        }
        if device.Status != model.DeviceStatusRunning {
            return nil, ErrDeviceNotRunning
        }
    }

    // 创建会话
    session := &model.SyncSession{
        SessionID:         uuid.New().String(),
        UserID:            userID,
        LeaderDeviceID:    req.LeaderDeviceID,
        FollowerDeviceIDs: req.FollowerDeviceIDs,
        Status:            "active",
        Config:            req.Config,
        Statistics:        &model.SyncStatistics{},
        CreatedAt:         time.Now(),
        UpdatedAt:         time.Now(),
    }

    if err := s.sessionRepo.Create(ctx, session); err != nil {
        return nil, err
    }

    // 通知所有 Agent
    s.mq.Publish("sync.session.created", session)

    return session, nil
}

// HandleOperation 处理操作事件
func (s *SyncService) HandleOperation(ctx context.Context, sessionID string, event *model.OperationEvent) error {
    // 获取会话
    session, err := s.sessionRepo.FindBySessionID(ctx, sessionID)
    if err != nil {
        return err
    }

    if session.Status != "active" {
        return ErrSessionNotActive
    }

    // 验证操作来源
    if event.DeviceID != session.LeaderDeviceID {
        return ErrNotLeaderDevice
    }

    // 分配序列号
    event.SeqNum = s.getNextSeqNum(sessionID)
    event.Timestamp = time.Now().UnixMilli()
    event.Status = "pending"

    // 保存事件
    if err := s.eventRepo.Create(ctx, event); err != nil {
        return err
    }

    // 广播到从设备
    s.broadcastOperation(session, event)

    return nil
}

// broadcastOperation 广播操作到从设备
func (s *SyncService) broadcastOperation(session *model.SyncSession, event *model.OperationEvent) {
    message := map[string]interface{}{
        "session_id":        session.SessionID,
        "leader_device_id":  session.LeaderDeviceID,
        "event":            event,
        "config":           session.Config,
    }

    subject := fmt.Sprintf("sync_session.%s.operations", session.SessionID)
    s.mq.Publish(subject, message)
}
```

### 6.2 Python - Agent 同步处理

```python
# agent/core/sync_handler.py

import asyncio
import json
from typing import Dict, List, Optional
from loguru import logger
from datetime import datetime

from core import mq, db
from core.device_manager import device_manager
from control import input_manager
from stream import stream_manager


class SyncSession:
    """同步会话"""

    def __init__(self, session_id: str, leader_device_id: str,
                 follower_device_ids: List[str], config: Dict):
        self.session_id = session_id
        self.leader_device_id = leader_device_id
        self.follower_device_ids = follower_device_ids
        self.config = config
        self.last_seq_num = 0
        self.is_leader = False
        self.subscriptions = []


class SyncHandler:
    """同步处理器"""

    def __init__(self):
        self.sessions: Dict[str, SyncSession] = {}
        self._lock = asyncio.Lock()

    async def join_session(self, session_data: Dict) -> None:
        """加入同步会话"""
        session_id = session_data["session_id"]
        leader_device_id = session_data["leader_device_id"]
        follower_device_ids = session_data["follower_device_ids"]
        config = session_data.get("config", {})

        # 检查本 Agent 是否包含主控设备或从设备
        agent_id = get_settings().agent_id
        my_devices = [d.device_id for d in device_manager._devices.values()]

        is_leader = leader_device_id in my_devices
        my_followers = [d for d in follower_device_ids if d in my_devices]

        if not is_leader and not my_followers:
            return

        session = SyncSession(
            session_id=session_id,
            leader_device_id=leader_device_id,
            follower_device_ids=my_followers,
            config=config,
        )
        session.is_leader = is_leader

        # 订阅操作事件
        subject = f"sync_session.{session_id}.operations"
        sub = await mq.subscribe_jetstream(
            subject,
            lambda msg: self._handle_operation(session, msg),
            durable=f"sync-{session_id}-{agent_id}",
        )
        session.subscriptions.append(sub)

        async with self._lock:
            self.sessions[session_id] = session

        logger.info(f"Joined sync session: {session_id}, leader: {is_leader}, followers: {my_followers}")

    async def leave_session(self, session_id: str) -> None:
        """离开同步会话"""
        async with self._lock:
            session = self.sessions.pop(session_id, None)
            if session:
                for sub in session.subscriptions:
                    await sub.unsubscribe()
                logger.info(f"Left sync session: {session_id}")

    async def _handle_operation(self, session: SyncSession, msg) -> None:
        """处理操作事件"""
        try:
            data = json.loads(msg.data)
            event = data.get("event", {})
            config = data.get("config", {})

            event_type = event.get("type")
            event_data = event.get("data", {})
            seq_num = event.get("seq_num", 0)

            # 检查序列号，防止重复执行
            if seq_num <= session.last_seq_num:
                await msg.ack()
                return

            # 执行操作
            for device_id in session.follower_device_ids:
                device = await device_manager.get_device(device_id)
                if not device:
                    continue

                try:
                    await self._execute_operation(device, event_type, event_data, config)

                    # 报告成功
                    await self._report_status(session.session_id, device_id, "success", seq_num)

                except Exception as e:
                    logger.error(f"Failed to execute operation on {device_id}: {e}")
                    await self._report_status(session.session_id, device_id, "failed", seq_num, str(e))

            session.last_seq_num = seq_num
            await msg.ack()

        except Exception as e:
            logger.error(f"Failed to handle sync operation: {e}")

    async def _execute_operation(self, device, event_type: str,
                                  event_data: Dict, config: Dict) -> None:
        """执行同步操作"""
        coordinate_mode = config.get("coordinate_mode", "relative")

        if event_type == "touch":
            # 坐标映射
            x, y = self._map_coordinates(
                event_data["x"], event_data["y"],
                event_data.get("source_width", 1080),
                event_data.get("source_height", 2340),
                device.config.width, device.config.height,
                coordinate_mode,
            )
            action = event_data.get("action", "tap")
            await input_manager.touch(device, x, y, action)

        elif event_type == "swipe":
            start_x, start_y = self._map_coordinates(
                event_data["start_x"], event_data["start_y"],
                event_data.get("source_width", 1080),
                event_data.get("source_height", 2340),
                device.config.width, device.config.height,
                coordinate_mode,
            )
            end_x, end_y = self._map_coordinates(
                event_data["end_x"], event_data["end_y"],
                event_data.get("source_width", 1080),
                event_data.get("source_height", 2340),
                device.config.width, device.config.height,
                coordinate_mode,
            )
            duration = event_data.get("duration", 300)
            await input_manager.swipe(device, start_x, start_y, end_x, end_y, duration)

        elif event_type == "key":
            keycode = event_data["keycode"]
            await input_manager.key(device, keycode)

        elif event_type == "text":
            text = event_data["text"]
            await input_manager.text(device, text)

        elif event_type == "gesture":
            points = event_data.get("points", [])
            for point in points:
                x, y = self._map_coordinates(
                    point["x"], point["y"],
                    event_data.get("source_width", 1080),
                    event_data.get("source_height", 2340),
                    device.config.width, device.config.height,
                    coordinate_mode,
                )
                await input_manager.touch(device, x, y, "move")
                if delay := point.get("delay", 0):
                    await asyncio.sleep(delay / 1000)

    def _map_coordinates(self, src_x: float, src_y: float,
                         src_w: int, src_h: int,
                         tgt_w: int, tgt_h: int,
                         mode: str) -> tuple:
        """坐标映射"""
        if mode == "absolute":
            return src_x, src_y

        # 相对坐标模式
        ratio_x = tgt_w / src_w
        ratio_y = tgt_h / src_h

        tgt_x = min(max(src_x * ratio_x, 0), tgt_w - 1)
        tgt_y = min(max(src_y * ratio_y, 0), tgt_h - 1)

        return int(tgt_x), int(tgt_y)

    async def _report_status(self, session_id: str, device_id: str,
                             status: str, seq_num: int, error: str = None) -> None:
        """报告执行状态"""
        await mq.publish("sync.operation.status", {
            "session_id": session_id,
            "device_id": device_id,
            "status": status,
            "seq_num": seq_num,
            "error": error,
            "timestamp": datetime.utcnow().isoformat(),
        })


# 全局实例
sync_handler = SyncHandler()
```

### 6.3 Vue 3 - 前端实现

```vue
<!-- frontend/src/views/device/SyncControl.vue -->

<template>
  <div class="sync-control">
    <!-- 设备选择区域 -->
    <div class="device-selection">
      <div class="selection-header">
        <h3>选择同步设备</h3>
        <el-button type="primary" @click="startSync" :disabled="!canStartSync">
          开始同步
        </el-button>
      </div>

      <div class="device-grid">
        <div
          v-for="device in devices"
          :key="device.device_id"
          class="device-card"
          :class="{
            'is-leader': leaderDeviceId === device.device_id,
            'is-follower': followerDeviceIds.includes(device.device_id),
          }"
          @click="toggleDevice(device)"
        >
          <div class="device-preview">
            <img :src="getScreenshotUrl(device.device_id)" />
          </div>
          <div class="device-info">
            <span class="device-name">{{ device.name }}</span>
            <el-tag v-if="leaderDeviceId === device.device_id" type="danger">
              主控
            </el-tag>
            <el-tag v-else-if="followerDeviceIds.includes(device.device_id)" type="success">
              从设备
            </el-tag>
          </div>
          <div class="device-status">
            {{ device.status }}
          </div>
        </div>
      </div>
    </div>

    <!-- 同步控制区域 -->
    <div v-if="syncSession" class="sync-area">
      <div class="sync-header">
        <span>同步会话: {{ syncSession.session_id }}</span>
        <el-button-group>
          <el-button
            :type="syncSession.status === 'active' ? 'warning' : 'success'"
            @click="togglePause"
          >
            {{ syncSession.status === 'active' ? '暂停' : '恢复' }}
          </el-button>
          <el-button type="danger" @click="stopSync">结束同步</el-button>
        </el-button-group>
      </div>

      <div class="sync-devices">
        <!-- 主控设备 -->
        <div class="leader-device">
          <div class="device-label">
            <el-tag type="danger">主控设备</el-tag>
            <span>{{ getDeviceName(leaderDeviceId) }}</span>
          </div>
          <div class="device-screen" ref="leaderScreen">
            <canvas
              ref="touchCanvas"
              @mousedown="handleTouchStart"
              @mousemove="handleTouchMove"
              @mouseup="handleTouchEnd"
              @touchstart.prevent="handleTouchStart"
              @touchmove.prevent="handleTouchMove"
              @touchend.prevent="handleTouchEnd"
            />
            <video ref="leaderVideo" autoplay muted />
          </div>
        </div>

        <!-- 从设备列表 -->
        <div class="follower-devices">
          <div
            v-for="deviceId in followerDeviceIds"
            :key="deviceId"
            class="follower-device"
            :class="{ 'sync-error': syncErrors[deviceId] }"
          >
            <div class="device-label">
              <el-tag type="success">从设备</el-tag>
              <span>{{ getDeviceName(deviceId) }}</span>
              <el-tag
                v-if="syncStatus[deviceId]"
                :type="syncStatus[deviceId] === 'synced' ? 'success' : 'warning'"
                size="small"
              >
                {{ syncStatus[deviceId] }}
              </el-tag>
            </div>
            <div class="device-screen">
              <video :id="`video-${deviceId}`" autoplay muted />
            </div>
          </div>
        </div>
      </div>

      <!-- 同步统计 -->
      <div class="sync-statistics">
        <el-statistic title="总操作数" :value="statistics.totalOperations" />
        <el-statistic title="成功率" :value="successRate" suffix="%" />
        <el-statistic title="平均延迟" :value="statistics.avgLatencyMs" suffix="ms" />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onUnmounted, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { deviceApi, request } from '@/api'
import { useDeviceStore } from '@/stores'

const deviceStore = useDeviceStore()

// 设备列表
const devices = ref<any[]>([])
const leaderDeviceId = ref<string>('')
const followerDeviceIds = ref<string[]>([])

// 同步会话
const syncSession = ref<any>(null)
const ws = ref<WebSocket | null>(null)

// 同步状态
const syncStatus = reactive<Record<string, string>>({})
const syncErrors = reactive<Record<string, string>>({})
const statistics = reactive({
  totalOperations: 0,
  successCount: 0,
  failedCount: 0,
  avgLatencyMs: 0,
})

// 触摸状态
const isTouching = ref(false)
const touchStart = reactive({ x: 0, y: 0 })
const touchCanvas = ref<HTMLCanvasElement>()
const leaderScreen = ref<HTMLElement>()

// 是否可以开始同步
const canStartSync = computed(() => {
  return leaderDeviceId.value && followerDeviceIds.value.length > 0
})

// 成功率
const successRate = computed(() => {
  if (statistics.totalOperations === 0) return 0
  return ((statistics.successCount / statistics.totalOperations) * 100).toFixed(1)
})

onMounted(async () => {
  await fetchDevices()
})

onUnmounted(() => {
  stopSync()
})

// 获取设备列表
async function fetchDevices() {
  const res = await deviceApi.list({ page: 1, page_size: 100 })
  devices.value = res.data.list.filter((d: any) => d.status === 'running')
}

// 切换设备选择
function toggleDevice(device: any) {
  if (device.status !== 'running') {
    ElMessage.warning('只能选择运行中的设备')
    return
  }

  const deviceId = device.device_id

  if (leaderDeviceId.value === deviceId) {
    // 取消主控
    leaderDeviceId.value = ''
  } else if (followerDeviceIds.value.includes(deviceId)) {
    // 取消从设备
    followerDeviceIds.value = followerDeviceIds.value.filter(id => id !== deviceId)
  } else if (!leaderDeviceId.value) {
    // 设为主控
    leaderDeviceId.value = deviceId
  } else {
    // 设为从设备
    followerDeviceIds.value.push(deviceId)
  }
}

// 开始同步
async function startSync() {
  try {
    const res = await request.post('/sync-sessions', {
      leader_device_id: leaderDeviceId.value,
      follower_device_ids: followerDeviceIds.value,
      config: {
        sync_touches: true,
        sync_keys: true,
        sync_text: true,
        coordinate_mode: 'relative',
        delay_ms: 0,
      },
    })

    syncSession.value = res.data

    // 连接 WebSocket
    connectWebSocket(res.data.session_id)

    ElMessage.success('同步会话已创建')
  } catch (error) {
    ElMessage.error('创建同步会话失败')
  }
}

// 连接 WebSocket
function connectWebSocket(sessionId: string) {
  const wsUrl = `${location.protocol === 'https:' ? 'wss:' : 'ws:'}//${location.host}/ws/sync/${sessionId}`
  ws.value = new WebSocket(wsUrl)

  ws.value.onopen = () => {
    console.log('WebSocket connected')
  }

  ws.value.onmessage = (event) => {
    const data = JSON.parse(event.data)
    handleWsMessage(data)
  }

  ws.value.onerror = (error) => {
    console.error('WebSocket error:', error)
  }

  ws.value.onclose = () => {
    console.log('WebSocket closed')
  }
}

// 处理 WebSocket 消息
function handleWsMessage(data: any) {
  switch (data.type) {
    case 'operation_broadcast':
      // 操作广播，更新统计
      statistics.totalOperations++
      if (data.followers_status) {
        for (const [deviceId, status] of Object.entries(data.followers_status)) {
          if ((status as any).status === 'success') {
            statistics.successCount++
          } else {
            statistics.failedCount++
          }
        }
      }
      break

    case 'device_status':
      syncStatus[data.device_id] = data.status
      delete syncErrors[data.device_id]
      break

    case 'sync_error':
      syncErrors[data.device_id] = data.error
      syncStatus[data.device_id] = 'error'
      break
  }
}

// 发送操作事件
function sendOperation(type: string, data: any) {
  if (!ws.value || ws.value.readyState !== WebSocket.OPEN) return
  if (!syncSession.value || syncSession.value.status !== 'active') return

  ws.value.send(JSON.stringify({
    type: 'operation',
    data: {
      type,
      ...data,
      source_width: 1080,  // 主控设备分辨率
      source_height: 2340,
    },
    timestamp: Date.now(),
  }))
}

// 触摸事件处理
function handleTouchStart(e: MouseEvent | TouchEvent) {
  isTouching.value = true
  const pos = getTouchPosition(e)
  touchStart.x = pos.x
  touchStart.y = pos.y

  sendOperation('touch', {
    x: pos.x,
    y: pos.y,
    action: 'down',
  })
}

function handleTouchMove(e: MouseEvent | TouchEvent) {
  if (!isTouching.value) return
  const pos = getTouchPosition(e)

  sendOperation('touch', {
    x: pos.x,
    y: pos.y,
    action: 'move',
  })
}

function handleTouchEnd(e: MouseEvent | TouchEvent) {
  if (!isTouching.value) return
  isTouching.value = false
  const pos = getTouchPosition(e)

  // 发送滑动事件（如果移动距离足够）
  const dx = pos.x - touchStart.x
  const dy = pos.y - touchStart.y
  const distance = Math.sqrt(dx * dx + dy * dy)

  if (distance > 10) {
    sendOperation('swipe', {
      start_x: touchStart.x,
      start_y: touchStart.y,
      end_x: pos.x,
      end_y: pos.y,
      duration: 300,
    })
  } else {
    sendOperation('touch', {
      x: pos.x,
      y: pos.y,
      action: 'up',
    })
  }
}

// 获取触摸位置
function getTouchPosition(e: MouseEvent | TouchEvent): { x: number; y: number } {
  const screen = leaderScreen.value
  if (!screen) return { x: 0, y: 0 }

  const rect = screen.getBoundingClientRect()
  let clientX: number, clientY: number

  if ('touches' in e) {
    clientX = e.touches[0]?.clientX ?? e.changedTouches[0]?.clientX
    clientY = e.touches[0]?.clientY ?? e.changedTouches[0]?.clientY
  } else {
    clientX = e.clientX
    clientY = e.clientY
  }

  // 转换为设备坐标
  const x = ((clientX - rect.left) / rect.width) * 1080
  const y = ((clientY - rect.top) / rect.height) * 2340

  return { x, y }
}

// 暂停/恢复
async function togglePause() {
  if (!syncSession.value) return

  const action = syncSession.value.status === 'active' ? 'pause' : 'resume'
  try {
    await request.post(`/sync-sessions/${syncSession.value.session_id}/${action}`)
    syncSession.value.status = action === 'pause' ? 'paused' : 'active'
  } catch (error) {
    ElMessage.error('操作失败')
  }
}

// 停止同步
async function stopSync() {
  if (!syncSession.value) return

  try {
    await request.delete(`/sync-sessions/${syncSession.value.session_id}`)
  } catch (error) {
    // ignore
  }

  ws.value?.close()
  ws.value = null
  syncSession.value = null
}

// 获取设备名称
function getDeviceName(deviceId: string): string {
  return devices.value.find(d => d.device_id === deviceId)?.name || deviceId
}

// 获取截图 URL
function getScreenshotUrl(deviceId: string): string {
  return deviceApi.getScreenshotUrl(deviceId)
}
</script>

<style lang="scss" scoped>
.sync-control {
  padding: 20px;
}

.device-selection {
  margin-bottom: 20px;

  .selection-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 15px;
  }
}

.device-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
  gap: 15px;
}

.device-card {
  border: 2px solid #e0e0e0;
  border-radius: 8px;
  padding: 10px;
  cursor: pointer;
  transition: all 0.3s;

  &:hover {
    border-color: #409eff;
  }

  &.is-leader {
    border-color: #f56c6c;
    background: rgba(245, 108, 108, 0.1);
  }

  &.is-follower {
    border-color: #67c23a;
    background: rgba(103, 194, 58, 0.1);
  }

  .device-preview {
    img {
      width: 100%;
      height: auto;
      border-radius: 4px;
    }
  }

  .device-info {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-top: 8px;
  }
}

.sync-area {
  .sync-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 20px;
    padding: 15px;
    background: #f5f7fa;
    border-radius: 8px;
  }
}

.sync-devices {
  display: flex;
  gap: 20px;

  .leader-device {
    flex: 0 0 400px;

    .device-screen {
      position: relative;
      width: 100%;
      aspect-ratio: 9 / 19.5;
      background: #000;
      border-radius: 8px;
      overflow: hidden;

      canvas {
        position: absolute;
        top: 0;
        left: 0;
        width: 100%;
        height: 100%;
        z-index: 10;
      }

      video {
        width: 100%;
        height: 100%;
        object-fit: contain;
      }
    }
  }

  .follower-devices {
    flex: 1;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
    gap: 15px;

    .follower-device {
      &.sync-error {
        border: 2px solid #f56c6c;
      }

      .device-screen {
        aspect-ratio: 9 / 19.5;
        background: #000;
        border-radius: 8px;
        overflow: hidden;

        video {
          width: 100%;
          height: 100%;
          object-fit: contain;
        }
      }
    }
  }
}

.sync-statistics {
  display: flex;
  gap: 40px;
  margin-top: 20px;
  padding: 20px;
  background: #f5f7fa;
  border-radius: 8px;
}
</style>
```

## 7. 关键技术点

### 7.1 低延迟保证

1. **WebSocket 实时通信**：前端与 API Gateway 保持长连接
2. **NATS 消息队列**：高性能的消息分发
3. **序列号机制**：保证操作顺序，防止重复执行
4. **异步执行**：Agent 端异步处理，不阻塞主线程

### 7.2 容错处理

1. **设备离线检测**：心跳机制检测设备状态
2. **错误重试**：操作失败时自动重试
3. **状态同步**：定期同步各设备状态
4. **优雅降级**：部分设备失败不影响其他设备

### 7.3 安全考虑

1. **权限验证**：只能同步自己的设备
2. **会话隔离**：不同用户的会话相互隔离
3. **操作审计**：记录所有操作事件
4. **频率限制**：防止操作过于频繁

## 8. 使用示例

```bash
# 1. 创建同步会话
curl -X POST http://localhost:8080/api/v1/sync-sessions \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{
    "leader_device_id": "device_001",
    "follower_device_ids": ["device_002", "device_003"],
    "config": {
      "sync_touches": true,
      "coordinate_mode": "relative"
    }
  }'

# 2. 连接 WebSocket
wscat -c "ws://localhost:8080/ws/sync/<session_id>"

# 3. 发送操作
{"type":"operation","data":{"type":"touch","x":540,"y":960,"action":"tap"},"timestamp":1234567890123}

# 4. 结束同步会话
curl -X DELETE http://localhost:8080/api/v1/sync-sessions/<session_id> \
  -H "Authorization: Bearer <token>"
```

这个设计方案提供了完整的多设备同步操作功能，包括会话管理、操作同步、坐标映射、实时通信等核心功能。
