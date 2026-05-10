# 云手机系统 API 文档

## 1. 概述

### 1.1 基础信息

- **Base URL**: `http://api.example.com/api/v1`
- **认证方式**: JWT Bearer Token
- **数据格式**: JSON
- **编码**: UTF-8

### 1.2 通用响应格式

#### 成功响应

```json
{
    "code": 0,
    "message": "success",
    "data": { ... }
}
```

#### 错误响应

```json
{
    "code": 1001,
    "message": "用户名已存在",
    "data": null
}
```

### 1.3 错误码定义

| 错误码 | 说明 |
|-------|------|
| 0 | 成功 |
| 1001-1099 | 认证相关错误 |
| 2001-2099 | 设备相关错误 |
| 3001-3099 | 自动化相关错误 |
| 4001-4099 | 备份相关错误 |
| 5001-5099 | 系统错误 |

#### 备份相关错误码 (4001-4099)

| 错误码 | 说明 | 处理建议 |
|-------|------|---------|
| 4001 | 备份不存在 | 检查 backup_id 是否正确 |
| 4002 | 备份创建失败 | 查看详细错误信息，可能是容器问题 |
| 4003 | 备份上传失败 | 检查 MinIO 连接和权限 |
| 4004 | 备份文件损坏 | etag 校验失败，需重新创建备份 |
| 4005 | 备份正在创建中 | 等待备份完成后再操作 |
| 4006 | 备份已被删除 | 该备份已删除，无法操作 |
| 4007 | MinIO 存储错误 | 检查 MinIO 服务状态 |
| 4008 | 备份数量超限 | 超过用户备份数量限制 |
| 4009 | 备份空间不足 | MinIO 存储空间不足 |
| 4010 | 恢复失败 | 查看详细错误信息 |
| 4011 | 设备正在备份中 | 该设备已有备份任务在进行 |
| 4012 | 下载链接已过期 | 重新获取下载链接 |

---

## 2. 认证接口

### 2.1 用户注册

**POST** `/auth/register`

**请求体**:
```json
{
    "username": "user001",
    "email": "user@example.com",
    "password": "Password123!"
}
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "user_id": "user-xxx-xxx",
        "username": "user001",
        "email": "user@example.com",
        "created_at": "2024-01-01T00:00:00Z"
    }
}
```

### 2.2 用户登录

**POST** `/auth/login`

**请求体**:
```json
{
    "username": "user001",
    "password": "Password123!"
}
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "token": "eyJhbGciOiJIUzI1NiIs...",
        "expires_at": "2024-01-02T00:00:00Z",
        "user": {
            "user_id": "user-xxx-xxx",
            "username": "user001",
            "email": "user@example.com",
            "role": "user"
        }
    }
}
```

### 2.3 获取当前用户

**GET** `/auth/me`

**请求头**:
```
Authorization: Bearer <token>
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "user_id": "user-xxx-xxx",
        "username": "user001",
        "email": "user@example.com",
        "role": "user",
        "status": "active",
        "plan": {
            "plan_id": "plan-basic",
            "name": "基础版",
            "expires_at": "2025-01-01T00:00:00Z"
        },
        "quota": {
            "max_devices": 5,
            "max_running_devices": 3,
            "max_backups": 20,
            "max_backup_storage_gb": 50,
            "max_daily_backups": 10,
            "max_proxies": 5,
            "max_scripts": 10
        },
        "usage": {
            "devices": 2,
            "running_devices": 1,
            "backups": 5,
            "backup_storage_gb": 12.5,
            "daily_backups": 3,
            "proxies": 2,
            "scripts": 3
        },
        "created_at": "2024-01-01T00:00:00Z"
    }
}
```

### 2.4 用户登出

**POST** `/auth/logout`

**请求头**:
```
Authorization: Bearer <token>
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": null
}
```

### 2.5 忘记密码

**POST** `/auth/forgot-password`

**请求体**:
```json
{
    "email": "user@example.com"
}
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "message": "重置邮件已发送，请查收"
    }
}
```

### 2.6 重置密码

**POST** `/auth/reset-password`

**请求体**:
```json
{
    "token": "reset-token-from-email",
    "new_password": "NewPassword123!"
}
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": null
}
```

### 2.7 邮箱验证

**POST** `/auth/verify-email`

**请求体**:
```json
{
    "token": "verify-token-from-email"
}
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "verified": true
    }
}
```

**POST** `/auth/resend-verification`

**请求体**:
```json
{
    "email": "user@example.com"
}
```

### 2.8 两步验证 (2FA)

**POST** `/auth/2fa/enable`

**请求头**:
```
Authorization: Bearer <token>
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "secret": "JBSWY3DPEHPK3PXP",
        "qr_code_url": "otpauth://totp/CloudPhone:user@example.com?secret=JBSWY3DPEHPK3PXP&issuer=CloudPhone",
        "backup_codes": [
            "12345678",
            "87654321",
            "..."
        ]
    }
}
```

**POST** `/auth/2fa/verify`

**请求体**:
```json
{
    "code": "123456"
}
```

**POST** `/auth/2fa/disable`

**请求体**:
```json
{
    "password": "current-password",
    "code": "123456"
}
```

### 2.9 会话管理

**GET** `/auth/sessions`

**请求头**:
```
Authorization: Bearer <token>
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "items": [
            {
                "session_id": "sess-xxx",
                "device": "Chrome on Windows",
                "ip": "192.168.1.100",
                "location": "上海, 中国",
                "is_current": true,
                "last_active": "2024-01-01T10:00:00Z",
                "created_at": "2024-01-01T08:00:00Z"
            }
        ]
    }
}
```

**DELETE** `/auth/sessions/:session_id`

**POST** `/auth/sessions/logout-all`

**响应**:
```json
{
    "code": 0,
    "data": {
        "logged_out_count": 3
    }
}
```

### 2.10 获取套餐列表

**GET** `/plans`

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "items": [
            {
                "plan_id": "plan-trial",
                "name": "试用版",
                "description": "免费试用，功能受限",
                "price": {
                    "monthly": 0,
                    "yearly": 0
                },
                "quota": {
                    "max_devices": 1,
                    "max_running_devices": 1,
                    "max_backups": 2,
                    "max_backup_storage_gb": 2,
                    "max_daily_backups": 2,
                    "max_proxies": 0,
                    "max_scripts": 1
                },
                "features": ["720p 视频流", "30 FPS"],
                "is_current": false
            },
            {
                "plan_id": "plan-basic",
                "name": "基础版",
                "description": "适合个人用户",
                "price": {"monthly": 99, "yearly": 999},
                "quota": {
                    "max_devices": 5,
                    "max_running_devices": 3,
                    "max_backups": 20,
                    "max_backup_storage_gb": 50,
                    "max_daily_backups": 10,
                    "max_proxies": 5,
                    "max_scripts": 10
                },
                "features": ["1080p 视频流", "60 FPS", "SOCKS5 代理"],
                "is_current": true
            }
        ]
    }
}
```

### 2.11 获取使用量

**GET** `/users/me/usage`

**请求头**:
```
Authorization: Bearer <token>
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "plan": {
            "plan_id": "plan-basic",
            "name": "基础版",
            "expires_at": "2025-01-01T00:00:00Z",
            "days_remaining": 180
        },
        "quota": {
            "max_devices": 5,
            "max_running_devices": 3,
            "max_backups": 20,
            "max_backup_storage_gb": 50,
            "max_daily_backups": 10,
            "max_proxies": 5,
            "max_scripts": 10
        },
        "usage": {
            "devices": {"current": 2, "limit": 5, "percent": 40},
            "running_devices": {"current": 1, "limit": 3, "percent": 33},
            "backups": {"current": 5, "limit": 20, "percent": 25},
            "backup_storage_gb": {"current": 12.5, "limit": 50, "percent": 25},
            "daily_backups": {"current": 3, "limit": 10, "percent": 30, "reset_at": "2024-01-02T00:00:00Z"},
            "proxies": {"current": 2, "limit": 5, "percent": 40},
            "scripts": {"current": 3, "limit": 10, "percent": 30}
        }
    }
}
```

### 2.12 订阅套餐

**POST** `/users/me/subscription`

**请求头**:
```
Authorization: Bearer <token>
```

**请求体**:
```json
{
    "plan_id": "plan-pro",
    "billing_cycle": "monthly"
}
```

| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| plan_id | string | 是 | 套餐ID |
| billing_cycle | string | 是 | 计费周期: monthly, yearly |

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "subscription": {
            "plan_id": "plan-pro",
            "name": "专业版",
            "billing_cycle": "monthly",
            "price": 199,
            "started_at": "2024-01-01T00:00:00Z",
            "expires_at": "2024-02-01T00:00:00Z"
        },
        "payment_url": "https://payment.example.com/pay/xxx"
    }
}
```

---

## 3. 设备接口

### 3.1 获取设备列表

**GET** `/devices`

