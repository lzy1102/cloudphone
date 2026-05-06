# Test script to create a device
$body = @{email="admin@cloudphone.local"; password="Admin@123"} | ConvertTo-Json -Compress
$response = Invoke-RestMethod -Uri "http://111.231.192.204:8080/api/v1/auth/login" -Method POST -ContentType "application/json" -Body $body
$token = $response.data.access_token
Write-Host "Token: $($token.Substring(0, 30))..."

# Create device
$deviceBody = @{
    name = "test-device-$(Get-Random -Maximum 9999)"
    android_version = "12.0.0"
    resolution = "720x1280"
    dpi = 320
    agent_id = "agent-001"
} | ConvertTo-Json -Compress

Write-Host "Creating device..."
$createResponse = Invoke-RestMethod -Uri "http://111.231.192.204:8080/api/v1/devices" -Method POST -Headers @{Authorization="Bearer $token"} -ContentType "application/json" -Body $deviceBody
Write-Host ($createResponse | ConvertTo-Json -Depth 3)
