// Package service 业务逻辑层
package service

import (
	"context"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/repository"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"golang.org/x/crypto/bcrypt"
)

// UserService 用户服务
type UserService struct {
	userRepo *repository.UserRepository
}

// NewUserService 创建用户服务
func NewUserService(userRepo *repository.UserRepository) *UserService {
	return &UserService{
		userRepo: userRepo,
	}
}

// GetByID 根据 ID 获取用户
func (s *UserService) GetByID(ctx context.Context, id primitive.ObjectID) (*model.User, error) {
	return s.userRepo.FindByID(ctx, id)
}

// GetByEmail 根据邮箱获取用户
func (s *UserService) GetByEmail(ctx context.Context, email string) (*model.User, error) {
	return s.userRepo.FindByEmail(ctx, email)
}

// UpdateProfile 更新用户资料
func (s *UserService) UpdateProfile(ctx context.Context, userID primitive.ObjectID, profile *model.UserProfile) error {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}

	user.Profile = profile
	return s.userRepo.Update(ctx, user)
}

// ChangePassword 修改密码
func (s *UserService) ChangePassword(ctx context.Context, userID primitive.ObjectID, oldPassword, newPassword string) error {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}

	// 验证旧密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(oldPassword)); err != nil {
		return apperrors.ErrInvalidPassword
	}

	// 哈希新密码
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	return s.userRepo.UpdatePassword(ctx, userID, string(hashedPassword))
}

// GetUsage 获取用户使用量
func (s *UserService) GetUsage(ctx context.Context, userID primitive.ObjectID) (*model.UserUsage, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return user.Usage, nil
}

// GetPlan 获取用户套餐
func (s *UserService) GetPlan(ctx context.Context, userID primitive.ObjectID) (*model.UserPlan, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return user.Plan, nil
}

// ListUsers 列出用户（管理员）
func (s *UserService) ListUsers(ctx context.Context, page, pageSize int64, filter bson.M) ([]*model.User, int64, error) {
	return s.userRepo.List(ctx, filter, page, pageSize)
}

// GetUser 获取用户详情（管理员）
func (s *UserService) GetUser(ctx context.Context, id primitive.ObjectID) (*model.User, error) {
	return s.userRepo.FindByID(ctx, id)
}

// UpdateUser 更新用户（管理员）
func (s *UserService) UpdateUser(ctx context.Context, id primitive.ObjectID, updates map[string]interface{}) error {
	user, err := s.userRepo.FindByID(ctx, id)
	if err != nil {
		return err
	}

	// 应用更新
	if nickname, ok := updates["nickname"].(string); ok {
		if user.Profile == nil {
			user.Profile = &model.UserProfile{}
		}
		user.Profile.Nickname = nickname
	}
	if phone, ok := updates["phone"].(string); ok {
		user.Phone = phone
	}

	return s.userRepo.Update(ctx, user)
}

// UpdateUserRole 更新用户角色（管理员）
func (s *UserService) UpdateUserRole(ctx context.Context, id primitive.ObjectID, role string) error {
	// 验证角色 (精简为3个有效角色)
	validRoles := map[string]bool{
		model.RoleAdmin:  true,
		model.RoleUser:   true,
		model.RoleTrial:  true,
		// 兼容已废弃角色
		model.RoleSuperAdmin: true,
		model.RoleEnterprise: true,
		model.RoleReseller:   true,
		model.RoleOperator:   true,
		model.RoleFinance:    true,
		model.RoleSupport:    true,
		model.RoleSales:      true,
		model.RoleAuditor:    true,
		model.RoleVIP:        true,
	}

	if !validRoles[role] {
		return apperrors.ErrInvalidRole
	}

	return s.userRepo.UpdateRole(ctx, id, role)
}

// UpdateUserQuota 更新用户配额（管理员）
func (s *UserService) UpdateUserQuota(ctx context.Context, id primitive.ObjectID, quota *model.UserQuota) error {
	return s.userRepo.UpdateQuota(ctx, id, quota)
}

// SuspendUser 暂停用户（管理员）
func (s *UserService) SuspendUser(ctx context.Context, id primitive.ObjectID, reason string) error {
	return s.userRepo.Suspend(ctx, id, reason)
}

// ActivateUser 激活用户（管理员）
func (s *UserService) ActivateUser(ctx context.Context, id primitive.ObjectID) error {
	return s.userRepo.Activate(ctx, id)
}

// DeleteUser 删除用户（管理员）
func (s *UserService) DeleteUser(ctx context.Context, id primitive.ObjectID) error {
	return s.userRepo.Delete(ctx, id)
}

// GetSubUsers 获取子用户（代理商）
func (s *UserService) GetSubUsers(ctx context.Context, parentID primitive.ObjectID) ([]*model.User, error) {
	return s.userRepo.FindByParentID(ctx, parentID)
}

// CreateSubUser 创建子用户（代理商）
func (s *UserService) CreateSubUser(ctx context.Context, parentID primitive.ObjectID, req *RegisterRequest) (*model.User, error) {
	// 检查邮箱是否已存在
	existingUser, _ := s.userRepo.FindByEmail(ctx, req.Email)
	if existingUser != nil {
		return nil, apperrors.ErrEmailExists
	}

	// 检查用户名是否已存在
	existingUser, _ = s.userRepo.FindByUsername(ctx, req.Username)
	if existingUser != nil {
		return nil, apperrors.ErrUsernameExists
	}

	// 哈希密码
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	// 创建子用户
	user := &model.User{
		UserID:        generateUserID(),
		Username:      req.Username,
		Email:         req.Email,
		Phone:         req.Phone,
		Password:      string(hashedPassword),
		Role:          model.RoleUser,
		Status:        model.UserStatusActive,
		EmailVerified: false,
		TwoFAEnabled:  false,
		ParentID:      parentID,
		Quota:         model.DefaultQuota(model.RoleUser),
		Usage:         &model.UserUsage{},
		Balance:       &model.UserBalance{},
		Profile:       &model.UserProfile{},
		Sessions:      []model.Session{},
	}

	if err := s.userRepo.Create(ctx, user); err != nil {
		return nil, err
	}

	return user, nil
}

// GetSystemOverview 获取系统概览（超级管理员）
func (s *UserService) GetSystemOverview(ctx context.Context) (*SystemOverview, error) {
	// 统计用户数
	_, totalUsers, _ := s.userRepo.List(ctx, bson.M{}, 1, 1)

	// 统计各角色用户数
	_, activeCount, _ := s.userRepo.List(ctx, bson.M{"status": model.UserStatusActive}, 1, 1)
	_, suspendedCount, _ := s.userRepo.List(ctx, bson.M{"status": model.UserStatusSuspended}, 1, 1)

	return &SystemOverview{
		TotalUsers:     totalUsers,
		ActiveUsers:    activeCount,
		SuspendedUsers: suspendedCount,
	}, nil
}

// SystemOverview 系统概览
type SystemOverview struct {
	TotalUsers     int64 `json:"total_users"`
	ActiveUsers    int64 `json:"active_users"`
	SuspendedUsers int64 `json:"suspended_users"`
}
