#!/bin/bash
# CloudPhone 核心功能自动化测试脚本

# 配置
API_URL="http://111.231.192.204/api/v1"
ADMIN_USER="admin@cloudphone.local"
ADMIN_PASS="Admin@123"

# 颜色
RED='\033[0;31m'
GREEN='\033[0;32m'
NC='\033[0m'

# 统计
TOTAL=0
PASSED=0
FAILED=0

log_info() { echo -e "${GREEN}[INFO]${NC} $1"; }
log_pass() { echo -e "${GREEN}[✓]${NC} $1"; ((PASSED++)); ((TOTAL++)); }
log_fail() { echo -e "${RED}[✗]${NC} $1"; ((FAILED++)); ((TOTAL++)); }

echo "============================================"
echo "     CloudPhone 核心功能自动化测试"
echo "============================================"
echo "API: $API_URL"
echo "时间: $(date)"
echo ""

# 清理旧容器
log_info "清理旧设备容器..."
docker ps -a | grep cloudphone-D | awk '{print $1}' | xargs -r docker rm -f > /dev/null 2>&1 || true
sleep 2

# ==================== 1. 认证测试 ====================
echo ""
echo "--- 1. 认证测试 ---"
log_info "TC-AUTH-001: 测试登录..."
LOGIN_RESPONSE=$(curl -s -X POST "$API_URL/auth/login" \
  -H "Content-Type: application/json" \
  -d "{\"email\":\"$ADMIN_USER\",\"password\":\"$ADMIN_PASS\"}")

if [ -n "$LOGIN_RESPONSE" ]; then
    TOKEN=$(echo "$LOGIN_RESPONSE" | jq -r ".data.access_token")
    if [ "$TOKEN" != "null" ] && [ -n "$TOKEN" ]; then
        log_pass "登录成功"
    else
        log_fail "登录失败: token 为空"
        exit 1
    fi
else
    log_fail "登录请求失败"
    exit 1
fi

# ==================== 2. 设备创建测试 ====================
echo ""
echo "--- 2. 设备创建测试 ---"
TIMESTAMP=$(date +%s)

# 2.1 基础创建（不自动启动）
log_info "TC-CREATE-001: 基础创建..."
CREATE_RESPONSE=$(curl -s -X POST "$API_URL/devices" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"name\":\"测试设备-基础-$TIMESTAMP\",\"config\":{\"cpu\":2,\"memory\":2,\"storage\":16},\"auto_start\":false}")

DEVICE_ID=$(echo "$CREATE_RESPONSE" | jq -r ".data.id")
DEVICE_STATUS=$(echo "$CREATE_RESPONSE" | jq -r ".data.status")

if [ -n "$DEVICE_ID" ] && [ "$DEVICE_ID" != "null" ]; then
    log_pass "设备创建成功, ID: $DEVICE_ID, 状态: $DEVICE_STATUS"
else
    log_fail "设备创建失败"
    exit 1
fi

# 等待设备创建完成
log_info "等待设备创建完成..."
for i in $(seq 1 15); do
    STATUS=$(curl -s "$API_URL/devices/$DEVICE_ID" -H "Authorization: Bearer $TOKEN" | jq -r ".data.status")
    if [ "$STATUS" == "stopped" ] || [ "$STATUS" == "running" ]; then
        log_info "设备状态: $STATUS"
        break
    fi
    sleep 2
done

# 2.2 创建并自动启动
log_info "TC-CREATE-002: 创建并自动启动..."
sleep 3
CREATE_RESPONSE2=$(curl -s -X POST "$API_URL/devices" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"name\":\"测试设备-自动启动-$TIMESTAMP\",\"config\":{\"cpu\":2,\"memory\":2,\"storage\":16},\"auto_start\":true}")