**请求头**:
```
Authorization: Bearer <token>
```

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| status | string | 否 | 筛选状态: running, stopped, error |
| group_id | string | 否 | 筛选分组 |
| search | string | 否 | 搜索设备名称 |
| tags | string | 否 | 筛选标签，逗号分隔 |
| page | int | 否 | 页码，默认 1 |
| page_size | int | 否 | 每页数量，默认 20 |

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "total": 5,
        "page": 1,
        "page_size": 20,
        "items": [
            {
                "device_id": "dev-xxx-001",
                "name": "游戏账号1-微信小号",
                "tags": ["游戏", "微信"],
                "group": {
                    "group_id": "group-xxx",
                    "name": "游戏账号",
                    "icon": "game",
                    "color": "#4CAF50"
                },
                "status": "running",
                "config": {
                    "width": 1080,
                    "height": 2340,
                    "dpi": 443,
                    "fps": 60,
                    "android_version": "12"
                },
                "proxy": {
                    "enabled": true,
                    "region": "us"
                },
                "websocket_url": "wss://agent-01.example.com/ws/device/dev-xxx-001",
                "automation": {
                    "running": false,
                    "script_name": null
                },
                "last_active_at": "2024-01-01T12:00:00Z",
                "created_at": "2024-01-01T00:00:00Z"
            }
        ]
    }
}
```

### 3.2 创建设备

**POST** `/devices`

**请求头**:
```
Authorization: Bearer <token>
```

**请求体**:
```json
{
    "name": "游戏账号1-微信小号",      // 设备名称
    "tags": ["游戏", "微信"],          // 可选，标签
    "group_id": "group-xxx",           // 可选，分组ID
    "agent_id": "agent-001",           // 可选，指定运行节点，不指定则自动分配
    "android_version": "12",           // 可选，默认 12，支持: 10, 11, 12, 13, 14
    "config": {
        "width": 1080,
        "height": 2340,
        "dpi": 443,
        "fps": 60
    },
    "backup_id": "backup-xxx",         // 可选，从备份恢复
    "proxy_id": "proxy-xxx",           // 可选，指定代理
    "notes": "这是我的游戏小号"         // 可选，备注
}
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "device_id": "dev-xxx-001",
        "name": "游戏账号1-微信小号",
        "tags": ["游戏", "微信"],
        "group_id": "group-xxx",
        "status": "creating",
        "android_version": "12",
        "config": {
            "width": 1080,
            "height": 2340,
            "dpi": 443,
            "fps": 60
        },
        "created_at": "2024-01-01T00:00:00Z"
    }
}
```

### 3.3 获取设备详情

**GET** `/devices/{device_id}`

**请求头**:
```
Authorization: Bearer <token>
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "device_id": "dev-xxx-001",
        "name": "游戏账号1-微信小号",
        "tags": ["游戏", "微信"],
        "notes": "这是我的游戏小号",
        "user_id": "user-xxx",
        "agent_id": "agent-001",
        "group": {
            "group_id": "group-xxx",
            "name": "游戏账号",
            "path": ["根目录", "游戏账号"]
        },
        "status": "running",
        "config": {
            "width": 1080,
            "height": 2340,
            "dpi": 443,
            "fps": 60,
            "android_version": "12"
        },
        "proxy": {
            "enabled": true,
            "proxy_id": "proxy-xxx",
            "name": "美国代理 01",
            "type": "socks5",
            "host": "***",
            "port": 1080,
            "region": "us"
        },
        "websocket_url": "wss://agent-01.example.com/ws/device/dev-xxx-001",
        "adb_connection": "adb connect 192.168.1.100:5555",
        "automation": {
            "running": true,
            "script_id": "script-xxx",
            "script_name": "刷视频脚本",
            "started_at": "2024-01-01T00:00:00Z"
        },
        "last_active_at": "2024-01-01T12:00:00Z",
        "created_at": "2024-01-01T00:00:00Z",
        "updated_at": "2024-01-01T00:00:00Z"
    }
}
```

### 3.4 更新设备信息

**PUT** `/devices/{device_id}`

**请求体**:
```json
{
    "name": "新设备名称",
    "tags": ["新标签"],
    "group_id": "group-yyy",
    "notes": "新的备注"
}
```

### 3.5 批量移动设备到分组

**POST** `/devices/batch/move`

**请求体**:
```json
{
    "device_ids": ["dev-001", "dev-002", "dev-003"],
    "group_id": "group-xxx"
}
```

### 3.6 批量添加标签

**POST** `/devices/batch/tags`

**请求体**:
```json
{
    "device_ids": ["dev-001", "dev-002"],
    "tags": ["游戏", "测试"],
    "mode": "add"  // add=添加, replace=替换, remove=移除
}
```

### 3.7 启动设备

**POST** `/devices/{device_id}/start`

**请求头**:
```
Authorization: Bearer <token>
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "device_id": "dev-xxx-001",
        "status": "starting"
    }
}
```

### 3.8 停止设备

**POST** `/devices/{device_id}/stop`

**请求头**:
```
Authorization: Bearer <token>
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "device_id": "dev-xxx-001",
        "status": "stopping"
    }
}
```

### 3.9 删除设备

**DELETE** `/devices/{device_id}`

**请求头**:
```
Authorization: Bearer <token>
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": null
}
```

### 3.10 批量启动设备

**POST** `/devices/batch/start`

**请求体**:
```json
{
    "device_ids": ["dev-001", "dev-002", "dev-003"]
}
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "success": ["dev-001", "dev-002"],
        "failed": [
            {
                "device_id": "dev-003",
                "reason": "余额不足"
            }
        ]
    }
}
```

### 3.11 批量停止设备

**POST** `/devices/batch/stop`

**请求体**:
```json
{
    "device_ids": ["dev-001", "dev-002"]
}
```

### 3.12 批量重启设备

**POST** `/devices/batch/restart`

**请求体**:
```json
{
    "device_ids": ["dev-001", "dev-002"]
}
```

### 3.13 批量删除设备

**POST** `/devices/batch/delete`

**请求体**:
```json
{
    "device_ids": ["dev-001", "dev-002"]
}
```

### 3.14 批量控制设备

**POST** `/devices/batch/control`

**描述**: 批量控制多个设备同时执行相同的操作

**请求体**:
```json
{
  "device_ids": ["device1", "device2"],
  "control_type": "touch", // touch, swipe, key, text
  "x": 100,
  "y": 200,
  "x2": 300, // for swipe
  "y2": 400, // for swipe
  "duration": 500, // for swipe (ms)
  "text": "hello", // for text
  "key_code": 46, // for key
}
```

**响应**:
```json
{
  "success": true,
  "data": {
    "results": {
      "device1": "success",
      "device2": "success"
    },
    "errors": {}
  }
}
```

### 3.15 批量截图

**POST** `/devices/batch/capture`

**描述**: 批量获取多个设备的截图

**请求体**:
```json
{
    "device_ids": ["dev-001", "dev-002"]
}
```

**响应**:
```json
{
  "success": true,
  "data": {
    "results": {
      "device1": "https://storage.example.com/screenshots/device1.png",
      "device2": "https://storage.example.com/screenshots/device2.png"
    },
    "errors": {}
  }
}
```

### 3.16 设备模板列表

**GET** `/device-templates`

**响应**:
```json
{
    "code": 0,
    "data": {
        "items": [
            {
                "template_id": "tpl-xxx",
                "name": "标准游戏设备",
                "description": "适合大多数游戏",
                "config": {
                    "width": 1080,
                    "height": 2340,
                    "dpi": 443,
                    "fps": 60,
                    "android_version": "12"
                },
                "created_at": "2024-01-01T00:00:00Z"
            }
        ]
    }
}
```

### 3.15 创建设备模板

**POST** `/device-templates`

**请求体**:
```json
{
    "name": "我的模板",
    "description": "自定义模板",
    "config": {
        "width": 1080,
        "height": 2340,
        "android_version": "12"
    }
}
```

### 3.16 从模板创建设备

**POST** `/devices/from-template`

**请求体**:
```json
{
    "template_id": "tpl-xxx",
    "name": "从模板创建的设备",
    "count": 3
}
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "devices": [
            {"device_id": "dev-001", "name": "从模板创建的设备-1"},
            {"device_id": "dev-002", "name": "从模板创建的设备-2"},
            {"device_id": "dev-003", "name": "从模板创建的设备-3"}
        ]
    }
}
```

### 3.17 设备定时任务

**POST** `/devices/{device_id}/schedule`

**请求体**:
```json
{
    "action": "start",
    "schedule": {
        "type": "cron",
        "expression": "0 9 * * *",
        "timezone": "Asia/Shanghai"
    },
    "enabled": true
}
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "schedule_id": "sch-xxx",
        "device_id": "dev-001",
        "action": "start",
        "next_run": "2024-01-02T09:00:00Z"
    }
}
```

**GET** `/devices/{device_id}/schedule` - 获取定时任务

**DELETE** `/devices/{device_id}/schedule` - 删除定时任务

### 3.18 设备监控指标

**GET** `/devices/{device_id}/metrics`

**响应**:
```json
{
    "code": 0,
    "data": {
        "device_id": "dev-001",
        "timestamp": "2024-01-01T10:00:00Z",
        "cpu": {
            "usage_percent": 45.5,
            "cores": 4
        },
        "memory": {
            "total_mb": 4096,
            "used_mb": 2048,
            "usage_percent": 50.0
        },
        "storage": {
            "total_mb": 16384,
            "used_mb": 8192,
            "usage_percent": 50.0
        },
        "network": {
            "rx_bytes_per_sec": 1024000,
            "tx_bytes_per_sec": 512000
        },
        "fps": 58,
        "latency_ms": 35
    }
}
```

### 3.19 设备截图

**GET** `/devices/{device_id}/screenshot`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| format | string | 否 | 格式: png, jpeg (默认 png) |
| quality | int | 否 | 质量 1-100 (jpeg 时) |

**响应**:
```
Content-Type: image/png
Content-Length: 123456

[二进制图片数据]
```

### 3.20 设备录屏

**POST** `/devices/{device_id}/recording/start`

**请求体**:
```json
{
    "format": "mp4",
    "max_duration": 300,
    "include_audio": false
}
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "recording_id": "rec-xxx",
        "status": "recording",
        "started_at": "2024-01-01T10:00:00Z"
    }
}
```

**POST** `/devices/{device_id}/recording/stop`

**响应**:
```json
{
    "code": 0,
    "data": {
        "recording_id": "rec-xxx",
        "status": "completed",
        "duration_seconds": 120,
        "file_size_mb": 25.5,
        "download_url": "https://storage.example.com/recordings/rec-xxx.mp4",
        "expires_at": "2024-01-08T10:00:00Z"
    }
}
```

**GET** `/devices/{device_id}/recordings`

**响应**:
```json
{
    "code": 0,
    "data": {
        "items": [
            {
                "recording_id": "rec-xxx",
                "duration_seconds": 120,
                "file_size_mb": 25.5,
                "download_url": "https://...",
                "created_at": "2024-01-01T10:00:00Z"
            }
        ]
    }
}
```

### 3.21 设备克隆

**POST** `/devices/{device_id}/clone`

**请求体**:
```json
{
    "name": "克隆的设备",
    "clone_backup": true
}
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "device_id": "dev-new",
        "name": "克隆的设备",
        "status": "creating",
        "source_device": "dev-001"
    }
}
```

---

## 4. 自动化接口

### 4.1 获取脚本列表

**GET** `/scripts`

**请求头**:
```
Authorization: Bearer <token>
```

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| is_public | bool | 否 | 是否公开脚本 |
| page | int | 否 | 页码 |
| page_size | int | 否 | 每页数量 |

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "total": 10,
        "items": [
            {
                "script_id": "script-xxx",
                "name": "刷视频脚本",
                "description": "自动刷短视频，随机点赞",
                "is_public": false,
                "created_at": "2024-01-01T00:00:00Z",
                "updated_at": "2024-01-01T00:00:00Z"
            }
        ]
    }
}
```

### 4.2 创建脚本

**POST** `/scripts`

**请求头**:
```
Authorization: Bearer <token>
```

**请求体**:
```json
{
    "name": "刷视频脚本",
    "description": "自动刷短视频，随机点赞",
    "script": "async def main(api):\n    while api.running:\n        await api.swipe_up(distance=800)\n        await api.sleep(random.randint(5, 15))\n        if await api.find_image('like.png'):\n            await api.tap_image('like.png')",
    "is_public": false
}
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "script_id": "script-xxx",
        "name": "刷视频脚本",
        "description": "自动刷短视频，随机点赞",
        "created_at": "2024-01-01T00:00:00Z"
    }
}
```

### 4.3 获取脚本详情

**GET** `/scripts/{script_id}`

**请求头**:
```
Authorization: Bearer <token>
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "script_id": "script-xxx",
        "user_id": "user-xxx",
        "name": "刷视频脚本",
        "description": "自动刷短视频，随机点赞",
        "script": "async def main(api):\n    ...",
        "is_public": false,
        "created_at": "2024-01-01T00:00:00Z",
        "updated_at": "2024-01-01T00:00:00Z"
    }
}
```

### 4.4 更新脚本

**PUT** `/scripts/{script_id}`

**请求头**:
```
Authorization: Bearer <token>
```

**请求体**:
```json
{
    "name": "刷视频脚本 v2",
    "description": "自动刷短视频，随机点赞和评论",
    "script": "async def main(api):\n    ...",
    "is_public": true
}
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "script_id": "script-xxx",
        "name": "刷视频脚本 v2",
        "updated_at": "2024-01-01T00:00:00Z"
    }
}
```

### 4.5 删除脚本

**DELETE** `/scripts/{script_id}`

**请求头**:
```
Authorization: Bearer <token>
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": null
}
```

### 4.6 启动自动化

**POST** `/devices/{device_id}/automation/start`

**请求头**:
```
Authorization: Bearer <token>
```

**请求体**:
```json
{
    "script_id": "script-xxx"
}
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "device_id": "dev-xxx-001",
        "automation_status": "running",
        "script_id": "script-xxx"
    }
}
```

### 4.7 停止自动化

**POST** `/devices/{device_id}/automation/stop`

**请求头**:
```
Authorization: Bearer <token>
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "device_id": "dev-xxx-001",
        "automation_status": "stopped"
    }
}
```

### 4.8 创建自动化任务

创建一个可以独立管理的自动化任务，支持环境恢复和保存。

**POST** `/automation/tasks`

**请求头**:
```
Authorization: Bearer <token>
```

**请求体**:
```json
{
    "name": "每日签到任务",
    "description": "自动完成应用每日签到",
    "script_id": "script-xxx",

    // 环境配置
    "environment_id": "backup-xxx",      // 可选，从备份恢复环境

    // 设备配置（用于临时创建设备）
    "device_config": {
        "android_version": "12",
        "width": 1080,
        "height": 2340,
        "fps": 60
    },

    // 调度配置（可选）
    "schedule": {
        "type": "cron",                  // once, cron, interval
        "expression": "0 9 * * *"        // 每天9点
    },

    // 任务选项
    "options": {
        "save_environment": true,        // 完成后保存环境
        "environment_name": "签到后环境",
        "cleanup_on_failure": true,
        "notification": {
            "on_start": true,
            "on_complete": true,
            "on_failure": true
        }
    }
}
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "task_id": "task-xxx",
        "name": "每日签到任务",
        "status": "pending",
        "queue_position": 2,             // 队列位置（如果排队中）
        "estimated_start": "2024-01-01T09:05:00Z",
        "config": {
            "script_id": "script-xxx",
            "environment_id": "backup-xxx",
            "save_environment": true
        },
        "created_at": "2024-01-01T00:00:00Z"
    }
}
```

### 4.9 获取任务列表

**GET** `/automation/tasks`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| status | string | 否 | 筛选状态: pending, running, completed, failed |
| script_id | string | 否 | 筛选脚本 |
| page | int | 否 | 页码 |
| page_size | int | 否 | 每页数量 |

**响应**:
```json
{
    "code": 0,
    "data": {
        "total": 25,
        "items": [
            {
                "task_id": "task-xxx",
                "name": "每日签到任务",
                "status": "running",
                "script": {
                    "script_id": "script-xxx",
                    "name": "签到脚本"
                },
                "environment": {
                    "source_id": "backup-xxx",
                    "name": "已登录账号"
                },
                "device": {
                    "device_id": "dev-temp-xxx",
                    "is_temporary": true
                },
                "progress": {
                    "current_step": "执行脚本",
                    "percentage": 65
                },
                "result": {
                    "started_at": "2024-01-01T09:00:00Z",
                    "duration_seconds": 180
                },
                "created_at": "2024-01-01T00:00:00Z"
            }
        ]
    }
}
```

### 4.10 获取任务详情

**GET** `/automation/tasks/{task_id}`

**响应**:
```json
{
    "code": 0,
    "data": {
        "task_id": "task-xxx",
        "user_id": "user-xxx",
        "name": "每日签到任务",
        "status": "running",

        "config": {
            "script_id": "script-xxx",
            "script_name": "签到脚本",
            "environment_id": "backup-xxx",
            "device_config": {...}
        },

        "device": {
            "device_id": "dev-temp-xxx",
            "is_temporary": true,
            "created_at": "2024-01-01T09:00:00Z"
        },

        "environment": {
            "source_id": "backup-xxx",
            "source_name": "已登录账号",
            "restored_at": "2024-01-01T09:01:00Z",
            "saved_id": null
        },

        "progress": {
            "current_step": "执行第5个任务",
            "percentage": 65,
            "message": "正在完成签到..."
        },

        "result": {
            "started_at": "2024-01-01T09:00:00Z",
            "completed_at": null,
            "duration_seconds": 180,
            "output": [
                {"time": "09:00:00", "level": "info", "message": "任务开始"},
                {"time": "09:01:00", "level": "info", "message": "环境恢复完成"},
                {"time": "09:02:00", "level": "info", "message": "开始执行脚本"}
            ],
            "screenshots": [
                "https://cdn.example.com/tasks/task-xxx/1.png"
            ],
            "error": null
        },

        "options": {
            "save_environment": true,
            "environment_name": "签到后环境"
        },

        "created_at": "2024-01-01T00:00:00Z",
        "updated_at": "2024-01-01T09:03:00Z"
    }
}
```

### 4.11 取消任务

**POST** `/automation/tasks/{task_id}/cancel`

