# 备份与回收站系统设计

## 1. 概述

### 1.1 备份策略

采用简化的两版本备份策略：
- **最新备份 (latest)**: 用户最近一次的备份
- **备用备份 (standby)**: 上一次的备份

每次备份时：
1. 如果存在 latest，将其重命名为 standby（覆盖旧的 standby）
2. 创建新备份保存为 latest

### 1.2 回收站策略

- 用户删除设备时，数据移入回收站
- 回收站有数量限制（默认每用户 10 个）
- 超过限制时，滚动删除最早的数据
- 删除回收站数据时，同步删除存储桶中的文件

## 2. 数据模型

### 2.1 备份模型

```go
// Backup 备份模型
type Backup struct {
    ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
    BackupID    string             `bson:"backup_id" json:"backup_id"`
    UserID      primitive.ObjectID `bson:"user_id" json:"user_id"`
    DeviceID    primitive.ObjectID `bson:"device_id" json:"device_id"`
    DeviceName  string             `bson:"device_name" json:"device_name"`

    // 备份信息
    Name        string             `bson:"name" json:"name"`
    Description string             `bson:"description,omitempty" json:"description,omitempty"`
    Type        string             `bson:"type" json:"type"` // latest, standby
    Status      string             `bson:"status" json:"status"`

    // 存储信息
    StoragePath string             `bson:"storage_path" json:"storage_path"`
    Size        int64              `bson:"size" json:"size"`
    Checksum    string             `bson:"checksum" json:"checksum"`

    // 时间信息
    CreatedAt   time.Time          `bson:"created_at" json:"created_at"`
    UpdatedAt   time.Time          `bson:"updated_at" json:"updated_at"`
}
```

### 2.2 回收站模型

```go
// RecycleItem 回收站项
type RecycleItem struct {
    ID                 primitive.ObjectID `bson:"_id,omitempty" json:"id"`
    UserID             primitive.ObjectID `bson:"user_id" json:"user_id"`
    OriginalCollection string             `bson:"original_collection" json:"original_collection"`
    OriginalID         primitive.ObjectID `bson:"original_id" json:"original_id"`

    // 原始数据（完整快照）
    Data               bson.M             `bson:"data" json:"data"`

    // 关联的存储路径（用于清理）
    StoragePaths       []string           `bson:"storage_paths" json:"storage_paths"`

    // 元信息
    Name               string             `bson:"name" json:"name"`         // 设备名称，方便用户识别
    Type               string             `bson:"type" json:"type"`         // device, backup, script

    // 时间信息
    DeletedAt          time.Time          `bson:"deleted_at" json:"deleted_at"`
    ExpiresAt          time.Time          `bson:"expires_at" json:"expires_at"` // 自动清理时间
}
```

## 3. 存储结构

### 3.1 MinIO 存储结构

```
backups bucket:
└── {user_id}/
    └── {device_id}/
        ├── latest.tar.gz      # 最新备份
        ├── standby.tar.gz     # 备用备份（可能不存在）
        └── meta.json          # 备份元数据

recordings bucket:
└── {user_id}/
    └── {device_id}/
        └── recording_{timestamp}.mp4

apps bucket:
└── {user_id}/
    └── {app_id}.apk
```

## 4. 备份服务实现

