# CloudPhone 核心功能测试计划

> 版本: v1.0
> 日期: 2024-03-18
> 服务器: 111.231.192.204

## 1. 测试环境

### 1.1 服务器信息
| 项目 | 值 |
|------|-----|
| 服务器 IP | 111.231.192.204 |
| 前端地址 | http://111.231.192.204/ |
| API 地址 | http://111.231.192.204/api/v1 |
| Stream 地址 | ws://111.231.192.204:8081 |
| MinIO 控制台 | http://111.231.192.204:9001/ |

### 1.2 测试账号
| 角色 | 用户名 | 密码 | 用途 |
|------|--------|------|------|
| 管理员 | admin | Admin@123 | 全功能测试 |
| 普通用户 | user | User@123 | 权限测试 |

### 1.3 前置条件
- [ ] 所有 Docker 容器运行正常
- [ ] MongoDB 连接正常
- [ ] NATS 连接正常
- [ ] Agent 注册成功

---

## 2. 新建设备测试

### 2.1 功能点

| ID | 测试项 | 前置条件 | 测试步骤 | 预期结果 | 优先级 |
|----|--------|----------|----------|----------|--------|
| TC-CREATE-001 | 基础创建 | 已登录 | 1. 点击"创建设备"<br>2. 输入名称"测试设备01"<br>3. 选择 2GB 内存<br>4. 点击创建 | 设备创建成功，状态为 stopped | P0 |
| TC-CREATE-002 | 自动启动 | 已登录 | 1. 创建设备时勾选"自动启动"<br>2. 点击创建 | 设备创建后自动启动，状态为 running | P0 |
| TC-CREATE-003 | 自定义配置 | 已登录 | 1. 创建设备<br>2. 选择 4GB 内存、32GB 存储<br>3. 选择 Android 13 | 设备按配置创建成功 | P1 |
| TC-CREATE-004 | 带代理创建 | 已有代理 | 1. 开启"使用代理"<br>2. 选择代理<br>3. 创建设备 | 设备使用代理创建成功 | P1 |
| TC-CREATE-005 | 名称校验 | 已登录 | 1. 输入 1 字符名称<br>2. 尝试创建 | 提示"名称长度 2-50 字符" | P2 |
| TC-CREATE-006 | 配额限制 | 已达上限 | 1. 尝试创建设备 | 提示"已达设备数量上限" | P2 |
| TC-CREATE-007 | 余额不足 | 余额为0 | 1. 尝试创建并启动 | 提示"余额不足" | P2 |

### 2.2 API 测试脚本

```bash
# TC-CREATE-001: 基础创建
TOKEN=$(curl -s -X POST http://111.231.192.204/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"admin","password":"Admin@123"}' | jq -r '.data.token')

# 创建设备（不自动启动）
curl -s -X POST http://111.231.192.204/api/v1/devices \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "API测试设备01",
    "config": {
      "cpu": 2,
      "memory": 2,
      "storage": 16,
      "android_version": "12"
    },
    "auto_start": false
  }' | jq .

# TC-CREATE-002: 创建并自动启动
curl -s -X POST http://111.231.192.204/api/v1/devices \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "API测试设备02-自动启动",
    "config": {
      "cpu": 2,
      "memory": 2,
      "storage": 16
    },
    "auto_start": true
  }' | jq .
```

---

## 3. 远程连接测试

### 3.1 功能点