**请求体**:
```json
{
    "save_state": true,      // 是否保存当前状态
    "reason": "用户取消"      // 取消原因
}
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "task_id": "task-xxx",
        "status": "cancelled",
        "saved_environment_id": "backup-new-xxx"  // 如果保存了状态
    }
}
```

### 4.12 重试任务

**POST** `/automation/tasks/{task_id}/retry`

**请求体**:
```json
{
    "restore_environment": true,    // 是否恢复原环境
    "clear_logs": false             // 是否清除之前的日志
}
```

### 4.13 获取任务日志

**GET** `/automation/tasks/{task_id}/logs`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| level | string | 否 | 日志级别: debug, info, warning, error |
| since | string | 否 | 起始时间 |
| limit | int | 否 | 数量限制 |

**响应**:
```json
{
    "code": 0,
    "data": {
        "total": 150,
        "items": [
            {
                "time": "2024-01-01T09:00:00Z",
                "level": "info",
                "message": "任务开始执行",
                "details": {
                    "script": "签到脚本",
                    "environment": "已登录账号"
                }
            },
            {
                "time": "2024-01-01T09:00:05Z",
                "level": "debug",
                "message": "找到目标元素",
                "details": {
                    "element": "签到按钮",
                    "position": [540, 800]
                }
            }
        ]
    }
}
```

### 4.14 获取任务截图

**GET** `/automation/tasks/{task_id}/screenshots`

**响应**:
```json
{
    "code": 0,
    "data": {
        "total": 5,
        "items": [
            {
                "screenshot_id": "ss-xxx",
                "url": "https://cdn.example.com/tasks/task-xxx/1.png",
                "taken_at": "2024-01-01T09:00:10Z",
                "trigger": "click",          // click, error, interval, manual
                "description": "点击签到按钮前"
            }
        ]
    }
}
```

### 4.15 获取可用环境列表

**GET** `/automation/environments`

获取可用于任务的环境（备份）列表。

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| type | string | 否 | 环境类型: backup, snapshot, template |
| search | string | 否 | 搜索关键词 |
| page | int | 否 | 页码 |

**响应**:
```json
{
    "code": 0,
    "data": {
        "total": 10,
        "items": [
            {
                "environment_id": "backup-xxx",
                "name": "微信已登录",
                "type": "backup",
                "device_config": {
                    "android_version": "12",
                    "width": 1080,
                    "height": 2340
                },
                "size_mb": 1024.5,
                "apps": ["微信", "支付宝"],
                "last_used": "2024-01-01T00:00:00Z",
                "created_at": "2024-01-01T00:00:00Z"
            }
        ]
    }
}
```

### 4.16 获取并发使用情况

**GET** `/automation/usage`

**响应**:
```json
{
    "code": 0,
    "data": {
        "quota": {
            "max_concurrent": 3,
            "max_queue": 10
        },
        "usage": {
            "running": 2,
            "queued": 5,
            "available": 1
        },
        "running_tasks": [
            {
                "task_id": "task-xxx",
                "name": "每日签到",
                "started_at": "2024-01-01T09:00:00Z",
                "progress": 65
            }
        ],
        "queued_tasks": [
            {
                "task_id": "task-yyy",
                "name": "刷视频",
                "queue_position": 1,
                "estimated_start": "2024-01-01T09:30:00Z"
            }
        ]
    }
}
```

### 4.17 批量创建任务

**POST** `/automation/tasks/batch`

使用不同环境批量创建相同脚本的任务。

**请求体**:
```json
{
    "name": "批量签到 - 账号组1",
    "script_id": "script-xxx",
    "environment_ids": ["backup-1", "backup-2", "backup-3"],
    "execution_mode": "sequential",     // sequential=顺序, parallel=并行
    "options": {
        "save_environment": true,
        "stop_on_error": false
    }
}
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "batch_id": "batch-xxx",
        "total": 3,
        "tasks": [
            {"task_id": "task-1", "environment_id": "backup-1", "status": "pending"},
            {"task_id": "task-2", "environment_id": "backup-2", "status": "pending"},
            {"task_id": "task-3", "environment_id": "backup-3", "status": "pending"}
        ]
    }
}
```

### 4.18 获取批量任务状态

**GET** `/automation/tasks/batch/{batch_id}`

**响应**:
```json
{
    "code": 0,
    "data": {
        "batch_id": "batch-xxx",
        "name": "批量签到 - 账号组1",
        "status": "running",
        "total": 3,
        "completed": 1,
        "failed": 0,
        "running": 1,
        "pending": 1,
        "tasks": [
            {"task_id": "task-1", "status": "completed", "result": "success"},
            {"task_id": "task-2", "status": "running", "progress": 50},
            {"task_id": "task-3", "status": "pending"}
        ]
    }
}
```

---

## 5. 定时任务计划接口

### 5.1 创建任务计划

创建一个定时执行的批量任务计划。

**POST** `/automation/schedules`

**请求头**:
```
Authorization: Bearer <token>
Content-Type: multipart/form-data
```

**请求体 (form-data)**:

| 字段 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| name | string | 是 | 计划名称 |
| description | string | 否 | 计划描述 |
| script_id | string | 是 | 自动化脚本ID |
| file | file | 是 | Excel/CSV 表格文件 |
| schedule_type | string | 是 | 调度类型: immediate, once, cron, interval |
| schedule_config | json | 否 | 调度配置 (JSON字符串) |
| concurrency | int | 否 | 并发数，默认3 |
| retry_count | int | 否 | 失败重试次数，默认2 |
| timeout | int | 否 | 单任务超时(秒)，默认600 |
| stop_on_error | bool | 否 | 遇错停止，默认false |
| save_environment | bool | 否 | 保存环境，默认true |
| notification | json | 否 | 通知配置 (JSON字符串) |

**schedule_config 示例**:

```json
// 立即执行
{"type": "immediate"}

// 定时执行一次
{
    "type": "once",
    "time": "2024-01-15T09:00:00Z"
}

// Cron 周期执行
{
    "type": "cron",
    "expression": "0 9 * * *",     // 每天9点
    "timezone": "Asia/Shanghai"
}

// 间隔执行
{
    "type": "interval",
    "value": 24,
    "unit": "hours"                 // hours, minutes, days
}
```

**notification 示例**:
```json
{
    "on_start": true,
    "on_complete": true,
    "on_error": true,
    "channels": ["email", "webhook"],
    "webhook_url": "https://webhook.example.com/notify"
}
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "schedule_id": "schedule-xxx",
        "name": "每日批量签到",
        "description": "每天早上9点执行签到任务",

        "script": {
            "script_id": "script-xxx",
            "name": "签到脚本",
            "version": "1.0"
        },

        "spreadsheet": {
            "file_id": "file-xxx",
            "filename": "账号列表.xlsx",
            "rows_count": 50,
            "columns": ["environment_id", "environment_name", "account", "target_user", "message"],
            "preview": [
                {
                    "row": 1,
                    "environment_id": "backup-001",
                    "environment_name": "微信小号1",
                    "account": "user1@qq.com",
                    "target_user": "friend001",
                    "message": "你好"
                }
            ],
            "uploaded_at": "2024-01-01T00:00:00Z"
        },

        "schedule": {
            "type": "cron",
            "expression": "0 9 * * *",
            "timezone": "Asia/Shanghai",
            "next_run": "2024-01-02T01:00:00Z"
        },

        "execution": {
            "concurrency": 3,
            "retry_count": 2,
            "timeout": 600,
            "stop_on_error": false,
            "save_environment": true
        },

        "status": "active",
        "created_at": "2024-01-01T00:00:00Z"
    }
}
```

### 5.2 获取任务计划列表

**GET** `/automation/schedules`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| status | string | 否 | 筛选状态: active, paused, deleted |
| script_id | string | 否 | 筛选脚本 |
| search | string | 否 | 搜索名称 |
| page | int | 否 | 页码 |
| page_size | int | 否 | 每页数量 |

**响应**:
```json
{
    "code": 0,
    "data": {
        "total": 10,
        "items": [
            {
                "schedule_id": "schedule-xxx",
                "name": "每日批量签到",
                "script": {
                    "script_id": "script-xxx",
                    "name": "签到脚本"
                },
                "schedule": {
                    "type": "cron",
                    "expression": "0 9 * * *",
                    "next_run": "2024-01-02T01:00:00Z"
                },
                "stats": {
                    "total_runs": 10,
                    "success_runs": 9,
                    "failed_runs": 1,
                    "last_run_at": "2024-01-01T01:00:00Z",
                    "last_run_status": "completed"
                },
                "status": "active",
                "created_at": "2024-01-01T00:00:00Z"
            }
        ]
    }
}
```

### 5.3 获取任务计划详情

**GET** `/automation/schedules/{schedule_id}`

**响应**:
```json
{
    "code": 0,
    "data": {
        "schedule_id": "schedule-xxx",
        "user_id": "user-xxx",
        "name": "每日批量签到",
        "description": "每天早上9点执行签到任务",

        "script": {
            "script_id": "script-xxx",
            "name": "签到脚本",
            "version": "1.0"
        },

        "spreadsheet": {
            "file_id": "file-xxx",
            "filename": "账号列表.xlsx",
            "rows_count": 50,
            "columns": ["environment_id", "account", "target_user"],
            "preview": [...],
            "download_url": "https://cdn.example.com/...",
            "uploaded_at": "2024-01-01T00:00:00Z"
        },

        "schedule": {
            "type": "cron",
            "expression": "0 9 * * *",
            "timezone": "Asia/Shanghai",
            "next_run": "2024-01-02T01:00:00Z",
            "last_run": "2024-01-01T01:00:00Z"
        },

        "execution": {
            "concurrency": 3,
            "retry_count": 2,
            "retry_delay": 60,
            "timeout": 600,
            "stop_on_error": false,
            "save_environment": true,
            "environment_suffix": "-signed"
        },

        "notification": {
            "on_start": true,
            "on_complete": true,
            "on_error": true,
            "channels": ["email", "webhook"],
            "webhook_url": "https://..."
        },

        "stats": {
            "total_runs": 10,
            "success_runs": 9,
            "failed_runs": 1,
            "last_run_at": "2024-01-01T01:00:00Z",
            "last_run_status": "completed"
        },

        "status": "active",
        "created_at": "2024-01-01T00:00:00Z",
        "updated_at": "2024-01-01T00:00:00Z"
    }
}
```

### 5.4 更新任务计划

**PUT** `/automation/schedules/{schedule_id}`

**请求头**:
```
Authorization: Bearer <token>
Content-Type: multipart/form-data
```

**可更新字段**: name, description, script_id, file (新表格), schedule_type, schedule_config, concurrency, retry_count, timeout, stop_on_error, save_environment, notification

### 5.5 更新表格文件

**POST** `/automation/schedules/{schedule_id}/upload-spreadsheet`

**请求头**:
```
Content-Type: multipart/form-data
```

**请求体**:
```
file: 新的 Excel/CSV 文件
```

### 5.6 暂停/恢复计划

**POST** `/automation/schedules/{schedule_id}/pause`

**响应**:
```json
{
    "code": 0,
    "data": {
        "schedule_id": "schedule-xxx",
        "status": "paused",
        "paused_at": "2024-01-01T00:00:00Z"
    }
}
```

**POST** `/automation/schedules/{schedule_id}/resume`

### 5.7 立即执行计划

不等待定时，立即触发一次执行。

**POST** `/automation/schedules/{schedule_id}/trigger`

**请求体**:
```json
{
    "rows": [0, 1, 2],      // 可选，指定执行的行号（默认全部）
    "concurrency": 5         // 可选，本次执行的并发数
}
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "execution_id": "exec-xxx",
        "schedule_id": "schedule-xxx",
        "status": "running",
        "total_subtasks": 50,
        "started_at": "2024-01-01T00:00:00Z"
    }
}
```

### 5.8 删除任务计划

**DELETE** `/automation/schedules/{schedule_id}`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| delete_executions | bool | 否 | 同时删除执行记录 |

### 5.9 获取执行历史

**GET** `/automation/schedules/{schedule_id}/executions`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| status | string | 否 | 筛选状态 |
| start_date | string | 否 | 开始日期 |
| end_date | string | 否 | 结束日期 |
| page | int | 否 | 页码 |

**响应**:
```json
{
    "code": 0,
    "data": {
        "total": 30,
        "items": [
            {
                "execution_id": "exec-xxx",
                "schedule_id": "schedule-xxx",
                "triggered_at": "2024-01-01T01:00:00Z",
                "completed_at": "2024-01-01T01:30:00Z",
                "duration_seconds": 1800,
                "status": "completed",
                "summary": {
                    "total": 50,
                    "completed": 48,
                    "failed": 2,
                    "success_rate": 96.0
                },
                "report_url": "https://cdn.example.com/reports/exec-xxx.xlsx"
            }
        ]
    }
}
```

### 5.10 获取执行详情

**GET** `/automation/executions/{execution_id}`

