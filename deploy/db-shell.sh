#!/bin/bash
# MongoDB 数据库交互式 Shell 脚本
# 用法: ./db-shell.sh [数据库名]
# 默认连接 cloudphone 数据库

DB_NAME="${1:-cloudphone}"
MONGO_USER="admin"
MONGO_PASS="cloudphone123"
MONGO_AUTH_DB="admin"

echo "========================================"
echo "  CloudPhone MongoDB Shell"
echo "========================================"
echo "数据库: $DB_NAME"
echo "用户: $MONGO_USER"
echo ""
echo "常用命令:"
echo "  show collections          - 查看所有集合"
echo "  db.users.find()           - 查看所有用户"
echo "  db.devices.find()         - 查看所有设备"
echo "  db.users.count()          - 统计用户数量"
echo "  db.devices.count()        - 统计设备数量"
echo "  db.users.findOne({username: \"admin\"})  - 查找指定用户"
echo "  db.dropDatabase()         - 删除当前数据库 (危险!)"
echo ""
echo "按 Ctrl+D 或输入 exit 退出"
echo "========================================"
echo ""

docker exec -it mongodb mongo \
  -u "$MONGO_USER" \
  -p "$MONGO_PASS" \
  --authenticationDatabase "$MONGO_AUTH_DB" \
  "$DB_NAME"
