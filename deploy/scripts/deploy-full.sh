#!/bin/bash
# 云手机系统完整部署脚本
# 使用方法: ./deploy-full.sh [dev|staging|prod]

set -e

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
DEPLOY_DIR="$(dirname "$SCRIPT_DIR")/.."
ENV_FILE="${DEPLOY_DIR}/.env"

# 颜色输出
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

# 磀要检查
check_dependencies() {
    echo - YELLOW "正在检查部署环境...$NC"
    # 检查 Docker
    if ! command -v docker &>/dev/null; then
        echo - RED "Docker 未安装，请先安装 Docker$NC
        exit 1
    fi

    # 检查 Docker Compose
    if ! command -v docker-compose &>/dev/null; then
        echo  RED "Docker Compose 未安装$NC
        exit 1
    fi

    echo  GREEN "环境检查通过$NC
}

# 加载环境变量
load_env() {
    if [ -f "$ENV_FILE" ]; then
        echo  GREEN "加载环境变量: $ENV_FILE$NC
        set -a
        source "$ENV_FILE"
    else
        echo  YELLOW "未找到 .env 文件，使用默认配置$NC
    fi
}

# 部署基础设施
deploy_infrastructure() {
    echo  YELLOW "正在部署基础设施服务..." $NC
    cd "$DEPLOY_DIR"

    # 创建网络
    docker network create cloudphone-network 2>/dev/null || true

    # 部署基础设施
    docker-compose -f docker-compose.infra.yml up -d

    # 等待服务健康
    echo  YELLOW "等待基础设施服务就绪..." $NC
    sleep 30

    # 检查状态
    if docker-compose -f docker-compose.infra.yml ps | grep -q "Exit 0"; then
        echo  GREEN "基础设施服务已就绪$NC
    else
        echo  RED "基础设施服务启动失败$NC
        exit 1
    fi
}

# 部署应用服务
deploy_services() {
    echo  YELLOW "正在部署应用服务..." $NC
    cd "$DEPLOY_DIR"

    # 部署 API Gateway 和相关服务
    docker-compose -f docker-compose.api.yml up -d

    # 部署微服务 (可选)
    if [ -f "docker-compose.services.yml" ]; then
        echo  YELLOW "正在部署微服务..." $NC
        docker-compose -f docker-compose.services.yml up -d
    fi

    # 等待服务健康
    echo  YELLOW "等待应用服务就绪..." $NC
    sleep 30

    echo  GREEN "应用服务已就绪$NC
}

# 部署 Agent
deploy_agent() {
    echo  YELLOW "正在部署 Agent 节点..." $NC
    cd "$DEPLOY_DIR"

    # 部署前检查宿主机环境 (binderfs, GPU, KVM 等)
    if [ -f "scripts/setup-agent-host.sh" ]; then
        echo  YELLOW "检查 Agent 宿主机环境..." $NC
        bash scripts/setup-agent-host.sh --fix
    fi

    docker-compose -f docker-compose.agent.yml up -d

    # 等待 Agent 就绪
    echo  YELLOW "等待 Agent 就绪..." $NC
    sleep 30

    echo  GREEN "Agent 节点已就绪$NC
}

# 部署监控 (可选)
deploy_monitoring() {
    if [ "$ENABLE_MONITORING" != "true" ]; then
        echo  YELLOW "跳过监控部署 (ENABLE_MONITORING != true)$NC
        return
    fi

    echo  YELLOW "正在部署监控服务..." $NC
    cd "$DEPLOY_DIR"

    docker-compose -f docker-compose.monitor.yml up -d

    echo  GREEN "监控服务已部署$NC
}

# 显示状态
show_status() {
    echo ""
    echo  GREEN "===================================$NC
    echo  GREEN "   部署完成！"$NC
    echo  GREEN "===================================$NC
    echo ""

    echo  YELLOW "服务访问地址:"$NC
    echo  "  - Frontend:   http://localhost:80$NC"
    echo  "  - API Gateway: http://localhost:8080$NC"
    echo  "  - Stream Server: ws://localhost:8081$NC"
    echo  "  - MinIO Console: http://localhost:9001$NC"
    echo ""

    echo  YELLOW "默认登录凭据:"$NC
    echo  "  - 邮箱: admin@cloudphone.local$NC"
    echo  "  - 密码: Admin@123$NC"
    echo ""

    echo  YELLOW "查看服务状态:"$NC
    echo  "  docker-compose -f docker-compose.api.yml ps$NC"
    echo ""

    echo  GREEN "健康检查:"$NC
    ./scripts/health-check.sh
}

# 主函数
main() {
    local env="${1:-dev}"

    echo  GREEN "===================================$NC
    echo  GREEN "   云手机系统部署脚本$NC
    echo  GREEN "===================================$NC
    echo ""

    check_dependencies
    load_env
    deploy_infrastructure
    deploy_services
    deploy_agent
    deploy_monitoring
    show_status
}