**响应**:
```json
{
    "code": 0,
    "data": {
        "execution_id": "exec-xxx",
        "schedule_id": "schedule-xxx",
        "user_id": "user-xxx",

        "schedule_name": "每日批量签到",
        "script_name": "签到脚本",

        "started_at": "2024-01-01T01:00:00Z",
        "completed_at": "2024-01-01T01:30:00Z",
        "duration_seconds": 1800,

        "status": "completed",

        "summary": {
            "total": 50,
            "completed": 48,
            "failed": 2,
            "skipped": 0,
            "success_rate": 96.0
        },

        "subtasks": [
            {
                "subtask_id": "sub-001",
                "row_index": 0,
                "environment_id": "backup-001",
                "environment_name": "微信小号1",
                "params": {
                    "account": "user1@qq.com",
                    "target_user": "friend001",
                    "message": "你好"
                },
                "status": "completed",
                "started_at": "2024-01-01T01:00:00Z",
                "completed_at": "2024-01-01T01:00:35Z",
                "duration_seconds": 35,
                "result": {
                    "message": "签到成功",
                    "points": 10
                },
                "error": null,
                "retry_count": 0,
                "screenshots": [
                    "https://cdn.example.com/screenshots/exec-xxx/sub-001/1.png"
                ],
                "logs_url": "https://cdn.example.com/logs/exec-xxx/sub-001.log"
            },
            {
                "subtask_id": "sub-002",
                "row_index": 1,
                "environment_id": "backup-002",
                "params": {...},
                "status": "failed",
                "error": "环境恢复失败: 备份文件损坏",
                "retry_count": 2,
                "screenshots": []
            }
        ],

        "report": {
            "excel_url": "https://cdn.example.com/reports/exec-xxx.xlsx",
            "screenshots_zip_url": "https://cdn.example.com/screenshots/exec-xxx.zip",
            "logs_url": "https://cdn.example.com/logs/exec-xxx.zip",
            "generated_at": "2024-01-01T01:31:00Z"
        },

        "created_at": "2024-01-01T01:00:00Z"
    }
}
```

### 5.11 获取子任务日志

**GET** `/automation/executions/{execution_id}/subtasks/{subtask_id}/logs`

### 5.12 获取子任务截图

**GET** `/automation/executions/{execution_id}/subtasks/{subtask_id}/screenshots`

### 5.13 下载执行报告

**GET** `/automation/executions/{execution_id}/report`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| format | string | 否 | 格式: excel, json, csv (默认 excel) |

**响应**:
返回文件下载，或返回预签名URL：

```json
{
    "code": 0,
    "data": {
        "download_url": "https://cdn.example.com/reports/exec-xxx.xlsx?signature=...",
        "expires_in": 3600
    }
}
```

### 5.14 重试失败的子任务

**POST** `/automation/executions/{execution_id}/retry-failed`

**请求体**:
```json
{
    "retry_all": true,          // 重试所有失败的子任务
    "subtask_ids": null         // 或指定子任务ID列表
}
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "retried_count": 2,
        "new_execution_id": "exec-yyy"   // 如果是新执行
    }
}
```

### 5.15 获取计划统计

**GET** `/automation/schedules/{schedule_id}/stats`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| period | string | 否 | 统计周期: day, week, month, year |

**响应**:
```json
{
    "code": 0,
    "data": {
        "period": "month",
        "stats": {
            "total_executions": 30,
            "successful": 28,
            "failed": 2,
            "total_subtasks": 1500,
            "successful_subtasks": 1450,
            "failed_subtasks": 50,
            "avg_duration_seconds": 1650,
            "success_rate": 93.3
        },
        "daily_stats": [
            {"date": "2024-01-01", "executions": 1, "success_rate": 100},
            {"date": "2024-01-02", "executions": 1, "success_rate": 96},
            ...
        ],
        "common_errors": [
            {"error": "环境恢复失败", "count": 25},
            {"error": "脚本执行超时", "count": 15},
            {"error": "网络连接异常", "count": 10}
        ]
    }
}
```

### 5.16 表格模板下载

**GET** `/automation/schedules/template`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| format | string | 否 | 格式: xlsx, csv (默认 xlsx) |

**响应**:
下载模板文件，包含：
- 表头说明
- 示例数据
- 参数说明表

### 5.17 验证表格文件

**POST** `/automation/schedules/validate-spreadsheet`

**请求头**:
```
Content-Type: multipart/form-data
```

**请求体**:
```
file: Excel/CSV 文件
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "valid": true,
        "rows_count": 50,
        "columns": ["environment_id", "account", "target_user"],
        "missing_columns": [],
        "warnings": [
            "Row 15: environment_id 'backup-015' 不存在",
            "Row 23: account 格式不正确"
        ],
        "environments_found": 48,
        "environments_missing": 2,
        "preview": [...]
    }
}
```
```

---

## 6. 设备分组接口

设备分组用于管理和组织大量设备，支持嵌套分组。

设备分组用于管理和组织大量设备，支持嵌套分组。

### 6.1 获取分组列表

**GET** `/device-groups`

**请求头**:
```
Authorization: Bearer <token>
```

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| parent_id | string | 否 | 父分组ID，不传则获取根分组 |
| include_stats | bool | 否 | 是否包含统计信息 |

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "total": 3,
        "items": [
            {
                "group_id": "group-xxx",
                "name": "游戏账号",
                "description": "用于游戏的多开账号",
                "icon": "game",
                "color": "#4CAF50",
                "parent_id": null,
                "stats": {
                    "total_devices": 5,
                    "running_devices": 3,
                    "stopped_devices": 2
                },
                "children_count": 2,
                "sort_order": 1,
                "created_at": "2024-01-01T00:00:00Z"
            }
        ]
    }
}
```

### 6.2 获取分组树

**GET** `/device-groups/tree`

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "tree": [
            {
                "group_id": "root",
                "name": "全部设备",
                "icon": "folder",
                "stats": {
                    "total_devices": 20,
                    "running_devices": 15
                },
                "children": [
                    {
                        "group_id": "group-xxx",
                        "name": "游戏账号",
                        "icon": "game",
                        "color": "#4CAF50",
                        "stats": {
                            "total_devices": 5,
                            "running_devices": 3
                        },
                        "children": [
                            {
                                "group_id": "group-yyy",
                                "name": "原神账号",
                                "icon": "game",
                                "color": "#FF9800",
                                "stats": {
                                    "total_devices": 2,
                                    "running_devices": 2
                                },
                                "children": []
                            }
                        ]
                    },
                    {
                        "group_id": "group-zzz",
                        "name": "社交媒体",
                        "icon": "social",
                        "color": "#2196F3",
                        "stats": {
                            "total_devices": 8,
                            "running_devices": 6
                        },
                        "children": []
                    }
                ]
            }
        ]
    }
}
```

### 6.3 创建分组

**POST** `/device-groups`

**请求头**:
```
Authorization: Bearer <token>
```

**请求体**:
```json
{
    "name": "游戏账号",
    "description": "用于游戏的多开账号",
    "parent_id": null,              // 可选，父分组ID
    "icon": "game",                 // game, social, work, shop, finance, media, dev, other
    "color": "#4CAF50",             // 十六进制颜色
    "settings": {
        "auto_start": false,
        "auto_start_delay": 5
    }
}
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "group_id": "group-xxx",
        "name": "游戏账号",
        "description": "用于游戏的多开账号",
        "icon": "game",
        "color": "#4CAF50",
        "parent_id": null,
        "path": ["游戏账号"],
        "created_at": "2024-01-01T00:00:00Z"
    }
}
```

### 6.4 获取分组详情

**GET** `/device-groups/{group_id}`

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "group_id": "group-xxx",
        "name": "游戏账号",
        "description": "用于游戏的多开账号",
        "icon": "game",
        "color": "#4CAF50",
        "parent_id": null,
        "path": ["游戏账号"],
        "settings": {
            "auto_start": false,
            "auto_start_delay": 5
        },
        "stats": {
            "total_devices": 5,
            "running_devices": 3,
            "stopped_devices": 2,
            "error_devices": 0
        },
        "children": [
            {
                "group_id": "group-yyy",
                "name": "原神账号",
                "stats": { "total_devices": 2, "running_devices": 2 }
            }
        ],
        "sort_order": 1,
        "created_at": "2024-01-01T00:00:00Z",
        "updated_at": "2024-01-01T00:00:00Z"
    }
}
```

### 6.5 更新分组

**PUT** `/device-groups/{group_id}`

**请求体**:
```json
{
    "name": "新分组名称",
    "description": "新描述",
    "icon": "social",
    "color": "#2196F3",
    "settings": {
        "auto_start": true,
        "auto_start_delay": 10
    }
}
```

### 6.6 移动分组

**POST** `/device-groups/{group_id}/move`

**请求体**:
```json
{
    "parent_id": "group-new-parent"  // null 表示移到根目录
}
```

### 6.7 删除分组

**DELETE** `/device-groups/{group_id}`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| move_devices_to | string | 否 | 将设备移动到指定分组 |
| delete_devices | bool | 否 | 是否同时删除设备（默认 false） |

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "deleted_group": "group-xxx",
        "moved_devices": 5,
        "moved_to": "root"
    }
}
```

### 6.8 获取分组内设备

**GET** `/device-groups/{group_id}/devices`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| include_children | bool | 否 | 是否包含子分组设备 |
| status | string | 否 | 筛选状态 |
| page | int | 否 | 页码 |
| page_size | int | 否 | 每页数量 |

### 6.9 批量操作分组内设备

**POST** `/device-groups/{group_id}/batch`

**请求体**:
```json
{
    "action": "start",              // start, stop, restart, delete
    "device_ids": null              // null 表示所有设备，否则指定设备ID
}
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "action": "start",
        "total": 5,
        "success": 4,
        "failed": 1,
        "errors": [
            { "device_id": "dev-xxx", "error": "Agent offline" }
        ]
    }
}
```

### 6.10 排序分组

**POST** `/device-groups/reorder`

**请求体**:
```json
{
    "orders": [
        { "group_id": "group-1", "sort_order": 1 },
        { "group_id": "group-2", "sort_order": 2 },
        { "group_id": "group-3", "sort_order": 3 }
    ]
}
```

### 6.11 可用图标列表

**GET** `/device-groups/icons`

**响应**:
```json
{
    "code": 0,
    "data": {
        "icons": [
            { "icon": "game", "name": "游戏", "emoji": "🎮" },
            { "icon": "social", "name": "社交", "emoji": "👥" },
            { "icon": "work", "name": "工作", "emoji": "💼" },
            { "icon": "shop", "name": "电商", "emoji": "🛒" },
            { "icon": "finance", "name": "金融", "emoji": "💰" },
            { "icon": "media", "name": "媒体", "emoji": "📺" },
            { "icon": "dev", "name": "开发", "emoji": "💻" },
            { "icon": "other", "name": "其他", "emoji": "📁" }
        ]
    }
}
```

---

## 7. 备份接口

备份接口实现以下功能：
- **MinIO 存储**: 备份文件存储在 MinIO 对象存储
- **MongoDB 元数据**: 备份元信息存储在 MongoDB
- **一一对应**: 每个 MinIO 文件对应一条 MongoDB 记录

### 7.1 获取备份列表

**GET** `/backups`

**请求头**:
```
Authorization: Bearer <token>
```

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| device_id | string | 否 | 按设备筛选 |
| status | string | 否 | 按状态筛选: creating, uploading, completed, failed |
| page | int | 否 | 页码 |
| page_size | int | 否 | 每页数量 |

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "total": 3,
        "items": [
            {
                "backup_id": "backup-20240101120000",
                "name": "游戏存档 2024-01-01",
                "device_id": "dev-xxx-001",
                "size_mb": 512,
                "status": "completed",
                "storage": {
                    "type": "minio",
                    "bucket": "cloudphone-backups",
                    "key": "backups/backup-20240101120000.tar.zst"
                },
                "created_at": "2024-01-01T12:00:00Z"
            }
        ]
    }
}
```

### 7.2 创建备份

**POST** `/backups`

创建备份会同时：
1. **配额检查**: 检查存储空间和备份数量限制
2. 在 MongoDB 创建记录（status: creating）
3. 执行备份流程
4. 上传到 MinIO
5. 更新 MongoDB 记录（status: completed）
6. **更新使用量**: 增加用户存储使用量

**配额检查**:
- 存储空间：已使用空间 + 新备份大小不能超过 `quota.max_backup_storage_gb`
- 备份数量：当前备份数不能超过 `quota.max_backups`
- 超出配额时返回错误码 4003（存储空间不足）或 4002（备份数量超限）

**请求头**:
```
Authorization: Bearer <token>
```

**请求体**:
```json
{
    "device_id": "dev-xxx-001",
    "name": "游戏存档 2024-01-01",
    "skip_upload": false
}
```

| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| device_id | string | 是 | 要备份的设备ID |
| name | string | 是 | 备份名称 |
| skip_upload | bool | 否 | 跳过上传到 MinIO（仅本地） |

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "backup_id": "backup-20240101120000",
        "name": "游戏存档 2024-01-01",
        "device_id": "dev-xxx-001",
        "status": "creating",
        "created_at": "2024-01-01T12:00:00Z"
    }
}
```

### 7.3 获取备份详情

**GET** `/backups/{backup_id}`

**请求头**:
```
Authorization: Bearer <token>
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "backup_id": "backup-20240101120000",
        "user_id": "user-xxx",
        "device_id": "dev-xxx-001",
        "name": "游戏存档 2024-01-01",
        "size_mb": 1024.5,
        "original_size_mb": 3500,
        "compression_ratio": 0.71,

        "status": "completed",

        "storage": {
            "type": "minio",
            "bucket": "cloudphone-backups",
            "key": "backups/backup-20240101120000.tar.zst",
            "etag": "abc123def456"
        },

        "device_config": {
            "android_version": "12",
            "width": 1080,
            "height": 2340,
            "dpi": 443,
            "fps": 60
        },

        "created_at": "2024-01-01T12:00:00Z",
        "uploaded_at": "2024-01-01T12:03:00Z"
    }
}
```

**状态说明**:
| 状态 | 说明 |
|-----|------|
| creating | 正在创建备份 |
| uploading | 正在上传到 MinIO |
| completed | 备份完成 |
| upload_failed | 上传失败（本地备份可用） |
| failed | 备份失败 |
| deleted | 已删除 |

### 7.4 删除备份

**DELETE** `/backups/{backup_id}`

删除备份会同时：
1. 软删除 MongoDB 记录
2. 删除 MinIO 文件

**请求头**:
```
Authorization: Bearer <token>
```

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| hard | bool | 否 | 物理删除（从数据库彻底删除） |

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "backup_id": "backup-20240101120000",
        "deleted_at": "2024-01-02T00:00:00Z"
    }
}
```

