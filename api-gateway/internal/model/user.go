// Package model 数据模型
package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// User 用户模型
type User struct {
	ID                  primitive.ObjectID `bson:"_id,omitempty" json:"-"`
	UserID              string             `bson:"user_id" json:"user_id"`
	Username            string             `bson:"username" json:"username"`
	Email               string             `bson:"email" json:"email"`
	Phone               string             `bson:"phone,omitempty" json:"phone,omitempty"`
	Password            string             `bson:"password" json:"-"`
	Role                string             `bson:"role" json:"role"`
	Status              string             `bson:"status" json:"status"`
	EmailVerified       bool               `bson:"email_verified" json:"email_verified"`
	EmailVerifyToken    string             `bson:"email_verify_token,omitempty" json:"-"`
	EmailVerifyExpiry   *time.Time         `bson:"email_verify_expiry,omitempty" json:"-"`
	PasswordResetToken  string             `bson:"password_reset_token,omitempty" json:"-"`
	PasswordResetExpiry *time.Time         `bson:"password_reset_expiry,omitempty" json:"-"`
	TwoFAEnabled        bool               `bson:"two_fa_enabled" json:"two_fa_enabled"`
	TwoFASecret         string             `bson:"two_fa_secret,omitempty" json:"-"`
	ParentID            primitive.ObjectID `bson:"parent_id,omitempty" json:"parent_id,omitempty"`
	Plan                *UserPlan          `bson:"plan,omitempty" json:"plan,omitempty"`
	Quota               *UserQuota         `bson:"quota,omitempty" json:"quota,omitempty"`
	Usage               *UserUsage         `bson:"usage,omitempty" json:"usage,omitempty"`
	Balance             *UserBalance       `bson:"balance,omitempty" json:"balance,omitempty"`
	Profile             *UserProfile       `bson:"profile,omitempty" json:"profile,omitempty"`
	NotificationSettings *NotificationSettings `bson:"notification_settings,omitempty" json:"notification_settings,omitempty"`
	SuspendReason       string             `bson:"suspend_reason,omitempty" json:"suspend_reason,omitempty"`
	SuspendedAt         time.Time          `bson:"suspended_at,omitempty" json:"suspended_at,omitempty"`
	LastLoginAt         time.Time          `bson:"last_login_at,omitempty" json:"last_login_at,omitempty"`
	LastLoginIP         string             `bson:"last_login_ip,omitempty" json:"last_login_ip,omitempty"`
	CreatedAt           time.Time          `bson:"created_at" json:"created_at"`
	UpdatedAt           time.Time          `bson:"updated_at" json:"updated_at"`
}

// UserPlan 用户套餐
type UserPlan struct {
	PlanID       string    `bson:"plan_id" json:"plan_id"`
	Name         string    `bson:"name" json:"name"`
	StartedAt    time.Time `bson:"started_at" json:"started_at"`
	ExpiresAt    time.Time `bson:"expires_at" json:"expires_at"`
	IsTrial      bool      `bson:"is_trial" json:"is_trial"`
	BillingCycle string    `bson:"billing_cycle" json:"billing_cycle"`
}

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

// UserBalance 用户余额
type UserBalance struct {
	Minutes        int       `bson:"minutes" json:"minutes"`
	TotalPurchased int       `bson:"total_purchased" json:"total_purchased"`
	TotalUsed      int       `bson:"total_used" json:"total_used"`
	TotalGifted    int       `bson:"total_gifted" json:"total_gifted"`
	TotalGiftedOut int       `bson:"total_gifted_out" json:"total_gifted_out"`
	LastDeductTime time.Time `bson:"last_deduct_time" json:"last_deduct_time"`
}

// UserProfile 用户资料
type UserProfile struct {
	Avatar     string `bson:"avatar" json:"avatar"`
	Nickname   string `bson:"nickname" json:"nickname"`
	Company    string `bson:"company" json:"company"`
	ReferrerID string `bson:"referrer_id" json:"referrer_id"`
}

// 用户状态常量
const (
	UserStatusActive    = "active"
	UserStatusSuspended = "suspended"
	UserStatusDeleted   = "deleted"
)

// 用户角色常量 (精简为3个角色)
const (
	RoleAdmin = "admin" // 管理员
	RoleUser  = "user"  // 普通用户
	RoleTrial = "trial" // 试用用户
)

// 已废弃角色常量 (保留用于兼容旧数据，但不再用于新用户)
const (
	RoleSuperAdmin = "super_admin" // 超级管理员 (已废弃，统一使用 admin)
	RoleOperator   = "operator"    // 已废弃
	RoleFinance    = "finance"     // 已废弃
	RoleSupport    = "support"     // 已废弃
	RoleSales      = "sales"       // 已废弃
	RoleAuditor    = "auditor"     // 已废弃
	RoleReseller   = "reseller"    // 已废弃
	RoleEnterprise = "enterprise"  // 已废弃
	RoleVIP        = "vip"         // 已废弃
)

