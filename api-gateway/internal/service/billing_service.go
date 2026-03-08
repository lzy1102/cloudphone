// Package service 业务逻辑层
package service

import (
	"context"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/repository"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// BillingService 计费服务
type BillingService struct {
	transactionRepo *repository.TransactionRepository
	userRepo        *repository.UserRepository
}

// NewBillingService 创建计费服务
func NewBillingService(transactionRepo *repository.TransactionRepository, userRepo *repository.UserRepository) *BillingService {
	return &BillingService{
		transactionRepo: transactionRepo,
		userRepo:        userRepo,
	}
}

// GetBalance 获取用户余额
func (s *BillingService) GetBalance(ctx context.Context, userID primitive.ObjectID) (*model.UserBalance, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return user.Balance, nil
}

// UpdateSettingsRequest 更新计费设置请求
type UpdateSettingsRequest struct {
	AutoStopOnEmpty     bool `json:"auto_stop_on_empty"`
	LowBalanceAlert     bool `json:"low_balance_alert"`
	LowBalanceThreshold int  `json:"low_balance_threshold"`
}

// UpdateSettings 更新计费设置
func (s *BillingService) UpdateSettings(ctx context.Context, userID primitive.ObjectID, req *UpdateSettingsRequest) error {
	// TODO: 保存计费设置到用户配置
	return nil
}

// GetTransactions 获取交易记录
func (s *BillingService) GetTransactions(ctx context.Context, userID primitive.ObjectID, page, pageSize int64) ([]*model.Transaction, int64, error) {
	return s.transactionRepo.FindByUserID(ctx, userID, page, pageSize)
}

// GetUsage 获取使用统计
func (s *BillingService) GetUsage(ctx context.Context, userID primitive.ObjectID, startDate, endDate time.Time) (*UsageStats, error) {
	// 获取时间段内的使用量
	usage, err := s.transactionRepo.GetUsageByPeriod(ctx, userID, startDate, endDate)
	if err != nil {
		return nil, err
	}

	// 获取每日使用量
	daily, err := s.transactionRepo.GetDailyUsage(ctx, userID, 30)
	if err != nil {
		return nil, err
	}

	return &UsageStats{
		TotalMinutes: usage,
		DailyUsage:   daily,
	}, nil
}

// GetSessions 获取使用会话
func (s *BillingService) GetSessions(ctx context.Context, userID primitive.ObjectID, page, pageSize int64) ([]*model.UsageSession, int64, error) {
	// TODO: 实现获取使用会话
	return []*model.UsageSession{}, 0, nil
}

// DeductUsage 扣除使用时长
func (s *BillingService) DeductUsage(ctx context.Context, userID primitive.ObjectID, minutes int64, deviceID primitive.ObjectID, description string) error {
	// 获取用户
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}

	// 检查余额
	if user.Balance.Minutes < int(minutes) {
		return apperrors.ErrInsufficientBalance
	}

	// 扣除余额
	if err := s.userRepo.UpdateBalance(ctx, userID, -minutes); err != nil {
		return err
	}

	// 创建交易记录
	transaction := &model.Transaction{
		UserID:      userID,
		Type:        model.TransactionTypeExpense,
		Amount:      minutes,
		Balance:     int64(user.Balance.Minutes) - minutes,
		Description: description,
		RelatedID:   deviceID,
		RelatedType: model.RelatedTypeDevice,
	}

	return s.transactionRepo.Create(ctx, transaction)
}