### 7.5 从备份恢复

**POST** `/devices/{device_id}/restore`

恢复备份会：
1. 从 MongoDB 查询备份信息
2. 从 MinIO 下载备份文件
3. 在 Agent 上执行恢复

**请求头**:
```
Authorization: Bearer <token>
```

**请求体**:
```json
{
    "backup_id": "backup-20240101120000"
}
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "device_id": "dev-xxx-002",
        "backup_id": "backup-20240101120000",
        "status": "restoring",
        "backup_info": {
            "name": "游戏存档 2024-01-01",
            "size_mb": 1024.5,
            "source_device": "dev-xxx-001"
        }
    }
}
```

### 7.6 校验备份

**GET** `/backups/{backup_id}/verify`

校验备份的 MinIO 文件和 MongoDB 记录是否一致。

**请求头**:
```
Authorization: Bearer <token>
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "backup_id": "backup-20240101120000",
        "valid": true,
        "checks": {
            "database_exists": true,
            "minio_exists": true,
            "etag_match": true,
            "size_match": true
        }
    }
}
```

### 7.7 下载备份

**GET** `/backups/{backup_id}/download`

获取备份文件的临时下载链接。

**请求头**:
```
Authorization: Bearer <token>
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "backup_id": "backup-20240101120000",
        "download_url": "https://minio.example.com/cloudphone-backups/backups/backup-xxx.tar.zst?X-Amz-...",
        "expires_in": 3600
    }
}
```

---

## 8. 应用市场接口

应用市场提供常用应用的一键安装功能，用户无需手动上传 APK。

**存储架构:**

应用市场的所有文件存储在 MinIO 对象存储中：

```
cloudphone-apps/                       # MinIO 存储桶
├── apps/                              # 官方应用
│   ├── com.tencent.mm/                # 按包名组织
│   │   ├── wechat-8.0.47.apk         # APK 文件
│   │   ├── icon.png                   # 应用图标
│   │   └── screenshots/               # 应用截图
│   │       ├── 1.png
│   │       └── 2.png
│   └── ...
├── user-apps/                         # 用户上传的应用
│   ├── user-xxx/                      # 按用户ID组织
│   │   ├── custom-app-1.0.0.apk
│   │   └── icon.png
│   └── ...
└── temp/                              # 临时上传目录
    └── upload-xxx.apk                 # 上传中的文件（完成后移动）
```

**文件访问:**

所有文件通过预签名 URL 访问，有效期 1 小时：
- 图标/截图：`GET /app-store/apps/{app_id}/icon` → 返回预签名 URL
- APK 下载：安装时自动从 MinIO 下载到 Agent，再推送到设备

### 8.1 获取应用分类

**GET** `/app-store/categories`

**响应**:
```json
{
    "code": 0,
    "data": {
        "categories": [
            {
                "category": "social",
                "name": "社交",
                "icon": "👥",
                "app_count": 25
            },
            {
                "category": "game",
                "name": "游戏",
                "icon": "🎮",
                "app_count": 120
            },
            {
                "category": "media",
                "name": "媒体",
                "icon": "📺",
                "app_count": 35
            },
            {
                "category": "tool",
                "name": "工具",
                "icon": "🔧",
                "app_count": 50
            },
            {
                "category": "finance",
                "name": "金融",
                "icon": "💰",
                "app_count": 20
            },
            {
                "category": "shop",
                "name": "购物",
                "icon": "🛒",
                "app_count": 30
            },
            {
                "category": "work",
                "name": "办公",
                "icon": "💼",
                "app_count": 25
            }
        ]
    }
}
```

### 8.2 获取应用列表

**GET** `/app-store/apps`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| category | string | 否 | 分类筛选 |
| search | string | 否 | 搜索关键词 |
| featured | bool | 否 | 仅推荐应用 |
| sort | string | 否 | 排序: popular, newest, rating |
| page | int | 否 | 页码 |
| page_size | int | 否 | 每页数量 |

**响应**:
```json
{
    "code": 0,
    "data": {
        "total": 150,
        "page": 1,
        "page_size": 20,
        "items": [
            {
                "app_id": "app-xxx",
                "name": "微信",
                "package_name": "com.tencent.mm",
                "category": "social",
                "icon_url": "https://cdn.example.com/apps/wechat/icon.png",
                "developer": "腾讯科技",
                "version": "8.0.47",
                "size_mb": 280.5,
                "rating": 4.5,
                "download_count": 15000,
                "is_verified": true,
                "is_free": true,
                "short_description": "微信，是一个生活方式"
            }
        ]
    }
}
```

### 8.3 获取应用详情

**GET** `/app-store/apps/{app_id}`

**响应**:
```json
{
    "code": 0,
    "data": {
        "app_id": "app-xxx",
        "name": "微信",
        "package_name": "com.tencent.mm",
        "category": "social",
        "subcategory": "即时通讯",
        "icon_url": "https://cdn.example.com/apps/wechat/icon.png",
        "screenshots": [
            "https://cdn.example.com/apps/wechat/1.png",
            "https://cdn.example.com/apps/wechat/2.png"
        ],
        "description": "微信，是一个生活方式\n\n微信是一款跨平台的通讯工具...",
        "developer": "腾讯科技",
        "version": "8.0.47",
        "version_code": 2600,
        "size_mb": 280.5,
        "rating": 4.5,
        "review_count": 1200,
        "download_count": 15000,
        "tags": ["社交", "聊天", "通讯"],
        "requirements": {
            "android_min": "5.0",
            "android_max": null
        },
        "is_verified": true,
        "is_free": true,
        "release_notes": "1. 修复已知问题\n2. 优化性能",
        "updated_at": "2024-01-01T00:00:00Z"
    }
}
```

### 8.4 安装应用到设备

**POST** `/app-store/apps/{app_id}/install`

**请求体**:
```json
{
    "device_ids": ["dev-001", "dev-002"],  // 可选，不传则安装到当前设备
    "auto_start": true                      // 安装后是否自动启动应用
}
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "task_id": "task-xxx",
        "status": "installing",
        "devices": [
            {
                "device_id": "dev-001",
                "status": "installing",
                "progress": 0
            },
            {
                "device_id": "dev-002",
                "status": "pending",
                "progress": 0
            }
        ]
    }
}
```

### 8.5 批量安装应用

**POST** `/app-store/batch-install`

**请求体**:
```json
{
    "app_ids": ["app-001", "app-002", "app-003"],
    "device_ids": ["dev-001"],
    "install_order": "sequential"  // sequential=顺序安装, parallel=并行安装
}
```

### 8.6 获取安装任务状态

**GET** `/app-store/installations/{task_id}`

**响应**:
```json
{
    "code": 0,
    "data": {
        "task_id": "task-xxx",
        "status": "completed",
        "total": 2,
        "completed": 2,
        "failed": 0,
        "devices": [
            {
                "device_id": "dev-001",
                "status": "completed",
                "progress": 100,
                "installed_at": "2024-01-01T12:00:00Z"
            },
            {
                "device_id": "dev-002",
                "status": "completed",
                "progress": 100,
                "installed_at": "2024-01-01T12:01:00Z"
            }
        ]
    }
}
```

### 8.7 获取设备已安装应用

**GET** `/devices/{device_id}/apps`

**响应**:
```json
{
    "code": 0,
    "data": {
        "total": 25,
        "items": [
            {
                "package_name": "com.tencent.mm",
                "name": "微信",
                "version": "8.0.47",
                "size_mb": 280.5,
                "install_time": "2024-01-01T00:00:00Z",
                "is_system": false,
                "icon_url": "https://cdn.example.com/apps/wechat/icon.png"
            }
        ]
    }
}
```

### 8.8 卸载设备应用

**DELETE** `/devices/{device_id}/apps/{package_name}`

### 8.9 批量卸载应用

**POST** `/devices/{device_id}/apps/batch-uninstall`

**请求体**:
```json
{
    "package_names": ["com.example.app1", "com.example.app2"]
}
```

### 8.10 用户上传应用

**POST** `/app-store/upload`

**请求头**:
```
Content-Type: multipart/form-data
Authorization: Bearer <token>
```

**请求体**:
```
file: APK文件
name: 应用名称（可选，自动从APK读取）
description: 应用描述（可选）
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "user_app_id": "uapp-xxx",
        "name": "我的自定义应用",
        "package_name": "com.example.custom",
        "version": "1.0.0",
        "size_mb": 15.5,
        "icon_url": "https://cdn.example.com/user-apps/uapp-xxx/icon.png",
        "is_shared": false,
        "created_at": "2024-01-01T00:00:00Z"
    }
}
```

### 8.11 获取用户上传的应用

**GET** `/app-store/my-apps`

**响应**:
```json
{
    "code": 0,
    "data": {
        "total": 5,
        "items": [
            {
                "user_app_id": "uapp-xxx",
                "name": "我的自定义应用",
                "package_name": "com.example.custom",
                "version": "1.0.0",
                "size_mb": 15.5,
                "is_shared": false,
                "share_status": null,
                "created_at": "2024-01-01T00:00:00Z"
            }
        ]
    }
}
```

### 8.12 分享应用到市场

**POST** `/app-store/my-apps/{user_app_id}/share`

**请求体**:
```json
{
    "description": "这是一个很棒的应用",
    "category": "tool",
    "tags": ["效率", "工具"]
}
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "user_app_id": "uapp-xxx",
        "share_status": "pending",
        "message": "应用已提交审核，审核通过后将出现在应用市场"
    }
}
```

### 8.13 获取推荐应用

**GET** `/app-store/featured`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| limit | int | 否 | 数量限制，默认 10 |

**响应**:
```json
{
    "code": 0,
    "data": {
        "banners": [
            {
                "app_id": "app-xxx",
                "name": "微信",
                "banner_url": "https://cdn.example.com/banners/wechat.png",
                "link": "/app-store/apps/app-xxx"
            }
        ],
        "featured": [
            {
                "category": "social",
                "name": "热门社交",
                "apps": [...]
            },
            {
                "category": "game",
                "name": "精选游戏",
                "apps": [...]
            }
        ]
    }
}
```

### 8.14 搜索应用

**GET** `/app-store/search`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| q | string | 是 | 搜索关键词 |
| category | string | 否 | 限定分类 |
| page | int | 否 | 页码 |
| page_size | int | 否 | 每页数量 |

### 8.15 检查应用更新

**GET** `/devices/{device_id}/apps/check-updates`

**响应**:
```json
{
    "code": 0,
    "data": {
        "has_updates": true,
        "updates": [
            {
                "package_name": "com.tencent.mm",
                "current_version": "8.0.45",
                "latest_version": "8.0.47",
                "app_id": "app-xxx"
            }
        ]
    }
}
```

### 8.16 批量更新应用

**POST** `/devices/{device_id}/apps/batch-update`

**请求体**:
```json
{
    "package_names": ["com.tencent.mm", "com.alibaba.android.rimet"]
}
```

---

## 9. 代理管理接口

### 9.1 获取代理列表

**GET** `/proxies`