```go
// internal/service/backup_service.go

package service

import (
    "context"
    "fmt"
    "time"

    "github.com/cloudphone/api-gateway/internal/model"
    "github.com/cloudphone/api-gateway/internal/repository"
    "github.com/cloudphone/api-gateway/pkg/errors"
    "github.com/cloudphone/api-gateway/pkg/storage"
    "go.mongodb.org/mongo-driver/bson"
    "go.mongodb.org/mongo-driver/bson/primitive"
)

const (
    BackupTypeLatest  = "latest"
    BackupTypeStandby = "standby"
)

type BackupService struct {
    backupRepo   *repository.BackupRepository
    deviceRepo   *repository.DeviceRepository
    recycleRepo  *repository.RecycleRepository
    mq           *MessageQueue
    storage      *storage.MinIOStorage
}

// CreateBackup 创建备份
func (s *BackupService) CreateBackup(ctx context.Context, userID primitive.ObjectID, req *CreateBackupRequest) (*model.Backup, error) {
    // 1. 验证设备
    device, err := s.deviceRepo.FindByIDAndUserID(ctx, req.DeviceID, userID)
    if err != nil {
        return nil, errors.ErrDeviceNotFound
    }

    // 2. 检查是否有正在进行的备份任务
    existingBackup, _ := s.backupRepo.FindLatestByDeviceID(ctx, req.DeviceID)
    if existingBackup != nil && existingBackup.Status == model.BackupStatusCreating {
        return nil, errors.ErrBackupInProgress
    }

    // 3. 构建存储路径
    basePath := fmt.Sprintf("%s/%s", userID.Hex(), req.DeviceID.Hex())
    latestPath := fmt.Sprintf("%s/latest.tar.gz", basePath)
    standbyPath := fmt.Sprintf("%s/standby.tar.gz", basePath)

    // 4. 如果存在 latest，将其移动到 standby
    if s.storage.ObjectExists("backups", latestPath) {
        // 删除旧的 standby（如果存在）
        if s.storage.ObjectExists("backups", standbyPath) {
            s.storage.DeleteObject("backups", standbyPath)

            // 更新数据库中的 standby 记录状态
            s.backupRepo.DeleteByDeviceIDAndType(ctx, req.DeviceID, BackupTypeStandby)
        }

        // 将 latest 复制到 standby
        if err := s.storage.CopyObject("backups", latestPath, standbyPath); err != nil {
            return nil, err
        }

        // 更新数据库：将 latest 记录改为 standby
        if existingBackup != nil {
            existingBackup.Type = BackupTypeStandby
            existingBackup.StoragePath = standbyPath
            s.backupRepo.Update(ctx, existingBackup)
        }
    }

    // 5. 创建新的备份记录
    backup := &model.Backup{
        BackupID:    generateBackupID(),
        UserID:      userID,
        DeviceID:    req.DeviceID,
        DeviceName:  device.Name,
        Name:        req.Name,
        Description: req.Description,
        Type:        BackupTypeLatest,
        Status:      model.BackupStatusCreating,
        StoragePath: latestPath,
        CreatedAt:   time.Now(),
        UpdatedAt:   time.Now(),
    }

    if err := s.backupRepo.Create(ctx, backup); err != nil {
        return nil, err
    }

    // 6. 发送备份任务到 Agent
    s.mq.Publish("backup.task.create", map[string]interface{}{
        "backup_id":    backup.BackupID,
        "device_id":    device.DeviceID,
        "agent_id":     device.AgentID,
        "storage_path": latestPath,
        "bucket":       "backups",
    })

    return backup, nil
}

// RestoreBackup 恢复备份
func (s *BackupService) RestoreBackup(ctx context.Context, userID primitive.ObjectID, deviceID primitive.ObjectID, backupType string) error {
    // 1. 验证设备
    device, err := s.deviceRepo.FindByIDAndUserID(ctx, deviceID, userID)
    if err != nil {
        return errors.ErrDeviceNotFound
    }

    // 2. 查找备份
    backup, err := s.backupRepo.FindByDeviceIDAndType(ctx, deviceID, backupType)
    if err != nil {
        return errors.ErrBackupNotFound
    }

    // 3. 验证备份文件存在
    if !s.storage.ObjectExists("backups", backup.StoragePath) {
        return errors.ErrBackupNotFound.WithMessage("备份文件不存在")
    }

    // 4. 发送恢复任务
    s.mq.Publish("backup.task.restore", map[string]interface{}{
        "backup_id":     backup.BackupID,
        "device_id":     device.DeviceID,
        "agent_id":      device.AgentID,
        "storage_path":  backup.StoragePath,
        "bucket":        "backups",
    })

    return nil
}

// GetLatestBackup 获取最新备份
func (s *BackupService) GetLatestBackup(ctx context.Context, deviceID primitive.ObjectID) (*model.Backup, error) {
    return s.backupRepo.FindByDeviceIDAndType(ctx, deviceID, BackupTypeLatest)
}

// GetStandbyBackup 获取备用备份
func (s *BackupService) GetStandbyBackup(ctx context.Context, deviceID primitive.ObjectID) (*model.Backup, error) {
    return s.backupRepo.FindByDeviceIDAndType(ctx, deviceID, BackupTypeStandby)
}

// DownloadBackup 获取下载链接
func (s *BackupService) DownloadBackup(ctx context.Context, userID primitive.ObjectID, backupID primitive.ObjectID) (string, error) {
    backup, err := s.backupRepo.FindByIDAndUserID(ctx, backupID, userID)
    if err != nil {
        return "", errors.ErrBackupNotFound
    }

    if backup.Status != model.BackupStatusCompleted {
        return "", errors.ErrBackupFailed.WithMessage("备份未完成")
    }

    // 生成预签名 URL（1小时有效）
    url, err := s.storage.GetPresignedURL("backups", backup.StoragePath, time.Hour)
    if err != nil {
        return "", err
    }

    return url, nil
}

// DeleteBackupsByDevice 删除设备的所有备份
func (s *BackupService) DeleteBackupsByDevice(ctx context.Context, userID primitive.ObjectID, deviceID primitive.ObjectID) error {
    basePath := fmt.Sprintf("%s/%s", userID.Hex(), deviceID.Hex())

    // 删除 MinIO 中的所有备份文件
    objects := s.storage.ListObjects("backups", basePath)
    for _, obj := range objects {
        s.storage.DeleteObject("backups", obj)
    }

    // 删除数据库记录
    return s.backupRepo.DeleteByDeviceID(ctx, deviceID)
}
```

