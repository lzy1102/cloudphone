#!/bin/bash
# 完全自动化测试脚本 - 无需人工干预

set -e

echo "=========================================="
echo "云手机 WebSocket 自动化测试"
echo "启动时间: $(date)"
echo "=========================================="

# 配置
API_SERVER="111.231.192.204:8080"
STREAM_SERVER="111.231.192.204:8081"
DEVICE_OID="69ccbc73a105e0834092b673"
DEVICE_ID="D69CCBC73"
USER_TOKEN="eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VyX2lkIjoiNjljYTJlODdhZDk2ZWRjMDVkYTVhMWM4IiwidXNlcm5hbWUiOiJ1c2VyIiwiZW1haWwiOiJ1c2VyQGNsb3VkcGhvbmUubG9jYWwiLCJyb2xlIjoidXNlciIsImlzcyI6ImNsb3VkcGhvbmUiLCJzdWIiOiI2OWNhMmU4N2FkOTZlZGMwNWRhNWExYzgiLCJleHAiOjE3NzU3ODY0MjksIm5iZiI6MTc3NTcwMDAyOSwiaWF0IjoxNzc1NzAwMDI5fQ.KMFCEjL4ThGAlBbWd6OgnmiIBT9h0kdfK569bltkOb0"

LOG_FILE="/tmp/websocket-test-$(date +%Y%m%d-%H%M%S).log"

# 日志函数
log() {
    echo "[$(date '+%H:%M:%S')] $1" | tee -a "$LOG_FILE"
}

# 步骤 1: 检查服务状态
log "步骤 1: 检查服务状态..."

API_HEALTH=$(curl -s -o /dev/null -w "%{http_code}" http://$API_SERVER/health 2>/dev/null || echo "000")
if [ "$API_HEALTH" = "200" ]; then
    log "✓ API Gateway 正常 (HTTP 200)"
else
    log "✗ API Gateway 异常 (HTTP $API_HEALTH)"
    exit 1
fi

# 步骤 2: 获取 session token
log "步骤 2: 获取 session token..."

SESSION_RESPONSE=$(curl -s -X GET \
    -H "Authorization: Bearer $USER_TOKEN" \
    "http://$API_SERVER/api/v1/devices/$DEVICE_OID/stream-session" 2>/dev/null)

USER_TOKEN_WS=$(echo "$SESSION_RESPONSE" | grep -o '"user_token":"[^"]*"' | cut -d'"' -f4)

if [ -z "$USER_TOKEN_WS" ]; then
    log "✗ 获取 token 失败"
    log "响应: $SESSION_RESPONSE"
    exit 1
fi

log "✓ 获取 token 成功"
log "  Token 前 50 字符: ${USER_TOKEN_WS:0:50}..."

# 步骤 3: 安装 websocat（如果不存在）
log "步骤 3: 检查 websocat..."

if ! command -v websocat &> /dev/null; then
    log "  安装 websocat..."
    curl -sL "https://github.com/vi/websocat/releases/download/v1.11.0/websocat.x86_64-unknown-linux-musl" \
        -o /tmp/websocat 2>/dev/null
    chmod +x /tmp/websocat
    WEBSOCAT="/tmp/websocat"
    log "✓ websocat 已安装到 /tmp"
else
    WEBSOCAT="websocat"
    log "✓ websocat 已存在"
fi

# 步骤 4: 测试 WebSocket 连接
log "步骤 4: 测试 WebSocket 连接..."

WS_URL="ws://$STREAM_SERVER/ws/user?session_key=$USER_TOKEN_WS"
log "  连接: ${WS_URL:0:80}..."

# 创建临时文件存储结果
RESULT_FILE=$(mktemp)

# 启动 WebSocket 连接测试
(
    # 发送 connect 消息
    echo '{"type":"connect","device_id":"'$DEVICE_ID'","timestamp":'$(date +%s%3N)'}'
    
    # 等待接收数据
    sleep 25
    
    # 发送 ping
    echo '{"type":"ping","timestamp":'$(date +%s%3N)'}'
    
    # 再等待一会儿
    sleep 5
) | $WEBSOCAT -H "Origin: http://111.231.192.204" "$WS_URL" 2>&1 | tee "$RESULT_FILE" &

WS_PID=$!

# 等待测试完成
log "  等待 30 秒测试..."
wait $WS_PID 2>/dev/null || true

# 步骤 5: 分析结果
log "步骤 5: 分析结果..."

# 统计接收到的数据
BINARY_COUNT=$(grep -c '^[A-Za-z0-9+/]*$' "$RESULT_FILE" 2>/dev/null || echo "0")
TEXT_MESSAGES=$(grep -c '{' "$RESULT_FILE" 2>/dev/null || echo "0")
TOTAL_LINES=$(wc -l < "$RESULT_FILE" 2>/dev/null || echo "0")

# 检查是否有视频帧（通过检查是否有二进制数据）
if [ "$BINARY_COUNT" -gt 0 ] || [ "$TOTAL_LINES" -gt 2 ]; then
    log "✓ 收到数据"
    log "  文本消息: $TEXT_MESSAGES"
    log "  总行数: $TOTAL_LINES"
    
    # 显示前几条消息
    log "  前 5 条消息:"
    head -5 "$RESULT_FILE" | while read line; do
        log "    ${line:0:100}"
    done
else
    log "✗ 未收到有效数据"
    log "  原始输出:"
    cat "$RESULT_FILE" | head -10 | while read line; do
        log "    $line"
    done
fi

# 步骤 6: 检查 Agent 状态
log "步骤 6: 检查 Agent 状态..."

AGENT_STATUS=$(docker ps --filter name=agent-001 --format "{{.Status}}" 2>/dev/null || echo "unknown")
log "  Agent 状态: $AGENT_STATUS"

# 获取 Agent 最近日志
log "  Agent 最近 10 条日志:"
docker logs agent-001 --tail 10 2>&1 | while read line; do
    log "    ${line:0:150}"
done

# 步骤 7: 生成报告
log "步骤 7: 生成测试报告..."

echo ""
echo "=========================================="
echo "测试报告"
echo "=========================================="
echo "测试时间: $(date)"
echo "日志文件: $LOG_FILE"
echo ""
echo "API Gateway: ✓ 正常"
echo "Session Token: ✓ 获取成功"
echo "WebSocket 连接: $([ "$TOTAL_LINES" -gt 2 ] && echo "✓ 成功" || echo "✗ 失败")"
echo "数据接收: $([ "$BINARY_COUNT" -gt 0 ] && echo "✓ 收到 $BINARY_COUNT 条" || echo "✗ 无数据")"
echo ""

if [ "$BINARY_COUNT" -gt 0 ]; then
    echo "结论: ✓ 测试通过 - 视频流正常"
    EXIT_CODE=0
else
    echo "结论: ✗ 测试失败 - 未收到视频帧"
    EXIT_CODE=1
fi

echo "=========================================="

# 清理
rm -f "$RESULT_FILE"

exit $EXIT_CODE
