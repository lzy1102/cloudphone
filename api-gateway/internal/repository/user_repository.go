// Package repository 数据访问层
package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/pkg/database"
	"github.com/cloudphone/api-gateway/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// UserRepository 用户仓储
type UserRepository struct {
	collection *mongo.Collection
}

// NewUserRepository 创建用户仓储
func NewUserRepository(db *database.MongoDB) *UserRepository {
	return &UserRepository{
		collection: db.Collection(database.CollectionUsers),
	}
}

// Create 创建用户
func (r *UserRepository) Create(ctx context.Context, user *model.User) error {
	user.ID = primitive.NewObjectID()
	user.CreatedAt = time.Now()
	user.UpdatedAt = time.Now()

	_, err := r.collection.InsertOne(ctx, user)
	return err
}

// FindByID 根据 ID 查找用户
func (r *UserRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.User, error) {
	var user model.User
	err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(&user)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// FindByEmail 根据邮箱查找用户
func (r *UserRepository) FindByEmail(ctx context.Context, email string) (*model.User, error) {
	var user model.User
	err := r.collection.FindOne(ctx, bson.M{"email": email}).Decode(&user)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// FindByUsername 根据用户名查找用户
func (r *UserRepository) FindByUsername(ctx context.Context, username string) (*model.User, error) {
	var user model.User
	err := r.collection.FindOne(ctx, bson.M{"username": username}).Decode(&user)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// Update 更新用户
func (r *UserRepository) Update(ctx context.Context, user *model.User) error {
	user.UpdatedAt = time.Now()

	filter := bson.M{"_id": user.ID}
	update := bson.M{"$set": user}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// Delete 删除用户
func (r *UserRepository) Delete(ctx context.Context, id primitive.ObjectID) error {
	result, err := r.collection.DeleteOne(ctx, bson.M{"_id": id})
	return checkDeleteResult(result, err)
}

// List 列出用户
func (r *UserRepository) List(ctx context.Context, filter bson.M, page, pageSize int64) ([]*model.User, int64, error) {
	// 计算总数
	total, err := r.collection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	// 分页查询
	opts := options.Find().
		SetSkip((page - 1) * pageSize).
		SetLimit(pageSize).
		SetSort(bson.D{{Key: "created_at", Value: -1}})

	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)

	var users []*model.User
	if err := cursor.All(ctx, &users); err != nil {
		return nil, 0, err
	}

	return users, total, nil
}

// FindByParentID 查找子用户
func (r *UserRepository) FindByParentID(ctx context.Context, parentID primitive.ObjectID) ([]*model.User, error) {
	cursor, err := r.collection.Find(ctx, bson.M{"parent_id": parentID})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var users []*model.User
	if err := cursor.All(ctx, &users); err != nil {
		return nil, err
	}

	return users, nil
}

// UpdateBalance 更新用户余额
func (r *UserRepository) UpdateBalance(ctx context.Context, id primitive.ObjectID, delta int64) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$inc": bson.M{"balance.minutes": delta},
		"$set": bson.M{"updated_at": time.Now()},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// DeductBalance 原子扣减余额（余额不足不透支），返回扣减后余额分钟数。
//
// 用带下限的 FindOneAndUpdate 一次完成 校验+扣减+total_used 累加，
// 消除先读后写的 TOCTOU 并发超扣。用户不存在返回 ErrNotFound，
// 余额不足返回 ErrInsufficientBalance。
func (r *UserRepository) DeductBalance(ctx context.Context, id primitive.ObjectID, minutes int64) (int64, error) {
	filter := bson.M{"_id": id, "balance.minutes": bson.M{"$gte": minutes}}
	update := bson.M{
		"$inc": bson.M{"balance.minutes": -minutes, "balance.total_used": minutes},
		"$set": bson.M{"updated_at": time.Now(), "balance.last_deduct_time": time.Now()},
	}
	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)

	var updated model.User
	if err := r.collection.FindOneAndUpdate(ctx, filter, update, opts).Decode(&updated); err != nil {
		if err == mongo.ErrNoDocuments {
			if _, findErr := r.FindByID(ctx, id); findErr != nil {
				return 0, findErr
			}
			return 0, errors.ErrInsufficientBalance
		}
		return 0, err
	}
	if updated.Balance == nil {
		return 0, errors.ErrNotFound
	}
	return int64(updated.Balance.Minutes), nil
}

// CompensateBalance 补偿回滚（记账失败时把扣掉的分钟数退回去）
func (r *UserRepository) CompensateBalance(ctx context.Context, id primitive.ObjectID, minutes int64) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$inc": bson.M{"balance.minutes": minutes, "balance.total_used": -minutes},
		"$set": bson.M{"updated_at": time.Now()},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// UpdateBillingSettings 更新计费设置
func (r *UserRepository) UpdateBillingSettings(ctx context.Context, id primitive.ObjectID, settings *model.BillingSettings) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$set": bson.M{"billing_settings": settings, "updated_at": time.Now()},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// EnsureIndexes 确保用户登录查询索引（init.js 未被 compose 挂载时兜底）
func (r *UserRepository) EnsureIndexes(ctx context.Context) error {
	models := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "email", Value: 1}},
			Options: options.Index().SetUnique(true).SetName("uniq_email"),
		},
		{
			Keys:    bson.D{{Key: "username", Value: 1}},
			Options: options.Index().SetUnique(true).SetName("uniq_username"),
		},
	}
	for _, m := range models {
		if _, err := r.collection.Indexes().CreateOne(ctx, m); err != nil {
			return err
		}
	}
	return nil
}