## 5. 回收站服务实现

```go
// internal/service/recycle_service.go

package service

import (
    "context"
    "fmt"
    "time"

    "github.com/cloudphone/api-gateway/internal/model"
    "github.com/cloudphone/api-gateway/internal/repository"
    "github.com/cloudphone/api-gateway/pkg/errors"
    "github.com/cloudphone/api-gateway/pkg/storage"
    "go.mongodb.org/mongo-driver/bson"
    "go.mongodb.org/mongo-driver/bson/primitive"
)

const (
    MaxRecycleItemsPerUser = 10       // 每用户最大回收站数量
    RecycleExpireDays      = 30       // 回收站过期天数
)

type RecycleService struct {
    recycleRepo *repository.RecycleRepository
    deviceRepo  *repository.DeviceRepository
    backupRepo  *repository.BackupRepository
    db          *database.MongoDB
    storage     *storage.MinIOStorage
}

// MoveDeviceToRecycle 将设备移入回收站
func (s *RecycleService) MoveDeviceToRecycle(ctx context.Context, userID primitive.ObjectID, deviceID primitive.ObjectID) error {
    // 1. 获取设备完整数据
    device, err := s.deviceRepo.FindByIDAndUserID(ctx, deviceID, userID)
    if err != nil {
        return errors.ErrDeviceNotFound
    }

    // 2. 收集所有关联的存储路径
    storagePaths := []string{
        fmt.Sprintf("%s/%s", userID.Hex(), deviceID.Hex()), // 备份路径
    }

    // 3. 获取关联的备份数据
    backups, _ := s.backupRepo.FindByDeviceID(ctx, deviceID)
    backupData := make([]bson.M, len(backups))
    for i, backup := range backups {
        backupData[i] = bson.M{
            "backup_id":    backup.BackupID,
            "name":         backup.Name,
            "storage_path": backup.StoragePath,
            "size":         backup.Size,
            "type":         backup.Type,
        }
    }

    // 4. 创建回收站记录
    recycleItem := &model.RecycleItem{
        UserID:             userID,
        OriginalCollection: "devices",
        OriginalID:         deviceID,
        Data: bson.M{
            "device":  device.ToBSON(),
            "backups": backupData,
        },
        StoragePaths: storagePaths,
        Name:         device.Name,
        Type:         "device",
        DeletedAt:    time.Now(),
        ExpiresAt:    time.Now().AddDate(0, 0, RecycleExpireDays),
    }

    if err := s.recycleRepo.Create(ctx, recycleItem); err != nil {
        return err
    }

    // 5. 标记设备为已删除（不真正删除，保留引用）
    device.Status = model.DeviceStatusDeleted
    s.deviceRepo.Update(ctx, device)

    // 6. 检查回收站数量，执行滚动删除
    return s.enforceRecycleLimit(ctx, userID)
}

// enforceRecycleLimit 确保回收站数量不超过限制
func (s *RecycleService) enforceRecycleLimit(ctx context.Context, userID primitive.ObjectID) error {
    for {
        // 统计当前数量
        count, err := s.recycleRepo.CountByUserID(ctx, userID)
        if err != nil {
            return err
        }

        // 如果不超过限制，结束
        if count <= MaxRecycleItemsPerUser {
            break
        }

        // 找到最早的记录
        oldest, err := s.recycleRepo.FindOldestByUserID(ctx, userID)
        if err != nil {
            return err
        }

        // 删除存储桶中的数据
        for _, path := range oldest.StoragePaths {
            // 列出该路径下的所有对象
            objects := s.storage.ListObjects("backups", path)
            for _, obj := range objects {
                if err := s.storage.DeleteObject("backups", obj); err != nil {
                    // 记录错误但继续
                    fmt.Printf("Failed to delete object %s: %v\n", obj, err)
                }
            }
        }

        // 删除回收站记录
        if err := s.recycleRepo.DeleteByID(ctx, oldest.ID); err != nil {
            return err
        }
    }

    return nil
}

// ListRecycleItems 列出回收站
func (s *RecycleService) ListRecycleItems(ctx context.Context, userID primitive.ObjectID) ([]*model.RecycleItem, error) {
    return s.recycleRepo.FindByUserID(ctx, userID)
}

// RestoreFromRecycle 从回收站恢复
func (s *RecycleService) RestoreFromRecycle(ctx context.Context, userID primitive.ObjectID, recycleID primitive.ObjectID) error {
    // 1. 获取回收站记录
    item, err := s.recycleRepo.FindByIDAndUserID(ctx, recycleID, userID)
    if err != nil {
        return errors.ErrNotFound
    }

    // 2. 恢复数据
    switch item.OriginalCollection {
    case "devices":
        // 恢复设备
        deviceData := item.Data["device"].(bson.M)
        device := &model.Device{}
        bsonBytes, _ := bson.Marshal(deviceData)
        bson.Unmarshal(bsonBytes, device)

        device.Status = model.DeviceStatusStopped
        if err := s.deviceRepo.Create(ctx, device); err != nil {
            return err
        }

        // 恢复备份记录
        if backups, ok := item.Data["backups"].(bson.A); ok {
            for _, b := range backups {
                backupMap := b.(bson.M)
                backup := &model.Backup{
                    BackupID:    backupMap["backup_id"].(string),
                    UserID:      userID,
                    DeviceID:    device.ID,
                    Name:        backupMap["name"].(string),
                    StoragePath: backupMap["storage_path"].(string),
                    Size:        backupMap["size"].(int64),
                    Type:        backupMap["type"].(string),
                    Status:      model.BackupStatusCompleted,
                    CreatedAt:   time.Now(),
                    UpdatedAt:   time.Now(),
                }
                s.backupRepo.Create(ctx, backup)
            }
        }
    }

    // 3. 删除回收站记录
    return s.recycleRepo.DeleteByID(ctx, recycleID)
}

// DeleteFromRecycle 彻底删除
func (s *RecycleService) DeleteFromRecycle(ctx context.Context, userID primitive.ObjectID, recycleID primitive.ObjectID) error {
    // 1. 获取回收站记录
    item, err := s.recycleRepo.FindByIDAndUserID(ctx, recycleID, userID)
    if err != nil {
        return errors.ErrNotFound
    }

    // 2. 删除存储桶中的数据
    for _, path := range item.StoragePaths {
        objects := s.storage.ListObjects("backups", path)
        for _, obj := range objects {
            s.storage.DeleteObject("backups", obj)
        }
    }

    // 3. 删除回收站记录
    return s.recycleRepo.DeleteByID(ctx, recycleID)
}

// CleanupExpired 清理过期的回收站数据（定时任务）
func (s *RecycleService) CleanupExpired(ctx context.Context) error {
    // 查找过期的记录
    expired, err := s.recycleRepo.FindExpired(ctx)
    if err != nil {
        return err
    }

    for _, item := range expired {
        // 删除存储桶中的数据
        for _, path := range item.StoragePaths {
            objects := s.storage.ListObjects("backups", path)
            for _, obj := range objects {
                s.storage.DeleteObject("backups", obj)
            }
        }

        // 删除回收站记录
        s.recycleRepo.DeleteByID(ctx, item.ID)
    }

    return nil
}
```

