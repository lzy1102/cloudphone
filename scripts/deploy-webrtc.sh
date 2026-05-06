#!/bin/bash
# WebRTC 功能部署脚本
# 使用方法: ./deploy-webrtc.sh

set -e

SERVER="111.231.192.204"
SERVER_USER="root"
SERVER_PASS="Shenlan@123"
DEPLOY_DIR="/opt/cloudphone"

echo "=== Cloud Phone WebRTC 部署 ==="
echo "目标服务器: $SERVER"
echo "部署目录: $DEPLOY_DIR"
echo ""

# 检查服务器连接
echo "检查服务器连接..."
if ! ping -c 1 -W 3 $SERVER > /dev/null 2>&1; then
    echo "错误: 无法连接到服务器 $SERVER"
    echo "请检查网络连接或 VPN"
    exit 1
fi

# 同步前端
echo "同步前端文件..."
rsync -avz --delete \
    --exclude='node_modules' \
    --exclude='.git' \
    --exclude='*.log' \
    /mnt/d/project/android/cloudphone/frontend/dist/ \
    $SERVER_USER@$SERVER:$DEPLOY_DIR/frontend/dist/

# 同步 Agent
echo "同步 Agent 文件..."
rsync -avz --delete \
    --exclude='__pycache__' \
    --exclude='*.pyc' \
    --exclude='.git' \
    --exclude='*.log' \
    /mnt/d/project/android/cloudphone/agent/ \
    $SERVER_USER@$SERVER:$DEPLOY_DIR/agent/

# 同步 Stream Server
echo "同步 Stream Server..."
rsync -avz \
    /mnt/d/project/android/cloudphone/api-gateway/bin/stream-server \
    $SERVER_USER@$SERVER:$DEPLOY_DIR/api-gateway/bin/

# 同步配置文件
echo "同步配置文件..."
rsync -avz \
    /mnt/d/project/android/cloudphone/deploy/ \
    $SERVER_USER@$SERVER:$DEPLOY_DIR/deploy/

echo ""
echo "=== 在服务器上执行部署 ==="

# 在服务器上执行部署命令
ssh $SERVER_USER@$SERVER << 'ENDSSH'
cd /opt/cloudphone

echo "停止现有服务..."
docker-compose -f deploy/docker-compose.api.yml down --remove-orphans 2>/dev/null || true

echo "重新构建并启动服务..."
docker-compose -f deploy/docker-compose.api.yml up -d --build

echo "等待服务启动..."
sleep 10

echo "检查服务状态..."
docker-compose -f deploy/docker-compose.api.yml ps

echo ""
echo "=== 部署完成 ==="
echo "前端: http://111.231.192.204"
echo "API: http://111.231.192.204:8080"
echo "Stream: http://111.231.192.204:8081"

ENDSSH

echo ""
echo "部署完成!"
