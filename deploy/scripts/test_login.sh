#!/bin/sh
echo "Testing login with plaintext password..."
wget -qO- --post-data='{"email":"admin@cloudphone.local","password":"LrmVU1MAt30HIR6WXL20"}' --header='Content-Type: application/json' http://api:8080/api/v1/auth/login 2>&1 || \
wget -qO- --post-data='{"email":"admin@cloudphone.local","password":"LrmVU1MAt30HIR6WXL20"}' --header='Content-Type: application/json' http://localhost:8080/api/v1/auth/login 2>&1