## 6. Agent 备份处理

```python
# agent/core/backup_handler.py

import asyncio
import tarfile
import hashlib
import tempfile
from pathlib import Path
from datetime import datetime
from loguru import logger

from core import mq, storage, get_settings


class BackupHandler:
    """备份处理器"""

    def __init__(self):
        self._temp_dir = Path("/tmp/backups")
        self._temp_dir.mkdir(parents=True, exist_ok=True)

    async def handle_create_backup(self, msg) -> None:
        """处理创建备份任务"""
        data = msg.data
        backup_id = data["backup_id"]
        device_id = data["device_id"]
        storage_path = data["storage_path"]
        bucket = data.get("bucket", "backups")

        logger.info(f"Creating backup: {backup_id} for device: {device_id}")

        try:
            # 1. 暂停设备
            await self._pause_device(device_id)

            # 2. 创建备份文件
            temp_file = self._temp_dir / f"{backup_id}.tar.gz"
            await self._create_backup_file(device_id, temp_file)

            # 3. 计算校验和
            checksum = await self._calculate_checksum(temp_file)
            size = temp_file.stat().st_size

            # 4. 上传到 MinIO
            await self._upload_to_minio(bucket, storage_path, temp_file)

            # 5. 清理临时文件
            temp_file.unlink(missing_ok=True)

            # 6. 恢复设备
            await self._resume_device(device_id)

            # 7. 报告完成
            await mq.publish("backup.task.completed", {
                "backup_id": backup_id,
                "device_id": device_id,
                "status": "completed",
                "size": size,
                "checksum": checksum,
            })

            await msg.ack()

        except Exception as e:
            logger.error(f"Backup failed: {e}")

            # 报告失败
            await mq.publish("backup.task.failed", {
                "backup_id": backup_id,
                "device_id": device_id,
                "error": str(e),
            })

            await msg.ack()

    async def handle_restore_backup(self, msg) -> None:
        """处理恢复备份任务"""
        data = msg.data
        backup_id = data["backup_id"]
        device_id = data["device_id"]
        storage_path = data["storage_path"]
        bucket = data.get("bucket", "backups")

        logger.info(f"Restoring backup: {backup_id} to device: {device_id}")

        try:
            # 1. 下载备份文件
            temp_file = self._temp_dir / f"{backup_id}_restore.tar.gz"
            await self._download_from_minio(bucket, storage_path, temp_file)

            # 2. 停止设备
            await self._stop_device(device_id)

            # 3. 恢复数据
            await self._restore_backup_file(device_id, temp_file)

            # 4. 清理临时文件
            temp_file.unlink(missing_ok=True)

            # 5. 启动设备
            await self._start_device(device_id)

            # 6. 报告完成
            await mq.publish("backup.restore.completed", {
                "backup_id": backup_id,
                "device_id": device_id,
                "status": "completed",
            })

            await msg.ack()

        except Exception as e:
            logger.error(f"Restore failed: {e}")

            await mq.publish("backup.restore.failed", {
                "backup_id": backup_id,
                "device_id": device_id,
                "error": str(e),
            })

            await msg.ack()

    async def _create_backup_file(self, device_id: str, output_path: Path) -> None:
        """创建备份文件"""
        container_id = await self._get_container_id(device_id)
        if not container_id:
            raise Exception(f"Container not found for device: {device_id}")

        # 方法1: 使用 docker commit + save
        image_name = f"backup:{device_id}"

        # 提交容器状态为镜像
        proc = await asyncio.create_subprocess_exec(
            "docker", "commit", container_id, image_name,
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )
        await proc.wait()

        # 保存镜像为文件
        proc = await asyncio.create_subprocess_exec(
            "docker", "save", "-o", str(output_path), image_name,
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )
        await proc.wait()

        # 清理临时镜像
        proc = await asyncio.create_subprocess_exec(
            "docker", "rmi", image_name,
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )
        await proc.wait()

    async def _restore_backup_file(self, device_id: str, backup_path: Path) -> None:
        """恢复备份文件"""
        container_id = await self._get_container_id(device_id)
        if not container_id:
            raise Exception(f"Container not found for device: {device_id}")

        # 加载镜像
        proc = await asyncio.create_subprocess_exec(
            "docker", "load", "-i", str(backup_path),
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )
        await proc.wait()

        # 注意: 实际恢复需要重新创建容器或替换文件系统
        # 这里简化处理，实际需要更复杂的逻辑

    async def _upload_to_minio(self, bucket: str, path: str, file_path: Path) -> None:
        """上传到 MinIO"""
        storage.upload_file(bucket, path, str(file_path))

    async def _download_from_minio(self, bucket: str, path: str, file_path: Path) -> None:
        """从 MinIO 下载"""
        storage.download_file(bucket, path, str(file_path))

    async def _calculate_checksum(self, file_path: Path) -> str:
        """计算校验和"""
        sha256 = hashlib.sha256()
        async with await asyncio.to_thread(open, file_path, "rb") as f:
            while chunk := await asyncio.to_thread(f.read, 8192):
                sha256.update(chunk)
        return sha256.hexdigest()

    async def _pause_device(self, device_id: str) -> None:
        """暂停设备"""
        container_id = await self._get_container_id(device_id)
        if container_id:
            proc = await asyncio.create_subprocess_exec(
                "docker", "pause", container_id,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )
            await proc.wait()

    async def _resume_device(self, device_id: str) -> None:
        """恢复设备"""
        container_id = await self._get_container_id(device_id)
        if container_id:
            proc = await asyncio.create_subprocess_exec(
                "docker", "unpause", container_id,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )
            await proc.wait()

    async def _stop_device(self, device_id: str) -> None:
        """停止设备"""
        container_id = await self._get_container_id(device_id)
        if container_id:
            proc = await asyncio.create_subprocess_exec(
                "docker", "stop", container_id,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )
            await proc.wait()

    async def _start_device(self, device_id: str) -> None:
        """启动设备"""
        container_id = await self._get_container_id(device_id)
        if container_id:
            proc = await asyncio.create_subprocess_exec(
                "docker", "start", container_id,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )
            await proc.wait()

    async def _get_container_id(self, device_id: str) -> str:
        """获取容器 ID"""
        # 从设备管理器获取
        from core.device_manager import device_manager
        device = await device_manager.get_device(device_id)
        return device.container_id if device else None


# 全局实例
backup_handler = BackupHandler()


async def setup_backup_handlers():
    """设置备份处理器"""
    # 订阅备份创建任务
    await mq.subscribe_jetstream(
        "backup.task.create",
        backup_handler.handle_create_backup,
        durable="backup-create-worker",
    )

    # 订阅备份恢复任务
    await mq.subscribe_jetstream(
        "backup.task.restore",
        backup_handler.handle_restore_backup,
        durable="backup-restore-worker",
    )
```

