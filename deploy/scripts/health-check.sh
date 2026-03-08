#!/bin/bash
# 系统健康检查脚本
# 检查所有服务的健康状态

set -e

# 颜色定义
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# 服务列表
SERVICES=(
    "mongodb:mongodb:27017"
    "redis:redis:6379"
    "nats:nats:4222"
    "minio:minio:9000"
    "api-gateway:api-gateway:8080"
    "stream-server:stream-server:8081"
    "frontend:frontend:80"
    "event-processor:event-processor:8083"
    "scheduler:scheduler:8084"
    "agent-1:agent-1:8080"
)

echo "=================================="
echo "Cloud Phone System Health Check"
echo "=================================="
echo ""

# 检查 Docker 服务
check_docker_service() {
    local name=$1
    local container=$2

    if docker ps --format '{{.Names}}' | grep -q "^${container}$"; then
        status=$(docker inspect --format='{{.State.Health.Status}}' ${container} 2>/dev/null || echo "unknown")
        case $status in
            healthy)
                echo -e "${GREEN}✓${NC} ${name}: ${status}"
                return 0
                ;;
            unhealthy)
                echo -e "${RED}✗${NC} ${name}: ${status}"
                return 1
                ;;
            starting)
                echo -e "${YELLOW}◐${NC} ${name}: ${status}"
                return 2
                ;;
            *)
                echo -e "${YELLOW}?${NC} ${name}: ${status}"
                return 3
                ;;
        esac
    else
        echo -e "${RED}✗${NC} ${name}: not running"
        return 1
    fi
}

# 检查 HTTP 端点
check_http_endpoint() {
    local name=$1
    local url=$2

    if curl -sf "${url}" > /dev/null 2>&1; then
        echo -e "${GREEN}✓${NC} ${name}: responding"
        return 0
    else
        echo -e "${RED}✗${NC} ${name}: not responding"
        return 1
    fi
}

# 检查 TCP 端口
check_tcp_port() {
    local name=$1
    local host=$2
    local port=$3

    if nc -z ${host} ${port} 2>/dev/null; then
        echo -e "${GREEN}✓${NC} ${name}: port ${port} open"
        return 0
    else
        echo -e "${RED}✗${NC} ${name}: port ${port} closed"
        return 1
    fi
}

# 执行检查
echo "Service Status:"
echo "---------------"

healthy=0
unhealthy=0
warning=0

for service in "${SERVICES[@]}"; do
    IFS=':' read -r name host port <<< "$service"

    if check_docker_service "${name}" "cloudphone-${name}"; then
        ((healthy++))
    else
        ((unhealthy++))
    fi
done

echo ""
echo "Summary:"
echo "--------"
echo -e "Healthy:   ${GREEN}${healthy}${NC}"
echo -e "Unhealthy: ${RED}${unhealthy}${NC}"
echo ""

# 返回状态码
if [ ${unhealthy} -gt 0 ]; then
    exit 1
else
    exit 0
fi
