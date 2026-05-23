#!/bin/bash
set -e

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$SCRIPT_DIR"

COMPOSE_INFRA="-f docker-compose.infra.yml"
COMPOSE_API="-f docker-compose.api.yml"
COMPOSE_AGENT="-f docker-compose.agent.yml"
COMPOSE_ALL="$COMPOSE_INFRA $COMPOSE_API $COMPOSE_AGENT"

usage() {
    echo "CloudPhone 部署脚本"
    echo ""
    echo "用法: $0 <命令> [选项]"
    echo ""
    echo "命令:"
    echo "  build [服务...]     构建镜像 (默认全部)"
    echo "  up [服务...]        启动服务 (默认全部)"
    echo "  down               停止所有服务"
    echo "  restart [服务...]   重启服务"
    echo "  ps                  查看服务状态"
    echo "  logs [服务]         查看日志"
    echo ""
    echo "示例:"
    echo "  $0 build                        # 构建所有镜像"
    echo "  $0 build api-gateway            # 只构建 API Gateway"
    echo "  $0 up                           # 启动所有服务"
    echo "  $0 up api-gateway stream-server # 只启动指定服务"
    echo "  $0 logs api-gateway             # 查看 API Gateway 日志"
    echo ""
    echo "服务名:"
    echo "  infra:    mongodb, redis, nats, minio"
    echo "  api:      api-gateway, stream-server, frontend"
    echo "  agent:    agent"
}

build() {
    echo "==> 构建镜像..."
    if [ $# -eq 0 ]; then
        echo "    构建所有服务..."
        docker compose $COMPOSE_API build
        docker compose $COMPOSE_AGENT build
    else
        for svc in "$@"; do
            case "$svc" in
                api-gateway|stream-server|frontend)
                    docker compose $COMPOSE_API build "$svc"
                    ;;
                agent)
                    docker compose $COMPOSE_AGENT build "$svc"
                    ;;
                *)
                    echo "未知服务: $svc"
                    exit 1
                    ;;
            esac
        done
    fi
    echo "==> 构建完成"
}

up() {
    echo "==> 启动服务..."
    if [ $# -eq 0 ]; then
        echo "    启动基础设施..."
        docker compose $COMPOSE_INFRA up -d
        echo "    等待基础设施就绪..."
        sleep 5
        echo "    启动 API 服务..."
        docker compose $COMPOSE_API up -d
    else
        for svc in "$@"; do
            case "$svc" in
                mongodb|redis|nats|minio)
                    docker compose $COMPOSE_INFRA up -d "$svc"
                    ;;
                api-gateway|stream-server|frontend)
                    docker compose $COMPOSE_API up -d "$svc"
                    ;;
                agent)
                    docker compose $COMPOSE_AGENT up -d
                    ;;
                infra)
                    docker compose $COMPOSE_INFRA up -d
                    ;;
                api)
                    docker compose $COMPOSE_API up -d
                    ;;
                all)
                    docker compose $COMPOSE_INFRA up -d
                    sleep 5
                    docker compose $COMPOSE_API up -d
                    docker compose $COMPOSE_AGENT up -d
                    ;;
                *)
                    echo "未知服务: $svc"
                    exit 1
                    ;;
            esac
        done
    fi
    echo "==> 启动完成"
}

down() {
    echo "==> 停止所有服务..."
    docker compose $COMPOSE_AGENT down 2>/dev/null || true
    docker compose $COMPOSE_API down 2>/dev/null || true
    docker compose $COMPOSE_INFRA down 2>/dev/null || true
    echo "==> 已停止"
}

restart() {
    if [ $# -eq 0 ]; then
        down
        up
    else
        for svc in "$@"; do
            case "$svc" in
                api-gateway|stream-server|frontend)
                    docker compose $COMPOSE_API restart "$svc"
                    ;;
                agent)
                    docker compose $COMPOSE_AGENT restart
                    ;;
                *)
                    echo "未知服务: $svc"
                    exit 1
                    ;;
            esac
        done
    fi
}

ps() {
    echo "=== 基础设施 ==="
    docker compose $COMPOSE_INFRA ps 2>/dev/null || true
    echo ""
    echo "=== API 服务 ==="
    docker compose $COMPOSE_API ps 2>/dev/null || true
    echo ""
    echo "=== Agent ==="
    docker compose $COMPOSE_AGENT ps 2>/dev/null || true
}

logs() {
    local svc="${1:-}"
    case "$svc" in
        mongodb|redis|nats|minio)
            docker compose $COMPOSE_INFRA logs -f "$svc"
            ;;
        api-gateway|stream-server|frontend)
            docker compose $COMPOSE_API logs -f "$svc"
            ;;
        agent)
            docker compose $COMPOSE_AGENT logs -f
            ;;
        "")
            docker compose $COMPOSE_API logs -f
            ;;
        *)
            echo "未知服务: $svc"
            exit 1
            ;;
    esac
}

case "${1:-}" in
    build)   shift; build "$@" ;;
    up)      shift; up "$@" ;;
    down)    down ;;
    restart) shift; restart "$@" ;;
    ps)      ps ;;
    logs)    shift; logs "$@" ;;
    *)       usage ;;
esac
