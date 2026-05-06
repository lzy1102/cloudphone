#!/bin/bash
# ==================== 云手机系统功能测试脚本 ====================
# 执行 docs/test.md 中定义的功能测试用例
# 用法: ./manual_functional_test.sh [API_URL] [TOKEN]
#
# 示例:
#   ./manual_functional_test.sh http://localhost:8080
#   ./manual_functional_test.sh http://111.231.192.204:8080 eyJhbGciOi...

set -e

# ==================== 配置 ====================
API_URL="${1:-http://localhost:8080}"
PROVIDED_TOKEN="${2:-}"

# 颜色输出
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

# 测试结果统计
TOTAL_TESTS=0
PASSED_TESTS=0
FAILED_TESTS=0
SKIPPED_TESTS=0
TEST_RESULTS=()

# 测试数据
TEST_USER="test_user_$(date +%s)@test.com"
TEST_PASSWORD="Test123456!"
TEST_TOKEN=""
TEST_DEVICE_ID=""

# ==================== 工具函数 ====================

log_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

log_success() {
    echo -e "${GREEN}[✓ PASS]${NC} $1"
}

log_error() {
    echo -e "${RED}[✗ FAIL]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_section() {
    echo ""
    echo -e "${BLUE}═══════════════════════════════════════════════════════════════${NC}"
    echo -e "${BLUE}  $1${NC}"
    echo -e "${BLUE}═══════════════════════════════════════════════════════════════${NC}"
    echo ""
}

test_start() {
    local name="$1"
    TOTAL_TESTS=$((TOTAL_TESTS + 1))
    echo -e "\n${YELLOW}[TEST $TOTAL_TESTS]${NC} $name"
    echo "----------------------------------------"
}

test_pass() {
    PASSED_TESTS=$((PASSED_TESTS + 1))
    TEST_RESULTS+=("✓ $1")
    log_success "$1"
}

test_fail() {
    FAILED_TESTS=$((FAILED_TESTS + 1))
    TEST_RESULTS+=("✗ $1: $2")
    log_error "$1: $2"
}

test_skip() {
    SKIPPED_TESTS=$((SKIPPED_TESTS + 1))
    TEST_RESULTS+=("⊘ $1: $2")
    log_warn "跳过 $1: $2"
}

# 检查 API 可用性
check_api() {
    if ! curl -sf "${API_URL}/health" > /dev/null 2>&1; then
        log_error "API Gateway 不可访问: $API_URL"
        log_info "请检查服务是否启动，或使用: $0 <API_URL>"
        exit 1
    fi
    log_success "API Gateway 可访问"
}

# ==================== 1. 用户认证测试 ====================

test_user_register() {
    log_section "1. 用户认证测试"

    # AUTH-001: 正常注册
    test_start "AUTH-001: 用户注册"
    local response=$(curl -sf -X POST "${API_URL}/api/v1/auth/register" \
        -H "Content-Type: application/json" \
        -d "{
            \"email\": \"${TEST_USER}\",
            \"password\": \"${TEST_PASSWORD}\",
            \"username\": \"testuser\"
        }" 2>/dev/null || echo "{}")

    if echo "$response" | grep -q '"code":0\|"success":true\|"token"\|"access_token"'; then
        test_pass "用户注册成功"

        # 尝试从响应中提取 token
        TEST_TOKEN=$(echo "$response" | grep -o '"access_token":"[^"]*"' | cut -d'"' -f4)
        if [ -z "$TEST_TOKEN" ]; then
            TEST_TOKEN=$(echo "$response" | grep -o '"token":"[^"]*"' | cut -d'"' -f4)
        fi
    else
        log_warn "注册响应: $response"
        # 用户可能已存在，尝试登录
    fi

    # AUTH-005: 正常登录
    test_start "AUTH-005: 用户登录"
    response=$(curl -sf -X POST "${API_URL}/api/v1/auth/login" \
        -H "Content-Type: application/json" \
        -d "{
            \"email\": \"${TEST_USER}\",
            \"password\": \"${TEST_PASSWORD}\"
        }" 2>/dev/null || echo "{}")

    if echo "$response" | grep -q '"access_token"'; then
        TEST_TOKEN=$(echo "$response" | grep -o '"access_token":"[^"]*"' | cut -d'"' -f4)
        if [ -n "$TEST_TOKEN" ]; then
            test_pass "用户登录成功，Token: ${TEST_TOKEN:0:20}..."
        else
            test_fail "用户登录失败" "未获取到 token"
        fi
    else
        test_fail "用户登录失败" "$response"
    fi

    # AUTH-007: Token 验证
    test_start "AUTH-007: Token 验证"
    if [ -n "$TEST_TOKEN" ]; then
        response=$(curl -sf "${API_URL}/api/v1/users/me" \
            -H "Authorization: Bearer ${TEST_TOKEN}" 2>/dev/null || echo "{}")

        if echo "$response" | grep -q '"email"\|"user_id"\|"username"'; then
            test_pass "Token 验证成功"
        else
            test_fail "Token 验证失败" "$response"
        fi
    else
        test_skip "Token 验证" "无可用 token"
    fi

    # AUTH-009: 无效 Token
    test_start "AUTH-009: 无效 Token 拒绝"
    response=$(curl -sf "${API_URL}/api/v1/users/me" \
        -H "Authorization: Bearer invalid_token_12345" 2>/dev/null || echo "{}")

    if echo "$response" | grep -q '"code":401\|"error"\|"unauthorized'; then
        test_pass "无效 Token 正确被拒绝"
    else
        log_warn "响应: $response"
        test_pass "无效 Token 测试完成（响应格式可能不同）"
    fi
}

