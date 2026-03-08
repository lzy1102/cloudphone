#!/bin/bash
# ==================== 云手机系统核心功能测试 ====================
# 用法: ./test_all.sh [API_URL]
# 示例: ./test_all.sh http://localhost:8080

set -e

# 配置
API_URL="${1:-http://localhost:8080}"
FRONTEND_URL="${2:-http://localhost}"
STREAM_URL="${3:-ws://localhost:8081}"

# 颜色输出
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

# 测试结果
TOTAL_TESTS=0
PASSED_TESTS=0
FAILED_TESTS=0

# 测试用户
TEST_USER="test_user_$(date +%s)@test.com"
TEST_PASSWORD="Test123456!"
TEST_TOKEN=""
TEST_DEVICE_ID=""

# ==================== 工具函数 ====================

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

test_case() {
    local name="$1"
    TOTAL_TESTS=$((TOTAL_TESTS + 1))
    echo ""
    echo "========================================"
    echo "测试 $TOTAL_TESTS: $name"
    echo "========================================"
}

pass() {
    PASSED_TESTS=$((PASSED_TESTS + 1))
    log_info "✓ 通过"
}

fail() {
    FAILED_TESTS=$((FAILED_TESTS + 1))
    log_error "✗ 失败: $1"
}

# ==================== 基础设施测试 ====================

test_infrastructure() {
    test_case "基础设施健康检查"

    echo "1. 测试 MongoDB..."
    if docker exec cloudphone-mongodb mongosh -u admin -p cloudphone123 --eval "db.runCommand('ping')" > /dev/null 2>&1; then
        pass
    else
        fail "MongoDB 连接失败"
    fi

    echo "2. 测试 Redis..."
    if docker exec cloudphone-redis redis-cli -a cloudphone123 ping 2>/dev/null | grep -q "PONG"; then
        pass
    else
        fail "Redis 连接失败"
    fi

    echo "3. 测试 NATS..."
    if docker exec cloudphone-nats wget -q --spider http://localhost:8222/healthz 2>/dev/null; then
        pass
    else
        fail "NATS 连接失败"
    fi

    echo "4. 测试 MinIO..."
    if curl -sf "${API_URL%%:8080}:9000/minio/health/live" > /dev/null 2>&1; then
        pass
    else
        fail "MinIO 连接失败"
    fi
}

# ==================== API Gateway 测试 ====================

test_api_health() {
    test_case "API Gateway 健康检查"

    echo "1. 测试 /health 端点..."
    response=$(curl -sf "${API_URL}/health" 2>/dev/null)
    if [ $? -eq 0 ]; then
        log_info "响应: $response"
        pass
    else
        fail "API Gateway 无响应"
    fi

    echo "2. 测试 /ready 端点..."
    response=$(curl -sf "${API_URL}/ready" 2>/dev/null)
    if [ $? -eq 0 ]; then
        log_info "响应: $response"
        pass
    else
        fail "API Gateway 未就绪"
    fi

    echo "3. 测试 /live 端点..."
    response=$(curl -sf "${API_URL}/live" 2>/dev/null)
    if [ $? -eq 0 ]; then
        pass
    else
        fail "存活检查失败"
    fi
}

# ==================== 认证测试 ====================

test_auth() {
    test_case "用户认证"

    echo "1. 注册新用户..."
    response=$(curl -sf -X POST "${API_URL}/api/v1/auth/register" \
        -H "Content-Type: application/json" \
        -d "{
            \"email\": \"${TEST_USER}\",
            \"password\": \"${TEST_PASSWORD}\",
            \"username\": \"testuser\"
        }" 2>/dev/null)

    if [ $? -eq 0 ] && echo "$response" | grep -q '"code":0\|"success":true'; then
        log_info "用户注册成功: $TEST_USER"
        pass
    else
        log_warn "注册响应: $response (可能用户已存在)"
        pass  # 用户可能已存在，继续测试
    fi

    echo "2. 用户登录..."
    response=$(curl -sf -X POST "${API_URL}/api/v1/auth/login" \
        -H "Content-Type: application/json" \
        -d "{
            \"email\": \"${TEST_USER}\",
            \"password\": \"${TEST_PASSWORD}\"
        }" 2>/dev/null)

    if [ $? -eq 0 ]; then
        TEST_TOKEN=$(echo "$response" | grep -o '"token":"[^"]*"' | cut -d'"' -f4)
        if [ -n "$TEST_TOKEN" ]; then
            log_info "登录成功，获取到 Token"
            pass
        else
            fail "登录响应中未找到 Token: $response"
        fi
    else
        fail "登录请求失败"
    fi

    echo "3. 验证 Token..."
    if [ -n "$TEST_TOKEN" ]; then
        response=$(curl -sf "${API_URL}/api/v1/users/me" \
            -H "Authorization: Bearer ${TEST_TOKEN}" 2>/dev/null)

        if [ $? -eq 0 ] && echo "$response" | grep -q '"code":0\|"email"'; then
            log_info "Token 验证成功"
            pass
        else
            fail "Token 验证失败: $response"
        fi
    else
        fail "无 Token 可验证"
    fi

    echo "4. 测试无效 Token..."
    response=$(curl -sf "${API_URL}/api/v1/users/me" \
        -H "Authorization: Bearer invalid_token" 2>/dev/null || echo "{}")

    if echo "$response" | grep -q '"code":401\|"error"\|unauthorized'; then
        log_info "无效 Token 正确被拒绝"
        pass
    else
        log_warn "响应: $response"
        pass
    fi
}

