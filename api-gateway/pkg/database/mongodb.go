// Package database 数据库连接
package database

import (
	"context"
	"fmt"
	"time"

	"github.com/cloudphone/api-gateway/internal/config"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readpref"
)

// MongoDB MongoDB 客户端
type MongoDB struct {
	Client   *mongo.Client
	Database *mongo.Database
}

// NewMongoDB 创建 MongoDB 连接
func NewMongoDB(cfg *config.DatabaseConfig) (*MongoDB, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 客户端选项
	clientOpts := options.Client().
		ApplyURI(cfg.URI).
		SetMaxPoolSize(uint64(cfg.PoolSize)).
		SetMinPoolSize(10).
		SetMaxConnIdleTime(30 * time.Second).
		SetConnectTimeout(10 * time.Second).
		SetServerSelectionTimeout(5 * time.Second)

	// 连接数据库
	client, err := mongo.Connect(ctx, clientOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to MongoDB: %w", err)
	}

	// 测试连接
	if err := client.Ping(ctx, readpref.Primary()); err != nil {
		return nil, fmt.Errorf("failed to ping MongoDB: %w", err)
	}

	db := client.Database(cfg.Database)

	// 注意：索引创建已移至 deploy/mongodb/init.js
	// 这样可以集中管理数据库初始化，便于运维

	return &MongoDB{
		Client:   client,
		Database: db,
	}, nil
}

// Close 关闭连接
func (m *MongoDB) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return m.Client.Disconnect(ctx)
}

// Collection 获取集合
func (m *MongoDB) Collection(name string) *mongo.Collection {
	return m.Database.Collection(name)
}

// 集合名称常量
const (
	CollectionUsers            = "users"
	CollectionDevices          = "devices"
	CollectionBackups          = "backups"
	CollectionDeviceGroups     = "device_groups"
	CollectionScripts          = "scripts"
	CollectionTasks            = "automation_tasks"
	CollectionTaskSchedules    = "task_schedules"
	CollectionTaskExecutions   = "task_executions"
	CollectionTransactions     = "balance_transactions"
	CollectionRechargeOrders   = "recharge_orders"
	CollectionProxies          = "proxies"
	CollectionAppStore         = "app_store"
	CollectionAppInstallations = "app_installations"
	CollectionUserSessions     = "user_sessions"
	CollectionLoginHistory     = "login_history"
	CollectionNotifications    = "notifications"
	CollectionAPIKeys          = "api_keys"
	CollectionDeviceSchedules  = "device_schedules"
	CollectionDeviceTemplates  = "device_templates"
	CollectionFiles            = "device_files"
	CollectionRecordings       = "device_recordings"
	CollectionAuditLogs        = "audit_logs"
	CollectionRecycleBin       = "recycle_bin"
)
