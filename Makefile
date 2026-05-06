.PHONY: help build clean deploy api stream frontend agent prepare-dirs services
.PHONY: deploy-api deploy-agent deploy-infra deploy-stream deploy-services
.PHONY: auth-service device-service session-service event-processor scheduler
.PHONY: tidy tidy-services tidy-all check-deps generate-certs
.PHONY: ios-agent ios-vm-manager

# 默认目标
.DEFAULT_GOAL := build

# ==================== 项目信息 ====================
PROJECT_NAME := cloudphone
VERSION := 1.0.0

# ==================== 目录定义 ====================
DEPLOY_DIR := deploy
API_GATEWAY_DIR := api-gateway
FRONTEND_DIR := frontend
AGENT_DIR := agent

# 微服务目录
AUTH_SERVICE_DIR := auth-service
DEVICE_SERVICE_DIR := device-service
SESSION_SERVICE_DIR := session-service
EVENT_PROCESSOR_DIR := event-processor
SCHEDULER_DIR := scheduler

# iOS 相关目录
IOS_VM_MANAGER_DIR := ios-vm-manager

# ==================== 构建参数 ====================
# Alpine 兼容: 禁用 CGO 生成静态链接二进制文件
GO_BUILD_FLAGS := CGO_ENABLED=0 GOOS=linux GOARCH=amd64
GO_LDFLAGS := -ldflags="-w -s -extldflags '-static'"