**请求头**:
```
Authorization: Bearer <token>
```

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| status | string | 否 | 筛选状态: active, inactive, error |
| region | string | 否 | 筛选地区: us, jp, kr, sg, hk, tw |
| in_use | bool | 否 | 筛选使用状态 |
| page | int | 否 | 页码，默认 1 |
| page_size | int | 否 | 每页数量，默认 20 |

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "total": 50,
        "page": 1,
        "page_size": 20,
        "items": [
            {
                "proxy_id": "proxy-xxx",
                "name": "美国代理 01",
                "type": "socks5",
                "host": "192.168.1.100",
                "port": 1080,
                "region": "us",
                "tags": ["美国", "高速"],
                "status": "active",
                "latency_ms": 120,
                "in_use": true,
                "device_count": 2,
                "devices": [
                    {"device_id": "dev-001", "name": "设备A"},
                    {"device_id": "dev-002", "name": "设备B"}
                ],
                "created_at": "2024-01-01T00:00:00Z"
            }
        ],
        "stats": {
            "total": 50,
            "active": 45,
            "in_use": 20,
            "error": 5
        }
    }
}
```

### 9.2 创建代理

**POST** `/proxies`

**请求头**:
```
Authorization: Bearer <token>
```

**请求体**:
```json
{
    "name": "美国代理 01",
    "type": "socks5",
    "host": "192.168.1.100",
    "port": 1080,
    "username": "user",
    "password": "pass",
    "region": "us",
    "tags": ["美国", "高速"]
}
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "proxy_id": "proxy-xxx",
        "name": "美国代理 01",
        "status": "active",
        "created_at": "2024-01-01T00:00:00Z"
    }
}
```

### 9.3 批量导入代理

**POST** `/proxies/import`

**请求头**:
```
Authorization: Bearer <token>
Content-Type: text/plain
```

**请求体** (支持多种格式):
```
# 每行一个代理，支持以下格式：
socks5://user:pass@192.168.1.100:1080 # 美国-01
socks5://user:pass@192.168.1.101:1080 # 美国-02
http://192.168.1.102:8080 # 日本-01
192.168.1.103:1080:user:pass # 韩国-01
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "total": 4,
        "success": 3,
        "failed": 1,
        "errors": [
            {"line": 4, "content": "invalid format", "error": "解析失败"}
        ],
        "imported": [
            {"proxy_id": "proxy-001", "name": "美国-01"},
            {"proxy_id": "proxy-002", "name": "美国-02"},
            {"proxy_id": "proxy-003", "name": "日本-01"}
        ]
    }
}
```

### 9.4 获取代理详情

**GET** `/proxies/{proxy_id}`

**请求头**:
```
Authorization: Bearer <token>
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "proxy_id": "proxy-xxx",
        "user_id": "user-xxx",
        "name": "美国代理 01",
        "type": "socks5",
        "host": "192.168.1.100",
        "port": 1080,
        "username": "user",
        "region": "us",
        "tags": ["美国", "高速"],
        "status": "active",
        "latency_ms": 120,
        "last_check": "2024-01-01T00:00:00Z",
        "usage": {
            "device_count": 2,
            "total_devices": 15,
            "devices": [
                {"device_id": "dev-001", "name": "设备A", "bind_at": "2024-01-01T00:00:00Z"},
                {"device_id": "dev-002", "name": "设备B", "bind_at": "2024-01-01T00:00:00Z"}
            ]
        },
        "created_at": "2024-01-01T00:00:00Z",
        "updated_at": "2024-01-01T00:00:00Z"
    }
}
```

### 9.5 更新代理

**PUT** `/proxies/{proxy_id}`

**请求头**:
```
Authorization: Bearer <token>
```

**请求体**:
```json
{
    "name": "美国代理 01 (更新)",
    "username": "newuser",
    "password": "newpass",
    "tags": ["美国", "高速", "稳定"]
}
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "proxy_id": "proxy-xxx",
        "name": "美国代理 01 (更新)",
        "updated_at": "2024-01-01T00:00:00Z"
    }
}
```

### 9.6 删除代理

**DELETE** `/proxies/{proxy_id}`

**请求头**:
```
Authorization: Bearer <token>
```

**响应** (成功):
```json
{
    "code": 0,
    "message": "success",
    "data": null
}
```

**响应** (代理正在使用中):
```json
{
    "code": 4001,
    "message": "代理正在使用中，无法删除",
    "data": {
        "device_count": 2,
        "devices": [
            {"device_id": "dev-001", "name": "设备A"},
            {"device_id": "dev-002", "name": "设备B"}
        ]
    }
}
```

### 9.7 测试代理

**POST** `/proxies/{proxy_id}/test`

**请求头**:
```
Authorization: Bearer <token>
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "proxy_id": "proxy-xxx",
        "success": true,
        "latency_ms": 120,
        "ip": "1.2.3.4",
        "location": {
            "country": "United States",
            "city": "Los Angeles"
        }
    }
}
```

### 9.8 批量测试代理

**POST** `/proxies/batch-test`

**请求头**:
```
Authorization: Bearer <token>
```

**请求体**:
```json
{
    "proxy_ids": ["proxy-001", "proxy-002", "proxy-003"]
}
```

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "total": 3,
        "results": [
            {"proxy_id": "proxy-001", "success": true, "latency_ms": 120},
            {"proxy_id": "proxy-002", "success": true, "latency_ms": 85},
            {"proxy_id": "proxy-003", "success": false, "error": "连接超时"}
        ]
    }
}
```

### 9.9 获取可用代理（供创建设备时选择）

**GET** `/proxies/available`

**请求头**:
```
Authorization: Bearer <token>
```

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| region | string | 否 | 筛选地区 |

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "items": [
            {
                "proxy_id": "proxy-001",
                "name": "美国代理 01",
                "region": "us",
                "latency_ms": 120,
                "in_use": false
            },
            {
                "proxy_id": "proxy-002",
                "name": "日本代理 01",
                "region": "jp",
                "latency_ms": 85,
                "in_use": true,
                "device_count": 1
            }
        ]
    }
}
```

### 9.10 获取可用节点列表（供创建设备时选择）

**GET** `/agents`

**请求头**:
```
Authorization: Bearer <token>
```

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| status | string | 否 | 筛选状态: online, offline |

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": [
        {
            "agent_id": "agent-001",
            "name": "Agent Node 1",
            "host": "192.168.1.100",
            "status": "online",
            "max_devices": 50,
            "device_count": 15,
            "running_count": 12,
            "labels": {
                "platform": "linux/arm64",
                "kvm_supported": "true"
            },
            "resources": {
                "cpu_cores": 8,
                "memory_mb": 32768,
                "used_cpu": 45.2,
                "used_memory": 60.5,
                "cpu_percent": 45.2,
                "memory_percent": 60.5
            },
            "last_heartbeat": "2024-01-01T12:00:00Z"
        }
    ]
}
```

> **说明**: 此接口可供普通用户访问，用于在创建设备时选择指定节点。不选择 `agent_id` 时，系统将自动根据调度策略分配最优节点。

---

## 10. WebSocket 接口

### 10.1 连接端点

**WebSocket** `/ws/device/{device_id}`

**连接参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| token | string | 是 | JWT 认证 Token |

**连接示例**:
```javascript
const ws = new WebSocket(`wss://agent.example.com/ws/device/dev-xxx?token=eyJhbGciOiJIUzI1NiIs...`);
```

### 10.2 消息格式

使用 MessagePack 进行二进制序列化。

#### 客户端 -> 服务端

**触摸事件**:
```json
{
    "type": "touch",
    "action": "down",  // down | move | up
    "x": 540,
    "y": 1170,
    "pointer_id": 0
}
```

**按键事件**:
```json
{
    "type": "key",
    "action": "down",  // down | up
    "keycode": 4,      // Android KeyCode
    "shift": false     // 是否按下 Shift 修饰键
}
```

**文本输入 (用于中文等非 ASCII 字符)**:
```json
{
    "type": "input",
    "text": "你好世界"
}
```

**常用 Android KeyCode**:
| KeyCode | 说明 | KeyCode | 说明 |
|---------|------|---------|------|
| 3 | HOME | 4 | BACK |
| 19-22 | 方向键 | 24-26 | 音量键 |
| 61 | TAB | 66 | ENTER |
| 67 | DEL (退格) | 112 | DELETE |
| 7-16 | 0-9 | 29-54 | A-Z |

**剪贴板同步 (浏览器 → Android)**:
```json
{
    "type": "clipboard",
    "source": "browser",
    "text": "从电脑复制的文字内容"
}
```

**命令**:
```json
{
    "type": "command",
    "action": "screenshot"  // screenshot | start_automation | stop_automation
}
```

#### 服务端 -> 客户端

**视频帧**:
```json
{
    "type": "video",
    "pts": 1234567890,  // 时间戳 (微秒)
    "is_keyframe": true,
    "data": <binary H.264 data>
}
```

**状态更新**:
```json
{
    "type": "status",
    "device_status": "running",
    "automation_status": "running",
    "fps": 60,
    "bitrate": 8000000
}
```

**截图响应**:
```json
{
    "type": "screenshot",
    "format": "jpeg",
    "width": 1080,
    "height": 2340,
    "data": <binary JPEG data>
}
```

**错误消息**:
```json
{
    "type": "error",
    "code": 2001,
    "message": "设备未运行"
}
```

**剪贴板同步 (Android → 浏览器)**:
```json
{
    "type": "clipboard",
    "source": "android",
    "text": "从云手机复制的文字内容"
}
```

### 10.3 常用按键码

| 按键码 | 说明 |
|-------|------|
| 3 | HOME |
| 4 | BACK |
| 24 | VOLUME_UP |
| 25 | VOLUME_DOWN |
| 26 | POWER |
| 66 | ENTER |
| 67 | DEL (退格) |

---

## 11. Webhook 通知

### 11.1 事件类型

| 事件 | 说明 |
|-----|------|
| device.created | 设备创建完成 |
| device.started | 设备启动完成 |
| device.stopped | 设备停止完成 |
| device.deleted | 设备删除完成 |
| automation.started | 自动化启动 |
| automation.stopped | 自动化停止 |
| automation.error | 自动化错误 |
| backup.started | 备份开始创建 |
| backup.created | 备份创建完成（含上传） |
| backup.uploading | 备份正在上传 |
| backup.completed | 备份完成（等同于 backup.created） |
| backup.failed | 备份失败 |
| backup.deleted | 备份删除完成 |
| backup.restored | 备份恢复完成 |

### 11.2 Webhook 格式

**POST** `{webhook_url}`

```json
{
    "event": "device.started",
    "timestamp": "2024-01-01T00:00:00Z",
    "data": {
        "device_id": "dev-xxx-001",
        "user_id": "user-xxx",
        "status": "running"
    }
}
```

**备份事件示例:**

```json
// backup.started
{
    "event": "backup.started",
    "timestamp": "2024-01-01T12:00:00Z",
    "data": {
        "backup_id": "backup-20240101120000",
        "device_id": "dev-xxx-001",
        "user_id": "user-xxx",
        "name": "每日备份"
    }
}

// backup.completed
{
    "event": "backup.completed",
    "timestamp": "2024-01-01T12:03:00Z",
    "data": {
        "backup_id": "backup-20240101120000",
        "device_id": "dev-xxx-001",
        "user_id": "user-xxx",
        "name": "每日备份",
        "size_mb": 1024.5,
        "minio_key": "backups/backup-20240101120000.tar.zst"
    }
}

// backup.failed
{
    "event": "backup.failed",
    "timestamp": "2024-01-01T12:01:30Z",
    "data": {
        "backup_id": "backup-20240101120000",
        "device_id": "dev-xxx-001",
        "user_id": "user-xxx",
        "error_code": 4002,
        "error_message": "docker commit failed: container not found"
    }
}