## 7. API 接口

### 7.1 备份接口

```yaml
# 创建备份
POST /api/v1/backups
Request:
  device_id: string
  name: string
  description?: string
Response:
  backup_id: string
  status: "creating"

# 获取设备备份信息
GET /api/v1/devices/{device_id}/backups
Response:
  latest: { backup_id, size, created_at, status }
  standby: { backup_id, size, created_at, status } | null

# 恢复备份
POST /api/v1/devices/{device_id}/restore
Request:
  backup_type: "latest" | "standby"
Response:
  status: "restoring"

# 下载备份
GET /api/v1/backups/{backup_id}/download
Response:
  url: string  # 预签名下载链接

# 验证备份
POST /api/v1/backups/{backup_id}/verify
Response:
  valid: boolean
  size: number
  checksum: string
```

### 7.2 回收站接口

```yaml
# 列出回收站
GET /api/v1/recycle-bin
Response:
  items: [
    {
      id: string
      name: string
      type: "device"
      deleted_at: string
      expires_at: string
    }
  ]
  total: number

# 从回收站恢复
POST /api/v1/recycle-bin/{id}/restore
Response:
  status: "restored"

# 彻底删除
DELETE /api/v1/recycle-bin/{id}
Response:
  status: "deleted"

# 清空回收站
DELETE /api/v1/recycle-bin
Response:
  deleted_count: number
```

