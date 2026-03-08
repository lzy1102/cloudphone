#!/bin/bash

# 构建验证脚本
# 用法: ./scripts/verify-build.sh

set -e

# 颜色定义
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[1;34m'
NC='\033[0m'

echo ""
echo "$(BLUE)======================================$(NC)"
echo "$(BLUE)  CloudPhone 构建验证$(NC)"
echo "$(BLUE)======================================$(NC)"
echo ""

ERRORS=0

# 检查 Go 服务
echo "$(YELLOW)[1/6] 检查 Go 微服务...$(NC)"

GO_SERVICES="api-gateway auth-service device-service session-service event-processor scheduler"

for svc in $GO_SERVICES; do
    if [ -f "$svc/main.go" ]; then
        echo "$(GREEN)  ✓$(NC) $svc/main.go"
    else
        echo "$(RED)  ✗$(NC) $svc/main.go 缺失"
        ERRORS=$((ERRORS + 1))
    fi

    if [ -f "$svc/go.mod" ]; then
        echo "$(GREEN)  ✓$(NC) $svc/go.mod"
    else
        echo "$(RED)  ✗$(NC) $svc/go.mod 缺失"
        ERRORS=$((ERRORS + 1))
    fi

    if [ -f "$svc/Dockerfile" ]; then
        echo "$(GREEN)  ✓$(NC) $svc/Dockerfile"
    else
        echo "$(RED)  ✗$(NC) $svc/Dockerfile 缺失"
        ERRORS=$((ERRORS + 1))
    fi
done

# 检查 API Gateway 特殊文件
echo ""
echo "$(YELLOW)[2/6] 检查 API Gateway...$(NC)"

if [ -f "api-gateway/cmd/server/main.go" ]; then
    echo "$(GREEN)  ✓$(NC) api-gateway/cmd/server/main.go"
else
    echo "$(RED)  ✗$(NC) api-gateway/cmd/server/main.go 缺失"
    ERRORS=$((ERRORS + 1))
fi

if [ -f "api-gateway/cmd/stream/main.go" ]; then
    echo "$(GREEN)  ✓$(NC) api-gateway/cmd/stream/main.go"
else
    echo "$(RED)  ✗$(NC) api-gateway/cmd/stream/main.go 缺失"
    ERRORS=$((ERRORS + 1))
fi

# 检查前端
echo ""
echo "$(YELLOW)[3/6] 检查前端...$(NC)"

if [ -f "frontend/package.json" ]; then
    echo "$(GREEN)  ✓$(NC) frontend/package.json"
else
    echo "$(RED)  ✗$(NC) frontend/package.json 缺失"
    ERRORS=$((ERRORS + 1))
fi

if [ -f "frontend/Dockerfile" ]; then
    echo "$(GREEN)  ✓$(NC) frontend/Dockerfile"
else
    echo "$(RED)  ✗$(NC) frontend/Dockerfile 缺失"
    ERRORS=$((ERRORS + 1))
fi

# 检查 Agent
echo ""
echo "$(YELLOW)[4/6] 检查 Agent...$(NC)"

if [ -f "agent/main.py" ]; then
    echo "$(GREEN)  ✓$(NC) agent/main.py"
else
    echo "$(RED)  ✗$(NC) agent/main.py 缺失"
    ERRORS=$((ERRORS + 1))
fi

if [ -f "agent/pyproject.toml" ]; then
    echo "$(GREEN)  ✓$(NC) agent/pyproject.toml"
else
    echo "$(RED)  ✗$(NC) agent/pyproject.toml 缺失"
    ERRORS=$((ERRORS + 1))
fi

if [ -f "agent/Dockerfile" ]; then
    echo "$(GREEN)  ✓$(NC) agent/Dockerfile"
else
    echo "$(RED)  ✗$(NC) agent/Dockerfile 缺失"
    ERRORS=$((ERRORS + 1))
fi

# 检查部署配置
echo ""
echo "$(YELLOW)[5/6] 检查部署配置...$(NC)"

COMPOSE_FILES=(
    "deploy/docker-compose.yml"
    "deploy/docker-compose.infra.yml"
    "deploy/docker-compose.api.yml"
    "deploy/docker-compose.services.yml"
    "deploy/docker-compose.agent.yml"
)

for f in $COMPOSE_FILES; do
    if [ -f "$f" ]; then
        echo "$(GREEN)  ✓$(NC) $f"
    else
        echo "$(RED)  ✗$(NC) $f 缺失"
        ERRORS=$((ERRORS + 1))
    fi
done

# 检查 Makefile
echo ""
echo "$(YELLOW)[6/6] 检查 Makefile...$(NC)"

if [ -f "Makefile" ]; then
    echo "$(GREEN)  ✓$(NC) Makefile"

    # 检查 Makefile 中是否包含微服务构建目标
    if grep -q "auth-service:" Makefile > /dev/null; then
        echo "$(GREEN)  ✓$(NC) Makefile 包含 auth-service 目标"
    else
        echo "$(RED)  ✗$(NC) Makefile 缺少 auth-service 目标"
        ERRORS=$((ERRORS + 1))
    fi

    if grep -q "event-processor:" Makefile > /dev/null; then
        echo "$(GREEN)  ✓$(NC) Makefile 包含 event-processor 目标"
    else
        echo "$(RED)  ✗$(NC) Makefile 缺少 event-processor 目标"
        ERRORS=$((ERRORS + 1))
    fi

    if grep -q "scheduler:" Makefile > /dev/null; then
        echo "$(GREEN)  ✓$(NC) Makefile 包含 scheduler 目标"
    else
        echo "$(RED)  ✗$(NC) Makefile 缺少 scheduler 目标"
        ERRORS=$((ERRORS + 1))
    fi
else
    echo "$(RED)  ✗$(NC) Makefile 缺失"
    ERRORS=$((ERRORS + 1))
fi

# 总结
echo ""
echo "$(BLUE)======================================$(NC)"
if [ $ERRORS -eq 0 ]; then
    echo "$(GREEN)  ✅ 所有检查通过！$(NC)"
    echo ""
    echo "构建命令:"
    echo "  make              # 构建所有组件"
    echo "  make build-core   # 仅构建核心组件"
    echo "  make build-services # 仅构建微服务"
    echo ""
    echo "部署命令:"
    echo "  cd deploy && docker-compose up -d"
else
    echo "$(RED)  ✗ 发现 $ERRORS 个错误$(NC)"
    exit 1
fi
echo "$(BLUE)======================================$(NC)"
