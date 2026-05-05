#!/usr/bin/env python3
import os
import shutil
from datetime import datetime

ENV_FILE = '/opt/cloudphone/.env'

backup = f'{ENV_FILE}.backup.{datetime.now().strftime("%Y%m%d%H%M%S")}'
shutil.copy2(ENV_FILE, backup)
print(f'Backup: {backup}')

replacements = {
    'MONGO_PASSWORD': '*yX7rt78S2m7rzsxw4E#MYA#',
    'REDIS_PASSWORD': 'Fb%bVWpcJlb2A*RjVL@&Q4pg',
    'NATS_PASSWORD': 'qR#fN4SmZWSv#b9@8cMBJ%X6',
    'MINIO_ROOT_PASSWORD': 'yTpgb4Qm3V4#@VSMpnS7!XsF',
    'JWT_SECRET': 'rE0X7*1I7vnfP#%1SdhG4GMoMwuIDppoHB#T1Uu0PH7U@T@O',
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
            new_lines.append(f'NATS_URL=nats://admin:{replacements["NATS_PASSWORD"]}@nats:4222\n')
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
