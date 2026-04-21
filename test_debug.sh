#!/bin/bash
LOGIN=$(curl -s http://localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' -d '{"email":"admin@cloudphone.local","password":"Admin@123"}')
TOKEN=$(echo $LOGIN | python3 -c 'import sys,json; print(json.load(sys.stdin)["data"]["access_token"])')

echo "=== GET /scripts ==="
curl -s -w "\nHTTP_CODE:%{http_code}" http://localhost:8080/api/v1/scripts -H "Authorization: Bearer $TOKEN"

echo ""
echo "=== GET /automation/tasks ==="
curl -s -w "\nHTTP_CODE:%{http_code}" http://localhost:8080/api/v1/automation/tasks -H "Authorization: Bearer $TOKEN"

echo ""
echo "=== GET /automation/schedules ==="
curl -s -w "\nHTTP_CODE:%{http_code}" http://localhost:8080/api/v1/automation/schedules -H "Authorization: Bearer $TOKEN"
