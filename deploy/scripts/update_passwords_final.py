#!/usr/bin/env python3
import secrets
import string
import shutil
from datetime import datetime

ENV_FILE = '/opt/cloudphone/.env'

chars = string.ascii_letters + string.digits

def gen(n):
    while True:
        pwd = ''.join(secrets.choice(chars) for _ in range(n))
        if any(c.isdigit() for c in pwd) and any(c.isupper() for c in pwd) and any(c.islower() for c in pwd):
            return pwd

NEW_MONGO_PASS = gen(24)
NEW_REDIS_PASS = gen(24)
NEW_NATS_PASS = gen(24)
NEW_MINIO_PASS = gen(24)
NEW_JWT_SECRET = gen(48)
NEW_ADMIN_PASS = gen(20)
NEW_TRIAL_PASS = gen(20)

print(f'MONGO_PASS={NEW_MONGO_PASS}')
print(f'REDIS_PASS={NEW_REDIS_PASS}')
print(f'NATS_PASS={NEW_NATS_PASS}')
print(f'MINIO_PASS={NEW_MINIO_PASS}')
print(f'JWT_SECRET={NEW_JWT_SECRET}')
print(f'ADMIN_PASS={NEW_ADMIN_PASS}')
print(f'TRIAL_PASS={NEW_TRIAL_PASS}')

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

print('=== .env updated ===')

# Update MongoDB admin password
import subprocess

# First try with current password
result = subprocess.run(
    ['docker', 'exec', 'mongodb', 'mongo', '-u', 'admin', '-p', NEW_MONGO_PASS,
     '--authenticationDatabase', 'admin', 'admin', '--eval',
     f'db.changeUserPassword("admin", "{NEW_MONGO_PASS}")', '--quiet'],
    capture_output=True, text=True
)

if result.returncode != 0:
    # Try with previous passwords
    for old_pass in ['*yX7rt78S2m7rzsxw4E#MYA#', 'cloudphone123']:
        result = subprocess.run(
            ['docker', 'exec', 'mongodb', 'mongo', '-u', 'admin', '-p', old_pass,
             '--authenticationDatabase', 'admin', 'admin', '--eval',
             f'db.changeUserPassword("admin", "{NEW_MONGO_PASS}")', '--quiet'],
            capture_output=True, text=True
        )
        if result.returncode == 0:
            print(f'MongoDB admin password updated (authenticated with old pass)')
            break
    else:
        print('WARNING: Could not update MongoDB admin password')
else:
    print('MongoDB admin password updated')

# Update user passwords in MongoDB (plaintext)
for email, pwd in [('admin@cloudphone.local', NEW_ADMIN_PASS), ('trial@cloudphone.local', NEW_TRIAL_PASS)]:
    subprocess.run(
        ['docker', 'exec', 'mongodb', 'mongo', '-u', 'admin', '-p', NEW_MONGO_PASS,
         '--authenticationDatabase', 'admin', 'cloudphone', '--eval',
         f'db.users.updateOne({{email:"{email}"}}, {{$set:{{password:"{pwd}"}}}})', '--quiet'],
        capture_output=True, text=True
    )
    print(f'Updated password for {email}')

print()
print('=== ALL PASSWORDS ===')
print(f'MongoDB:   {NEW_MONGO_PASS}')
print(f'Redis:     {NEW_REDIS_PASS}')
print(f'NATS:      {NEW_NATS_PASS}')
print(f'MinIO:     {NEW_MINIO_PASS}')
print(f'JWT:       {NEW_JWT_SECRET}')
print(f'Admin用户: {NEW_ADMIN_PASS}')
print(f'Trial用户: {NEW_TRIAL_PASS}')
