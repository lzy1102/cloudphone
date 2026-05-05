#!/usr/bin/env python3
import re

# Update docker-compose.infra.yml - expose MongoDB port
infra_file = '/opt/cloudphone/docker-compose.infra.yml'
with open(infra_file, 'r') as f:
    content = f.read()

# Uncomment MongoDB port mapping
content = content.replace(
    '    # ports:\n    #   - "${MONGO_PORT:-27017}:27017"  # 生产环境不对外暴露',
    '    ports:\n      - "${MONGO_PORT:-27017}:27017"  # 对外暴露，方便操作'
)

# Also update MINIO_ROOT_PASSWORD reference in minio section
content = content.replace(
    'MINIO_ROOT_PASSWORD: ${MINIO_PASSWORD:-cloudphone123}',
    'MINIO_ROOT_PASSWORD: ${MINIO_ROOT_PASSWORD:-cloudphone123}'
)

with open(infra_file, 'w') as f:
    f.write(content)

print('Updated docker-compose.infra.yml')
print('- MongoDB port exposed (27017)')
print('- MinIO password env var aligned with .env')

# Update docker-compose.api.yml - fix MINIO env vars
api_file = '/opt/cloudphone/docker-compose.api.yml'
with open(api_file, 'r') as f:
    content = f.read()

# Fix MINIO_ACCESS_KEY to use MINIO_ROOT_USER
content = content.replace(
    'MINIO_ACCESS_KEY=${MINIO_ROOT_USER:-admin}',
    'MINIO_ACCESS_KEY=${MINIO_ROOT_USER:-minioadmin}'
)

# Fix MINIO_SECRET_KEY to use MINIO_ROOT_PASSWORD
content = content.replace(
    'MINIO_SECRET_KEY=${MINIO_ROOT_PASSWORD:-cloudphone123}',
    'MINIO_SECRET_KEY=${MINIO_ROOT_PASSWORD:-cloudphone123}'
)

with open(api_file, 'w') as f:
    f.write(content)

print('Updated docker-compose.api.yml')
print('- MinIO credentials aligned with .env')
