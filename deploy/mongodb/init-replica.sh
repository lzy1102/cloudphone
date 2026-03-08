#!/bin/bash
# MongoDB 副本集自动初始化脚本

set -e

HOST="${MONGO_HOST:-mongodb}"
PORT="${MONGO_PORT:-27017}"
REPLICA_SET="${REPLICA_SET:-rs0}"

echo "Waiting for MongoDB to be ready..."
until mongo --host "$HOST" --port "$PORT" --eval "db.adminCommand('ping')" > /dev/null 2>&1; do
  echo "MongoDB not ready yet, waiting..."
  sleep 2
done

echo "MongoDB is ready, checking replica set status..."

# 检查副本集是否已初始化
STATUS=$(mongo --host "$HOST" --port "$PORT" --quiet --eval "rs.status().ok" 2>/dev/null || echo "0")

if [ "$STATUS" = "1" ]; then
  echo "Replica set already initialized"
else
  echo "Initializing replica set..."
  mongo --host "$HOST" --port "$PORT" --eval "
    rs.initiate({
      _id: '$REPLICA_SET',
      members: [{ _id: 0, host: '$HOST:$PORT' }]
    })
  "

  echo "Waiting for replica set to elect PRIMARY..."
  sleep 5

  # 等待成为 PRIMARY
  for i in $(seq 1 30); do
    STATE=$(mongo --host "$HOST" --port "$PORT" --quiet --eval "rs.status().members[0].stateStr" 2>/dev/null || echo "")
    if [ "$STATE" = "PRIMARY" ]; then
      echo "Replica set initialized successfully, node is PRIMARY"
      exit 0
    fi
    echo "Waiting for PRIMARY election... (current: $STATE)"
    sleep 2
  done

  echo "Warning: Replica set initialized but PRIMARY election may still be in progress"
fi

exit 0