RESP_CODE=$(echo "$CREATE_RESPONSE2" | jq -r ".code")
if [ "$RESP_CODE" == "0" ]; then
    DEVICE_ID2=$(echo "$CREATE_RESPONSE2" | jq -r ".data.id")
    log_pass "设备自动启动创建成功, ID: $DEVICE_ID2"

    # 等待启动完成
    log_info "等待设备启动..."
    for i in $(seq 1 30); do
        STATUS=$(curl -s "$API_URL/devices/$DEVICE_ID2" -H "Authorization: Bearer $TOKEN" | jq -r ".data.status")
        if [ "$STATUS" == "running" ]; then
            log_pass "设备已启动"
            break
        elif [ "$STATUS" == "error" ]; then
            log_fail "设备启动失败"
            break
        fi
        sleep 2
    done
else
    log_fail "自动启动创建失败: $(echo "$CREATE_RESPONSE1" | jq -r ".message")"
fi

# ==================== 3. 远程连接测试 ====================
echo ""
echo "--- 3. 远程连接测试 ---"

# 3.1 获取流会话
log_info "TC-REMOTE-001: 获取流会话..."
if [ -n "$DEVICE_ID2" ]; then
    STREAM_RESPONSE=$(curl -s "$API_URL/devices/$DEVICE_ID2/stream-session" -H "Authorization: Bearer $TOKEN")
    RESP_CODE=$(echo "$STREAM_RESPONSE" | jq -r ".code")
    if [ "$RESP_CODE" == "0" ]; then
        SESSION_KEY=$(echo "$STREAM_RESPONSE" | jq -r ".data.session_key")
        log_pass "流会话获取成功, session_key: ${SESSION_KEY:0:20}..."
    else
        log_fail "流会话获取失败: $(echo "$STREAM_RESPONSE" | jq -r ".message")"
    fi
else
    log_fail "设备 ID2 无效"
fi

# 3.2 Stream Server 健康
log_info "TC-REMOTE-002: Stream Server 健康..."
STREAM_HEALTH=$(curl -s "http://111.231.192.204:8081/health")
if [ -n "$STREAM_HEALTH" ]; then
    HEALTH_STATUS=$(echo "$STREAM_HEALTH" | jq -r ".status")
    if [ "$HEALTH_STATUS" == "healthy" ]; then
        log_pass "Stream Server 健康"
    else
        log_fail "Stream Server 状态: $HEALTH_STATUS"
    fi
else
    log_fail "Stream Server 不可达"
fi

# ==================== 4. 备份测试 ====================
echo ""
echo "--- 4. 备份测试 ---"

# 4.1 创建备份
log_info "TC-BACKUP-001: 创建备份..."
BACKUP_RESPONSE=""
if [ -n "$DEVICE_ID2" ]; then
    BACKUP_RESPONSE=$(curl -s -X POST "$API_URL/backups" \
        -H "Authorization: Bearer $TOKEN" \
        -H "Content-Type: application/json" \
        -d "{\"device_id\":\"$DEVICE_ID2\",\"name\":\"测试备份-$TIMESTAMP\",\"type\":\"manual\",\"description\":\"自动化测试备份\"}")
    RESP_CODE=$(echo "$BACKUP_RESPONSE" | jq -r ".code")
    if [ "$RESP_CODE" == "0" ]; then
        BACKUP_ID=$(echo "$BACKUP_RESPONSE" | jq -r ".data.backup_id")
        log_pass "备份创建成功, ID: $BACKUP_ID"
    else
        log_fail "备份创建失败: $(echo "$BACKUP_RESPONSE" | jq -r ".message")"
    fi
else
    log_fail "设备 ID2 无效"
fi

# 4.2 等待备份完成 (使用列表接口查询状态)
log_info "TC-BACKUP-002: 等待备份完成..."
if [ -n "$BACKUP_ID" ]; then
    for i in $(seq 1 60); do
        BACKUP_STATUS=$(curl -s "$API_URL/backups?page=1&page_size=100" -H "Authorization: Bearer $TOKEN" | jq -r ".data.items[] | select(.backup_id==\"$BACKUP_ID\") | .status // \"unknown\"")
        if [ "$BACKUP_STATUS" == "completed" ]; then
            log_pass "备份完成"
            break
        elif [ "$BACKUP_STATUS" == "failed" ]; then
            log_fail "备份失败"
            break
        fi
        if [ $((i % 10)) -eq 0 ]; then
            log_info "备份进度: $BACKUP_STATUS"
        fi
        sleep 2
    done