// Session 会话模型 (独立集合存储)
type Session struct {
	ID           primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	UserID       primitive.ObjectID `bson:"user_id" json:"user_id"`
	Token        string             `bson:"token" json:"-"`
	RefreshToken string             `bson:"refresh_token" json:"-"`
	DeviceName   string             `bson:"device_name" json:"device_name"`
	IPAddress    string             `bson:"ip_address" json:"ip_address"`
	UserAgent    string             `bson:"user_agent" json:"user_agent"`
	ExpiresAt    time.Time          `bson:"expires_at" json:"expires_at"`
	CreatedAt    time.Time          `bson:"created_at" json:"created_at"`
	LastUsedAt   time.Time          `bson:"last_used_at" json:"last_used_at"`
}

// 默认配额 (精简为3个角色)
func DefaultQuota(role string) *UserQuota {
	quotas := map[string]*UserQuota{
		RoleAdmin: {
			MaxDevices:         999,
			MaxRunningDevices:  999,
			MaxBackups:         999,
			MaxStorageGB:       9999,
			MaxDailyBackups:    999,
			MaxProxies:         999,
			MaxScripts:         999,
			MaxTeamMembers:     999,
			MaxConcurrentTasks: 999,
		},
		RoleUser: {
			MaxDevices:         10,
			MaxRunningDevices:  5,
			MaxBackups:         50,
			MaxStorageGB:       200,
			MaxDailyBackups:    20,
			MaxProxies:         10,
			MaxScripts:         20,
			MaxTeamMembers:     0,
			MaxConcurrentTasks: 5,
		},
		RoleTrial: {
			MaxDevices:         1,
			MaxRunningDevices:  1,
			MaxBackups:         2,
			MaxStorageGB:       2,
			MaxDailyBackups:    2,
			MaxProxies:         0,
			MaxScripts:         1,
			MaxTeamMembers:     0,
			MaxConcurrentTasks: 1,
		},
		// 兼容已废弃角色
		RoleSuperAdmin: {
			MaxDevices:         999,
			MaxRunningDevices:  999,
			MaxBackups:         999,
			MaxStorageGB:       9999,
			MaxDailyBackups:    999,
			MaxProxies:         999,
			MaxScripts:         999,
			MaxTeamMembers:     999,
			MaxConcurrentTasks: 999,
		},
		RoleEnterprise: {
			MaxDevices:         50,
			MaxRunningDevices:  20,
			MaxBackups:         200,
			MaxStorageGB:       500,
			MaxDailyBackups:    50,
			MaxProxies:         50,
			MaxScripts:         100,
			MaxTeamMembers:     20,
			MaxConcurrentTasks: 20,
		},
		RoleReseller: {
			MaxDevices:         100,
			MaxRunningDevices:  30,
			MaxBackups:         500,
			MaxStorageGB:       1000,
			MaxDailyBackups:    100,
			MaxProxies:         100,
			MaxScripts:         50,
			MaxTeamMembers:     0,
			MaxConcurrentTasks: 30,
		},
		RoleOperator: {
			MaxDevices:         200,
			MaxRunningDevices:  100,
			MaxBackups:         200,
			MaxStorageGB:       1000,
			MaxDailyBackups:    100,
			MaxProxies:         50,
			MaxScripts:         50,
			MaxTeamMembers:     50,
			MaxConcurrentTasks: 50,
		},
		RoleFinance: {
			MaxDevices:         10,
			MaxRunningDevices:  5,
			MaxBackups:         50,
			MaxStorageGB:       200,
			MaxDailyBackups:    20,
			MaxProxies:         10,
			MaxScripts:         20,
			MaxTeamMembers:     0,
			MaxConcurrentTasks: 5,
		},
		RoleSupport: {
			MaxDevices:         10,
			MaxRunningDevices:  5,
			MaxBackups:         50,
			MaxStorageGB:       200,
			MaxDailyBackups:    20,
			MaxProxies:         10,
			MaxScripts:         20,
			MaxTeamMembers:     0,
			MaxConcurrentTasks: 5,
		},
		RoleSales: {
			MaxDevices:         10,
			MaxRunningDevices:  5,
			MaxBackups:         50,
			MaxStorageGB:       200,
			MaxDailyBackups:    20,
			MaxProxies:         10,
			MaxScripts:         20,
			MaxTeamMembers:     0,
			MaxConcurrentTasks: 5,
		},
		RoleAuditor: {
			MaxDevices:         10,
			MaxRunningDevices:  5,
			MaxBackups:         50,
			MaxStorageGB:       200,
			MaxDailyBackups:    20,
			MaxProxies:         10,
			MaxScripts:         20,
			MaxTeamMembers:     0,
			MaxConcurrentTasks: 5,
		},
		RoleVIP: {
			MaxDevices:         10,
			MaxRunningDevices:  5,
			MaxBackups:         50,
			MaxStorageGB:       200,
			MaxDailyBackups:    20,
			MaxProxies:         10,
			MaxScripts:         20,
			MaxTeamMembers:     0,
			MaxConcurrentTasks: 5,
		},
	}

	if quota, ok := quotas[role]; ok {
		return quota
	}

	return quotas[RoleUser]
}