| ID | 测试项 | 前置条件 | 测试步骤 | 预期结果 | 优先级 |
|----|--------|----------|----------|----------|--------|
| TC-REMOTE-001 | WebSocket 连接 | 设备运行中 | 1. 点击"连接设备"<br>2. 等待连接 | WebSocket 连接成功，显示画面 | P0 |
| TC-REMOTE-002 | 视频流显示 | 已连接 | 1. 观察视频画面 | 画面流畅，延迟 <100ms | P0 |
| TC-REMOTE-003 | 触控操作 | 已连接 | 1. 在画面上点击<br>2. 滑动操作 | Android 响应操作 | P0 |
| TC-REMOTE-004 | 键盘输入 | 已连接 | 1. 打开输入框<br>2. 输入文字 | 文字正确输入 | P1 |
| TC-REMOTE-005 | 多点触控 | 已连接 | 1. 双指缩放 | 页面正确缩放 | P1 |
| TC-REMOTE-006 | 断线重连 | 已连接 | 1. 断开网络 5 秒<br>2. 恢复网络 | 自动重连成功 | P1 |
| TC-REMOTE-007 | 延迟统计 | 已连接 | 1. 查看延迟面板 | 显示端到端延迟 | P2 |
| TC-REMOTE-008 | 截图功能 | 已连接 | 1. 点击截图按钮 | 截图保存成功 | P2 |

### 3.2 WebSocket 连接测试脚本

```bash
# 获取流会话
DEVICE_ID="<设备ID>"

SESSION=$(curl -s http://111.231.192.204/api/v1/devices/$DEVICE_ID/stream-session \
  -H "Authorization: Bearer $TOKEN")

echo "Stream Session:"
echo $SESSION | jq .

# 提取 session_key
SESSION_KEY=$(echo $SESSION | jq -r '.data.session_key')
STREAM_URL=$(echo $SESSION | jq -r '.data.stream_url')

echo ""
echo "连接命令 (使用 wscat):"
echo "wscat -c \"$STREAM_URL?session_key=$SESSION_KEY\""
```

### 3.3 延迟测试

```bash
# 在前端开发者工具中执行
// 查看帧延迟
console.log(window.frameDecoder?.getStats?.())

// 查看连接延迟
console.log(window.latencyTracker?.getStats?.())
```

---

## 4. 备份功能测试

### 4.1 功能点

| ID | 测试项 | 前置条件 | 测试步骤 | 预期结果 | 优先级 |
|----|--------|----------|----------|----------|--------|
| TC-BACKUP-001 | 创建备份 | 设备存在 | 1. 选择设备<br>2. 点击"创建备份"<br>3. 输入备注<br>4. 确认 | 备份创建成功，显示进度 | P0 |
| TC-BACKUP-002 | 备份列表 | 有备份 | 1. 查看备份列表 | 显示所有备份记录 | P0 |
| TC-BACKUP-003 | 备份下载 | 备份完成 | 1. 点击下载按钮 | 备份文件下载成功 | P1 |
| TC-BACKUP-004 | 备份删除 | 有备份 | 1. 点击删除按钮<br>2. 确认删除 | 备份删除成功 | P1 |
| TC-BACKUP-005 | 大备份 | 设备有数据 | 1. 创建大容量备份 | 备份成功，显示大小 | P2 |
| TC-BACKUP-006 | 并发备份 | 多设备 | 1. 同时备份多个设备 | 队列处理，全部成功 | P2 |

### 4.2 API 测试脚本

```bash
# TC-BACKUP-001: 创建备份
DEVICE_ID="<设备MongoDB ID>"

curl -s -X POST http://111.231.192.204/api/v1/backups \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d "{
    \"device_id\": \"$DEVICE_ID\",
    \"type\": \"manual\",
    \"description\": \"测试备份\"
  }" | jq .

# TC-BACKUP-002: 查看备份列表
curl -s http://111.231.192.204/api/v1/backups \
  -H "Authorization: Bearer $TOKEN" | jq .

# TC-BACKUP-003: 查看设备备份
curl -s http://111.231.192.204/api/v1/devices/$DEVICE_ID/backups \
  -H "Authorization: Bearer $TOKEN" | jq .
```

---

## 5. 还原功能测试

### 5.1 功能点