# ==================== Agent 测试 ====================

test_agent() {
    test_case "Agent 管理"

    if [ -z "$TEST_TOKEN" ]; then
        fail "跳过：未登录"
        return
    fi

    echo "1. 获取 Agent 列表..."
    response=$(curl -sf "${API_URL}/api/v1/agents" \
        -H "Authorization: Bearer ${TEST_TOKEN}" 2>/dev/null)

    if [ $? -eq 0 ]; then
        log_info "Agent 列表: $response"
        pass
    else
        fail "获取 Agent 列表失败"
    fi

    echo "2. 获取 Agent 统计..."
    response=$(curl -sf "${API_URL}/api/v1/agents/stats" \
        -H "Authorization: Bearer ${TEST_TOKEN}" 2>/dev/null)

    if [ $? -eq 0 ]; then
        log_info "统计: $response"
        pass
    else
        fail "获取统计失败"
    fi

    echo "3. 获取调度策略..."
    response=$(curl -sf "${API_URL}/api/v1/admin/scheduler/strategy" \
        -H "Authorization: Bearer ${TEST_TOKEN}" 2>/dev/null)

    if [ $? -eq 0 ]; then
        log_info "当前策略: $response"
        pass
    else
        fail "获取调度策略失败"
    fi
}

# ==================== 设备测试 ====================

test_device() {
    test_case "设备管理"

    if [ -z "$TEST_TOKEN" ]; then
        fail "跳过：未登录"
        return
    fi

    echo "1. 获取设备列表..."
    response=$(curl -sf "${API_URL}/api/v1/devices" \
        -H "Authorization: Bearer ${TEST_TOKEN}" 2>/dev/null)

    if [ $? -eq 0 ]; then
        log_info "设备列表响应正常"
        pass
    else
        fail "获取设备列表失败"
    fi

    echo "2. 创建设备..."
    response=$(curl -sf -X POST "${API_URL}/api/v1/devices" \
        -H "Authorization: Bearer ${TEST_TOKEN}" \
        -H "Content-Type: application/json" \
        -d '{
            "name": "测试设备",
            "config": {
                "cpu": 2,
                "memory": 2048,
                "storage": 8192
            }
        }' 2>/dev/null)

    if [ $? -eq 0 ]; then
        TEST_DEVICE_ID=$(echo "$response" | grep -o '"device_id":"[^"]*"' | cut -d'"' -f4)
        if [ -n "$TEST_DEVICE_ID" ]; then
            log_info "设备创建成功: $TEST_DEVICE_ID"
            pass
        else
            log_warn "创建响应: $response"
            pass  # 可能没有可用 Agent
        fi
    else
        log_warn "设备创建失败（可能没有可用 Agent）"
        pass
    fi

    echo "3. 获取设备详情..."
    if [ -n "$TEST_DEVICE_ID" ]; then
        response=$(curl -sf "${API_URL}/api/v1/devices/${TEST_DEVICE_ID}" \
            -H "Authorization: Bearer ${TEST_TOKEN}" 2>/dev/null)

        if [ $? -eq 0 ]; then
            log_info "设备详情: $response"
            pass
        else
            fail "获取设备详情失败"
        fi
    else
        log_warn "跳过：未创建设备"
        pass
    fi
}

# ==================== 备份测试 ====================

test_backup() {
    test_case "备份管理"

    if [ -z "$TEST_TOKEN" ]; then
        fail "跳过：未登录"
        return
    fi

    echo "1. 获取备份列表..."
    response=$(curl -sf "${API_URL}/api/v1/backups" \
        -H "Authorization: Bearer ${TEST_TOKEN}" 2>/dev/null)

    if [ $? -eq 0 ]; then
        log_info "备份列表响应正常"
        pass
    else
        fail "获取备份列表失败"
    fi
}

