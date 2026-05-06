# Test script to start a device
$body = @{email="admin@cloudphone.local"; password="Admin@123"} | ConvertTo-Json -Compress
$response = Invoke-RestMethod -Uri "http://111.231.192.204:8080/api/v1/auth/login" -Method POST -ContentType "application/json" -Body $body
$token = $response.data.access_token

$deviceId = "D69DB99AD"
Write-Host "Starting device $deviceId..."
$startResponse = Invoke-RestMethod -Uri "http://111.231.192.204:8080/api/v1/devices/$deviceId/start" -Method POST -Headers @{Authorization="Bearer $token"}
Write-Host ($startResponse | ConvertTo-Json -Depth 3)

# Wait and check status
Start-Sleep -Seconds 5
Write-Host "Checking device status..."
$statusResponse = Invoke-RestMethod -Uri "http://111.231.192.204:8080/api/v1/devices/$deviceId" -Headers @{Authorization="Bearer $token"}
Write-Host "Status: $($statusResponse.data.status)"