// backup.restored
{
    "event": "backup.restored",
    "timestamp": "2024-01-01T14:00:00Z",
    "data": {
        "backup_id": "backup-20240101120000",
        "source_device_id": "dev-xxx-001",
        "target_device_id": "dev-xxx-002",
        "user_id": "user-xxx"
    }
}
```

---

## 12. 限流策略

| 接口 | 限制 |
|-----|------|
| 认证接口 | 10 次/分钟/IP |
| 设备创建 | 5 次/小时/用户 |
| 备份创建 | 10 次/天/用户 |
| 备份下载 | 20 次/小时/用户 |
| 备份恢复 | 5 次/小时/用户 |
| 备份删除 | 30 次/小时/用户 |
| 其他接口 | 100 次/分钟/用户 |

### 12.1 备份配额

| 配额项 | 默认值 | 说明 |
|-------|-------|------|
| 单用户最大备份数 | 100 | 超过后需删除旧备份 |
| 单用户最大存储空间 | 500 GB | 超过后需删除旧备份 |
| 单设备最大备份数 | 20 | 防止单设备占用过多 |
| 备份文件保留期 | 永久 | 除非手动删除或配额触发清理 |

---

## 13. 管理员接口

管理员接口需要 `admin` 或 `super_admin` 角色权限。

### 13.1 用户管理

#### 9.1.1 获取用户列表

**GET** `/admin/users`

**请求头**:
```
Authorization: Bearer <token>
```

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| role | string | 否 | 筛选角色: trial, user, admin |
| status | string | 否 | 筛选状态: active, suspended |
| search | string | 否 | 搜索用户名或邮箱 |
| page | int | 否 | 页码 |
| page_size | int | 否 | 每页数量 |

**响应**:
```json
{
    "code": 0,
    "data": {
        "total": 150,
        "items": [
            {
                "user_id": "user-xxx",
                "username": "user001",
                "email": "user@example.com",
                "role": "user",
                "status": "active",
                "plan": {
                    "name": "基础版",
                    "expires_at": "2025-01-01T00:00:00Z"
                },
                "usage": {
                    "devices": 2,
                    "backups": 5,
                    "backup_storage_gb": 12.5
                },
                "created_at": "2024-01-01T00:00:00Z"
            }
        ]
    }
}
```

#### 9.1.2 获取用户详情

**GET** `/admin/users/{user_id}`

#### 9.1.3 修改用户信息

**PUT** `/admin/users/{user_id}`

**请求体**:
```json
{
    "username": "new_username",
    "email": "new@example.com"
}
```

#### 9.1.4 修改用户角色

**PUT** `/admin/users/{user_id}/role`

**请求体**:
```json
{
    "role": "admin"
}
```

| 角色 | 需要权限 |
|-----|---------|
| trial, user | admin |
| admin | super_admin |
| super_admin | 不允许修改 |

#### 9.1.5 修改用户配额

**PUT** `/admin/users/{user_id}/quota`

**请求体**:
```json
{
    "max_devices": 10,
    "max_running_devices": 5,
    "max_backups": 50,
    "max_backup_storage_gb": 100,
    "max_daily_backups": 20,
    "max_proxies": 10,
    "max_scripts": 20
}
```

#### 9.1.6 暂停用户

**POST** `/admin/users/{user_id}/suspend`

**请求体**:
```json
{
    "reason": "违规使用"
}
```

**效果**:
- 用户无法登录
- 所有设备停止运行
- 数据保留

#### 9.1.7 激活用户

**POST** `/admin/users/{user_id}/activate`

#### 9.1.8 删除用户

**DELETE** `/admin/users/{user_id}`

**效果**:
- 删除所有设备
- 删除所有备份
- 删除所有脚本
- 软删除用户记录

### 13.2 系统概览

#### 9.2.1 获取系统概览

**GET** `/admin/overview`

**响应**:
```json
{
    "code": 0,
    "data": {
        "users": {
            "total": 150,
            "active": 120,
            "trial": 30,
            "suspended": 5,
            "new_today": 3
        },
        "devices": {
            "total": 350,
            "running": 180,
            "stopped": 165,
            "error": 5
        },
        "backups": {
            "total": 1200,
            "storage_gb": 1250.5,
            "created_today": 25
        },
        "agents": {
            "total": 5,
            "online": 4,
            "offline": 1,
            "total_capacity": 100,
            "used_capacity": 65
        },
        "revenue": {
            "monthly": 15000,
            "yearly": 150000
        }
    }
}
```

#### 9.2.2 获取 Agent 列表

**GET** `/admin/agents`

**响应**:
```json
{
    "code": 0,
    "data": {
        "items": [
            {
                "agent_id": "agent-001",
                "region": "cn-east-1",
                "status": "online",
                "capacity": {
                    "max_devices": 20,
                    "current_devices": 15,
                    "cpu_percent": 65,
                    "memory_percent": 70
                },
                "last_heartbeat": "2024-01-01T12:00:00Z"
            }
        ]
    }
}
```

### 13.3 套餐管理

#### 9.3.1 创建套餐

**POST** `/admin/plans`

**请求体**:
```json
{
    "plan_id": "plan-enterprise",
    "name": "企业版",
    "description": "适合企业用户",
    "price": {
        "monthly": 499,
        "yearly": 4999
    },
    "quota": {
        "max_devices": 50,
        "max_running_devices": 20,
        "max_backups": 200,
        "max_backup_storage_gb": 500,
        "max_daily_backups": 100,
        "max_proxies": 100,
        "max_scripts": 100
    },
    "features": [
        "4K 视频流",
        "120 FPS",
        "GPU 加速",
        "专属客服"
    ]
}
```

#### 9.3.2 更新套餐

**PUT** `/admin/plans/{plan_id}`

#### 9.3.3 禁用/启用套餐

**POST** `/admin/plans/{plan_id}/disable`
**POST** `/admin/plans/{plan_id}/enable`

### 13.4 协助模式管理

#### 9.4.1 发起协助请求

**POST** `/admin/assist/request`

**权限**: operator, support

**请求体**:
```json
{
    "user_id": "user-xxx",
    "device_id": "dev-xxx",
    "reason": "用户反馈触摸不响应，需要排查",
    "duration_minutes": 30
}
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "request_id": "assist-xxx",
        "status": "pending",
        "expires_at": "2024-01-01T12:30:00Z"
    }
}
```

#### 9.4.2 查看协助请求状态

**GET** `/admin/assist/{request_id}`

#### 9.4.3 结束协助

**POST** `/admin/assist/{request_id}/end`

### 13.5 审计日志

#### 9.5.1 查看操作日志

**GET** `/admin/audit/logs`

**权限**: super_admin, admin, auditor

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| user_id | string | 否 | 筛选用户 |
| action | string | 否 | 操作类型 |
| start_time | string | 否 | 开始时间 |
| end_time | string | 否 | 结束时间 |
| page | int | 否 | 页码 |
| page_size | int | 否 | 每页数量 |

**响应**:
```json
{
    "code": 0,
    "data": {
        "total": 1500,
        "items": [
            {
                "log_id": "log-xxx",
                "user_id": "user-xxx",
                "username": "user001",
                "action": "device.create",
                "resource": {
                    "type": "device",
                    "id": "dev-xxx"
                },
                "details": {
                    "device_name": "My Device",
                    "android_version": "12"
                },
                "ip": "192.168.1.100",
                "user_agent": "Mozilla/5.0...",
                "created_at": "2024-01-01T12:00:00Z"
            }
        ]
    }
}
```

---

## 14. 代理商接口

代理商接口需要 `reseller` 角色权限。

### 14.1 下级用户管理

#### 14.1.1 获取下级用户列表

**GET** `/reseller/users`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| level | int | 否 | 层级: 1=直接下级, 2=二级下级 |
| status | string | 否 | 筛选状态 |
| search | string | 否 | 搜索用户名或邮箱 |
| page | int | 否 | 页码 |

**响应**:
```json
{
    "code": 0,
    "data": {
        "total": 50,
        "items": [
            {
                "user_id": "user-xxx",
                "username": "sub_user001",
                "email": "sub@example.com",
                "role": "user",
                "level": 1,
                "plan": {
                    "name": "基础版",
                    "expires_at": "2025-01-01T00:00:00Z"
                },
                "usage": {
                    "devices": 2,
                    "backups": 5
                },
                "status": "active",
                "created_at": "2024-01-01T00:00:00Z"
            }
        ]
    }
}
```

#### 14.1.2 创建下级用户

**POST** `/reseller/users`

**请求体**:
```json
{
    "username": "sub_user002",
    "email": "sub2@example.com",
    "password": "Password123!",
    "plan_id": "plan-basic",
    "custom_price": {
        "monthly": 89
    }
}
```

#### 14.1.3 修改下级用户配额

**PUT** `/reseller/users/{user_id}/quota`

**请求体**:
```json
{
    "max_devices": 10,
    "max_running_devices": 5
}
```

### 14.2 定价管理

#### 14.2.1 获取自定义定价

**GET** `/reseller/pricing`

**响应**:
```json
{
    "code": 0,
    "data": {
        "plans": [
            {
                "plan_id": "plan-basic",
                "original_price": { "monthly": 99, "yearly": 999 },
                "custom_price": { "monthly": 89, "yearly": 899 },
                "enabled": true
            }
        ]
    }
}
```

#### 14.2.2 设置自定义定价

**PUT** `/reseller/pricing`

**请求体**:
```json
{
    "plans": [
        {
            "plan_id": "plan-basic",
            "custom_price": { "monthly": 89, "yearly": 899 },
            "enabled": true
        }
    ]
}
```

### 14.3 收益统计

#### 14.3.1 获取收益概览

**GET** `/reseller/revenue/overview`

**响应**:
```json
{
    "code": 0,
    "data": {
        "total_users": 50,
        "active_users": 45,
        "this_month": {
            "revenue": 4500,
            "commission": 450,
            "new_users": 5
        },
        "last_month": {
            "revenue": 4200,
            "commission": 420
        },
        "pending_commission": 150,
        "withdrawn_commission": 1200
    }
}
```

#### 14.3.2 获取收益明细

**GET** `/reseller/revenue/transactions`

---

## 15. 企业团队接口

企业团队接口需要 `enterprise` 角色权限。

### 15.1 团队成员管理

#### 15.1.1 获取团队成员列表

**GET** `/team/members`

**响应**:
```json
{
    "code": 0,
    "data": {
        "total": 5,
        "items": [
            {
                "user_id": "user-yyy",
                "username": "team_member1",
                "email": "member1@company.com",
                "role": "team_admin",
                "permissions": ["device:read", "device:write", "backup:read", "backup:write"],
                "joined_at": "2024-01-01T00:00:00Z"
            }
        ]
    }
}
```

#### 15.1.2 邀请团队成员

**POST** `/team/members/invite`

**请求体**:
```json
{
    "email": "new_member@company.com",
    "role": "team_member",
    "permissions": ["device:read", "device:write"]
}
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "invite_id": "invite-xxx",
        "invite_url": "https://app.example.com/invite/xxx",
        "expires_at": "2024-01-08T00:00:00Z"
    }
}
```

#### 15.1.3 移除团队成员

**DELETE** `/team/members/{user_id}`

#### 15.1.4 修改成员权限

**PUT** `/team/members/{user_id}/permissions`

**请求体**:
```json
{
    "role": "team_admin",
    "permissions": ["device:read", "device:write", "backup:read", "backup:write", "team:manage"]
}
```

### 15.2 设备共享

#### 15.2.1 获取共享设备列表

**GET** `/team/devices`

#### 15.2.2 设置设备共享

**PUT** `/team/devices/{device_id}/sharing`

**请求体**:
```json
{
    "shared": true,
    "shared_with": ["user-yyy", "user-zzz"]
}
```

### 15.3 团队配额

#### 15.3.1 获取团队配额使用情况

**GET** `/team/usage`

**响应**:
```json
{
    "code": 0,
    "data": {
        "quota": {
            "max_devices": 50,
            "max_running_devices": 20,
            "max_team_members": 20
        },
        "usage": {
            "devices": 15,
            "running_devices": 8,
            "team_members": 5
        },
        "members": [
            {
                "user_id": "user-yyy",
                "username": "team_member1",
                "usage": {
                    "devices": 3,
                    "running_devices": 1
                }
            }
        ]
    }
}
```

---

## 16. 时长计费接口

### 16.1 余额查询

**GET** `/billing/balance`

**响应**:
```json
{
    "code": 0,
    "data": {
        "balance": {
            "minutes": 500,
            "total_purchased": 1000,
            "total_used": 500,
            "total_gifted": 200
        },
        "billing": {
            "low_balance_threshold": 30,
            "auto_stop_on_empty": true,
            "notify_on_low_balance": true
        },
        "running_devices": 2,
        "estimated_hours": 4.17
    }
}
```

### 16.2 交易记录

**GET** `/billing/transactions`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| type | string | 否 | 筛选类型: deduct, recharge, gift, refund |
| start_date | string | 否 | 开始日期 |
| end_date | string | 否 | 结束日期 |
| page | int | 否 | 页码 |
| page_size | int | 否 | 每页数量 |

**响应**:
```json
{
    "code": 0,
    "data": {
        "total": 150,
        "items": [
            {
                "transaction_id": "txn-xxx",
                "type": "deduct",
                "amount": -3,
                "balance_before": 503,
                "balance_after": 500,
                "reference": {
                    "type": "device_usage",
                    "device_id": "dev-001"
                },
                "description": "设备 dev-001 使用 3 分钟",
                "created_at": "2024-01-01T10:15:00Z"
            },
            {
                "transaction_id": "txn-yyy",
                "type": "recharge",
                "amount": 550,
                "balance_before": 0,
                "balance_after": 550,
                "reference": {
                    "type": "recharge",
                    "order_id": "order-xxx"
                },
                "description": "管理员充值: 500分钟套餐",
                "created_at": "2024-01-01T09:00:00Z"
            },
            {
                "transaction_id": "txn-zzz",
                "type": "gift",
                "amount": 100,
                "balance_before": 400,
                "balance_after": 500,
                "reference": {
                    "type": "gift_in",
                    "from_user_id": "user-admin"
                },
                "description": "获赠时长: 新用户福利",
                "created_at": "2024-01-01T08:00:00Z"
            }
        ],
        "summary": {
            "total_received": 1000,
            "total_used": 500,
            "total_gifted": 100
        }
    }
}
```

### 16.3 使用统计

**GET** `/billing/usage`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| period | string | 否 | 统计周期: today, week, month, all |
| start_date | string | 否 | 自定义开始日期 |
| end_date | string | 否 | 自定义结束日期 |

**响应**:
```json
{
    "code": 0,
    "data": {
        "period": {
            "start": "2024-01-01",
            "end": "2024-01-31"
        },
        "summary": {
            "total_minutes": 1500,
            "total_sessions": 45,
            "avg_daily_minutes": 50,
            "max_concurrent_devices": 3
        },
        "daily": [
            {
                "date": "2024-01-01",
                "minutes": 45,
                "sessions": 3
            },
            {
                "date": "2024-01-02",
                "minutes": 60,
                "sessions": 5
            }
        ],
        "by_device": [
            {
                "device_id": "dev-001",
                "device_name": "My Device 1",
                "minutes": 800,
                "sessions": 20
            },
            {
                "device_id": "dev-002",
                "device_name": "My Device 2",
                "minutes": 700,
                "sessions": 25
            }
        ]
    }
}
```

### 16.4 设备使用记录

**GET** `/billing/sessions`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| device_id | string | 否 | 筛选设备 |
| start_date | string | 否 | 开始日期 |
| end_date | string | 否 | 结束日期 |
| page | int | 否 | 页码 |
| page_size | int | 否 | 每页数量 |

**响应**:
```json
{
    "code": 0,
    "data": {
        "total": 100,
        "items": [
            {
                "session_id": "session-xxx",
                "device_id": "dev-001",
                "device_name": "My Device 1",
                "started_at": "2024-01-01T10:00:00Z",
                "ended_at": "2024-01-01T10:30:00Z",
                "duration_minutes": 30,
                "minutes_charged": 30,
                "end_reason": "user_stop"
            }
        ]
    }
}
```

### 16.5 更新计费设置

**PUT** `/billing/settings`

**请求体**:
```json
{
    "low_balance_threshold": 50,
    "auto_stop_on_empty": true,
    "notify_on_low_balance": true
}
```

### 16.6 获取配额价格表

**GET** `/billing/quota/prices`

获取可购买的配额类型和价格。

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": [
        { "type": "storage", "quantity": 10, "cost_minutes": 100, "description": "10GB 存储空间" },
        { "type": "storage", "quantity": 50, "cost_minutes": 400, "description": "50GB 存储空间" },
        { "type": "storage", "quantity": 100, "cost_minutes": 700, "description": "100GB 存储空间" },
        { "type": "backups", "quantity": 5, "cost_minutes": 50, "description": "5个备份位" },
        { "type": "backups", "quantity": 10, "cost_minutes": 90, "description": "10个备份位" },
        { "type": "backups", "quantity": 50, "cost_minutes": 400, "description": "50个备份位" },
        { "type": "devices", "quantity": 5, "cost_minutes": 200, "description": "5个设备位" },
        { "type": "devices", "quantity": 10, "cost_minutes": 350, "description": "10个设备位" }
    ]
}
```

### 16.7 购买配额

**POST** `/billing/quota/purchase`

使用账户余额购买额外的配额。

**请求体**:
```json
{
    "type": "storage",
    "quantity": 10
}
```

| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| type | string | 是 | 配额类型: storage, backups, devices |
| quantity | int | 是 | 购买数量（必须匹配价格表中的选项） |

**响应**:
```json
{
    "code": 0,
    "message": "success",
    "data": {
        "quota_type": "storage",
        "added": 10,
        "new_limit": 60,
        "cost_minutes": 100
    }
}
```

