#!/bin/bash
set -e

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

GO_IMAGE=${GO_IMAGE:-"golang:1.21-alpine"}
NODE_IMAGE=${NODE_IMAGE:-"node:20-alpine"}
GOPROXY=${GOPROXY:-"https://goproxy.cn,direct"}
NPM_REGISTRY=${NPM_REGISTRY:-"https://registry.npmmirror.com"}

build_api_gateway() {
    echo -e "${YELLOW}[1/2] 编译 API Gateway (Go)...${NC}"

    if [ ! -d "${PROJECT_DIR}/api-gateway" ]; then
        echo -e "${RED}错误: 未找到 api-gateway 目录${NC}"
        exit 1
    fi

    docker run --rm \
        -v "${PROJECT_DIR}/api-gateway:/app" \
        -w /app \
        -e GOPROXY="${GOPROXY}" \
        -e CGO_ENABLED=0 \
        -e GOOS=linux \
        -e GOARCH=amd64 \
        ${GO_IMAGE} \
        sh -c "go mod download && go build -ldflags='-w -s' -o /app/cloudphone-server ./cmd/server"

    if [ -f "${PROJECT_DIR}/api-gateway/cloudphone-server" ]; then
        local size=$(du -h "${PROJECT_DIR}/api-gateway/cloudphone-server" | cut -f1)
        echo -e "${GREEN}API Gateway 编译成功! 大小: ${size}${NC}"
        cp "${PROJECT_DIR}/api-gateway/cloudphone-server" "${PROJECT_DIR}/deploy/api-gateway/cloudphone-server" 2>/dev/null || true
    else
        echo -e "${RED}API Gateway 编译失败!${NC}"
        exit 1
    fi
}

build_frontend() {
    echo -e "${YELLOW}[2/2] 编译 Frontend (Vue)...${NC}"

    if [ ! -d "${PROJECT_DIR}/frontend" ]; then
        echo -e "${RED}错误: 未找到 frontend 目录${NC}"
        exit 1
    fi

    docker run --rm \
        -v "${PROJECT_DIR}/frontend:/app" \
        -w /app \
        ${NODE_IMAGE} \
        sh -c "npm install --registry=${NPM_REGISTRY} && npx vite build"

    if [ -d "${PROJECT_DIR}/frontend/dist" ]; then
        local size=$(du -sh "${PROJECT_DIR}/frontend/dist" | cut -f1)
        echo -e "${GREEN}Frontend 编译成功! 大小: ${size}${NC}"
        rm -rf "${PROJECT_DIR}/deploy/frontend/dist" 2>/dev/null || true
        cp -r "${PROJECT_DIR}/frontend/dist" "${PROJECT_DIR}/deploy/frontend/dist"
    else
        echo -e "${RED}Frontend 编译失败!${NC}"
        exit 1
    fi
}

build_all() {
    echo -e "${GREEN}========================================${NC}"
    echo -e "${GREEN}  云手机系统 Docker 编译${NC}"
    echo -e "${GREEN}========================================${NC}"
    echo ""
    echo -e "Go 镜像:   ${GO_IMAGE}"
    echo -e "Node 镜像: ${NODE_IMAGE}"
    echo -e "Go 代理:   ${GOPROXY}"
    echo -e "NPM 源:    ${NPM_REGISTRY}"
    echo ""

    build_api_gateway
    echo ""
    build_frontend

    echo ""
    echo -e "${GREEN}========================================${NC}"
    echo -e "${GREEN}  编译全部完成!${NC}"
    echo -e "${GREEN}========================================${NC}"
    echo ""
    echo -e "产物位置:"
    echo -e "  API Gateway: ${PROJECT_DIR}/deploy/api-gateway/cloudphone-server"
    echo -e "  Frontend:    ${PROJECT_DIR}/deploy/frontend/dist/"
}

case "${1:-all}" in
    api|api-gateway|gateway)
        build_api_gateway
        ;;
    fe|frontend|web)
        build_frontend
        ;;
    all)
        build_all
        ;;
    *)
        echo "用法: $0 [all|api|frontend]"
        echo ""
        echo "  all       - 编译全部 (默认)"
        echo "  api       - 仅编译 API Gateway"
        echo "  frontend  - 仅编译前端"
        echo ""
        echo "环境变量:"
        echo "  GO_IMAGE      - Go 镜像 (默认: golang:1.21-alpine)"
        echo "  NODE_IMAGE    - Node 镜像 (默认: node:20-alpine)"
        echo "  GOPROXY       - Go 代理 (默认: https://goproxy.cn,direct)"
        echo "  NPM_REGISTRY  - NPM 源 (默认: https://registry.npmmirror.com)"
        exit 1
        ;;
esac
