#!/usr/bin/env python3
import secrets
import string

# Avoid URI-conflicting chars: @ # : / ? % & = + [ ] 
safe_chars = string.ascii_letters + string.digits + '!$*^~_-.'

def gen(n):
    while True:
        pwd = ''.join(secrets.choice(safe_chars) for _ in range(n))
        if any(c.isdigit() for c in pwd) and any(c.isupper() for c in pwd) and any(c.islower() for c in pwd):
            return pwd

print(f'MONGO_PASS={gen(24)}')
print(f'REDIS_PASS={gen(24)}')
print(f'NATS_PASS={gen(24)}')
print(f'MINIO_PASS={gen(24)}')
print(f'JWT_SECRET={gen(48)}')
print(f'ADMIN_PASS={gen(20)}')
print(f'TRIAL_PASS={gen(20)}')