## 8. 定时任务

```go
// 每天凌晨 3 点清理过期的回收站数据
func StartCleanupScheduler() {
    cron.AddFunc("0 3 * * *", func() {
        ctx := context.Background()

        // 清理过期回收站
        recycleService.CleanupExpired(ctx)

        log.Println("Recycle bin cleanup completed")
    })
}
```

## 9. 存储配额管理

### 9.1 配额模型

```go
// UserQuota 用户配额
type UserQuota struct {
    MaxDevices         int `bson:"max_devices" json:"max_devices"`
    MaxRunningDevices  int `bson:"max_running_devices" json:"max_running_devices"`
    MaxBackups         int `bson:"max_backups" json:"max_backups"`
    MaxStorageGB       int `bson:"max_backup_storage_gb" json:"max_backup_storage_gb"`
    MaxDailyBackups    int `bson:"max_daily_backups" json:"max_daily_backups"`
    MaxProxies         int `bson:"max_proxies" json:"max_proxies"`
    MaxScripts         int `bson:"max_scripts" json:"max_scripts"`
    MaxTeamMembers     int `bson:"max_team_members" json:"max_team_members"`
    MaxConcurrentTasks int `bson:"max_concurrent_tasks" json:"max_concurrent_tasks"`
}

// UserUsage 用户使用量
type UserUsage struct {
    Devices        int       `bson:"devices" json:"devices"`
    RunningDevices int       `bson:"running_devices" json:"running_devices"`
    Backups        int       `bson:"backups" json:"backups"`
    StorageGB      float64   `bson:"backup_storage_gb" json:"backup_storage_gb"`
    DailyBackups   int       `bson:"daily_backups" json:"daily_backups"`
    Proxies        int       `bson:"proxies" json:"proxies"`
    Scripts        int       `bson:"scripts" json:"scripts"`
    TeamMembers    int       `bson:"team_members" json:"team_members"`
    RunningTasks   int       `bson:"running_tasks" json:"running_tasks"`
    DailyBackupsAt time.Time `bson:"daily_backups_reset" json:"daily_backups_reset"`
}
```

