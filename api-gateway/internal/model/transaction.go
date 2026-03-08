// Package model 数据模型
package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Transaction 交易模型
type Transaction struct {
	ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	UserID      primitive.ObjectID `bson:"user_id" json:"user_id"`
	Type        string             `bson:"type" json:"type"`
	Amount      int64              `bson:"amount" json:"amount"`   // 分钟数
	Balance     int64              `bson:"balance" json:"balance"` // 交易后余额
	Description string             `bson:"description" json:"description"`
	RelatedID   primitive.ObjectID `bson:"related_id,omitempty" json:"related_id,omitempty"` // 关联ID（设备/订单等）
	RelatedType string             `bson:"related_type,omitempty" json:"related_type,omitempty"`
	OperatorID  primitive.ObjectID `bson:"operator_id,omitempty" json:"operator_id,omitempty"` // 操作人ID（赠送时）
	CreatedAt   time.Time          `bson:"created_at" json:"created_at"`
}

// 交易类型常量
const (
	TransactionTypeIncome  = "income"  // 收入（充值、赠送）
	TransactionTypeExpense = "expense" // 支出（使用）
)

// 交易相关类型
const (
	RelatedTypeDevice     = "device"
	RelatedTypeRecharge   = "recharge"
	RelatedTypeGift       = "gift"
	RelatedTypeRefund     = "refund"
	RelatedTypeAdjustment = "adjustment"
)

// BalanceSummary 余额汇总
type BalanceSummary struct {
	TotalIncome  int64 `bson:"total_income" json:"total_income"`
	TotalExpense int64 `bson:"total_expense" json:"total_expense"`
}

// DailyUsage 每日使用量
type DailyUsage struct {
	Date  string `bson:"_id" json:"date"`
	Usage int64  `bson:"usage" json:"usage"`
}

// BillingOverview 计费概览
type BillingOverview struct {
	TodayIncome       int64 `json:"today_income"`
	TodayExpense      int64 `json:"today_expense"`
	MonthIncome       int64 `json:"month_income"`
	MonthExpense      int64 `json:"month_expense"`
	TotalTransactions int64 `json:"total_transactions"`
}

// UsageSession 使用会话（设备使用记录）
type UsageSession struct {
	ID         primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	UserID     primitive.ObjectID `bson:"user_id" json:"user_id"`
	DeviceID   primitive.ObjectID `bson:"device_id" json:"device_id"`
	DeviceName string             `bson:"device_name" json:"device_name"`
	StartTime  time.Time          `bson:"start_time" json:"start_time"`
	EndTime    time.Time          `bson:"end_time,omitempty" json:"end_time,omitempty"`
	Duration   int64              `bson:"duration" json:"duration"` // 秒
	Minutes    int64              `bson:"minutes" json:"minutes"`   // 计费分钟数
	Status     string             `bson:"status" json:"status"`
	CreatedAt  time.Time          `bson:"created_at" json:"created_at"`
}

// 使用会话状态
const (
	SessionStatusActive    = "active"
	SessionStatusCompleted = "completed"
	SessionStatusStopped   = "stopped"
)
