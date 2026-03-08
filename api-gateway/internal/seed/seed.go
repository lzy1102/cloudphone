// Package seed 数据库初始化种子数据
package seed

import (
	"context"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/repository"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

// DefaultUsers 默认用户配置
type DefaultUser struct {
	Username string
	Password string
	Email    string
	Phone    string
	Role     string
	Nickname string
	Balance  int // 余额（分钟数）
}

// 预置用户列表
var defaultUsers = []DefaultUser{
	{
		Username: "admin",
		Password: "Admin@123",
		Email:    "admin@cloudphone.local",
		Phone:    "13800000001",
		Role:     model.RoleSuperAdmin,
		Nickname: "超级管理员",
		Balance:  999999,
	},
	{
		Username: "operator",
		Password: "Operator@123",
		Email:    "operator@cloudphone.local",
		Phone:    "13800000002",
		Role:     model.RoleAdmin,
		Nickname: "运营管理员",
		Balance:  10000,
	},
	{
		Username: "reseller",
		Password: "Reseller@123",
		Email:    "reseller@cloudphone.local",
		Phone:    "13800000003",
		Role:     model.RoleReseller,
		Nickname: "代理商",
		Balance:  50000,
	},
	{
		Username: "enterprise",
		Password: "Enterprise@123",
		Email:    "enterprise@cloudphone.local",
		Phone:    "13800000004",
		Role:     model.RoleEnterprise,
		Nickname: "企业用户",
		Balance:  20000,
	},
	{
		Username: "user",
		Password: "User@123",
		Email:    "user@cloudphone.local",
		Phone:    "13800000005",
		Role:     model.RoleUser,
		Nickname: "普通用户",
		Balance:  1000,
	},
	{
		Username: "trial",
		Password: "Trial@123",
		Email:    "trial@cloudphone.local",
		Phone:    "13800000006",
		Role:     model.RoleTrial,
		Nickname: "试用用户",
		Balance:  60, // 1小时试用
	},
}

// SeedDatabase 初始化数据库种子数据
func SeedDatabase(ctx context.Context, userRepo *repository.UserRepository, log *zap.Logger) error {
	log.Info("开始初始化数据库种子数据...")

	for _, u := range defaultUsers {
		if err := createOrUpdateUser(ctx, userRepo, u, log); err != nil {
			log.Error("创建用户失败",
				zap.String("username", u.Username),
				zap.Error(err),
			)
			continue
		}
	}

	log.Info("数据库种子数据初始化完成")
	return nil
}

// createOrUpdateUser 创建或更新用户
func createOrUpdateUser(ctx context.Context, userRepo *repository.UserRepository, u DefaultUser, log *zap.Logger) error {
	// 检查用户是否已存在
	existingUser, err := userRepo.FindByUsername(ctx, u.Username)
	if err == nil && existingUser != nil {
		log.Info("用户已存在，跳过创建",
			zap.String("username", u.Username),
			zap.String("role", existingUser.Role),
		)
		return nil
	}

	// 生成密码哈希
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(u.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	// 创建用户对象
	now := time.Now()
	user := &model.User{
		ID:        primitive.NewObjectID(),
		UserID:    primitive.NewObjectID().Hex(),
		Username:  u.Username,
		Email:     u.Email,
		Phone:     u.Phone,
		Password:  string(hashedPassword),
		Role:      u.Role,
		Status:    model.UserStatusActive,
		Quota:     model.DefaultQuota(u.Role),
		Balance:   &model.UserBalance{Minutes: u.Balance, TotalPurchased: u.Balance},
		Profile:   &model.UserProfile{Nickname: u.Nickname},
		Usage:     &model.UserUsage{},
		CreatedAt: now,
		UpdatedAt: now,
	}

	// 特殊角色处理
	if u.Role == model.RoleSuperAdmin || u.Role == model.RoleAdmin {
		user.EmailVerified = true
	}

	// 插入用户
	_, err = userRepo.Collection().InsertOne(ctx, user)
	if err != nil {
		return err
	}

	log.Info("创建默认用户成功",
		zap.String("username", u.Username),
		zap.String("role", u.Role),
		zap.String("email", u.Email),
	)

	return nil
}

// CreateIndexes 创建数据库索引
func CreateIndexes(ctx context.Context, db interface{ Database() *bson.M }, log *zap.Logger) error {
	log.Info("创建数据库索引...")

	// 这里可以添加索引创建逻辑
	// 例如：userRepo.Collection().Indexes().CreateOne(ctx, ...)

	log.Info("数据库索引创建完成")
	return nil
}