### 9.2 配额检查流程

创建备份时检查配额：

```go
func (s *BackupService) CreateBackup(ctx context.Context, userID primitive.ObjectID, req *CreateBackupRequest) (*model.Backup, error) {
    // 1. 验证设备
    device, err := s.deviceRepo.FindByIDAndUserID(ctx, req.DeviceID, userID)
    if err != nil {
        return nil, errors.ErrDeviceNotFound
    }

    // 2. 检查存储配额
    user, err := s.userRepo.FindByID(ctx, userID)
    if err != nil {
        return nil, err
    }

    // 获取当前已使用存储空间
    usedBytes, err := s.backupRepo.GetTotalSizeByUserID(ctx, userID)
    if err != nil {
        return nil, err
    }
    usedGB := usedBytes / (1024 * 1024 * 1024)

    // 检查是否超出配额
    if usedGB >= int64(user.Quota.MaxStorageGB) {
        return nil, errors.ErrStorageFull.WithMessage("存储空间不足，请删除旧备份或购买更多空间")
    }

    // 检查备份数量限制
    backupCount, err := s.backupRepo.CountActiveByUserID(ctx, userID)
    if err != nil {
        return nil, err
    }
    if backupCount >= int64(user.Quota.MaxBackups) {
        return nil, errors.ErrBackupLimitReached
    }

    // ... 继续创建备份
}
```

### 9.3 使用量更新

备份完成时更新使用量：

```go
func (s *BackupService) HandleBackupCompleted(ctx context.Context, backupID string, size int64, checksum string) error {
    backup, err := s.backupRepo.FindByBackupID(ctx, backupID)
    if err != nil {
        return err
    }

    // 更新备份状态
    err = s.backupRepo.UpdateStatusAndInfo(ctx, backupID, model.BackupStatusCompleted, size, checksum)
    if err != nil {
        return err
    }

    // 更新用户存储使用量
    sizeGB := float64(size) / (1024 * 1024 * 1024)
    return s.userRepo.IncrementStorageUsage(ctx, backup.UserID, sizeGB)
}
```

删除备份时释放空间：

```go
func (s *BackupService) DeleteBackup(ctx context.Context, backupID string, userID primitive.ObjectID) error {
    backup, err := s.backupRepo.FindByBackupID(ctx, backupID)
    if err != nil {
        return errors.ErrBackupNotFound
    }

    // 删除存储文件
    if s.storage != nil && backup.StoragePath != "" {
        s.storage.DeleteObject(ctx, s.config.BackupBucketName, backup.StoragePath)
    }

    // 释放存储空间配额
    if backup.Size > 0 {
        sizeGB := float64(backup.Size) / (1024 * 1024 * 1024)
        s.userRepo.DecrementStorageUsage(ctx, userID, sizeGB)
    }

    // 删除备份记录
    return s.backupRepo.Delete(ctx, backup.ID)
}
```

### 9.4 配额购买

用户可以通过账户余额购买额外的存储配额：