**错误码**:
| 错误码 | 说明 |
|-------|------|
| 5001 | 余额不足 |
| 1004 | 无效的配额类型或数量 |

---

## 17. 代理商时长管理接口

### 17.1 查询代理商余额

**GET** `/reseller/balance`

**响应**:
```json
{
    "code": 0,
    "data": {
        "balance": {
            "minutes": 5000,
            "total_purchased": 10000,
            "total_used": 3000,
            "total_gifted_out": 2000
        },
        "sub_users": {
            "total": 50,
            "active": 40
        },
        "summary": {
            "this_month_gifted": 500,
            "this_month_revenue": 1000
        }
    }
}
```

### 17.2 赠送时长给下级用户

**POST** `/reseller/users/:user_id/gift`

**请求体**:
```json
{
    "minutes": 100,
    "message": "新用户福利"
}
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "transaction_id": "txn-xxx",
        "from_balance": 5100,
        "to_balance": 5000,
        "gifted_minutes": 100,
        "target_user": {
            "user_id": "user-xxx",
            "username": "sub_user001",
            "new_balance": 200
        }
    }
}
```

**错误码**:
| 错误码 | 说明 |
|-------|------|
| 4001 | 余额不足 |
| 4002 | 目标用户不是您的下级 |
| 4003 | 赠送数量必须大于0 |

---

## 18. 管理员计费管理接口

### 18.1 增加用户余额

**POST** `/admin/users/:user_id/balance`

**请求体**:
```json
{
    "minutes": 100,
    "type": "gift",              // gift=赠送, deduct=扣减, refund=退还
    "message": "系统补偿"
}
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "transaction_id": "txn-xxx",
        "user_id": "user-xxx",
        "balance_before": 100,
        "balance_after": 200,
        "amount": 100
    }
}
```

### 18.2 计费概览

**GET** `/admin/billing/overview`

**响应**:
```json
{
    "code": 0,
    "data": {
        "summary": {
            "total_balance_minutes": 50000,
            "total_users_with_balance": 200,
            "total_minutes_used_today": 5000,
            "total_minutes_used_month": 150000
        },
        "transactions": {
            "today_count": 50,
            "today_minutes": 500,
            "month_count": 1500,
            "month_minutes": 15000
        },
        "alerts": {
            "low_balance_users": 30,
            "empty_balance_users": 10,
            "auto_stopped_devices": 5
        }
    }
}
```

### 18.3 时长调整记录

**GET** `/admin/billing/transactions`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| user_id | string | 否 | 筛选用户 |
| type | string | 否 | 类型: gift, deduct, refund |
| start_date | string | 否 | 开始日期 |
| end_date | string | 否 | 结束日期 |
| page | int | 否 | 页码 |

**响应**:
```json
{
    "code": 0,
    "data": {
        "total": 500,
        "items": [
            {
                "transaction_id": "txn-xxx",
                "user_id": "user-xxx",
                "username": "user001",
                "type": "gift",
                "amount": 500,
                "balance_before": 0,
                "balance_after": 500,
                "operator": "admin-xxx",
                "message": "新用户福利",
                "created_at": "2024-01-01T10:00:00Z"
            }
        ]
    }
}
```

---

## 19. 文件传输接口

### 19.1 上传文件到设备

**POST** `/devices/{device_id}/files/upload`

**请求头**:
```
Authorization: Bearer <token>
Content-Type: multipart/form-data
```

**请求体**:
| 字段 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| file | file | 是 | 要上传的文件 |
| path | string | 否 | 目标路径，默认 /sdcard/Download/ |
| overwrite | bool | 否 | 是否覆盖已存在文件，默认 false |

**响应**:
```json
{
    "code": 0,
    "data": {
        "file_id": "file-xxx",
        "device_id": "dev-001",
        "path": "/sdcard/Download/app.apk",
        "name": "app.apk",
        "size": 50000000,
        "uploaded_at": "2024-01-01T10:00:00Z"
    }
}
```

### 19.2 从设备下载文件

**GET** `/devices/{device_id}/files/download`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| path | string | 是 | 文件路径 |

**响应**:
```
Content-Type: application/octet-stream
Content-Disposition: attachment; filename="app.apk"

[二进制文件数据]
```

### 19.3 浏览设备文件

**GET** `/devices/{device_id}/files`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| path | string | 否 | 目录路径，默认 /sdcard/ |

**响应**:
```json
{
    "code": 0,
    "data": {
        "path": "/sdcard/",
        "items": [
            {
                "name": "Download",
                "type": "directory",
                "size": 0,
                "modified_at": "2024-01-01T00:00:00Z"
            },
            {
                "name": "test.txt",
                "type": "file",
                "size": 1024,
                "modified_at": "2024-01-01T10:00:00Z"
            }
        ]
    }
}
```

### 19.4 删除设备文件

**DELETE** `/devices/{device_id}/files`

**请求体**:
```json
{
    "path": "/sdcard/test.txt"
}
```

### 19.5 批量上传文件

**POST** `/devices/{device_id}/files/batch-upload`

**请求头**:
```
Content-Type: multipart/form-data
```

**请求体**:
| 字段 | 类型 | 说明 |
|-----|------|------|
| files | file[] | 多个文件 |
| path | string | 目标目录 |

**响应**:
```json
{
    "code": 0,
    "data": {
        "success": [
            {"name": "file1.apk", "path": "/sdcard/file1.apk"},
            {"name": "file2.apk", "path": "/sdcard/file2.apk"}
        ],
        "failed": [
            {"name": "file3.apk", "reason": "文件已存在"}
        ]
    }
}
```

### 19.6 安装 APK 文件

**POST** `/devices/{device_id}/files/install-apk`

**请求体**:
```json
{
    "path": "/sdcard/Download/app.apk"
}
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "package_name": "com.example.app",
        "version": "1.0.0",
        "installed_at": "2024-01-01T10:00:00Z"
    }
}
```

---

## 20. 通知系统接口

### 20.1 获取通知列表

**GET** `/notifications`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| type | string | 否 | 类型: system, billing, device, security |
| read | bool | 否 | 是否已读 |
| page | int | 否 | 页码 |

**响应**:
```json
{
    "code": 0,
    "data": {
        "total": 50,
        "unread_count": 5,
        "items": [
            {
                "notification_id": "notif-xxx",
                "type": "billing",
                "title": "余额不足提醒",
                "message": "您的时长余额已低于 30 分钟",
                "read": false,
                "created_at": "2024-01-01T10:00:00Z"
            }
        ]
    }
}
```

### 20.2 标记通知已读

**POST** `/notifications/read`

**请求体**:
```json
{
    "notification_ids": ["notif-001", "notif-002"]
}
```

**POST** `/notifications/read-all` - 全部标记已读

### 20.3 获取通知设置

**GET** `/notifications/settings`

**响应**:
```json
{
    "code": 0,
    "data": {
        "channels": {
            "email": true,
            "sms": false,
            "in_app": true
        },
        "types": {
            "billing": {
                "low_balance": true,
                "balance_empty": true,
                "recharge_success": true
            },
            "device": {
                "auto_stop": true,
                "backup_complete": true,
                "offline": true
            },
            "security": {
                "new_login": true,
                "password_change": true
            },
            "automation": {
                "task_complete": true,
                "task_failed": true
            }
        }
    }
}
```

### 20.4 更新通知设置

**PUT** `/notifications/settings`

**请求体**:
```json
{
    "channels": {
        "email": true,
        "sms": true
    },
    "types": {
        "billing": {
            "low_balance": true
        }
    }
}
```

### 20.5 删除通知

**DELETE** `/notifications/{notification_id}`

**DELETE** `/notifications` - 删除所有已读通知

---

## 21. API Key 管理接口

### 21.1 获取 API Key 列表

**GET** `/api-keys`

**响应**:
```json
{
    "code": 0,
    "data": {
        "items": [
            {
                "key_id": "key-xxx",
                "name": "自动化脚本",
                "prefix": "cp_live_abc...",
                "permissions": ["device:read", "device:write"],
                "rate_limit": 1000,
                "last_used_at": "2024-01-01T10:00:00Z",
                "expires_at": "2025-01-01T00:00:00Z",
                "created_at": "2024-01-01T00:00:00Z"
            }
        ]
    }
}
```

### 21.2 创建 API Key

**POST** `/api-keys`

**请求体**:
```json
{
    "name": "自动化脚本",
    "permissions": ["device:read", "device:write", "automation:read", "automation:write"],
    "rate_limit": 1000,
    "expires_in_days": 365
}
```

**响应**:
```json
{
    "code": 0,
    "data": {
        "key_id": "key-xxx",
        "name": "自动化脚本",
        "key": "cp_live_abcdefghijklmnopqrstuvwxyz123456",
        "permissions": ["device:read", "device:write", "automation:read", "automation:write"],
        "expires_at": "2025-01-01T00:00:00Z",
        "warning": "请妥善保存 API Key，此密钥只会显示一次"
    }
}
```

### 21.3 更新 API Key

**PUT** `/api-keys/{key_id}`

**请求体**:
```json
{
    "name": "新名称",
    "permissions": ["device:read"],
    "rate_limit": 500
}
```

### 21.4 删除 API Key

**DELETE** `/api-keys/{key_id}`

### 21.5 重新生成 API Key

**POST** `/api-keys/{key_id}/regenerate`

**响应**:
```json
{
    "code": 0,
    "data": {
        "key_id": "key-xxx",
        "key": "cp_live_newkey...",
        "warning": "旧密钥已失效，请更新您的应用程序"
    }
}
```

---

## 22. 安全与审计接口

### 22.1 获取登录历史

**GET** `/security/login-history`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| page | int | 否 | 页码 |
| start_date | string | 否 | 开始日期 |
| end_date | string | 否 | 结束日期 |

**响应**:
```json
{
    "code": 0,
    "data": {
        "items": [
            {
                "login_id": "login-xxx",
                "ip": "192.168.1.100",
                "location": "上海, 中国",
                "device": "Chrome on Windows",
                "status": "success",
                "timestamp": "2024-01-01T10:00:00Z"
            },
            {
                "login_id": "login-yyy",
                "ip": "10.0.0.1",
                "location": "未知",
                "device": "Unknown",
                "status": "failed",
                "reason": "密码错误",
                "timestamp": "2024-01-01T09:00:00Z"
            }
        ]
    }
}
```

### 22.2 获取操作日志

**GET** `/security/audit-logs`

**查询参数**:
| 参数 | 类型 | 必填 | 说明 |
|-----|------|-----|------|
| action | string | 否 | 操作类型: create, update, delete, login |
| resource_type | string | 否 | 资源类型: device, backup, script |
| page | int | 否 | 页码 |

**响应**:
```json
{
    "code": 0,
    "data": {
        "items": [
            {
                "log_id": "log-xxx",
                "action": "create",
                "resource_type": "device",
                "resource_id": "dev-001",
                "details": {
                    "name": "My Device",
                    "android_version": "12"
                },
                "ip": "192.168.1.100",
                "timestamp": "2024-01-01T10:00:00Z"
            }
        ]
    }
}
```

### 22.3 IP 白名单管理

**GET** `/security/ip-whitelist`

**响应**:
```json
{
    "code": 0,
    "data": {
        "enabled": true,
        "items": [
            {
                "whitelist_id": "wl-xxx",
                "ip": "192.168.1.0/24",
                "description": "办公室网络",
                "created_at": "2024-01-01T00:00:00Z"
            }
        ]
    }
}
```

**POST** `/security/ip-whitelist`

**请求体**:
```json
{
    "ip": "10.0.0.0/8",
    "description": "内网"
}
```

**DELETE** `/security/ip-whitelist/{whitelist_id}`

**PUT** `/security/ip-whitelist/toggle`

**请求体**:
```json
{
    "enabled": true
}
```

---

## 23. 系统健康检查

### 23.1 API 健康检查

**GET** `/health`

**无需认证**

**响应**:
```json
{
    "status": "healthy",
    "timestamp": "2024-01-01T10:00:00Z",
    "version": "1.0.0",
    "services": {
        "database": "healthy",
        "storage": "healthy",
        "message_queue": "healthy"
    }
}
```

### 23.2 就绪检查

**GET** `/ready`

**无需认证**

用于 K8s 就绪探针。

### 23.3 存活检查

**GET** `/live`

**无需认证**

用于 K8s 存活探针。

---

## 24. SDK 示例

### 24.1 JavaScript/TypeScript

```typescript
import { CloudPhoneClient } from '@cloudphone/sdk';

const client = new CloudPhoneClient({
    baseUrl: 'https://api.example.com',
    token: 'eyJhbGciOiJIUzI1NiIs...'
});

// 获取设备列表
const devices = await client.devices.list();

// 创建设备
const device = await client.devices.create({
    name: 'My Device',
    config: { width: 1080, height: 2340 }
});

// 连接设备
const connection = await client.connect(device.device_id);

// 发送触摸事件
connection.touch(540, 1170, 'down');
connection.touch(540, 1500, 'move');
connection.touch(540, 1500, 'up');

// 监听视频帧
connection.on('video', (frame) => {
    decoder.decode(frame.data);
});
```

### 24.2 Python

```python
from cloudphone import CloudPhoneClient

client = CloudPhoneClient(
    base_url='https://api.example.com',
    token='eyJhbGciOiJIUzI1NiIs...'
)

# 获取设备列表
devices = client.devices.list()

# 创建设备
device = client.devices.create(
    name='My Device',
    config={'width': 1080, 'height': 2340}
)

# 启动自动化
client.automation.start(device.device_id, script_id='script-xxx')
```