// UpdatePassword 更新密码
func (r *UserRepository) UpdatePassword(ctx context.Context, id primitive.ObjectID, hashedPassword string) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$set": bson.M{
			"password":   hashedPassword,
			"updated_at": time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// UpdateEmailVerified 更新邮箱验证状态
func (r *UserRepository) UpdateEmailVerified(ctx context.Context, id primitive.ObjectID, verified bool) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$set": bson.M{
			"email_verified": verified,
			"updated_at":     time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// AddSession 添加会话
func (r *UserRepository) AddSession(ctx context.Context, userID primitive.ObjectID, session *model.Session) error {
	session.ID = primitive.NewObjectID()
	session.CreatedAt = time.Now()

	filter := bson.M{"_id": userID}
	update := bson.M{
		"$push": bson.M{"sessions": session},
		"$set":  bson.M{"updated_at": time.Now()},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// RemoveSession 移除会话
func (r *UserRepository) RemoveSession(ctx context.Context, userID, sessionID primitive.ObjectID) error {
	filter := bson.M{"_id": userID}
	update := bson.M{
		"$pull": bson.M{"sessions": bson.M{"_id": sessionID}},
		"$set":  bson.M{"updated_at": time.Now()},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// RemoveAllSessions 移除所有会话（登出所有设备）
func (r *UserRepository) RemoveAllSessions(ctx context.Context, userID primitive.ObjectID) error {
	filter := bson.M{"_id": userID}
	update := bson.M{
		"$set": bson.M{
			"sessions":   []model.Session{},
			"updated_at": time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// Enable2FA 启用双因素认证
func (r *UserRepository) Enable2FA(ctx context.Context, userID primitive.ObjectID, secret string) error {
	filter := bson.M{"_id": userID}
	update := bson.M{
		"$set": bson.M{
			"two_fa_enabled": true,
			"two_fa_secret":  secret,
			"updated_at":     time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// Disable2FA 禁用双因素认证
func (r *UserRepository) Disable2FA(ctx context.Context, userID primitive.ObjectID) error {
	filter := bson.M{"_id": userID}
	update := bson.M{
		"$set": bson.M{
			"two_fa_enabled": false,
			"two_fa_secret":  "",
			"updated_at":     time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// UpdateLastLogin 更新最后登录时间
func (r *UserRepository) UpdateLastLogin(ctx context.Context, userID primitive.ObjectID, ip string) error {
	filter := bson.M{"_id": userID}
	update := bson.M{
		"$set": bson.M{
			"last_login_at": time.Now(),
			"last_login_ip": ip,
			"updated_at":    time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// Suspend 暂停用户
func (r *UserRepository) Suspend(ctx context.Context, id primitive.ObjectID, reason string) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$set": bson.M{
			"status":         model.UserStatusSuspended,
			"suspend_reason": reason,
			"suspended_at":   time.Now(),
			"updated_at":     time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// Activate 激活用户
func (r *UserRepository) Activate(ctx context.Context, id primitive.ObjectID) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$set": bson.M{
			"status":         model.UserStatusActive,
			"suspend_reason": "",
			"updated_at":     time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// UpdateRole 更新用户角色
func (r *UserRepository) UpdateRole(ctx context.Context, id primitive.ObjectID, role string) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$set": bson.M{
			"role":       role,
			"updated_at": time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// UpdateQuota 更新用户配额
func (r *UserRepository) UpdateQuota(ctx context.Context, id primitive.ObjectID, quota *model.UserQuota) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$set": bson.M{
			"quota":      quota,
			"updated_at": time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// VerifyEmail 验证邮箱
func (r *UserRepository) VerifyEmail(ctx context.Context, id primitive.ObjectID) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$set": bson.M{
			"email_verified":    true,
			"email_verify_token": "",
			"updated_at":        time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// SetEmailVerifyToken 设置邮箱验证 Token
func (r *UserRepository) SetEmailVerifyToken(ctx context.Context, id primitive.ObjectID, token string) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$set": bson.M{
			"email_verify_token": token,
			"updated_at":         time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// FindByEmailVerifyToken 通过邮箱验证 Token 查找用户
func (r *UserRepository) FindByEmailVerifyToken(ctx context.Context, token string) (*model.User, error) {
	var user model.User
	err := r.collection.FindOne(ctx, bson.M{"email_verify_token": token}).Decode(&user)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// SetPasswordResetToken 设置密码重置 Token
func (r *UserRepository) SetPasswordResetToken(ctx context.Context, id primitive.ObjectID, token string, expiry time.Time) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$set": bson.M{
			"password_reset_token":  token,
			"password_reset_expiry": expiry,
			"updated_at":            time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// FindByPasswordResetToken 通过密码重置 Token 查找用户
func (r *UserRepository) FindByPasswordResetToken(ctx context.Context, token string) (*model.User, error) {
	var user model.User
	err := r.collection.FindOne(ctx, bson.M{"password_reset_token": token}).Decode(&user)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// ClearPasswordResetToken 清除密码重置 Token
func (r *UserRepository) ClearPasswordResetToken(ctx context.Context, id primitive.ObjectID) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$set": bson.M{
			"password_reset_token":  "",
			"password_reset_expiry": nil,
			"updated_at":            time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// Set2FASecret 设置 2FA 密钥（不启用）
func (r *UserRepository) Set2FASecret(ctx context.Context, id primitive.ObjectID, secret string) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$set": bson.M{
			"two_fa_secret": secret,
			"updated_at":    time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// UpdateNotificationSettings 更新通知设置
func (r *UserRepository) UpdateNotificationSettings(ctx context.Context, id primitive.ObjectID, settings *model.NotificationSettings) error {
	filter := bson.M{"_id": id}
	update := bson.M{
		"$set": bson.M{
			"notification_settings": settings,
			"updated_at":            time.Now(),
		},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// Collection 返回 MongoDB 集合（用于种子数据初始化）
func (r *UserRepository) Collection() *mongo.Collection {
	return r.collection
}

// IncrementStorageUsage 增加存储使用量
func (r *UserRepository) IncrementStorageUsage(ctx context.Context, userID primitive.ObjectID, sizeGB float64) error {
	filter := bson.M{"_id": userID}
	update := bson.M{
		"$inc": bson.M{"usage.backup_storage_gb": sizeGB},
		"$set": bson.M{"updated_at": time.Now()},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// DecrementStorageUsage 减少存储使用量
func (r *UserRepository) DecrementStorageUsage(ctx context.Context, userID primitive.ObjectID, sizeGB float64) error {
	filter := bson.M{"_id": userID}
	update := bson.M{
		"$inc": bson.M{"usage.backup_storage_gb": -sizeGB},
		"$set": bson.M{"updated_at": time.Now()},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}

// IncrementQuota 增加用户配额
func (r *UserRepository) IncrementQuota(ctx context.Context, userID primitive.ObjectID, quotaType string, quantity int) error {
	fieldMap := map[string]string{
		"storage": "quota.max_backup_storage_gb",
		"backups": "quota.max_backups",
		"devices": "quota.max_devices",
	}

	field, ok := fieldMap[quotaType]
	if !ok {
		return fmt.Errorf("invalid quota type: %s", quotaType)
	}

	filter := bson.M{"_id": userID}
	update := bson.M{
		"$inc":  bson.M{field: quantity},
		"$set":  bson.M{"updated_at": time.Now()},
	}

	result, err := r.collection.UpdateOne(ctx, filter, update)
	return checkUpdateResult(result, err)
}