```go
// 配额价格表（分钟）
var quotaPrices = map[string]int{
    "storage_10":  100,  // 10GB = 100分钟
    "storage_50":  400,  // 50GB = 400分钟
    "storage_100": 700,  // 100GB = 700分钟
    "backups_5":   50,   // 5个备份位 = 50分钟
    "backups_10":  90,   // 10个备份位 = 90分钟
}

func (s *BillingService) PurchaseQuota(ctx context.Context, userID primitive.ObjectID, req *QuotaPurchaseRequest) (*QuotaPurchaseResponse, error) {
    // 1. 计算费用
    priceKey := fmt.Sprintf("%s_%d", req.Type, req.Quantity)
    costMinutes, ok := quotaPrices[priceKey]
    if !ok {
        return nil, errors.ErrBadRequest.WithMessage("无效的配额类型")
    }

    // 2. 检查余额
    user, err := s.userRepo.FindByID(ctx, userID)
    if err != nil {
        return nil, err
    }
    if user.Balance.Minutes < costMinutes {
        return nil, errors.ErrInsufficientBalance
    }

    // 3. 扣除余额
    if err := s.userRepo.UpdateBalance(ctx, userID, -costMinutes); err != nil {
        return nil, err
    }

    // 4. 增加配额
    if err := s.userRepo.IncrementQuota(ctx, userID, req.Type, req.Quantity); err != nil {
        // 回滚余额
        s.userRepo.UpdateBalance(ctx, userID, costMinutes)
        return nil, err
    }

    // 5. 创建交易记录
    s.createTransaction(ctx, userID, -costMinutes, "quota_purchase", fmt.Sprintf("购买%s配额+%d", req.Type, req.Quantity))

    return &QuotaPurchaseResponse{
        QuotaType:   req.Type,
        Added:       req.Quantity,
        CostMinutes: costMinutes,
    }, nil
}
```

### 9.5 API 接口

```yaml
# 获取配额价格表
GET /api/v1/billing/quota/prices
Response:
  [
    { "type": "storage", "quantity": 10, "cost_minutes": 100, "description": "10GB 存储空间" },
    { "type": "storage", "quantity": 50, "cost_minutes": 400, "description": "50GB 存储空间" },
    { "type": "backups", "quantity": 10, "cost_minutes": 90, "description": "10个备份位" }
  ]

# 购买配额
POST /api/v1/billing/quota/purchase
Request:
  { "type": "storage", "quantity": 10 }
Response:
  {
    "quota_type": "storage",
    "added": 10,
    "new_limit": 60,
    "cost_minutes": 100
  }

# 删除备份（释放空间）
DELETE /api/v1/backups/{id}
Response:
  { "message": "备份已删除" }
```

## 9. 流程示例

### 9.1 用户备份流程

```
用户点击"备份"按钮
     │
     ▼
检查是否有 latest.tar.gz
     │
     ├── 有 ────────────────────────────────┐
     │   │                                   │
     │   ▼                                   │
     │  删除旧的 standby.tar.gz              │
     │   (如果存在)                          │
     │   │                                   │
     │   ▼                                   │
     │  复制 latest.tar.gz → standby.tar.gz │
     │   │                                   │
     │   ▼                                   │
     │  更新数据库: latest → standby        │
     │                                       │
     └── 无                                  │
         │                                   │
         ▼                                   │
    创建新备份                               │
    保存为 latest.tar.gz                     │
         │                                   │
         ▼                                   │
    更新数据库                               │
         │                                   │
         ▼                                   │
    完成备份                                 │
```

### 9.2 用户删除设备流程

```
用户点击"删除设备"
     │
     ▼
查询设备完整数据 + 关联数据
     │
     ▼
打包数据，插入 recycle_bin
     │
     ▼
标记设备状态为 deleted
     │
     ▼
统计用户回收站数量
     │
     ├── 数量 <= 10 ────────────────────────┐
     │   │                                   │
     │   ▼                                   │
     │  完成删除                             │
     │                                       │
     └── 数量 > 10                          │
         │                                   │
         ▼                                   │
    找到最早的回收站记录                     │
         │                                   │
         ▼                                   │
    删除 MinIO 中的文件                      │
    (backups/{user_id}/{device_id}/*)        │
         │                                   │
         ▼                                   │
    删除回收站记录                           │
         │                                   │
         ▼                                   │
    重复直到数量 <= 10                       │
```