| ID | 测试项 | 前置条件 | 测试步骤 | 预期结果 | 优先级 |
|----|--------|----------|----------|----------|--------|
| TC-RESTORE-001 | 基础还原 | 有备份 | 1. 选择备份<br>2. 点击"还原"<br>3. 确认 | 还原成功，设备重启 | P0 |
| TC-RESTORE-002 | 同设备还原 | 设备有数据 | 1. 修改设备数据<br>2. 还原旧备份 | 数据恢复到备份状态 | P0 |
| TC-RESTORE-003 | 跨设备还原 | 有其他设备 | 1. 选择备份<br>2. 选择目标设备 | 还原到目标设备 | P1 |
| TC-RESTORE-004 | 还原中断 | 还原中 | 1. 开始还原<br>2. 中断操作 | 设备状态恢复，可重试 | P2 |
| TC-RESTORE-005 | 版本兼容 | 不同版本 | 1. 高版本备份还原到低版本 | 提示兼容性警告 | P2 |

### 5.2 API 测试脚本

```bash
# TC-RESTORE-001: 还原备份
BACKUP_ID="<备份ID>"
DEVICE_ID="<设备ID>"

curl -s -X POST http://111.231.192.204/api/v1/backups/$BACKUP_ID/restore \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d "{
    \"target_device_id\": \"$DEVICE_ID\"
  }" | jq .

# 查看还原状态
curl -s http://111.231.192.204/api/v1/devices/$DEVICE_ID \
  -H "Authorization: Bearer $TOKEN" | jq '.data.status'
```

---

## 6. 综合场景测试

### 6.1 完整流程测试

```
┌─────────────────────────────────────────────────────────────┐
│                      完整业务流程                            │
├─────────────────────────────────────────────────────────────┤
│  1. 创建设备 (auto_start=true)                              │
│     ↓                                                       │
│  2. 等待设备启动 → 状态变为 running                          │
│     ↓                                                       │
│  3. 连接设备 → 验证视频流和触控                              │
│     ↓                                                       │
│  4. 安装应用 / 修改设置                                      │
│     ↓                                                       │
│  5. 创建备份 → 等待完成                                      │
│     ↓                                                       │
│  6. 修改设备数据                                             │
│     ↓                                                       │
│  7. 还原备份 → 验证数据恢复                                  │
│     ↓                                                       │
│  8. 断开连接 → 停止设备                                      │
│     ↓                                                       │
│  9. 删除设备                                                 │
└─────────────────────────────────────────────────────────────┘
```

### 6.2 自动化测试脚本

```bash
#!/bin/bash
# comprehensive_test.sh - 综合功能测试

set -e

API="http://111.231.192.204/api/v1"
TOKEN=""

echo "=== CloudPhone 综合功能测试 ==="

# 1. 登录
echo "[1/9] 登录..."
TOKEN=$(curl -s -X POST $API/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"admin","password":"Admin@123"}' | jq -r '.data.token')

if [ "$TOKEN" == "null" ] || [ -z "$TOKEN" ]; then
  echo "❌ 登录失败"
  exit 1
fi
echo "✅ 登录成功"

# 2. 创建设备（自动启动）
echo "[2/9] 创建设备..."
DEVICE=$(curl -s -X POST $API/devices \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "综合测试设备",
    "config": {"cpu": 2, "memory": 2, "storage": 16},
    "auto_start": true
  }')
DEVICE_ID=$(echo $DEVICE | jq -r '.data.id')
echo "✅ 设备创建成功: $DEVICE_ID"

# 3. 等待设备启动
echo "[3/9] 等待设备启动..."
for i in {1..30}; do
  STATUS=$(curl -s $API/devices/$DEVICE_ID \
    -H "Authorization: Bearer $TOKEN" | jq -r '.data.status')
  if [ "$STATUS" == "running" ]; then
    echo "✅ 设备已启动"
    break
  fi
  echo "   等待中... ($STATUS)"
  sleep 2
done

# 4. 获取流会话
echo "[4/9] 获取流会话..."
SESSION=$(curl -s $API/devices/$DEVICE_ID/stream-session \
  -H "Authorization: Bearer $TOKEN")
if [ "$(echo $SESSION | jq -r '.code')" == "0" ]; then
  echo "✅ 流会话获取成功"
else
  echo "❌ 流会话获取失败"
fi

# 5. 创建备份
echo "[5/9] 创建备份..."
BACKUP=$(curl -s -X POST $API/backups \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"device_id\": \"$DEVICE_ID\", \"type\": \"manual\", \"description\": \"测试备份\"}")
BACKUP_ID=$(echo $BACKUP | jq -r '.data.id')
echo "✅ 备份创建请求已发送: $BACKUP_ID"

# 6. 等待备份完成
echo "[6/9] 等待备份完成..."
for i in {1..60}; do
  STATUS=$(curl -s $API/backups/$BACKUP_ID \
    -H "Authorization: Bearer $TOKEN" 2>/dev/null | jq -r '.data.status // "unknown"')
  if [ "$STATUS" == "completed" ]; then
    echo "✅ 备份完成"
    break
  elif [ "$STATUS" == "failed" ]; then
    echo "❌ 备份失败"
    break
  fi
  echo "   等待中... ($STATUS)"
  sleep 2
done

# 7. 还原备份
echo "[7/9] 还原备份..."
RESTORE=$(curl -s -X POST $API/backups/$BACKUP_ID/restore \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"target_device_id\": \"$DEVICE_ID\"}")
echo "✅ 还原请求已发送"

# 8. 停止设备
echo "[8/9] 停止设备..."
curl -s -X POST $API/devices/$DEVICE_ID/stop \
  -H "Authorization: Bearer $TOKEN" > /dev/null
echo "✅ 设备已停止"

# 9. 删除设备
echo "[9/9] 删除设备..."
curl -s -X DELETE $API/devices/$DEVICE_ID \
  -H "Authorization: Bearer $TOKEN" > /dev/null
echo "✅ 设备已删除"

echo ""
echo "=== 测试完成 ==="
```

