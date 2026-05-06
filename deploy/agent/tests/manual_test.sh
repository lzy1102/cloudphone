#!/bin/bash
#
# Agent 手动测试脚本
#
# 使用方法:
#   chmod +x tests/manual_test.sh
#   ./tests/manual_test.sh
#

set -e

# 颜色定义
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[1;34m'
NC='\033[0m'

# 默认配置
API_URL="${API_URL:-http://111.231.192.204:8080}"
STREAM_URL="${STREAM_URL:-ws://111.231.192.204:8081}"
USERNAME="${USERNAME:-testuser}"
PASSWORD="${PASSWORD:-testpass123}"

# 测试结果
PASS_COUNT=0
FAIL_COUNT=0

log_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

log_success() {
    echo -e "${GREEN}[OK]${NC} $1"
    ((PASS_COUNT++))
}

log_error() {
    echo -e "${RED}[FAIL]${NC} $1"
    ((FAIL_COUNT++))
}

log_warning() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

check_command() {
    if ! command -v "$1" &> /dev/null; then
        log_error "需要安装 $1"
        exit 1
    fi
}

# 检查依赖
check_command curl
check_command jq

echo -e "${BLUE}================================${NC}"
echo -e "${BLUE}   Agent 功能测试脚本${NC}"
echo -e "${BLUE}================================${NC}"
echo ""
log_info "API URL: $API_URL"
log_info "Stream URL: $STREAM_URL"
echo ""

# ==================== 1. 健康检查 ====================
echo -e "${BLUE}>>> 1. 健康检查${NC}"
echo "----------------------------------------"

# API Gateway
if curl -sf "$API_URL/health" > /dev/null 2>&1; then
    log_success "API Gateway 健康"
else
    log_error "API Gateway 不可用"
fi

# Stream Server
if curl -sf "${STREAM_URL/ws:/http:}/health" > /dev/null 2>&1 || \
   curl -sf "http://111.231.192.204:8081/health" > /dev/null 2>&1; then
    log_success "Stream Server 健康"
else
    log_warning "Stream Server 不可用 (可能未启动)"
fi

echo ""

# ==================== 2. 用户认证 ====================
echo -e "${BLUE}>>> 2. 用户认证${NC}"
echo "----------------------------------------"

# 注册用户 (忽略已存在错误)
curl -sf -X POST "$API_URL/api/v1/auth/register" \
    -H "Content-Type: application/json" \
    -d "{\"username\":\"$USERNAME\",\"password\":\"$PASSWORD\",\"email\":\"$USERNAME@test.com\"}" > /dev/null 2>&1 || true

# 登录
LOGIN_RESPONSE=$(curl -sf -X POST "$API_URL/api/v1/auth/login" \
    -H "Content-Type: application/json" \
    -d "{\"email\":\"$USERNAME@test.com\",\"password\":\"$PASSWORD\"}" 2>/dev/null)

if [ $? -eq 0 ] && [ -n "$LOGIN_RESPONSE" ]; then
    TOKEN=$(echo "$LOGIN_RESPONSE" | jq -r '.data.access_token // empty')
    USER_ID=$(echo "$LOGIN_RESPONSE" | jq -r '.data.user.user_id // empty')

    if [ -n "$TOKEN" ] && [ "$TOKEN" != "null" ]; then
        log_success "登录成功"
        log_info "User ID: $USER_ID"
        log_info "Token: ${TOKEN:0:50}..."
    else
        log_error "登录失败: 无法获取 token"
        echo "Response: $LOGIN_RESPONSE"
        exit 1
    fi
else
    log_error "登录请求失败"
    exit 1
fi

echo ""

# ==================== 3. 设备管理 ====================
echo -e "${BLUE}>>> 3. 设备管理${NC}"
echo "----------------------------------------"

# 创建设备
log_info "创建设备..."
DEVICE_RESPONSE=$(curl -sf -X POST "$API_URL/api/v1/devices" \
    -H "Authorization: Bearer $TOKEN" \
    -H "Content-Type: application/json" \
    -d '{"name":"Test Device","config":{"cpu":2,"memory":2048,"storage":8192}}' 2>/dev/null)

if [ $? -eq 0 ] && [ -n "$DEVICE_RESPONSE" ]; then
    DEVICE_MONGO_ID=$(echo "$DEVICE_RESPONSE" | jq -r '.data.id // empty')
    DEVICE_ID=$(echo "$DEVICE_RESPONSE" | jq -r '.data.device_id // empty')

    if [ -n "$DEVICE_MONGO_ID" ] && [ "$DEVICE_MONGO_ID" != "null" ]; then
        log_success "设备创建成功"
        log_info "Device ID: $DEVICE_ID"
        log_info "Mongo ID: $DEVICE_MONGO_ID"
    else
        log_error "设备创建失败"
        echo "Response: $DEVICE_RESPONSE"
        exit 1
    fi
else
    log_error "创建设备请求失败"
    exit 1
fi

# 等待设备就绪
log_info "等待设备就绪 (最多 60 秒)..."
DEVICE_STATUS="creating"
for i in $(seq 1 60); do
    STATUS_RESPONSE=$(curl -sf "$API_URL/api/v1/devices/$DEVICE_MONGO_ID" \
        -H "Authorization: Bearer $TOKEN" 2>/dev/null)

    DEVICE_STATUS=$(echo "$STATUS_RESPONSE" | jq -r '.data.status // "unknown"')

    printf "\r%s" "状态: $DEVICE_STATUS ($i 秒)"

    if [ "$DEVICE_STATUS" == "stopped" ]; then
        # 设备创建完成，需要启动
        echo ""
        log_info "设备已创建，正在启动..."
        curl -sf -X POST "$API_URL/api/v1/devices/$DEVICE_MONGO_ID/start" \
            -H "Authorization: Bearer $TOKEN" > /dev/null 2>&1
    elif [ "$DEVICE_STATUS" == "running" ]; then
        echo ""
        log_success "设备运行中"
        break
    elif [ "$DEVICE_STATUS" == "error" ]; then
        echo ""
        log_error "设备错误"
        echo "$STATUS_RESPONSE" | jq '.data.error_message // "Unknown error"'
        break
    fi

    sleep 1
done

if [ "$DEVICE_STATUS" != "running" ]; then
    log_error "设备未能在规定时间内启动"
    # 继续执行其他测试
fi

echo ""

# ==================== 4. 流会话 ====================
echo -e "${BLUE}>>> 4. 流会话${NC}"
echo "----------------------------------------"

if [ "$DEVICE_STATUS" == "running" ]; then
    log_info "获取流会话..."
    SESSION_RESPONSE=$(curl -sf "$API_URL/api/v1/devices/$DEVICE_MONGO_ID/stream-session" \
        -H "Authorization: Bearer $TOKEN" 2>/dev/null)

    if [ $? -eq 0 ] && [ -n "$SESSION_RESPONSE" ]; then
        SESSION_ID=$(echo "$SESSION_RESPONSE" | jq -r '.data.session_id // empty')
        SESSION_KEY=$(echo "$SESSION_RESPONSE" | jq -r '.data.user_token // .data.session_key // empty')
        WS_URL=$(echo "$SESSION_RESPONSE" | jq -r '.data.user_ws_url // empty')

        if [ -n "$SESSION_KEY" ] && [ "$SESSION_KEY" != "null" ]; then
            log_success "获取流会话成功"
            log_info "Session ID: $SESSION_ID"
            log_info "WS URL: $WS_URL"
        else
            log_error "获取流会话失败"
            echo "Response: $SESSION_RESPONSE"
        fi
    else
        log_error "获取流会话请求失败"
    fi
else
    log_warning "跳过流会话测试 (设备未运行)"
fi

echo ""

# ==================== 5. Agent 状态检查 ====================
echo -e "${BLUE}>>> 5. Agent 状态检查${NC}"
echo "----------------------------------------"

# 检查 Agent 容器
if docker ps --format '{{.Names}}' 2>/dev/null | grep -q "cloudphone-agent"; then
    log_success "Agent 容器运行中"

    # 检查 Agent 进程
    if docker exec cloudphone-agent-agent-001 pgrep -f "python.*main.py" > /dev/null 2>&1; then
        log_success "Agent 进程运行中"
    else
        log_error "Agent 进程未运行"
    fi

    # 检查 NATS 连接
    if docker logs cloudphone-agent-agent-001 2>&1 | grep -q "NATS connected"; then
        log_success "Agent 已连接 NATS"
    else
        log_warning "Agent 可能未连接 NATS"
    fi
else
    log_warning "Agent 容器未运行"
fi

echo ""

# ==================== 6. 清理 ====================
echo -e "${BLUE}>>> 6. 清理${NC}"
echo "----------------------------------------"

if [ -n "$DEVICE_MONGO_ID" ]; then
    log_info "删除设备..."
    curl -sf -X DELETE "$API_URL/api/v1/devices/$DEVICE_MONGO_ID" \
        -H "Authorization: Bearer $TOKEN" > /dev/null 2>&1

    if [ $? -eq 0 ]; then
        log_success "设备已删除"
    else
        log_warning "设备删除失败"
    fi
fi

echo ""

# ==================== 结果汇总 ====================
echo -e "${BLUE}================================${NC}"
echo -e "${BLUE}   测试结果汇总${NC}"
echo -e "${BLUE}================================${NC}"
echo ""
echo -e "通过: ${GREEN}$PASS_COUNT${NC}"
echo -e "失败: ${RED}$FAIL_COUNT${NC}"
echo ""

if [ $FAIL_COUNT -eq 0 ]; then
    echo -e "${GREEN}所有测试通过!${NC}"
    exit 0
else
    echo -e "${RED}有测试失败${NC}"
    exit 1
fi
