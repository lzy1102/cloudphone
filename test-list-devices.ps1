# List devices
$body = @{email="admin@cloudphone.local"; password="Admin@123"} | ConvertTo-Json -Compress
$response = Invoke-RestMethod -Uri "http://111.231.192.204:8080/api/v1/auth/login" -Method POST -ContentType "application/json" -Body $body
$token = $response.data.access_token

Write-Host "Listing devices..."
$listResponse = Invoke-RestMethod -Uri "http://111.231.192.204:8080/api/v1/devices?page=1&page_size=10" -Headers @{Authorization="Bearer $token"}
Write-Host "Total: $($listResponse.data.total)"
foreach ($device in $listResponse.data.list) {
    Write-Host "Device: $($device.device_id) - $($device.name) - Status: $($device.status)"
}
