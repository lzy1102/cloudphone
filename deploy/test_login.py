import urllib.request, json
data = json.dumps({"email": "admin@cloudphone.local", "password": "LrmVU1MAt30HIR6WXL20"}).encode()
req = urllib.request.Request("http://127.0.0.1:8080/api/v1/auth/login", data=data, headers={"Content-Type": "application/json"})
try:
    resp = urllib.request.urlopen(req)
    print(resp.read().decode())
except Exception as e:
    print(f"Error: {e}")
