# 备份与跨 Agent 迁移方案

## 概述

本文档描述云手机系统的容器备份和跨 Agent 迁移实现方案。

## 技术方案：Docker commit + save

### 方案对比

| 方案 | 优点 | 缺点 |
|------|------|------|
| docker export | 文件较小 | 只导出文件系统，丢失容器配置，恢复复杂 |
| **docker commit + save** | 完整镜像，标准格式，恢复简单 | 文件稍大，需要额外保存运行时配置 |

我们选择 **docker commit + save** 方案，因为：
1. 生成标准 Docker 镜像格式
2. 跨 Agent 恢复更可靠
3. 支持完整的容器状态迁移

### 备份流程

```
备份流程:
┌─────────────────────────────────────────────────────────────┐
│  1. docker commit {container} cloudphone-backup:{device_id} │
│     - 自动 pause 保证数据一致性                              │
│     - 容器状态完整保存到镜像                                 │
│                                                             │
│  2. docker save -o {device_id}.tar cloudphone-backup:{device_id} │
│     - 导出镜像为 tar 文件                                    │
│                                                             │
│  3. 生成 manifest.json                                      │
│     - 记录设备配置（CPU、内存、分辨率等）                     │
│     - 记录原始 Agent ID                                     │
│                                                             │
│  4. 上传 tar + manifest 到 MinIO                            │
│     - 路径: {user_id}/{device_id}/latest.tar                │
│     - 路径: {user_id}/{device_id}/latest.json               │
│                                                             │
│  5. 清理本地资源                                            │
│     - docker rm -f {container}  # 删除容器                  │
│     - docker rmi cloudphone-backup:{device_id}  # 删除镜像  │
│     - rm {device_id}.tar        # 删除临时文件              │
└─────────────────────────────────────────────────────────────┘
```

### 恢复流程

```
恢复流程:
┌─────────────────────────────────────────────────────────────┐
│  1. 从 MinIO 下载 tar + manifest                            │
│                                                             │
│  2. docker load -i {device_id}.tar                          │
│     - 加载镜像到本地 Docker                                  │
│                                                             │
│  3. 根据 manifest 配置创建容器                              │
│     - CPU、内存限制                                         │
│     - 网络、端口映射                                        │
│     - Android 参数（分辨率、DPI、FPS）                       │
│                                                             │
│  4. 启动容器并等待 ADB 就绪                                  │
│                                                             │
│  5. 清理临时文件                                            │
│     - rm {device_id}.tar                                    │
│     (镜像保留，因为容器在运行)                               │
└─────────────────────────────────────────────────────────────┘
```

## 存储结构

```
MinIO (cloudphone-backups bucket):
─────────────────────────────────────────────────────────
{user_id}/
  └── {device_id}/
      ├── latest.tar           # 最新备份镜像
      ├── latest.json          # 最新备份 manifest
      ├── standby.tar          # 备用备份镜像
      └── standby.json         # 备用备份 manifest
```

## manifest.json 结构

```json
{
  "version": "1.0",
  "identity": {
    "backup_id": "bkp_1710844800000000",
    "device_id": "device_abc123",
    "device_name": "我的测试机",
    "created_at": "2026-03-19T10:00:00.000000"
  },
  "image": {
    "name": "cloudphone-backup:device_abc123",
    "size": 3145728000,
    "original_image": "redroid/redroid:11"
  },
  "container_config": {
    "cpu": 2,
    "memory": 4096,
    "network": "cloudphone-internal",
    "android": {
      "width": 720,
      "height": 1280,
      "dpi": 320,
      "fps": 60
    },
    "ports": {
      "adb": 5555,
      "stream": 27183
    }
  },
  "original_agent_id": "agent-001"
}
```

## 代码实现

### 关键文件

| 文件 | 说明 |
|------|------|
| `agent/container/runtime.py` | Docker commit/save/load 方法 |
| `agent/container/android_manager.py` | 备份创建和恢复逻辑 |
| `agent/core/device_manager.py` | 备份接口封装 |
| `agent/core/command_handler.py` | NATS 命令处理 |
| `api-gateway/internal/service/backup_service.go` | API Gateway 备份服务 |

### 新增方法

#### ContainerRuntime

```python
async def commit_container(container_id, image_name, message, timeout) -> bool
async def save_image(image_name, output_path, timeout) -> bool
async def load_image(input_path, timeout) -> Optional[str]
async def remove_image(image_name, force, timeout) -> bool
async def get_image_size(image_name, timeout) -> Optional[int]
```

#### AndroidContainerManager

```python
async def create_backup(device_id, output_dir, timeout) -> Optional[Dict]
async def cleanup_after_backup(device_id, image_name, tar_path) -> bool
async def restore_backup(device_id, tar_path, manifest, timeout) -> bool
```

## 注意事项

### 数据一致性

- `docker commit` 内置 pause 机制，自动保证数据一致性
- 不需要手动 pause/unpause

### Volume 挂载

- 当前 Android 容器**没有 volume 挂载**
- 所有数据都在容器内部
- `docker commit` 会包含所有数据

### 镜像清理

- 备份后：容器和镜像都可以删除
- 恢复后：镜像不能删除（容器在用），下次备份时会清理

### 网络迁移

- 跨 Agent 恢复时，新 Agent 需要加入相同的 Docker 网络
- 端口由新 Agent 分配

## 测试验证

```bash
# 创建备份
curl -X POST http://localhost:8080/api/v1/devices/{device_id}/backups \
  -H "Authorization: Bearer {token}" \
  -H "Content-Type: application/json" \
  -d '{"name": "测试备份", "description": "迁移测试"}'

# 恢复备份
curl -X POST http://localhost:8080/api/v1/devices/{device_id}/backups/restore \
  -H "Authorization: Bearer {token}" \
  -H "Content-Type: application/json" \
  -d '{"backup_type": "latest"}'
```

## 未来优化

1. **增量备份**：只备份变化的层
2. **压缩优化**：使用 gzip/zstd 压缩 tar
3. **加密**：备份数据加密存储
4. **断点续传**：支持大文件分片上传