# ==================== 颜色定义 ====================
RED := \033[0;31m
GREEN := \033[0;32m
YELLOW := \033[1;33m
BLUE := \033[1;34m
NC := \033[0m

# ==================== 默认目标 ====================
help:
	@echo ""
	@echo "云手机系统 - 构建命令 v$(VERSION)"
	@echo ""
	@echo "$(BLUE)构建命令:$(NC)"
	@echo "  make              - 构建所有组件 (核心 + 微服务)"
	@echo "  make build        - 同上 (别名)"
	@echo "  make build-core   - 仅构建核心组件 (api/stream/frontend/agent)"
	@echo "  make build-services - 仅构建微服务"
	@echo "  make tidy-all     - 下载所有依赖 (go mod tidy)"
	@echo "  make clean        - 清理编译产物"
	@echo ""
	@echo "$(BLUE)单独构建 - 核心组件:$(NC)"
	@echo "  make api          - 仅构建 API Gateway"
	@echo "  make stream       - 仅构建 Stream Server"
	@echo "  make frontend     - 仅构建前端"
	@echo "  make agent        - 仅构建 Agent"
	@echo ""
	@echo "$(BLUE)单独构建 - 微服务:$(NC)"
	@echo "  make auth-service      - 构建认证服务"
	@echo "  make device-service    - 构建设备服务"
	@echo "  make session-service   - 构建会话服务"
	@echo "  make event-processor   - 构建事件处理器"
	@echo "  make scheduler         - 构建调度器"
	@echo ""
	@echo "$(BLUE)单独构建 - iOS (实验性):$(NC)"
	@echo "  make ios-vm-manager    - 构建 iOS VM Manager (需要 Apple Silicon)"
	@echo "  make ios-agent         - 构建 iOS Agent"
	@echo ""
	@echo "$(BLUE)部署命令:$(NC)"
	@echo "  make deploy            - 部署到服务器 (需要 DEPLOY_HOST)"
	@echo "  make deploy-infra      - 仅部署基础设施"
	@echo "  make deploy-api        - 仅部署 API Gateway"
	@echo "  make deploy-services   - 仅部署微服务"
	@echo "  make deploy-agent      - 仅部署 Agent"
	@echo ""
	@echo "$(BLUE)环境变量:$(NC)"
	@echo "  DEPLOY_HOST     - 部署目标服务器 (user@ip)"
	@echo "  ADVERTISE_HOST  - Stream Server 对外地址"
	@echo "  VITE_WS_HOST    - 前端 WebSocket 地址 (构建时)"
	@echo ""
	@echo "$(BLUE)开发模式:$(NC)"
	@echo "  make dev          - 启动本地基础设施"
	@echo "  make dev-down     - 停止本地基础设施"
	@echo ""
	@echo "$(BLUE)证书管理:$(NC)"
	@echo "  make generate-certs - 生成HTTPS自签名证书 (可指定 SERVER_IP)"
	@echo ""

# ==================== 构建所有组件 ====================
build: prepare-dirs tidy-all build-core build-services
	@echo ""
	@echo "$(GREEN)[SUCCESS]$(NC) 所有组件构建完成！"
	@echo ""
	@echo "输出目录: $(DEPLOY_DIR)/"
	@echo ""
	@echo "部署方式:"
	@echo "  全量部署:   cd deploy && docker-compose up -d"
	@echo "  微服务部署: cd deploy && docker-compose -f docker-compose.services.yml up -d"
	@echo "  分布式部署: cd deploy && docker-compose -f docker-compose.xxx.yml up -d"
	@echo ""

# 仅构建核心组件
build-core: api stream frontend agent

# 仅构建微服务
build-services: auth-service device-service session-service event-processor scheduler

# ==================== 准备部署目录 ====================
prepare-dirs:
	@echo "$(GREEN)[INFO]$(NC) 准备部署目录..."
	@mkdir -p $(DEPLOY_DIR)/api-gateway
	@mkdir -p $(DEPLOY_DIR)/stream-server
	@mkdir -p $(DEPLOY_DIR)/frontend/dist
	@mkdir -p $(DEPLOY_DIR)/agent
	@mkdir -p $(DEPLOY_DIR)/auth-service
	@mkdir -p $(DEPLOY_DIR)/device-service
	@mkdir -p $(DEPLOY_DIR)/session-service
	@mkdir -p $(DEPLOY_DIR)/event-processor
	@mkdir -p $(DEPLOY_DIR)/scheduler
	@mkdir -p $(DEPLOY_DIR)/configs/api-gateway
	@mkdir -p $(DEPLOY_DIR)/configs/agent
	@mkdir -p $(DEPLOY_DIR)/configs/storage
	@mkdir -p $(DEPLOY_DIR)/configs/prometheus
	@mkdir -p $(DEPLOY_DIR)/configs/grafana/provisioning/datasources
	@mkdir -p $(DEPLOY_DIR)/nginx

# ==================== 依赖管理 ====================
tidy-all: tidy tidy-services

tidy:
	@echo "$(GREEN)[INFO]$(NC) 下载 API Gateway 依赖..."
	@cd $(API_GATEWAY_DIR) && go mod tidy

tidy-services:
	@echo "$(GREEN)[INFO]$(NC) 下载微服务依赖..."
	@cd $(AUTH_SERVICE_DIR) && go mod tidy
	@cd $(DEVICE_SERVICE_DIR) && go mod tidy
	@cd $(SESSION_SERVICE_DIR) && go mod tidy
	@cd $(EVENT_PROCESSOR_DIR) && go mod tidy
	@cd $(SCHEDULER_DIR) && go mod tidy

# ==================== 构建 API Gateway ====================
api: prepare-dirs
	@echo "$(GREEN)[INFO]$(NC) 构建 API Gateway..."
	@cd $(API_GATEWAY_DIR) && $(GO_BUILD_FLAGS) go build $(GO_LDFLAGS) -o cloudphone-server ./cmd/server
	@cp $(API_GATEWAY_DIR)/cloudphone-server $(DEPLOY_DIR)/api-gateway/
	@cp $(API_GATEWAY_DIR)/Dockerfile $(DEPLOY_DIR)/api-gateway/ 2>/dev/null || true
	@echo "$(GREEN)[SUCCESS]$(NC) API Gateway 构建完成"

# ==================== 构建 Stream Server ====================
stream: prepare-dirs
	@echo "$(GREEN)[INFO]$(NC) 构建 Stream Server..."
	@cd $(API_GATEWAY_DIR) && $(GO_BUILD_FLAGS) go build $(GO_LDFLAGS) -o stream-server ./cmd/stream
	@cp $(API_GATEWAY_DIR)/stream-server $(DEPLOY_DIR)/stream-server/
	@echo "$(GREEN)[SUCCESS]$(NC) Stream Server 构建完成"

# ==================== 构建前端 ====================
frontend: prepare-dirs
	@echo "$(GREEN)[INFO]$(NC) 构建前端..."
	@cd $(FRONTEND_DIR) && npm run build
	@rm -rf $(DEPLOY_DIR)/frontend/dist
	@mkdir -p $(DEPLOY_DIR)/frontend/dist
	@cp -r $(FRONTEND_DIR)/dist/* $(DEPLOY_DIR)/frontend/dist/
	@cp $(FRONTEND_DIR)/nginx.conf $(DEPLOY_DIR)/frontend/
	@cp $(FRONTEND_DIR)/Dockerfile $(DEPLOY_DIR)/frontend/ 2>/dev/null || true
	@echo "$(GREEN)[SUCCESS]$(NC) 前端构建完成"

# ==================== 构建 Agent ====================
agent: prepare-dirs
	@echo "$(GREEN)[INFO]$(NC) 构建 Agent..."
	@mkdir -p $(DEPLOY_DIR)/agent
	@cp -r $(AGENT_DIR)/* $(DEPLOY_DIR)/agent/
	@rm -rf $(DEPLOY_DIR)/agent/__pycache__ $(DEPLOY_DIR)/agent/*/__pycache__ 2>/dev/null || true
	@rm -f $(DEPLOY_DIR)/agent/*.pyc 2>/dev/null || true
	@echo "$(GREEN)[SUCCESS]$(NC) Agent 构建完成"

# ==================== 构建微服务 (Alpine 兼容) ====================

# Auth Service
auth-service: prepare-dirs
	@echo "$(GREEN)[INFO]$(NC) 构建 Auth Service..."
	@cd $(AUTH_SERVICE_DIR) && $(GO_BUILD_FLAGS) go build $(GO_LDFLAGS) -o auth-service .
	@cp $(AUTH_SERVICE_DIR)/auth-service $(DEPLOY_DIR)/auth-service/
	@cp $(AUTH_SERVICE_DIR)/Dockerfile $(DEPLOY_DIR)/auth-service/ 2>/dev/null || true
	@echo "$(GREEN)[SUCCESS]$(NC) Auth Service 构建完成"

# Device Service
device-service: prepare-dirs
	@echo "$(GREEN)[INFO]$(NC) 构建 Device Service..."
	@cd $(DEVICE_SERVICE_DIR) && $(GO_BUILD_FLAGS) go build $(GO_LDFLAGS) -o device-service .
	@cp $(DEVICE_SERVICE_DIR)/device-service $(DEPLOY_DIR)/device-service/
	@cp $(DEVICE_SERVICE_DIR)/Dockerfile $(DEPLOY_DIR)/device-service/ 2>/dev/null || true
	@echo "$(GREEN)[SUCCESS]$(NC) Device Service 构建完成"

# Session Service
session-service: prepare-dirs
	@echo "$(GREEN)[INFO]$(NC) 构建 Session Service..."
	@cd $(SESSION_SERVICE_DIR) && $(GO_BUILD_FLAGS) go build $(GO_LDFLAGS) -o session-service .
	@cp $(SESSION_SERVICE_DIR)/session-service $(DEPLOY_DIR)/session-service/
	@cp $(SESSION_SERVICE_DIR)/Dockerfile $(DEPLOY_DIR)/session-service/ 2>/dev/null || true
	@echo "$(GREEN)[SUCCESS]$(NC) Session Service 构建完成"

# Event Processor
event-processor: prepare-dirs
	@echo "$(GREEN)[INFO]$(NC) 构建 Event Processor..."
	@cd $(EVENT_PROCESSOR_DIR) && $(GO_BUILD_FLAGS) go build $(GO_LDFLAGS) -o event-processor .
	@cp $(EVENT_PROCESSOR_DIR)/event-processor $(DEPLOY_DIR)/event-processor/
	@cp $(EVENT_PROCESSOR_DIR)/Dockerfile $(DEPLOY_DIR)/event-processor/ 2>/dev/null || true
	@echo "$(GREEN)[SUCCESS]$(NC) Event Processor 构建完成"

# Scheduler
scheduler: prepare-dirs
	@echo "$(GREEN)[INFO]$(NC) 构建 Scheduler..."
	@cd $(SCHEDULER_DIR) && $(GO_BUILD_FLAGS) go build $(GO_LDFLAGS) -o scheduler .
	@cp $(SCHEDULER_DIR)/scheduler $(DEPLOY_DIR)/scheduler/
	@cp $(SCHEDULER_DIR)/Dockerfile $(DEPLOY_DIR)/scheduler/ 2>/dev/null || true
	@echo "$(GREEN)[SUCCESS]$(NC) Scheduler 构建完成"

# ==================== 清理编译产物 ====================
clean:
	@echo "$(YELLOW)[INFO]$(NC) 清理编译产物..."
	@rm -rf $(DEPLOY_DIR)/api-gateway
	@rm -rf $(DEPLOY_DIR)/stream-server
	@rm -rf $(DEPLOY_DIR)/frontend/dist
	@rm -rf $(DEPLOY_DIR)/frontend/Dockerfile
	@rm -rf $(DEPLOY_DIR)/agent
	@rm -rf $(DEPLOY_DIR)/auth-service
	@rm -rf $(DEPLOY_DIR)/device-service
	@rm -rf $(DEPLOY_DIR)/session-service
	@rm -rf $(DEPLOY_DIR)/event-processor
	@rm -rf $(DEPLOY_DIR)/scheduler
	@rm -f $(API_GATEWAY_DIR)/cloudphone-server 2>/dev/null || true
	@rm -f $(API_GATEWAY_DIR)/stream-server 2>/dev/null || true
	@rm -f $(AUTH_SERVICE_DIR)/auth-service 2>/dev/null || true
	@rm -f $(DEVICE_SERVICE_DIR)/device-service 2>/dev/null || true
	@rm -f $(SESSION_SERVICE_DIR)/session-service 2>/dev/null || true
	@rm -f $(EVENT_PROCESSOR_DIR)/event-processor 2>/dev/null || true
	@rm -f $(SCHEDULER_DIR)/scheduler 2>/dev/null || true
	@echo "$(GREEN)[SUCCESS]$(NC) 清理完成"

# ==================== 部署到服务器 ====================
deploy: build
	@echo "$(GREEN)[INFO]$(NC) 部署到服务器..."
	@if [ -z "$(DEPLOY_HOST)" ]; then \
		echo "$(RED)[ERROR]$(NC) 请设置 DEPLOY_HOST 环境变量"; \
		echo "例如: DEPLOY_HOST=root@111.231.192.204 make deploy"; \
		exit 1; \
	fi
	@rsync -avz --delete --exclude='.env' --exclude='node_modules' --exclude='__pycache__' --exclude='*.pyc' $(DEPLOY_DIR)/ $(DEPLOY_HOST):/opt/cloudphone/
	@echo "$(GREEN)[SUCCESS]$(NC) 部署完成！"
	@echo "SSH 登录: ssh $(DEPLOY_HOST)"
	@echo "在服务器上执行: cd /opt/cloudphone && docker-compose up -d"

# ==================== 分布式部署 ====================

deploy-infra:
	@echo "$(GREEN)[INFO]$(NC) 部署基础设施..."
	@if [ -z "$(DEPLOY_HOST)" ]; then \
		echo "$(RED)[ERROR]$(NC) 请设置 DEPLOY_HOST 环境变量"; \
		exit 1; \
	fi
	@rsync -avz --delete --exclude='.env' \
		--include='docker-compose.infra.yml' \
		--include='.env.example' \
		--include='configs/***' \
		--exclude='*' \
		$(DEPLOY_DIR)/ $(DEPLOY_HOST):/opt/cloudphone/
	@echo "$(GREEN)[SUCCESS]$(NC) 基础设施部署完成！"
	@echo "在服务器上执行: cd /opt/cloudphone && docker-compose -f docker-compose.infra.yml up -d"

deploy-api: api
	@echo "$(GREEN)[INFO]$(NC) 部署 API Gateway..."
	@if [ -z "$(DEPLOY_HOST)" ]; then \
		echo "$(RED)[ERROR]$(NC) 请设置 DEPLOY_HOST 环境变量"; \
		exit 1; \
	fi
	@rsync -avz --delete --exclude='.env' \
		--include='docker-compose.api.yml' \
		--include='api-gateway/***' \
		--include='frontend/***' \
		--include='nginx/***' \
		--include='scripts/***' \
		--include='configs/***' \
		--exclude='*' \
		$(DEPLOY_DIR)/ $(DEPLOY_HOST):/opt/cloudphone/
	@echo "$(GREEN)[INFO]$(NC) 在服务器上生成 HTTPS 证书..."
	@ssh $(DEPLOY_HOST) "bash /opt/cloudphone/scripts/generate-certs.sh $$(echo $(DEPLOY_HOST) | sed 's/.*@//')" 2>/dev/null || \
		ssh $(DEPLOY_HOST) "bash /opt/cloudphone/scripts/generate-certs.sh" 2>/dev/null || \
		echo "$(YELLOW)[WARN]$(NC) 证书生成失败，请手动执行: bash /opt/cloudphone/scripts/generate-certs.sh"
	@echo "$(GREEN)[SUCCESS]$(NC) API Gateway 部署完成！"

deploy-stream: stream
	@echo "$(GREEN)[INFO]$(NC) 部署 Stream Server..."
	@if [ -z "$(DEPLOY_HOST)" ]; then \
		echo "$(RED)[ERROR]$(NC) 请设置 DEPLOY_HOST 环境变量"; \
		exit 1; \
	fi
	@rsync -avz --delete --exclude='.env' \
		--include='docker-compose.stream.yml' \
		--include='stream-server/***' \
		--include='configs/***' \
		--exclude='*' \
		$(DEPLOY_DIR)/ $(DEPLOY_HOST):/opt/cloudphone/
	@echo "$(GREEN)[SUCCESS]$(NC) Stream Server 部署完成！"

deploy-services: build-services
	@echo "$(GREEN)[INFO]$(NC) 部署微服务..."
	@if [ -z "$(DEPLOY_HOST)" ]; then \
		echo "$(RED)[ERROR]$(NC) 请设置 DEPLOY_HOST 环境变量"; \
		exit 1; \
	fi
	@rsync -avz --delete --exclude='.env' \
		--include='docker-compose.services.yml' \
		--include='auth-service/***' \
		--include='device-service/***' \
		--include='session-service/***' \
		--include='event-processor/***' \
		--include='scheduler/***' \
		--include='configs/***' \
		--exclude='*' \
		$(DEPLOY_DIR)/ $(DEPLOY_HOST):/opt/cloudphone/
	@echo "$(GREEN)[SUCCESS]$(NC) 微服务部署完成！"
	@echo "在服务器上执行: cd /opt/cloudphone && docker-compose -f docker-compose.services.yml up -d"

deploy-agent: agent
	@echo "$(GREEN)[INFO]$(NC) 部署 Agent (集群模式)..."
	@if [ -z "$(DEPLOY_HOST)" ]; then \
		echo "$(RED)[ERROR]$(NC) 请设置 DEPLOY_HOST 环境变量"; \
		exit 1; \
	fi
	@if [ -z "$(AGENT_ID)" ]; then \
		echo "$(RED)[ERROR]$(NC) 请设置 AGENT_ID 环境变量"; \
		exit 1; \
	fi
	@rsync -avz --delete --exclude='.env' \
		--include='docker-compose.agent.yml' \
		--include='agent/***' \
		--include='configs/***' \
		--include='scripts/***' \
		--exclude='*' \
		$(DEPLOY_DIR)/ $(DEPLOY_HOST):/opt/cloudphone/
	@echo "$(GREEN)[SUCCESS]$(NC) Agent 部署完成！"
	@echo "Agent ID: $(AGENT_ID)"
	@echo ""
	@echo "启动命令:"
	@echo "  ssh $(DEPLOY_HOST)"
	@echo "  cd /opt/cloudphone"
	@echo "  # 首次部署建议先运行环境检查: bash scripts/setup-agent-host.sh --fix"
	@echo "  AGENT_ID=$(AGENT_ID) NATS_URL=nats://<NATS地址>:4222 \\"
	@echo "  docker-compose -f docker-compose.agent.yml up -d --build"

# ==================== 开发模式 ====================
dev:
	cd $(DEPLOY_DIR) && docker-compose -f docker-compose.infra.yml up -d

dev-logs:
	cd $(DEPLOY_DIR) && docker-compose logs -f

dev-down:
	cd $(DEPLOY_DIR) && docker-compose down

# ==================== 测试命令 ====================
test-api:
	@curl -s http://localhost:8080/health

test-frontend:
	@curl -s -o /dev/null -w '%{http_code}' http://localhost/

test-services:
	@echo "$(BLUE)[INFO]$(NC) 测试微服务健康状态..."
	@echo "Auth Service:     $$(curl -s http://localhost:8085/health 2>/dev/null || echo 'N/A')"
	@echo "Device Service:   $$(curl -s http://localhost:8086/health 2>/dev/null || echo 'N/A')"
	@echo "Session Service:  $$(curl -s http://localhost:8087/health 2>/dev/null || echo 'N/A')"
	@echo "Event Processor:  $$(curl -s http://localhost:8083/health 2>/dev/null || echo 'N/A')"
	@echo "Scheduler:        $$(curl -s http://localhost:8084/health 2>/dev/null || echo 'N/A')"

# ==================== 检查依赖 ====================
check-deps:
	@echo "$(BLUE)[INFO]$(NC) 检查构建依赖..."
	@command -v go >/dev/null 2>&1 || { echo "$(RED)[ERROR]$(NC) Go 未安装"; exit 1; }
	@command -v node >/dev/null 2>&1 || { echo "$(RED)[ERROR]$(NC) Node.js 未安装"; exit 1; }
	@command -v npm >/dev/null 2>&1 || { echo "$(RED)[ERROR]$(NC) npm 未安装"; exit 1; }
	@command -v docker >/dev/null 2>&1 || { echo "$(RED)[ERROR]$(NC) Docker 未安装"; exit 1; }
	@echo "$(GREEN)[OK]$(NC) 所有依赖已安装"
	@echo "Go:       $$(go version | awk '{print $$3}')"
	@echo "Node.js:  $$(node --version)"
	@echo "Docker:   $$(docker --version | awk '{print $$3}' | tr -d ',')"

# ==================== Docker 构建 ====================
docker-build-all:
	@echo "$(GREEN)[INFO]$(NC) 构建所有 Docker 镜像..."
	cd $(DEPLOY_DIR) && docker-compose build

docker-build-services:
	@echo "$(GREEN)[INFO]$(NC) 构建微服务 Docker 镜像..."
	cd $(DEPLOY_DIR) && docker-compose -f docker-compose.services.yml build

# ==================== iOS 构建 (实验性) ====================

# iOS VM Manager (需要 Apple Silicon Mac)
ios-vm-manager:
	@echo "$(GREEN)[INFO]$(NC) 构建 iOS VM Manager..."
	@if [ "$$(uname -m)" != "arm64" ]; then \
		echo "$(YELLOW)[WARN]$(NC) iOS VM Manager 需要 Apple Silicon Mac"; \
	fi
	@if [ "$$(uname)" != "Darwin" ]; then \
		echo "$(YELLOW)[WARN]$(NC) iOS VM Manager 只能在 macOS 上构建"; \
	fi
	@cd $(IOS_VM_MANAGER_DIR) && swift build -c release
	@mkdir -p $(DEPLOY_DIR)/ios-vm-manager
	@cp $(IOS_VM_MANAGER_DIR)/.build/release/ios-vm-manager $(DEPLOY_DIR)/ios-vm-manager/ 2>/dev/null || true
	@echo "$(GREEN)[SUCCESS]$(NC) iOS VM Manager 构建完成"

# iOS Agent
ios-agent:
	@echo "$(GREEN)[INFO]$(NC) 构建 iOS Agent..."
	@mkdir -p $(DEPLOY_DIR)/ios-agent
	@cp -r $(AGENT_DIR)/ios $(DEPLOY_DIR)/ios-agent/
	@rm -rf $(DEPLOY_DIR)/ios-agent/__pycache__ $(DEPLOY_DIR)/ios-agent/*/__pycache__ 2>/dev/null || true
	@echo "$(GREEN)[SUCCESS]$(NC) iOS Agent 构建完成"

# ==================== 证书管理 ====================
generate-certs:
	@echo "$(GREEN)[INFO]$(NC) 生成 HTTPS 自签名证书..."
	@if [ -n "$(SERVER_IP)" ]; then \
		bash $(DEPLOY_DIR)/scripts/generate-certs.sh $(SERVER_IP); \
	else \
		bash $(DEPLOY_DIR)/scripts/generate-certs.sh; \
	fi
