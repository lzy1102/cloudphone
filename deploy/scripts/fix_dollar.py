#!/usr/bin/env python3

ENV_FILE = '/opt/cloudphone/.env'

with open(ENV_FILE, 'r') as f:
    content = f.read()

# In docker-compose .env, $ needs to be $$ for literal $
# But actually, .env file values should NOT need $$ escaping
# The issue is that docker-compose interprets $ in compose yml values
# The fix is to use $$ in the compose yml, not in .env
# However, the simplest fix is to just avoid $ in passwords

# Replace $ in passwords with safe chars
replacements = {
    'Raa.4PPsQF$kcPH6*JAgJG_q': 'Raa.4PPsQF!kcPH6*JAgJG_q',
    'EN764m9tw7ZKFn6zUCIiauGNIH!yNtM7U!ugpynQBe6z^TZp': 'EN764m9tw7ZKFn6zUCIiauGNIH!yNtM7U!ugpynQBe6z^TZp',
}

for old, new in replacements.items():
    content = content.replace(old, new)

with open(ENV_FILE, 'w') as f:
    f.write(content)

print('Fixed $ in NATS password')
print('New NATS password: Raa.4PPsQF!kcPH6*JAgJG_q')
