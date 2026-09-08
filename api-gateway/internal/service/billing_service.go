// Package service 业务逻辑层
package service

import (
	"context"
	"fmt"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/repository"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.uber.org/zap"
)

// BillingService 计费服务
type BillingService struct {
	transactionRepo *repository.TransactionRepository
	userRepo        *repository.UserRepository
	db              *mongo.Database
}

// NewBillingService 创建计费服务
func NewBillingService(transactionRepo *repository.TransactionRepository, userRepo *repository.UserRepository) *BillingService {
	return &BillingService{
		transactionRepo: transactionRepo,
		userRepo:        userRepo,
	}
}

// SetDB 设置数据库（用于事务支持）
func (s *BillingService) SetDB(db *mongo.Database) {
	s.db = db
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

// UpdateSettings 更新计费设置（真实持久化到 users.billing_settings）
func (s *BillingService) UpdateSettings(ctx context.Context, userID primitive.ObjectID, req *UpdateSettingsRequest) error {
	return s.userRepo.UpdateBillingSettings(ctx, userID, &model.BillingSettings{
		AutoStopOnEmpty:     req.AutoStopOnEmpty,
		LowBalanceAlert:     req.LowBalanceAlert,
		LowBalanceThreshold: req.LowBalanceThreshold,
	})
}

// GetSettings 获取计费设置（未设置过返回零值默认）
func (s *BillingService) GetSettings(ctx context.Context, userID primitive.ObjectID) (*model.BillingSettings, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user.BillingSettings == nil {
		return &model.BillingSettings{}, nil
	}
	return user.BillingSettings, nil
}

// GetTransactions 获取交易记录（支持日期过滤）
func (s *BillingService) GetTransactions(ctx context.Context, userID primitive.ObjectID, page, pageSize int64, start, end *time.Time) ([]*model.Transaction, int64, error) {
	return s.transactionRepo.FindByUserIDFiltered(ctx, userID, page, pageSize, start, end)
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

// SessionUsageVO 使用会话视图（读 event-processor 落的 sessions 表）
type SessionUsageVO struct {
	SessionID   string     `json:"session_id"`
	DeviceID    string     `json:"device_id"`
	Status      string     `json:"status"`
	StartedAt   time.Time  `json:"started_at"`
	EndedAt     *time.Time `json:"ended_at,omitempty"`
	DurationMin int64      `json:"duration_min"`
}

// GetSessions 获取使用会话（按用户聚合 sessions 表；db 未注入时返回空）
func (s *BillingService) GetSessions(ctx context.Context, userID primitive.ObjectID, page, pageSize int64) ([]*SessionUsageVO, int64, error) {
	if s.db == nil {
		return []*SessionUsageVO{}, 0, nil
	}
	collection := s.db.Collection("sessions")
	filter := bson.M{"user_id": userID.Hex()}

	total, err := collection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	cursor, err := collection.Find(ctx, filter,
		options.Find().
			SetSort(bson.D{{Key: "started_at", Value: -1}}).
			SetSkip((page-1)*pageSize).
			SetLimit(pageSize))
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)

	now := time.Now()
	var out []*SessionUsageVO
	for cursor.Next(ctx) {
		var doc struct {
			SessionID string     `bson:"session_id"`
			DeviceID  string     `bson:"device_id"`
			Status    string     `bson:"status"`
			StartedAt time.Time  `bson:"started_at"`
			EndedAt   *time.Time `bson:"ended_at"`
		}
		if err := cursor.Decode(&doc); err != nil {
			continue
		}
		end := now
		if doc.EndedAt != nil {
			end = *doc.EndedAt
		}
		out = append(out, &SessionUsageVO{
			SessionID:   doc.SessionID,
			DeviceID:    doc.DeviceID,
			Status:      doc.Status,
			StartedAt:   doc.StartedAt,
			EndedAt:     doc.EndedAt,
			DurationMin: int64(end.Sub(doc.StartedAt).Minutes()),
		})
	}
	if out == nil {
		out = []*SessionUsageVO{}
	}
	return out, total, nil
}

// DeductUsage 扣除使用时长（原子：校验+扣减一次完成，不过透支）
//
// 记账失败会把余额补回去并返回错误，不再静默丢账。
func (s *BillingService) DeductUsage(ctx context.Context, userID primitive.ObjectID, minutes int64, deviceID primitive.ObjectID, description string) error {
	// 原子扣减（余额不足直接返回 ErrInsufficientBalance）
	newBalance, err := s.userRepo.DeductBalance(ctx, userID, minutes)
	if err != nil {
		return err
	}

	// 创建交易记录
	transaction := &model.Transaction{
		UserID:      userID,
		Type:        model.TransactionTypeExpense,
		Amount:      minutes,
		Balance:     newBalance,
		Description: description,
		RelatedID:   deviceID,
		RelatedType: model.RelatedTypeDevice,
	}

	if err := s.transactionRepo.Create(ctx, transaction); err != nil {
		// 记账失败：补偿余额后返回原错
		if rbErr := s.userRepo.CompensateBalance(ctx, userID, minutes); rbErr != nil {
			zap.L().Error("Failed to compensate balance after ledger failure",
				zap.String("user_id", userID.Hex()),
				zap.Int64("minutes", minutes),
				zap.Error(rbErr))
		}
		return err
	}
	return nil
}

// GiftBalance 赠送时长（代理商给子用户）
func (s *BillingService) GiftBalance(ctx context.Context, parentID, childID primitive.ObjectID, minutes int64) error {
	child, err := s.userRepo.FindByID(ctx, childID)
	if err != nil {
		return apperrors.ErrUserNotFound
	}

	if child.ParentID != parentID {
		return apperrors.ErrPermissionDenied
	}

	parent, err := s.userRepo.FindByID(ctx, parentID)
	if err != nil {
		return err
	}

	if parent.Balance.Minutes < int(minutes) {
		return apperrors.ErrInsufficientBalance
	}

	if s.db != nil {
		return s.giftBalanceWithTransaction(ctx, parentID, childID, minutes, parent, child)
	}

	return s.giftBalanceFallback(ctx, parentID, childID, minutes, parent, child)
}

// giftBalanceWithTransaction 使用 MongoDB 事务的赠送逻辑
func (s *BillingService) giftBalanceWithTransaction(ctx context.Context, parentID, childID primitive.ObjectID, minutes int64, parent, child *model.User) error {
	session, err := s.db.Client().StartSession()
	if err != nil {
		zap.L().Warn("Failed to start MongoDB session, using fallback", zap.Error(err))
		return s.giftBalanceFallback(ctx, parentID, childID, minutes, parent, child)
	}
	defer session.EndSession(ctx)

	_, err = session.WithTransaction(ctx, func(sessCtx mongo.SessionContext) (interface{}, error) {
		if err := s.userRepo.UpdateBalance(sessCtx, parentID, -minutes); err != nil {
			return nil, err
		}
		if err := s.userRepo.UpdateBalance(sessCtx, childID, minutes); err != nil {
			return nil, err
		}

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
		if err := s.transactionRepo.Create(sessCtx, parentTransaction); err != nil {
			return nil, err
		}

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
		if err := s.transactionRepo.Create(sessCtx, childTransaction); err != nil {
			return nil, err
		}

		return nil, nil
	})

	return err
}

// giftBalanceFallback 无事务的回退逻辑（带手动回滚）
func (s *BillingService) giftBalanceFallback(ctx context.Context, parentID, childID primitive.ObjectID, minutes int64, parent, child *model.User) error {
	if err := s.userRepo.UpdateBalance(ctx, parentID, -minutes); err != nil {
		return err
	}

	if err := s.userRepo.UpdateBalance(ctx, childID, minutes); err != nil {
		if rbErr := s.userRepo.UpdateBalance(ctx, parentID, minutes); rbErr != nil {
			zap.L().Error("Failed to rollback parent balance after gift failure",
				zap.String("parent_id", parentID.Hex()),
				zap.Error(rbErr))
		}
		return err
	}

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
	// 记账失败必须报错，不再吞错（否则余额动了账没有）
	if err := s.transactionRepo.Create(ctx, parentTransaction); err != nil {
		return err
	}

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
	if err := s.transactionRepo.Create(ctx, childTransaction); err != nil {
		return err
	}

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

// QuotaPurchaseRequest 配额购买请求
type QuotaPurchaseRequest struct {
	Type     string `json:"type" binding:"required"`     // "storage", "backups", "devices"
	Quantity int    `json:"quantity" binding:"required"` // 购买数量
}

// QuotaPurchaseResponse 配额购买响应
type QuotaPurchaseResponse struct {
	QuotaType   string `json:"quota_type"`
	Added       int    `json:"added"`
	NewLimit    int    `json:"new_limit"`
	CostMinutes int    `json:"cost_minutes"`
}

// 配额价格表（分钟）
var quotaPrices = map[string]int{
	"storage_10":  100, // 10GB = 100分钟
	"storage_50":  400, // 50GB = 400分钟
	"storage_100": 700, // 100GB = 700分钟
	"backups_5":   50,  // 5个备份位 = 50分钟
	"backups_10":  90,  // 10个备份位 = 90分钟
	"backups_50":  400, // 50个备份位 = 400分钟
	"devices_5":   200, // 5个设备位 = 200分钟
	"devices_10":  350, // 10个设备位 = 350分钟
}

// PurchaseQuota 购买配额
func (s *BillingService) PurchaseQuota(ctx context.Context, userID primitive.ObjectID, req *QuotaPurchaseRequest) (*QuotaPurchaseResponse, error) {
	// 构建价格键
	priceKey := fmt.Sprintf("%s_%d", req.Type, req.Quantity)
	costMinutes, ok := quotaPrices[priceKey]
	if !ok {
		return nil, apperrors.ErrBadRequest.WithMessage("无效的配额类型或数量")
	}

	// 获取用户
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	// 检查余额
	if user.Balance.Minutes < costMinutes {
		return nil, apperrors.ErrInsufficientBalance
	}

	// 扣除余额
	if err := s.userRepo.UpdateBalance(ctx, userID, -int64(costMinutes)); err != nil {
		return nil, err
	}

	// 增加配额
	if err := s.userRepo.IncrementQuota(ctx, userID, req.Type, req.Quantity); err != nil {
		// 回滚余额（回滚失败打日志并返回原错，不再静默）
		if rbErr := s.userRepo.UpdateBalance(ctx, userID, int64(costMinutes)); rbErr != nil {
			zap.L().Error("Failed to rollback balance after quota failure",
				zap.String("user_id", userID.Hex()),
				zap.Error(rbErr))
		}
		return nil, err
	}

	// 创建交易记录
	transaction := &model.Transaction{
		UserID:      userID,
		Type:        model.TransactionTypeExpense,
		Amount:      int64(costMinutes),
		Balance:     int64(user.Balance.Minutes) - int64(costMinutes),
		Description: fmt.Sprintf("购买%s配额+%d", req.Type, req.Quantity),
		RelatedType: model.RelatedTypeAdjustment,
	}
	if err := s.transactionRepo.Create(ctx, transaction); err != nil {
		return nil, err
	}

	// 获取新配额
	user, _ = s.userRepo.FindByID(ctx, userID)
	var newLimit int
	if user.Quota != nil {
		newLimit = getQuotaByType(user.Quota, req.Type)
	}

	return &QuotaPurchaseResponse{
		QuotaType:   req.Type,
		Added:       req.Quantity,
		NewLimit:    newLimit,
		CostMinutes: costMinutes,
	}, nil
}

// getQuotaByType 根据类型获取配额值
func getQuotaByType(quota *model.UserQuota, quotaType string) int {
	if quota == nil {
		return 0
	}
	switch quotaType {
	case "storage":
		return quota.MaxStorageGB
	case "backups":
		return quota.MaxBackups
	case "devices":
		return quota.MaxDevices
	default:
		return 0
	}
}
