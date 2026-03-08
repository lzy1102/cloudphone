#!/bin/bash

# 云手机系统备份脚本

set -e

# 颜色定义
GREEN='\033[0;32m'
NC='\033[0m'

BACKUP_DIR="./backups"
DATE=$(date +%Y%m%d_%H%M%S)
BACKUP_FILE="cloudphone_backup_${DATE}.tar.gz"

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

cd "$(dirname "$0")/.."

mkdir -p $BACKUP_DIR

log_info "开始备份数据..."

# 备份 MongoDB
log_info "备份 MongoDB..."
docker exec cloudphone-mongodb mongodump \
    --username=admin \
    --password=cloudphone123 \
    --authenticationDatabase=admin \
    --db=cloudphone \
    --out=/tmp/backup

docker cp cloudphone-mongodb:/tmp/backup ./mongodb_backup

# 备份 Redis
log_info "备份 Redis..."
docker exec cloudphone-redis redis-cli -a cloudphone123 BGSAVE
sleep 2
docker cp cloudphone-redis:/data/dump.rdb ./redis_backup.rdb

# 备份 MinIO
log_info "备份 MinIO..."
mkdir -p ./minio_backup
docker exec cloudphone-minio mc mirror local ./backup 2>/dev/null || true

# 打包备份
log_info "打包备份文件..."
tar -czf "${BACKUP_DIR}/${BACKUP_FILE}" \
    ./mongodb_backup \
    ./redis_backup.rdb \
    ./minio_backup

# 清理临时文件
rm -rf ./mongodb_backup ./redis_backup.rdb ./minio_backup

log_info "备份完成: ${BACKUP_DIR}/${BACKUP_FILE}"

# 清理旧备份 (保留最近7天)
find $BACKUP_DIR -name "*.tar.gz" -mtime +7 -delete
log_info "已清理7天前的备份文件"
