#!/usr/bin/env python3
import bcrypt
import shutil
from datetime import datetime

ENV_FILE = '/opt/cloudphone/.env'

NEW_MONGO_PASS = 'Bqq_vTA67S1SftHVoWvMkef_'
NEW_REDIS_PASS = 'umDRG.bY0lLHTKnihb6x4kWw'
NEW_NATS_PASS = 'Raa.4PPsQF$kcPH6*JAgJG_q'
NEW_MINIO_PASS = 'kjNU2gbA6Wqkkl5.zwxRL8O!'
NEW_JWT_SECRET = 'EN764m9tw7ZKFn6zUCIiauGNIH!yNtM7U!ugpynQBe6z^TZp'
NEW_ADMIN_PASS = 'LrmVU1MAt30HIR.6WX-L'
NEW_TRIAL_PASS = 'iOOG8G^VAo2mkFAPHow7'

# Generate bcrypt hashes
admin_hash = bcrypt.hashpw(NEW_ADMIN_PASS.encode(), bcrypt.gensalt(10)).decode()
trial_hash = bcrypt.hashpw(NEW_TRIAL_PASS.encode(), bcrypt.gensalt(10)).decode()

print(f'ADMIN_HASH={admin_hash}')
print(f'TRIAL_HASH={trial_hash}')

# Update .env
backup = f'{ENV_FILE}.backup.{datetime.now().strftime("%Y%m%d%H%M%S")}'
shutil.copy2(ENV_FILE, backup)
print(f'Backup: {backup}')

replacements = {
    'MONGO_PASSWORD': NEW_MONGO_PASS,
    'REDIS_PASSWORD': NEW_REDIS_PASS,
    'NATS_PASSWORD': NEW_NATS_PASS,
    'MINIO_ROOT_PASSWORD': NEW_MINIO_PASS,
    'JWT_SECRET': NEW_JWT_SECRET,
}

with open(ENV_FILE, 'r') as f:
    lines = f.readlines()

new_lines = []
for line in lines:
    stripped = line.strip()
    updated = False
    for key, val in replacements.items():
        if stripped.startswith(f'{key}='):
            new_lines.append(f'{key}={val}\n')
            updated = True
            break
    if not updated:
        if stripped.startswith('NATS_URL='):
            new_lines.append(f'NATS_URL=nats://admin:{NEW_NATS_PASS}@nats:4222\n')
            updated = True
        else:
            new_lines.append(line)

with open(ENV_FILE, 'w') as f:
    f.writelines(new_lines)

print('=== Updated .env ===')
with open(ENV_FILE, 'r') as f:
    for line in f:
        if any(k in line for k in ['MONGO_PASSWORD', 'REDIS_PASSWORD', 'NATS_PASSWORD', 'NATS_URL=', 'MINIO_ROOT_PASSWORD', 'JWT_SECRET']):
            print(line.rstrip())

# Output password summary
print()
print('=== Password Summary ===')
print(f'MongoDB admin: {NEW_MONGO_PASS}')
print(f'Redis: {NEW_REDIS_PASS}')
print(f'NATS: {NEW_NATS_PASS}')
print(f'MinIO: {NEW_MINIO_PASS}')
print(f'JWT: {NEW_JWT_SECRET}')
print(f'App admin: {NEW_ADMIN_PASS}')
print(f'App trial: {NEW_TRIAL_PASS}')