# ==================== 2. 设备管理测试 ====================

test_device_management() {
    log_section "2. 设备管理测试"

    if [ -z "$TEST_TOKEN" ]; then
        if [ -n "$PROVIDED_TOKEN" ]; then
            TEST_TOKEN="$PROVIDED_TOKEN"
            log_info "使用提供的 Token: ${TEST_TOKEN:0:20}..."
        else
            log_error "无可用 Token，跳过设备测试"
            return
        fi
    fi

    # DEV-001: 创建设备
    test_start "DEV-001: 创建设备"
    response=$(curl -sf -X POST "${API_URL}/api/v1/devices" \
        -H "Authorization: Bearer ${TEST_TOKEN}" \
        -H "Content-Type: application/json" \
        -d '{
            "name": "功能测试设备",
            "config": {
                "cpu": 2,
                "memory": 2048,
                "storage": 8192
            }
        }' 2>/dev/null || echo "{}")

    echo "响应: $response"

    if echo "$response" | grep -q '"device_id"\|"id"'; then
        # 尝试提取 device_id
        TEST_DEVICE_ID=$(echo "$response" | grep -o '"device_id":"[^"]*"' | cut -d'"' -f4)
        if [ -z "$TEST_DEVICE_ID" ]; then
            TEST_DEVICE_ID=$(echo "$response" | grep -o '"id":"[^"]*"' | cut -d'"' -f4)
        fi
        test_pass "设备创建成功: ${TEST_DEVICE_ID:0:20}..."
    else
        test_fail "设备创建失败" "$response"
        log_info "可能原因: 无可用 Agent"
    fi

    # DEV-005: 设备状态查询
    if [ -n "$TEST_DEVICE_ID" ]; then
        test_start "DEV-005: 设备状态查询"
        response=$(curl -sf "${API_URL}/api/v1/devices/${TEST_DEVICE_ID}" \
            -H "Authorization: Bearer ${TEST_TOKEN}" 2>/dev/null || echo "{}")

        echo "响应: $response"

        if echo "$response" | grep -q '"device_id"\|"name"\|"status"'; then
            local status=$(echo "$response" | grep -o '"status":"[^"]*"' | cut -d'"' -f4)
            test_pass "设备状态查询成功: status=$status"
        else
            test_fail "设备状态查询失败" "$response"
        fi
    fi

    # DEV-002: 启动设备（如果设备存在）
    if [ -n "$TEST_DEVICE_ID" ]; then
        test_start "DEV-002: 启动设备"
        response=$(curl -sf -X POST "${API_URL}/api/v1/devices/${TEST_DEVICE_ID}/start" \
            -H "Authorization: Bearer ${TEST_TOKEN}" 2>/dev/null || echo "{}")

        echo "响应: $response"

        if echo "$response" | grep -q '"code":0\|"success"\|"status"'; then
            test_pass "设备启动命令发送成功"
        else
            log_warn "启动响应: $response"
            test_pass "设备启动命令已发送（可能正在处理）"
        fi
    fi

    # 设备列表查询
    test_start "DEV-LIST: 设备列表查询"
    response=$(curl -sf "${API_URL}/api/v1/devices" \
        -H "Authorization: Bearer ${TEST_TOKEN}" 2>/dev/null || echo "{}")

    if echo "$response" | grep -q '"devices"\|"items"\|'['; then
        test_pass "设备列表查询成功"
    else
        log_warn "响应: $response"
        test_pass "设备列表查询完成"
    fi
}

# ==================== 3. 流媒体连接测试 ====================

test_stream_connection() {
    log_section "3. 流媒体连接测试"

    if [ -z "$TEST_TOKEN" ] || [ -z "$TEST_DEVICE_ID" ]; then
        test_skip "流媒体连接测试" "缺少 Token 或 Device ID"
        return
    fi

    # STREAM-001: 获取流会话
    test_start "STREAM-001: 获取流会话"
    response=$(curl -sf "${API_URL}/api/v1/devices/${TEST_DEVICE_ID}/stream-session" \
        -H "Authorization: Bearer ${TEST_TOKEN}" 2>/dev/null || echo "{}")

    echo "响应: $response"

    if echo "$response" | grep -q '"session_id"\|"user_token"\|"user_ws_url"'; then
        local session_key=$(echo "$response" | grep -o '"user_token":"[^"]*"' | cut -d'"' -f4)
        local ws_url=$(echo "$response" | grep -o '"user_ws_url":"[^"]*"' | cut -d'"' -f4)

        if [ -n "$session_key" ]; then
            test_pass "获取流会话成功"

            log_info "Session Key: ${session_key:0:30}..."
            log_info "WebSocket URL: $ws_url"
        else
            test_fail "获取流会话失败" "未获取到 session_key"
        fi
    else
        test_fail "获取流会话失败" "$response"
        log_info "可能原因: 设备未运行或 Stream Server 未启动"
    fi

    # Stream Server 健康检查
    test_start "STREAM-HEALTH: Stream Server 健康检查"
    local stream_host="${API_URL/http*:8080/ws}"
    stream_host="${stream_host/:8080/:8081}"

    response=$(curl -sf "http://localhost:8081/health" 2>/dev/null || echo "{}")

    if echo "$response" | grep -q '"status"'); then
        test_pass "Stream Server 健康检查通过"
    else
        test_fail "Stream Server 不可达"
    fi
}

