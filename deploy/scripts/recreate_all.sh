#!/bin/bash
set -e

cd /opt/cloudphone

echo "=== Step 1: Recreate infrastructure services (MongoDB, Redis, NATS, MinIO) ==="
docker compose -f docker-compose.infra.yml up -d --force-recreate

echo ""
echo "=== Step 2: Wait for infrastructure to be healthy ==="
sleep 15

echo ""
echo "=== Step 3: Recreate API services ==="
docker compose -f docker-compose.api.yml up -d --force-recreate

echo ""
echo "=== Step 4: Wait for API services ==="
sleep 10

echo ""
echo "=== Step 5: Recreate Agent ==="
docker compose -f docker-compose.agent.yml up -d --force-recreate

echo ""
echo "=== Step 6: Wait for Agent ==="
sleep 10

echo ""
echo "=== Step 7: Check all services ==="
docker ps --format "table {{.Names}}\t{{.Status}}\t{{.Ports}}" 2>/dev/null || docker ps --format "{{.Names}}\t{{.Status}}"

echo ""
echo "=== Done ==="
