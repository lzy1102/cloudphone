#!/bin/bash

# 云手机系统启动脚本

set -e

# 颜色定义
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# 打印函数
log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# 检查 Docker
check_docker() {
    if ! command -v docker &> /dev/null; then
        log_error "Docker 未安装，请先安装 Docker"
        exit 1
    fi

    if ! command -v docker-compose &> /dev/null && ! docker compose version &> /dev/null; then
        log_error "Docker Compose 未安装，请先安装 Docker Compose"
        exit 1
    fi

    log_info "Docker 环境检查通过"
}

# 检查环境变量文件
check_env() {
    if [ ! -f .env ]; then
        log_warn ".env 文件不存在，从 .env.example 复制"
        cp .env.example .env
        log_warn "请修改 .env 文件中的配置"
    fi
    log_info "环境变量文件检查通过"
}

# 创建必要的目录
create_dirs() {
    log_info "创建必要的目录..."
    mkdir -p deploy/mongo
    mkdir -p deploy/prometheus
    mkdir -p deploy/grafana/provisioning
}

# 启动服务
start_services() {
    log_info "启动云手机服务..."
    
    # 使用 docker compose 或 docker-compose
    if docker compose version &> /dev/null; then
        COMPOSE_CMD="docker compose"
    else
        COMPOSE_CMD="docker-compose"
    fi

    # 启动基础服务
    $COMPOSE_CMD up -d mongodb redis nats minio
    
    log_info "等待基础服务启动..."
    sleep 10
    
    # 启动应用服务
    $COMPOSE_CMD up -d api-gateway agent-1 frontend
    
    log_info "等待应用服务启动..."
    sleep 5
    
    # 检查服务状态
    $COMPOSE_CMD ps
    
    log_info "服务启动完成！"
    echo ""
    echo "================================"
    echo "  云手机系统已启动"
    echo "================================"
    echo ""
    echo "访问地址:"
    echo "  前端:     http://localhost"
    echo "  API:      http://localhost:8080"
    echo "  MinIO:    http://localhost:9001"
    echo ""
    echo "默认账号:"
    echo "  MinIO:    minioadmin / cloudphone123"
    echo ""
}

# 主函数
main() {
    log_info "开始部署云手机系统..."
    
    cd "$(dirname "$0")/.."
    
    check_docker
    check_env
    create_dirs
    start_services
}

main "$@"