// GiftBalance 赠送时长（代理商给子用户）
func (s *BillingService) GiftBalance(ctx context.Context, parentID, childID primitive.ObjectID, minutes int64) error {
	// 验证子用户
	child, err := s.userRepo.FindByID(ctx, childID)
	if err != nil {
		return apperrors.ErrUserNotFound
	}

	// 验证父子关系
	if child.ParentID != parentID {
		return apperrors.ErrPermissionDenied
	}

	// 获取代理商
	parent, err := s.userRepo.FindByID(ctx, parentID)
	if err != nil {
		return err
	}

	// 检查代理商余额
	if parent.Balance.Minutes < int(minutes) {
		return apperrors.ErrInsufficientBalance
	}

	// 扣除代理商余额
	if err := s.userRepo.UpdateBalance(ctx, parentID, -minutes); err != nil {
		return err
	}

	// 增加子用户余额
	if err := s.userRepo.UpdateBalance(ctx, childID, minutes); err != nil {
		// 回滚代理商扣款
		_ = s.userRepo.UpdateBalance(ctx, parentID, minutes)
		return err
	}

	// 创建代理商支出记录
	parentTransaction := &model.Transaction{
		UserID:      parentID,
		Type:        model.TransactionTypeExpense,
		Amount:      minutes,
		Balance:     int64(parent.Balance.Minutes) - minutes,
		Description: "赠送时长给子用户",
		RelatedID:   childID,
		RelatedType: model.RelatedTypeGift,
		OperatorID:  parentID,
	}
	_ = s.transactionRepo.Create(ctx, parentTransaction)

	// 创建子用户收入记录
	childTransaction := &model.Transaction{
		UserID:      childID,
		Type:        model.TransactionTypeIncome,
		Amount:      minutes,
		Balance:     int64(child.Balance.Minutes) + minutes,
		Description: "获得上级赠送时长",
		RelatedID:   parentID,
		RelatedType: model.RelatedTypeGift,
		OperatorID:  parentID,
	}
	_ = s.transactionRepo.Create(ctx, childTransaction)

	return nil
}

// AdminAddBalance 管理员增加余额
func (s *BillingService) AdminAddBalance(ctx context.Context, adminID, userID primitive.ObjectID, minutes int64, reason string) error {
	// 获取用户
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return apperrors.ErrUserNotFound
	}

	// 增加余额
	if err := s.userRepo.UpdateBalance(ctx, userID, minutes); err != nil {
		return err
	}

	// 创建交易记录
	transaction := &model.Transaction{
		UserID:      userID,
		Type:        model.TransactionTypeIncome,
		Amount:      minutes,
		Balance:     int64(user.Balance.Minutes) + minutes,
		Description: reason,
		RelatedType: model.RelatedTypeAdjustment,
		OperatorID:  adminID,
	}

	return s.transactionRepo.Create(ctx, transaction)
}

// GetResellerBalance 获取代理商余额
func (s *BillingService) GetResellerBalance(ctx context.Context, resellerID primitive.ObjectID) (*ResellerBalance, error) {
	user, err := s.userRepo.FindByID(ctx, resellerID)
	if err != nil {
		return nil, err
	}

	// 获取子用户数量
	subUsers, _ := s.userRepo.FindByParentID(ctx, resellerID)

	// 获取子用户总余额
	var totalSubBalance int64
	for _, sub := range subUsers {
		totalSubBalance += int64(sub.Balance.Minutes)
	}

	return &ResellerBalance{
		OwnBalance:      int64(user.Balance.Minutes),
		SubUsersCount:   len(subUsers),
		SubUsersBalance: totalSubBalance,
		TotalGifted:     int64(user.Balance.TotalGiftedOut),
	}, nil
}

// GetBillingOverview 获取计费概览（管理员）
func (s *BillingService) GetBillingOverview(ctx context.Context) (*model.BillingOverview, error) {
	return s.transactionRepo.GetBillingOverview(ctx)
}

// GetAdminTransactions 获取所有交易记录（管理员）
func (s *BillingService) GetAdminTransactions(ctx context.Context, page, pageSize int64, filter bson.M) ([]*model.Transaction, int64, error) {
	return s.transactionRepo.List(ctx, filter, page, pageSize)
}

// UsageStats 使用统计
type UsageStats struct {
	TotalMinutes int64               `json:"total_minutes"`
	DailyUsage   []*model.DailyUsage `json:"daily_usage"`
}

// ResellerBalance 代理商余额
type ResellerBalance struct {
	OwnBalance      int64 `json:"own_balance"`
	SubUsersCount   int   `json:"sub_users_count"`
	SubUsersBalance int64 `json:"sub_users_balance"`
	TotalGifted     int64 `json:"total_gifted"`
}
