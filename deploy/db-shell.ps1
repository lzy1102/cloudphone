# MongoDB 数据库交互式 Shell 脚本 (PowerShell)
# 用法: .\db-shell.ps1 [数据库名]
# 默认连接 cloudphone 数据库

param(
    [string]$DatabaseName = "cloudphone"
)

$MongoUser = "admin"
$MongoPass = "cloudphone123"
$MongoAuthDb = "admin"

Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  CloudPhone MongoDB Shell" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host "数据库: $DatabaseName"
Write-Host "用户: $MongoUser"
Write-Host ""
Write-Host "常用命令:" -ForegroundColor Yellow
Write-Host "  show collections          - 查看所有集合"
Write-Host "  db.users.find()           - 查看所有用户"
Write-Host "  db.devices.find()         - 查看所有设备"
Write-Host "  db.users.count()          - 统计用户数量"
Write-Host "  db.devices.count()        - 统计设备数量"
Write-Host "  db.users.findOne({username: 'admin'})  - 查找指定用户"
Write-Host "  db.dropDatabase()         - 删除当前数据库 (危险!)"
Write-Host ""
Write-Host "按 Ctrl+D 或输入 exit 退出" -ForegroundColor Green
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""

$cmd = "docker exec -it mongodb mongo -u $MongoUser -p $MongoPass --authenticationDatabase $MongoAuthDb $DatabaseName"
Invoke-Expression $cmd