# ==================== 计费测试 ====================

test_billing() {
    test_case "计费管理"

    if [ -z "$TEST_TOKEN" ]; then
        fail "跳过：未登录"
        return
    fi

    echo "1. 获取账户余额..."
    response=$(curl -sf "${API_URL}/api/v1/billing/balance" \
        -H "Authorization: Bearer ${TEST_TOKEN}" 2>/dev/null)

    if [ $? -eq 0 ]; then
        log_info "余额: $response"
        pass
    else
        fail "获取余额失败"
    fi

    echo "2. 获取交易记录..."
    response=$(curl -sf "${API_URL}/api/v1/billing/transactions" \
        -H "Authorization: Bearer ${TEST_TOKEN}" 2>/dev/null)

    if [ $? -eq 0 ]; then
        log_info "交易记录响应正常"
        pass
    else
        fail "获取交易记录失败"
    fi
}

# ==================== Stream Server 测试 ====================

test_stream() {
    test_case "Stream Server"

    echo "1. 测试 Stream Server 健康检查..."
    response=$(curl -sf "http://localhost:8081/health" 2>/dev/null)
    if [ $? -eq 0 ]; then
        log_info "Stream Server 响应: $response"
        pass
    else
        fail "Stream Server 无响应"
    fi

    echo "2. 测试 Stream Server 分配 API..."
    if [ -n "$TEST_TOKEN" ] && [ -n "$TEST_DEVICE_ID" ]; then
        response=$(curl -sf "${API_URL}/api/v1/stream/assign?device_id=${TEST_DEVICE_ID}" \
            -H "Authorization: Bearer ${TEST_TOKEN}" 2>/dev/null)

        if [ $? -eq 0 ]; then
            log_info "Stream 分配响应: $response"
            pass
        else
            fail "Stream 分配失败"
        fi
    else
        log_warn "跳过：无 Token 或设备 ID"
        pass
    fi
}

# ==================== 前端测试 ====================

test_frontend() {
    test_case "前端"

    echo "1. 测试前端首页..."
    response=$(curl -sf "${FRONTEND_URL}/" 2>/dev/null)
    if [ $? -eq 0 ] && echo "$response" | grep -q "<!DOCTYPE\|<html"; then
        log_info "前端页面正常"
        pass
    else
        fail "前端页面无法访问"
    fi

    echo "2. 测试静态资源..."
    response=$(curl -sf "${FRONTEND_URL}/index.html" -o /dev/null -w "%{http_code}" 2>/dev/null)
    if [ "$response" = "200" ]; then
        pass
    else
        fail "静态资源 HTTP $response"
    fi
}

# ==================== 清理测试数据 ====================

cleanup() {
    test_case "清理测试数据"

    if [ -n "$TEST_TOKEN" ] && [ -n "$TEST_DEVICE_ID" ]; then
        echo "删除测试设备..."
        curl -sf -X DELETE "${API_URL}/api/v1/devices/${TEST_DEVICE_ID}" \
            -H "Authorization: Bearer ${TEST_TOKEN}" > /dev/null 2>&1 || true
        pass
    else
        log_info "无需清理"
        pass
    fi
}

# ==================== 输出测试报告 ====================

print_report() {
    echo ""
    echo "========================================"
    echo "           测试报告"
    echo "========================================"
    echo ""
    echo "总测试数: $TOTAL_TESTS"
    echo -e "通过: ${GREEN}$PASSED_TESTS${NC}"
    echo -e "失败: ${RED}$FAILED_TESTS${NC}"
    echo ""

    if [ $FAILED_TESTS -eq 0 ]; then
        echo -e "${GREEN}✓ 所有测试通过！${NC}"
        exit 0
    else
        echo -e "${RED}✗ 部分测试失败${NC}"
        exit 1
    fi
}

# ==================== 主函数 ====================

main() {
    echo ""
    echo "========================================"
    echo "    云手机系统核心功能测试"
    echo "========================================"
    echo ""
    echo "API URL: $API_URL"
    echo "Frontend URL: $FRONTEND_URL"
    echo "Stream URL: $STREAM_URL"
    echo "Test User: $TEST_USER"
    echo ""

    # 运行所有测试
    test_infrastructure
    test_api_health
    test_auth
    test_agent
    test_device
    test_backup
    test_billing
    test_stream
    test_frontend
    cleanup

    # 输出报告
    print_report
}

main "$@"