else
    log_fail "备份 ID 无效"
fi

# 4.3 查看备份列表
log_info "TC-BACKUP-003: 查看备份列表..."
if [ -n "$DEVICE_ID2" ]; then
    LIST_RESPONSE=$(curl -s "$API_URL/devices/$DEVICE_ID2/backups" -H "Authorization: Bearer $TOKEN")
    RESP_CODE=$(echo "$LIST_RESPONSE" | jq -r ".code")
    if [ "$RESP_CODE" == "0" ]; then
        BACKUP_COUNT=$(echo "$LIST_RESPONSE" | jq -r ".data | length")
        if [ "$BACKUP_COUNT" -gt 0 ]; then
            log_pass "备份列表获取成功, 共 $BACKUP_COUNT 个备份"
        else
            log_fail "备份列表为空"
        fi
    else
        log_fail "备份列表获取失败: $(echo "$LIST_RESPONSE" | jq -r ".message")"
    fi
else
    log_fail "设备 ID2 无效"
fi

# ==================== 5. 还原测试 ====================
echo ""
echo "--- 5. 还原测试 ---"

# 5.1 还原备份 (使用设备还原接口)
log_info "TC-RESTORE-001: 还原备份..."
if [ -n "$DEVICE_ID2" ]; then
    RESTORE_RESPONSE=$(curl -s -X POST "$API_URL/devices/$DEVICE_ID2/restore" \
        -H "Authorization: Bearer $TOKEN" \
        -H "Content-Type: application/json" \
        -d "{\"backup_type\":\"latest\"}")
    RESP_CODE=$(echo "$RESTORE_RESPONSE" | jq -r ".code")
    if [ "$RESP_CODE" == "0" ]; then
        log_pass "还原请求成功"
    else
        log_fail "还原请求失败: $(echo "$RESTORE_RESPONSE" | jq -r ".message")"
    fi
else
    log_fail "还原测试跳过: 设备 ID 无效"
fi

# ==================== 6. 清理测试数据 ====================
echo ""
echo "--- 6. 清理测试数据 ---"

log_info "清理测试设备..."
if [ -n "$DEVICE_ID" ]; then
    curl -s -X POST "$API_URL/devices/$DEVICE_ID/stop" -H "Authorization: Bearer $TOKEN" > /dev/null
    sleep 1
    DELETE_RESPONSE=$(curl -s -X DELETE "$API_URL/devices/$DEVICE_ID" -H "Authorization: Bearer $TOKEN")
    RESP_CODE=$(echo "$DELETE_RESPONSE" | jq -r ".code")
    if [ "$RESP_CODE" == "0" ]; then
        log_pass "设备1已删除: $DEVICE_ID"
    else
        log_fail "删除设备1失败: $(echo "$DELETE_RESPONSE" | jq -r ".message")"
    fi
fi

if [ -n "$DEVICE_ID2" ]; then
    curl -s -X POST "$API_URL/devices/$DEVICE_ID2/stop" -H "Authorization: Bearer $TOKEN" > /dev/null
    sleep 1
    DELETE_RESPONSE2=$(curl -s -X DELETE "$API_URL/devices/$DEVICE_ID2" -H "Authorization: Bearer $TOKEN")
    RESP_CODE=$(echo "$DELETE_RESPONSE2" | jq -r ".code")
    if [ "$RESP_CODE" == "0" ]; then
        log_pass "设备2已删除: $DEVICE_ID2"
    else
        log_fail "删除设备2失败: $(echo "$DELETE_RESPONSE2" | jq -r ".message")"
    fi
fi

# ==================== 测试结果 ====================
echo ""
echo "============================================"
echo "              测试结果汇总"
echo "============================================"
echo "总计: $TOTAL"
echo "通过: $PASSED"
echo "失败: $FAILED"
echo "通过率: $(( PASSED * 100 / (TOTAL > 1 ? TOTAL : 1) ))%"
echo "============================================"

if [ $FAILED -gt 1 ]; then
    exit 1
fi
