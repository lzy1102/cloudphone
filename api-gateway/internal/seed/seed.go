// Package seed 数据库初始化种子数据
//
// 注意: 所有初始化数据都在 MongoDB init.js 中完成
// 这里只保留兼容性接口
//
package seed

import (
	"context"

	"go.mongodb.org/mongo-driver/bson"
	"go.uber.org/zap"
)

// SeedDatabase 初始化数据库种子数据
// 已禁用: 所有数据初始化都在 deploy/mongodb/init.js 中完成
// 此函数保留为空实现，仅打印日志
func SeedDatabase(ctx context.Context, userRepo interface {
	Collection() interface{}
	Database() *bson.M
}, log *zap.Logger) error {
	log.Info("数据库种子数据初始化已禁用 - 请使用 MongoDB init.js")
	// 所有数据在 MongoDB init.js 中初始化
	return nil
}

// CreateIndexes 创建数据库索引
// 索引创建在 MongoDB init.js 中完成
func CreateIndexes(ctx context.Context, db interface{ Database() *bson.M }, log *zap.Logger) error {
	log.Info("数据库索引创建...")

	// 索引创建在 MongoDB init.js 中完成
	// 这里可以添加额外的运行时索引创建逻辑

	log.Info("数据库索引创建完成")
	return nil
}
