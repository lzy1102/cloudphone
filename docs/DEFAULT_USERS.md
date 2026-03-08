# 云手机系统 - 默认用户账号

系统初始化时会自动创建以下内置用户账号。

> 📁 **源码位置**: `api-gateway/internal/seed/seed.go`

## 用户列表

### 管理员账号

| 用户名 | 密码 | 角色 | 邮箱 | 手机 | 余额(分钟) | 说明 |
|--------|------|------|------|------|------------|------|
| admin | Admin@123 | super_admin | admin@cloudphone.local | 13800000001 | 999,999 | 超级管理员，拥有所有权限 |
| operator | Operator@123 | admin | operator@cloudphone.local | 13800000002 | 10,000 | 运营管理员，管理日常运营 |

### 商业用户

| 用户名 | 密码 | 角色 | 邮箱 | 手机 | 余额(分钟) | 说明 |
|--------|------|------|------|------|------------|------|
| reseller | Reseller@123 | reseller | reseller@cloudphone.local | 13800000003 | 50,000 | 代理商，可发展子用户 |
| enterprise | Enterprise@123 | enterprise | enterprise@cloudphone.local | 13800000004 | 20,000 | 企业用户，高配额 |

### 普通用户

| 用户名 | 密码 | 角色 | 邮箱 | 手机 | 余额(分钟) | 说明 |
|--------|------|------|------|------|------------|------|
| user | User@123 | user | user@cloudphone.local | 13800000005 | 1,000 | 普通用户，标准配额 |
| trial | Trial@123 | trial | trial@cloudphone.local | 13800000006 | 60 | 试用用户，1小时体验 |

## 角色权限说明

### super_admin (超级管理员)
- 所有管理功能
- 用户管理（创建、删除、修改角色）
- 系统配置
- Agent 节点管理
- 审计日志查看
- 计费管理

### admin (管理员)
- 用户管理
- 设备管理
- 备份管理
- 计费查看
- 审计日志查看

### reseller (代理商)
- 子用户管理
- 设备分配
- 余额充值（给自己和子用户）
- 独立计费

### enterprise (企业用户)
- 高配额设备
- 团队成员管理
- 批量操作
- API 访问

### user (普通用户)
- 标准设备管理
- 备份恢复
- 脚本执行
- 计费查看

### trial (试用用户)
- 1 台设备
- 1 小时体验时间
- 基础功能

## 用户配额详情

### 试用用户 (trial)
```
最大设备数:        1
同时运行设备:      1
最大备份数:        2
存储空间:         2 GB
每日备份数:        2
代理数量:         0
脚本数量:         1
团队成员:         0
并发任务:         1
```

### 普通用户 (user)
```
最大设备数:        5
同时运行设备:      3
最大备份数:       20
存储空间:        50 GB
每日备份数:       10
代理数量:         5
脚本数量:        10
团队成员:         0
并发任务:         3
```

### 代理商 (reseller)
```
最大设备数:      100
同时运行设备:     30
最大备份数:      500
存储空间:      1000 GB (1 TB)
每日备份数:      100
代理数量:       100
脚本数量:        50
团队成员:         0
并发任务:        30
```

### 企业用户 (enterprise)
```
最大设备数:        50
同时运行设备:      20
最大备份数:       200
存储空间:       500 GB
每日备份数:        50
代理数量:         50
脚本数量:        100
团队成员:         20
并发任务:         20
```

## 安全建议

1. **首次登录后请立即修改密码**
   ```bash
   # 登录后通过 API 修改密码
   curl -X PUT http://localhost:8080/api/v1/users/password \
     -H "Authorization: Bearer <token>" \
     -H "Content-Type: application/json" \
     -d '{"old_password":"Admin@123","new_password":"NewSecurePass@456"}'
   ```

2. **生产环境部署时**
   - 删除或禁用试用账号 (trial)
   - 修改所有默认密码
   - 为管理员账号启用双因素认证 (2FA)

3. **定期安全审计**
   - 检查用户账号列表
   - 审查权限分配
   - 查看审计日志

4. **密码策略**
   - 最少 8 个字符
   - 包含大小写字母、数字和特殊字符
   - 定期更换密码

## 快速测试

### 登录管理员账号
```bash
curl -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"admin","password":"Admin@123"}'
```

### 登录普通用户
```bash
curl -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"user","password":"User@123"}'
```

### 登录试用用户
```bash
curl -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"trial","password":"Trial@123"}'
```

## 修改默认用户

如需修改默认用户配置，编辑以下文件：

```
api-gateway/internal/seed/seed.go
```

修改 `defaultUsers` 变量：

```go
var defaultUsers = []DefaultUser{
    {
        Username: "admin",
        Password: "YourCustomPassword",
        Email:    "admin@yourdomain.com",
        Role:     model.RoleSuperAdmin,
        Balance:  1000000,
    },
    // ... 其他用户
}
```

修改后重新编译并重启服务：

```bash
cd api-gateway
go build -o cloudphone-server ./cmd/server
./cloudphone-server
```

## 禁用自动初始化

如果不想自动创建默认用户，可以在启动时跳过初始化：

```go
// 在 cmd/server/main.go 中注释掉以下代码
// if err := seed.SeedDatabase(ctx, userRepo, log); err != nil {
//     log.Warn("数据库种子数据初始化失败", zap.Error(err))
// }
```

或者添加环境变量控制：

```go
if os.Getenv("SKIP_SEED") != "true" {
    if err := seed.SeedDatabase(ctx, userRepo, log); err != nil {
        log.Warn("数据库种子数据初始化失败", zap.Error(err))
    }
}
```

---

> 📝 **注意**: 本文档会随着系统更新而变化，请以最新版本为准。
