#!/usr/bin/env python3
import requests
import json

# Login
login_resp = requests.post(
    "http://111.231.192.204:8080/api/v1/auth/login",
    json={"email": "admin@cloudphone.local", "password": "Admin@123"}
)
token = login_resp.json()["data"]["access_token"]
print(f"Token: {token[:30]}...")

# Create device
import random
device_name = f"test-device-{random.randint(1000, 9999)}"
create_resp = requests.post(
    "http://111.231.192.204:8080/api/v1/devices",
    headers={"Authorization": f"Bearer {token}"},
    json={
        "name": device_name,
        "android_version": "12.0.0",
        "resolution": "720x1280",
        "dpi": 320,
        "agent_id": "agent-001"
    }
)
print(f"\nCreate response: {json.dumps(create_resp.json(), indent=2)}")

if create_resp.json().get("code") == 0:
    device_id = create_resp.json()["data"]["device_id"]
    print(f"\nDevice created: {device_id}")
    
    # Start device
    print(f"\nStarting device {device_id}...")
    start_resp = requests.post(
        f"http://111.231.192.204:8080/api/v1/devices/{device_id}/start",
        headers={"Authorization": f"Bearer {token}"}
    )
    print(f"Start response: {json.dumps(start_resp.json(), indent=2)}")
    
    # Check container status
    import time
    time.sleep(3)
    print(f"\nChecking container status...")
    import subprocess
    result = subprocess.run(
        ["ssh", "root@111.231.192.204", "docker", "ps", "--filter", f"name=cloudphone-{device_id}", "--format", "{{.Names}}\t{{.Status}}\t{{.Ports}}"],
        capture_output=True, text=True
    )
    print(f"Container status: {result.stdout.strip()}")
