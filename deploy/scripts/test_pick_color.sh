#!/bin/bash
TOKEN=$(curl -s -X POST http://localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' -d '{"email":"user@cloudphone.local","password":"User@123"}' | python3 -c 'import sys,json; d=json.load(sys.stdin); print(d.get("data",{}).get("access_token",""))')
echo "Token: ${TOKEN:0:30}..."

DEVICE_ID="69ead9a9e08f354351bfddf6"
echo "Using device: $DEVICE_ID"

echo "=== Test pick-color ==="
curl -s -X POST "http://localhost:8080/api/v1/devices/$DEVICE_ID/pick-color" -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"x":100,"y":200}' | python3 -m json.tool

echo "=== Test find-multi-color ==="
curl -s -X POST "http://localhost:8080/api/v1/devices/$DEVICE_ID/find-multi-color" -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"first_color":"ffffff","offset_colors":"10|0|ffffff","threshold":0.8,"color_tolerance":20}' | python3 -m json.tool
