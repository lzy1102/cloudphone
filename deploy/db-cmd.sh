#!/bin/bash
# MongoDB 快捷命令脚本
# 用法: ./db-cmd.sh <命令>
# 示例:
#   ./db-cmd.sh users        - 查看所有用户
#   ./db-cmd.sh devices      - 查看所有设备
#   ./db-cmd.sh user admin   - 查看指定用户详情
#   ./db-cmd.sh device 001   - 查看指定设备详情
#   ./db-cmd.sh stats        - 数据库统计
#   ./db-cmd.sh shell        - 进入交互式 shell

MONGO_USER="admin"
MONGO_PASS="cloudphone123"
MONGO_AUTH_DB="admin"
DB_NAME="cloudphone"

CMD="$1"
ARG="$2"

case "$CMD" in
  users|userlist)
    echo "=== 用户列表 ==="
    docker exec mongodb mongo -u "$MONGO_USER" -p "$MONGO_PASS" --authenticationDatabase "$MONGO_AUTH_DB" "$DB_NAME" --eval 'db.users.find({}, {username:1, role:1, email:1, _id:0}).forEach(function(u){print(u.username + " | " + u.role + " | " + u.email)})'
    ;;
  devices|devicelist)
    echo "=== 设备列表 ==="
    docker exec mongodb mongo -u "$MONGO_USER" -p "$MONGO_PASS" --authenticationDatabase "$MONGO_AUTH_DB" "$DB_NAME" --eval 'db.devices.find({}, {name:1, device_id:1, status:1, _id:0}).forEach(function(d){print((d.name||d.device_id) + " | " + (d.status||"N/A"))})'
    ;;
  user)
    if [ -z "$ARG" ]; then
      echo "用法: ./db-cmd.sh user <用户名>"
      exit 1
    fi
    echo "=== 用户详情: $ARG ==="
    docker exec mongodb mongo -u "$MONGO_USER" -p "$MONGO_PASS" --authenticationDatabase "$MONGO_AUTH_DB" "$DB_NAME" --eval "db.users.findOne({username: '$ARG'}, {password:0})"
    ;;
  device)
    if [ -z "$ARG" ]; then
      echo "用法: ./db-cmd.sh device <设备ID或名称>"
      exit 1
    fi
    echo "=== 设备详情: $ARG ==="
    docker exec mongodb mongo -u "$MONGO_USER" -p "$MONGO_PASS" --authenticationDatabase "$MONGO_AUTH_DB" "$DB_NAME" --eval "db.devices.findOne({\$or:[{device_id:'$ARG'},{name:'$ARG'}]})"
    ;;
  stats|status)
    echo "=== 数据库统计 ==="
    docker exec mongodb mongo -u "$MONGO_USER" -p "$MONGO_PASS" --authenticationDatabase "$MONGO_AUTH_DB" "$DB_NAME" --eval 'print("用户: " + db.users.count()); print("设备: " + db.devices.count()); print("文件: " + (db.file_library ? db.file_library.count() : 0))'
    ;;
  query)
    echo "=== 执行快速查询 ==="
    docker exec mongodb mongo -u "$MONGO_USER" -p "$MONGO_PASS" --authenticationDatabase "$MONGO_AUTH_DB" "$DB_NAME" /tmp/db-query.js
    ;;
  shell|mongo)
    echo "=== 进入 MongoDB Shell ==="
    docker exec -it mongodb mongo -u "$MONGO_USER" -p "$MONGO_PASS" --authenticationDatabase "$MONGO_AUTH_DB" "$DB_NAME"
    ;;
  *)
    echo "CloudPhone MongoDB 快捷命令"
    echo ""
    echo "用法: ./db-cmd.sh <命令> [参数]"
    echo ""
    echo "命令:"
    echo "  users              查看所有用户"
    echo "  devices            查看所有设备"
    echo "  user <用户名>       查看指定用户详情"
    echo "  device <设备ID>     查看指定设备详情"
    echo "  stats              数据库统计"
    echo "  query              执行快速查询脚本"
    echo "  shell              进入交互式 MongoDB Shell"
    echo ""
    ;;
esac
