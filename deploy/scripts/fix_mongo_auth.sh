#!/bin/bash
set -e

NEW_MONGO_PASS='kSdjgowp5Tx8XLscCdzTTFsd'

echo "=== Stopping MongoDB ==="
cd /opt/cloudphone
docker compose -f docker-compose.infra.yml stop mongodb

echo "=== Starting MongoDB without auth ==="
docker run --rm -d --name mongo-temp \
  -v cloudphone_mongodb_data:/data/db \
  mongo:4.4 \
  mongod --noauth --bind_ip_all

echo "=== Waiting for MongoDB to start ==="
sleep 5

echo "=== Updating admin password ==="
docker exec mongo-temp mongo admin --eval "
  db.auth('admin', 'cloudphone123');
  db.changeUserPassword('admin', '${NEW_MONGO_PASS}');
  print('Password updated');
" --quiet 2>/dev/null || docker exec mongo-temp mongo admin --eval "
  var u = db.getUser('admin');
  if (u) {
    db.changeUserPassword('admin', '${NEW_MONGO_PASS}');
    print('Password updated');
  } else {
    db.createUser({
      user: 'admin',
      pwd: '${NEW_MONGO_PASS}',
      roles: [{role: 'root', db: 'admin'}]
    });
    print('Admin user recreated');
  }
" --quiet

echo "=== Verifying new password ==="
docker exec mongo-temp mongo -u admin -p "${NEW_MONGO_PASS}" --authenticationDatabase admin admin --eval "db.runCommand({ping:1})" --quiet

echo "=== Stopping temp MongoDB ==="
docker stop mongo-temp

echo "=== Starting MongoDB normally ==="
docker compose -f docker-compose.infra.yml start mongodb

echo "=== Done ==="
