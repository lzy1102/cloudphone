#!/bin/bash
echo "=== Docker compose files ==="
ls -la /opt/cloudphone/docker-compose*.yml 2>/dev/null || echo "No compose files"
echo ""
echo "=== Container origins ==="
for c in mongodb redis nats minio api agent-001 web stream event scheduler; do
  echo "--- $c ---"
  docker inspect $c --format '{{index .Config.Labels "com.docker.compose.project.working_dir"}}' 2>/dev/null || echo "not compose"
done
