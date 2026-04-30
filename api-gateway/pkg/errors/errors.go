// Package errors 统一错误处理
package errors

import (
	"errors"
	"fmt"
	"net/http"
)

// AppError 应用错误
type AppError struct {
	Code       int    `json:"code"`
	Message    string `json:"message"`
	HTTPStatus int    `json:"-"`
	Err        error  `json:"-"`
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("[%d] %s: %v", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("[%d] %s", e.Code, e.Message)
}

// Unwrap 返回内部错误
func (e *AppError) Unwrap() error {
	return e.Err
}

// New 创建新错误
func New(code int, message string, httpStatus int) *AppError {
	return &AppError{
		Code:       code,
		Message:    message,
		HTTPStatus: httpStatus,
	}
}

// Wrap 包装错误
func Wrap(err error, appErr *AppError) *AppError {
	return &AppError{
		Code:       appErr.Code,
		Message:    appErr.Message,
		HTTPStatus: appErr.HTTPStatus,
		Err:        err,
	}
}

// WithMessage 自定义消息
func (e *AppError) WithMessage(message string) *AppError {
	return &AppError{
		Code:       e.Code,
		Message:    message,
		HTTPStatus: e.HTTPStatus,
		Err:        e.Err,
	}
}

// WithError 包装内部错误
func (e *AppError) WithError(err error) *AppError {
	return &AppError{
		Code:       e.Code,
		Message:    e.Message,
		HTTPStatus: e.HTTPStatus,
		Err:        err,
	}
}

// 通用错误 1xxx
var (
	ErrUnauthorized       = &AppError{Code: 1001, Message: "未授权访问", HTTPStatus: http.StatusUnauthorized}
	ErrForbidden          = &AppError{Code: 1002, Message: "无访问权限", HTTPStatus: http.StatusForbidden}
	ErrNotFound           = &AppError{Code: 1003, Message: "资源不存在", HTTPStatus: http.StatusNotFound}
	ErrBadRequest         = &AppError{Code: 1004, Message: "请求参数错误", HTTPStatus: http.StatusBadRequest}
	ErrInternal           = &AppError{Code: 1005, Message: "服务器内部错误", HTTPStatus: http.StatusInternalServerError}
	ErrNotImplemented     = &AppError{Code: 1006, Message: "功能尚未实现", HTTPStatus: http.StatusNotImplemented}
	ErrConflict           = &AppError{Code: 1007, Message: "资源冲突", HTTPStatus: http.StatusConflict}
	ErrTooManyRequest     = &AppError{Code: 1008, Message: "请求过于频繁", HTTPStatus: http.StatusTooManyRequests}
	ErrServiceUnavailable = &AppError{Code: 1009, Message: "服务暂时不可用", HTTPStatus: http.StatusServiceUnavailable}
)

// 认证错误 2xxx
var (
	ErrInvalidCredentials  = &AppError{Code: 2001, Message: "用户名或密码错误", HTTPStatus: http.StatusUnauthorized}
	ErrTokenExpired        = &AppError{Code: 2002, Message: "登录已过期", HTTPStatus: http.StatusUnauthorized}
	ErrTokenInvalid        = &AppError{Code: 2003, Message: "无效的令牌", HTTPStatus: http.StatusUnauthorized}
	ErrUserExists          = &AppError{Code: 2004, Message: "用户已存在", HTTPStatus: http.StatusConflict}
	ErrUserNotFound        = &AppError{Code: 2005, Message: "用户不存在", HTTPStatus: http.StatusNotFound}
	ErrPasswordWeak        = &AppError{Code: 2006, Message: "密码强度不足", HTTPStatus: http.StatusBadRequest}
	ErrEmailNotVerified    = &AppError{Code: 2007, Message: "邮箱未验证", HTTPStatus: http.StatusForbidden}
	Err2FARequired         = &AppError{Code: 2008, Message: "需要两步验证", HTTPStatus: http.StatusForbidden}
	Err2FAInvalid          = &AppError{Code: 2009, Message: "两步验证码错误", HTTPStatus: http.StatusUnauthorized}
	ErrUserSuspended       = &AppError{Code: 2010, Message: "账号已被暂停", HTTPStatus: http.StatusForbidden}
	ErrEmailExists         = &AppError{Code: 2011, Message: "邮箱已被注册", HTTPStatus: http.StatusConflict}
	ErrUsernameExists      = &AppError{Code: 2012, Message: "用户名已被使用", HTTPStatus: http.StatusConflict}
	ErrInvalidPassword     = &AppError{Code: 2013, Message: "密码错误", HTTPStatus: http.StatusUnauthorized}
	ErrInvalidRole         = &AppError{Code: 2014, Message: "无效的角色", HTTPStatus: http.StatusBadRequest}
	Err2FANotEnabled       = &AppError{Code: 2015, Message: "未启用两步验证", HTTPStatus: http.StatusBadRequest}
	ErrPermissionDenied    = &AppError{Code: 2016, Message: "权限不足", HTTPStatus: http.StatusForbidden}
	ErrInvalidToken        = &AppError{Code: 2017, Message: "无效的验证令牌", HTTPStatus: http.StatusBadRequest}
	ErrInvalid2FACode      = &AppError{Code: 2018, Message: "两步验证码错误", HTTPStatus: http.StatusUnauthorized}
)

// 设备错误 3xxx
var (
	ErrDeviceNotFound       = &AppError{Code: 3001, Message: "设备不存在", HTTPStatus: http.StatusNotFound}
	ErrDeviceAlreadyExists  = &AppError{Code: 3002, Message: "设备已存在", HTTPStatus: http.StatusConflict}
	ErrDeviceLimitReached   = &AppError{Code: 3003, Message: "设备数量已达上限", HTTPStatus: http.StatusForbidden}
	ErrDeviceRunning        = &AppError{Code: 3004, Message: "设备正在运行", HTTPStatus: http.StatusBadRequest}
	ErrDeviceNotRunning     = &AppError{Code: 3005, Message: "设备未运行", HTTPStatus: http.StatusBadRequest}
	ErrDeviceBusy           = &AppError{Code: 3006, Message: "设备忙，请稍后重试", HTTPStatus: http.StatusConflict}
	ErrAgentUnavailable     = &AppError{Code: 3007, Message: "Agent 不可用", HTTPStatus: http.StatusServiceUnavailable}
	ErrQuotaExceeded        = &AppError{Code: 3008, Message: "配额已用尽", HTTPStatus: http.StatusForbidden}
	ErrRunningLimitExceeded = &AppError{Code: 3009, Message: "同时运行设备数已达上限", HTTPStatus: http.StatusForbidden}
	ErrDeviceAlreadyRunning = &AppError{Code: 3010, Message: "设备已在运行中", HTTPStatus: http.StatusBadRequest}
	ErrGroupNotEmpty        = &AppError{Code: 3011, Message: "分组不为空，请先删除设备", HTTPStatus: http.StatusBadRequest}
)

// 备份错误 4xxx
var (
	ErrBackupNotFound     = &AppError{Code: 4001, Message: "备份不存在", HTTPStatus: http.StatusNotFound}
	ErrBackupLimitReached = &AppError{Code: 4002, Message: "备份数量已达上限", HTTPStatus: http.StatusForbidden}
	ErrStorageFull        = &AppError{Code: 4003, Message: "存储空间不足", HTTPStatus: http.StatusForbidden}
	ErrBackupInProgress   = &AppError{Code: 4004, Message: "备份正在进行中", HTTPStatus: http.StatusConflict}
	ErrBackupFailed       = &AppError{Code: 4005, Message: "备份失败", HTTPStatus: http.StatusInternalServerError}
	ErrRestoreFailed      = &AppError{Code: 4006, Message: "恢复失败", HTTPStatus: http.StatusInternalServerError}
	ErrBackupFileNotFound = &AppError{Code: 4007, Message: "备份文件不存在", HTTPStatus: http.StatusNotFound}
	ErrBackupNotCompleted = &AppError{Code: 4008, Message: "备份未完成", HTTPStatus: http.StatusBadRequest}
)

// 回收站错误 7xxx
var (
	ErrRecycleItemNotFound  = &AppError{Code: 7001, Message: "回收站记录不存在", HTTPStatus: http.StatusNotFound}
	ErrRecycleRestoreFailed = &AppError{Code: 7002, Message: "从回收站恢复失败", HTTPStatus: http.StatusInternalServerError}
	ErrRecycleDeleteFailed  = &AppError{Code: 7003, Message: "删除回收站记录失败", HTTPStatus: http.StatusInternalServerError}
)

// 计费错误 5xxx
var (
	ErrInsufficientBalance = &AppError{Code: 5001, Message: "余额不足", HTTPStatus: http.StatusForbidden}
	ErrBalanceEmpty        = &AppError{Code: 5002, Message: "余额已用完", HTTPStatus: http.StatusForbidden}
	ErrTransactionFailed   = &AppError{Code: 5003, Message: "交易失败", HTTPStatus: http.StatusInternalServerError}
	ErrGiftNotAllowed      = &AppError{Code: 5004, Message: "只能给下级用户赠送时长", HTTPStatus: http.StatusForbidden}
	ErrGiftAmountInvalid   = &AppError{Code: 5005, Message: "赠送数量无效", HTTPStatus: http.StatusBadRequest}
)

// API Key 错误 8xxx
var (
	ErrAPIKeyNotFound  = &AppError{Code: 8001, Message: "API Key 不存在", HTTPStatus: http.StatusNotFound}
	ErrAPIKeyRevoked   = &AppError{Code: 8002, Message: "API Key 已被撤销", HTTPStatus: http.StatusForbidden}
	ErrAPIKeyExpired   = &AppError{Code: 8003, Message: "API Key 已过期", HTTPStatus: http.StatusForbidden}
	ErrAPIKeyInvalid   = &AppError{Code: 8004, Message: "API Key 无效", HTTPStatus: http.StatusUnauthorized}
	ErrAPIKeyLimitReached = &AppError{Code: 8005, Message: "API Key 数量已达上限", HTTPStatus: http.StatusForbidden}
)

// 自动化错误 6xxx
var (
	ErrScriptNotFound     = &AppError{Code: 6001, Message: "脚本不存在", HTTPStatus: http.StatusNotFound}
	ErrScriptLimitReached = &AppError{Code: 6002, Message: "脚本数量已达上限", HTTPStatus: http.StatusForbidden}
	ErrTaskNotFound       = &AppError{Code: 6003, Message: "任务不存在", HTTPStatus: http.StatusNotFound}
	ErrTaskAlreadyRunning = &AppError{Code: 6004, Message: "任务已在运行", HTTPStatus: http.StatusConflict}
	ErrConcurrencyLimit   = &AppError{Code: 6005, Message: "并发任务数已达上限", HTTPStatus: http.StatusForbidden}
	ErrTaskCannotCancel   = &AppError{Code: 6006, Message: "任务无法取消", HTTPStatus: http.StatusConflict}
	ErrScheduleNotFound   = &AppError{Code: 6007, Message: "定时任务不存在", HTTPStatus: http.StatusNotFound}
	ErrScheduleNoCron     = &AppError{Code: 6008, Message: "Cron 表达式不能为空", HTTPStatus: http.StatusBadRequest}
)

// IsAppError 检查是否是应用错误
func IsAppError(err error) bool {
	var appErr *AppError
	return errors.As(err, &appErr)
}

// GetAppError 获取应用错误
func GetAppError(err error) *AppError {
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr
	}
	return ErrInternal.WithError(err)
}
