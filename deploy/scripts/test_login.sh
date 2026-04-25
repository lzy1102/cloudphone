#!/bin/bash
TOKEN=$(curl -s -X POST http://localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' -d '{"email":"admin@cloudphone.local","password":"Admin@123"}' | python3 -c 'import sys,json; d=json.load(sys.stdin); print(d.get("data",{}).get("access_token",""))')

echo "=== List Devices (raw first 1000 chars) ==="
curl -s "http://localhost:8080/api/v1/devices?page=1&page_size=5" -H "Authorization: Bearer $TOKEN" | head -c 1000
echo ""
