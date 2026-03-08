#!/bin/bash
# WebSocket 测试运行脚本

echo "=========================================="
echo "WebSocket 测试套件"
echo "=========================================="
echo ""

# 颜色定义
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# 计数器
PASS=0
FAIL=0

# 运行 Go 测试
echo -e "${YELLOW}[1/2] 运行 Go WebSocket 测试...${NC}"
echo ""

cd /mnt/d/project/android/cloudphone/api-gateway
if go test ./internal/websocket/... -v; then
    echo ""
    echo -e "${GREEN}✓ Go WebSocket 测试通过${NC}"
    ((PASS++))
else
    echo ""
    echo -e "${RED}✗ Go WebSocket 测试失败${NC}"
    ((FAIL++))
fi

echo ""
echo "------------------------------------------"
echo ""

# 运行 Go 编译检查
echo -e "${YELLOW}[2/2] 检查 Go 编译...${NC}"
echo ""

cd /mnt/d/project/android/cloudphone/api-gateway
if go build ./cmd/server/...; then
    echo -e "${GREEN}✓ Go 编译成功${NC}"
    ((PASS++))
else
    echo -e "${RED}✗ Go 编译失败${NC}"
    ((FAIL++))
fi

echo ""
echo "=========================================="
echo "测试总结"
echo "=========================================="
echo ""
echo -e "通过: ${GREEN}${PASS}${NC}"
echo -e "失败: ${RED}${FAIL}${NC}"
echo ""

if [ $FAIL -eq 0 ]; then
    echo -e "${GREEN}所有测试通过!${NC}"
    exit 0
else
    echo -e "${RED}有 ${FAIL} 个测试失败${NC}"
    exit 1
fi
