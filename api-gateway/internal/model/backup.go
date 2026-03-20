package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Backup 备份模型
type Backup struct {
	ID         primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	BackupID   string             `bson:"backup_id" json:"backup_id"`
	UserID     primitive.ObjectID `bson:"user_id" json:"user_id"`
	DeviceID   primitive.ObjectID `bson:"device_id" json:"device_id"`
	DeviceName string             `bson:"device_name" json:"device_name"`

	// 备份信息
	Name        string `bson:"name" json:"name"`
	Description string `bson:"description,omitempty" json:"description,omitempty"`
	Type        string `bson:"type" json:"type"` // latest, standby
	Status      string `bson:"status" json:"status"`

	// 存储信息
	StoragePath string `bson:"storage_path" json:"storage_path"`
	Size        int64  `bson:"size" json:"size"` // 字节数
	Checksum    string `bson:"checksum,omitempty" json:"checksum,omitempty"`

	// 设备配置快照 (用于跨 Agent 恢复)
	DeviceConfig     *DeviceConfig `bson:"device_config,omitempty" json:"device_config,omitempty"`
	DeviceProxy      *DeviceProxy  `bson:"device_proxy,omitempty" json:"device_proxy,omitempty"`
	AndroidImage     string        `bson:"android_image,omitempty" json:"android_image,omitempty"`
	OriginalAgentID  string        `bson:"original_agent_id,omitempty" json:"original_agent_id,omitempty"`

	// 时间信息
	CreatedAt time.Time `bson:"created_at" json:"created_at"`
	UpdatedAt time.Time `bson:"updated_at" json:"updated_at"`
}

// ToBSON 转换为 BSON 格式
func (b *Backup) ToBSON() bson.M {
	return bson.M{
		"backup_id":    b.BackupID,
		"user_id":      b.UserID,
		"device_id":    b.DeviceID,
		"device_name":  b.DeviceName,
		"name":         b.Name,
		"description":  b.Description,
		"type":         b.Type,
		"status":       b.Status,
		"storage_path": b.StoragePath,
		"size":         b.Size,
		"checksum":     b.Checksum,
		"created_at":   b.CreatedAt,
		"updated_at":   b.UpdatedAt,
	}
}

// 备份状态
const (
	BackupStatusPending   = "pending"
	BackupStatusCreating  = "creating"
	BackupStatusCompleted = "completed"
	BackupStatusFailed    = "failed"
	BackupStatusRestoring = "restoring"
	BackupStatusRestored  = "restored"
)

// 备份类型 (用于最新/备用策略)
const (
	BackupTypeLatest  = "latest"  // 最新备份
	BackupTypeStandby = "standby" // 备用备份
)

// RecycleItem 回收站项
type RecycleItem struct {
	ID                 primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	UserID             primitive.ObjectID `bson:"user_id" json:"user_id"`
	OriginalCollection string             `bson:"original_collection" json:"original_collection"`
	OriginalID         primitive.ObjectID `bson:"original_id" json:"original_id"`

	// 原始数据（完整快照）
	Data bson.M `bson:"data" json:"data"`

	// 关联的存储路径（用于清理 MinIO 数据）
	StoragePaths []string `bson:"storage_paths" json:"storage_paths"`

	// 元信息
	Name string `bson:"name" json:"name"` // 设备名称，方便用户识别
	Type string `bson:"type" json:"type"` // device, backup, script

	// 时间信息
	DeletedAt time.Time `bson:"deleted_at" json:"deleted_at"`
	ExpiresAt time.Time `bson:"expires_at" json:"expires_at"` // 自动清理时间
}

// 回收站项类型
const (
	RecycleTypeDevice = "device"
	RecycleTypeBackup = "backup"
	RecycleTypeScript = "script"
)

// BackupConfig 备份配置
type BackupConfig struct {
	MaxRecycleItemsPerUser int    // 每用户最大回收站数量
	RecycleExpireDays      int    // 回收站过期天数
	BackupBucketName       string // 备份存储桶名称
}

// DefaultBackupConfig 默认备份配置
var DefaultBackupConfig = BackupConfig{
	MaxRecycleItemsPerUser: 10,
	RecycleExpireDays:      30,
	BackupBucketName:       "cloudphone-backups",
}
