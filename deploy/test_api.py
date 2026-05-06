import urllib.request, json

base = "http://127.0.0.1:8080/api/v1"

data = json.dumps({"email": "admin@cloudphone.local", "password": "LrmVU1MAt30HIR6WXL20"}).encode()
req = urllib.request.Request(f"{base}/auth/login", data=data, headers={"Content-Type": "application/json"})
resp = urllib.request.urlopen(req)
result = json.loads(resp.read().decode())
token = result["data"]["access_token"]

req2 = urllib.request.Request(f"{base}/apps/categories", headers={"Authorization": f"Bearer {token}"})
resp2 = urllib.request.urlopen(req2)
print(resp2.read().decode())

req3 = urllib.request.Request(f"{base}/devices", headers={"Authorization": f"Bearer {token}"})
resp3 = urllib.request.urlopen(req3)
print(resp3.read().decode()[:200])