---

## 7. 性能指标

### 7.1 关键指标

| 指标 | 目标值 | 测试方法 |
|------|--------|----------|
| 设备创建时间 | < 30s | 计时器 |
| 视频延迟 (端到端) | < 100ms | 延迟追踪器 |
| 备份速度 | > 50MB/s | 大小/时间 |
| 还原速度 | > 50MB/s | 大小/时间 |
| WebSocket 重连 | < 3s | 断网测试 |
| 触控响应延迟 | < 50ms | 操作计时 |

### 7.2 压力测试

| 场景 | 指标 | 目标 |
|------|------|------|
| 并发创建 | 10 设备同时创建 | 全部成功 |
| 并发连接 | 10 用户同时连接 | 无卡顿 |
| 长时间运行 | 24小时稳定运行 | 无崩溃 |
| 网络抖动 | 50% 丢包率 | 自动恢复 |

---

## 8. 缺陷等级定义

| 等级 | 定义 | 示例 |
|------|------|------|
| P0 - 致命 | 功能完全不可用 | 无法创建设备、无法连接 |
| P1 - 严重 | 核心功能受损 | 视频卡顿、操作延迟 > 500ms |
| P2 - 一般 | 功能可用但有缺陷 | UI 显示异常、提示不清 |
| P3 - 建议 | 优化建议 | 交互优化、文案调整 |

---

## 9. 测试报告模板

```markdown
# CloudPhone 功能测试报告

**测试日期**: YYYY-MM-DD
**测试人员**: XXX
**版本**: vX.X.X

## 测试概况

| 模块 | 用例数 | 通过 | 失败 | 通过率 |
|------|--------|------|------|--------|
| 新建设备 | 7 | X | X | X% |
| 远程连接 | 8 | X | X | X% |
| 备份功能 | 6 | X | X | X% |
| 还原功能 | 5 | X | X | X% |

## 缺陷列表

| ID | 描述 | 等级 | 状态 |
|----|------|------|------|
| BUG-001 | XXX | P1 | Open |

## 结论

[测试结论和建议]
```

---

## 10. 执行检查清单

### 测试前
- [ ] 确认所有服务运行正常
- [ ] 确认测试账号可用
- [ ] 确认网络连接正常

### 测试中
- [ ] 记录每个用例的执行结果
- [ ] 截图保存关键步骤
- [ ] 记录缺陷详情

### 测试后
- [ ] 汇总测试数据
- [ ] 编写测试报告
- [ ] 提交缺陷单
