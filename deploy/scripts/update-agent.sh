#!/bin/bash
# 更新 Agent 服务到服务器
# 用法: ./update-agent.sh [server_host]

set -e

SERVER_HOST="${1:-111.231.192.204}"
SERVER_USER="root"
DEPLOY_DIR="/opt/cloudphone"
AGENT_DIR="agent"

echo "Updating Agent service to server: $SERVER_HOST"

# 同步代码到服务器
echo "Syncing agent code..."
rsync -avz --delete \
    --exclude '*.pyc' \
    --exclude '__pycache__' \
    --exclude '.git' \
    --exclude 'tests' \
    --exclude '*.log' \
    ../agent/ ${SERVER_USER}@${SERVER_HOST}:${DEPLOY_DIR}/${AGENT_DIR}/

# 重新构建并重启服务
echo "Rebuilding and restarting agent service..."
ssh ${SERVER_USER}@${SERVER_HOST} << 'REMOTE_EOF'
cd ${DEPLOY_DIR}

# 重新构建镜像
docker-compose -f docker-compose.agent.yml build agent

# 重启服务
docker-compose -f docker-compose.agent.yml up -d agent

# 等待服务启动
sleep 5

# 检查服务状态
docker-compose -f docker-compose.agent.yml ps agent

# 查看日志
echo "Service logs:"
docker-compose -f docker-compose.agent.yml logs --tail=50 agent

REMOTE_EOF

echo "Agent update complete!"
