#!/usr/bin/env python3
import bcrypt

admin_pass = 'hP6!EMRf!Gf88eQzFv5T'
trial_pass = '46s6HzH!elKmm4FvkHij'

admin_hash = bcrypt.hashpw(admin_pass.encode(), bcrypt.gensalt(10)).decode()
trial_hash = bcrypt.hashpw(trial_pass.encode(), bcrypt.gensalt(10)).decode()

print(f'ADMIN_HASH={admin_hash}')
print(f'TRIAL_HASH={trial_hash}')