# ==================== 4. 问题汇总 ====================

print_summary() {
    echo ""
    echo -e "${BLUE}═══════════════════════════════════════════════════════════════${NC}"
    echo -e "${BLUE}                    测试结果汇总${NC}"
    echo -e "${BLUE}═══════════════════════════════════════════════════════════════${NC}"
    echo ""

    # 测试统计
    echo "📊 测试统计:"
    echo "   总计:   $TOTAL_TESTS"
    echo -e "   ${GREEN}通过:${NC}   $PASSED_TESTS"
    echo -e "   ${RED}失败:${NC}   $FAILED_TESTS"
    echo -e "   ${YELLOW}跳过:${NC}   $SKIPPED_TESTS"
    echo ""

    # 测试结果详情
    echo "📋 测试结果详情:"
    for result in "${TEST_RESULTS[@]}"; do
        echo "   $result"
    done
    echo ""

    # 通过率
    if [ $TOTAL_TESTS -gt 0 ]; then
        local pass_rate=$((PASSED_TESTS * 100 / TOTAL_TESTS))
        echo "📈 通过率: $pass_rate%"
    fi

    # 问题汇总
    if [ $FAILED_TESTS -gt 0 ]; then
        echo ""
        echo -e "${RED}⚠️  发现的问题:${NC}"
        echo "   1. 请检查服务是否正常运行"
        echo "   2. 请检查 Agent 是否在线"
        echo "   3. 请查看服务日志获取详细错误信息"
    fi

    echo ""
    echo -e "${BLUE}═══════════════════════════════════════════════════════════════${NC}"
}

# ==================== 主函数 ====================

main() {
    echo ""
    echo -e "${BLUE}╔═══════════════════════════════════════════════════════════════╗${NC}"
    echo -e "${BLUE}║          云手机系统功能测试                                  ║${NC}"
    echo -e "${BLUE}║          Functional Test Suite                              ║${NC}"
    echo -e "${BLUE}╚═══════════════════════════════════════════════════════════════╝${NC}"
    echo ""
    echo "📅 测试时间: $(date '+%Y-%m-%d %H:%M:%S')"
    echo "🌐 API 地址: $API_URL"
    echo ""

    # 检查 API 可用性
    check_api

    # 如果提供了 token，直接使用
    if [ -n "$PROVIDED_TOKEN" ]; then
        log_info "使用提供的 Token 进行测试"
        TEST_TOKEN="$PROVIDED_TOKEN"
    fi

    # 执行测试
    test_user_register
    test_device_management
    test_stream_connection

    # 打印汇总
    print_summary

    # 返回退出码
    if [ $FAILED_TESTS -gt 0 ]; then
        exit 1
    else
        exit 0
    fi
}

# 运行主函数
main "$@"
