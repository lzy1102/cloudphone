// Package service 业务逻辑层
package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	stderrors "errors"
	"fmt"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/repository"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"github.com/cloudphone/api-gateway/pkg/jwt"
	"github.com/cloudphone/api-gateway/pkg/totp"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"golang.org/x/crypto/bcrypt"
)

// EmailService 邮件服务接口
type EmailService interface {
	SendVerificationEmail(to, username, verifyLink string) error
	SendPasswordResetEmail(to, username, resetLink string) error
	SendWelcomeEmail(to, username string) error
	SendNotificationEmail(to, subject, message string) error
}

// AuthService 认证服务
type AuthService struct {
	userRepo     *repository.UserRepository
	sessionRepo  *repository.SessionRepository
	jwtService   *jwt.JWTService
	emailService EmailService
	totp         *totp.TOTP
}

// NewAuthService 创建认证服务
func NewAuthService(userRepo *repository.UserRepository, sessionRepo *repository.SessionRepository, jwtService *jwt.JWTService, emailService EmailService) *AuthService {
	return &AuthService{
		userRepo:     userRepo,
		sessionRepo:  sessionRepo,
		jwtService:   jwtService,
		emailService: emailService,
		totp:         totp.New(totp.DefaultConfig),
	}
}

// RegisterRequest 注册请求
type RegisterRequest struct {
	Username string `json:"username" binding:"required,min=3,max=20"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8,max=32"`
	Phone    string `json:"phone"`
}

// LoginRequest 登录请求
type LoginRequest struct {
	Email     string `json:"email" binding:"required,email"`
	Password  string `json:"password" binding:"required"`
	TwoFACode string `json:"two_fa_code"`
}

// LoginResponse 登录响应
type LoginResponse struct {
	AccessToken  string      `json:"access_token"`
	RefreshToken string      `json:"refresh_token"`
	ExpiresIn    int64       `json:"expires_in"`
	User         *model.User `json:"user"`
}

// Register 用户注册
func (s *AuthService) Register(ctx context.Context, req *RegisterRequest) (*model.User, error) {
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

	// 生成邮箱验证 Token
	emailVerifyToken := generateVerifyToken()

	// 创建用户
	user := &model.User{
		UserID:           generateUserID(),
		Username:         req.Username,
		Email:            req.Email,
		Phone:            req.Phone,
		Password:         string(hashedPassword),
		Role:             model.RoleUser,
		Status:           model.UserStatusActive,
		EmailVerified:    false,
		EmailVerifyToken: emailVerifyToken,
		TwoFAEnabled:     false,
		Quota:            model.DefaultQuota(model.RoleUser),
		Usage:            &model.UserUsage{},
		Balance:          &model.UserBalance{},
		Profile:          &model.UserProfile{},
		Sessions:         []model.Session{},
	}

	if err := s.userRepo.Create(ctx, user); err != nil {
		return nil, err
	}

	// 发送验证邮件（异步）
	if s.emailService != nil {
		go func() {
			verifyLink := fmt.Sprintf("https://cloud.example.com/verify-email?token=%s", emailVerifyToken)
			if err := s.emailService.SendVerificationEmail(user.Email, user.Username, verifyLink); err != nil {
				// 记录错误但不影响注册流程
				fmt.Printf("Failed to send verification email: %v\n", err)
			}
		}()
	}

	return user, nil
}

// Login 用户登录
func (s *AuthService) Login(ctx context.Context, req *LoginRequest, ipAddress, userAgent string) (*LoginResponse, error) {
	// 查找用户
	user, err := s.userRepo.FindByEmail(ctx, req.Email)
	if err != nil {
		return nil, apperrors.ErrInvalidCredentials
	}

	// 验证密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		return nil, apperrors.ErrInvalidCredentials
	}

	// 检查用户状态
	if user.Status == model.UserStatusSuspended {
		return nil, apperrors.ErrUserSuspended
	}

	// 检查双因素认证
	if user.TwoFAEnabled {
		if req.TwoFACode == "" {
			return nil, apperrors.Err2FARequired
		}
		// 验证 2FA 代码
		if !s.totp.Validate(user.TwoFASecret, req.TwoFACode) {
			return nil, apperrors.ErrInvalid2FACode
		}
	}

	// 生成 Token
	tokenPair, err := s.jwtService.GenerateToken(user.ID.Hex(), user.Username, user.Email, user.Role)
	if err != nil {
		return nil, err
	}

	refreshToken := generateRefreshToken()
	expiresIn := int64(3600 * 24) // 24 小时

	// 创建会话（独立集合）
	session := &model.Session{
		UserID:       user.ID,
		Token:        tokenPair.AccessToken,
		RefreshToken: refreshToken,
		DeviceName:   parseUserAgent(userAgent),
		IPAddress:    ipAddress,
		UserAgent:    userAgent,
		ExpiresAt:    time.Now().Add(time.Duration(expiresIn) * time.Second),
		LastUsedAt:   time.Now(),
	}

	if err := s.sessionRepo.Create(ctx, session); err != nil {
		return nil, err
	}

	// 更新最后登录信息
	_ = s.userRepo.UpdateLastLogin(ctx, user.ID, ipAddress)

	return &LoginResponse{
		AccessToken:  tokenPair.AccessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    expiresIn,
		User:         user,
	}, nil
}

// Logout 用户登出
func (s *AuthService) Logout(ctx context.Context, userID primitive.ObjectID) error {
	// 从上下文中获取当前会话的 Token，这里简化处理
	// 实际应该删除当前会话而不是所有会话
	return nil
}

// GetSessions 获取用户所有会话
func (s *AuthService) GetSessions(ctx context.Context, userID primitive.ObjectID) ([]model.Session, error) {
	return s.sessionRepo.FindByUserID(ctx, userID)
}

// DeleteSession 删除指定会话
func (s *AuthService) DeleteSession(ctx context.Context, userID, sessionID primitive.ObjectID) error {
	return s.sessionRepo.Delete(ctx, sessionID)
}

// LogoutAll 登出所有设备
func (s *AuthService) LogoutAll(ctx context.Context, userID primitive.ObjectID) error {
	return s.sessionRepo.DeleteByUserID(ctx, userID)
}

// ForgotPassword 忘记密码
func (s *AuthService) ForgotPassword(ctx context.Context, email string) error {
	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		// 不暴露用户是否存在
		return nil
	}

	// 生成重置 Token
	resetToken := generateVerifyToken()
	resetExpiry := time.Now().Add(1 * time.Hour)

	// 保存 Token
	if err := s.userRepo.SetPasswordResetToken(ctx, user.ID, resetToken, resetExpiry); err != nil {
		return err
	}

	// 发送重置邮件（异步）
	if s.emailService != nil {
		go func() {
			resetLink := fmt.Sprintf("https://cloud.example.com/reset-password?token=%s", resetToken)
			if err := s.emailService.SendPasswordResetEmail(user.Email, user.Username, resetLink); err != nil {
				fmt.Printf("Failed to send password reset email: %v\n", err)
			}
		}()
	}

	return nil
}

// ResetPassword 重置密码
func (s *AuthService) ResetPassword(ctx context.Context, token, newPassword string) error {
	// 查找具有该 Token 的用户
	user, err := s.userRepo.FindByPasswordResetToken(ctx, token)
	if err != nil {
		return apperrors.ErrInvalidToken
	}

	// 检查 Token 是否过期
	if user.PasswordResetExpiry == nil || user.PasswordResetExpiry.Before(time.Now()) {
		return apperrors.ErrTokenExpired
	}

	// 哈希新密码
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	// 更新密码并清除 Token
	if err := s.userRepo.UpdatePassword(ctx, user.ID, string(hashedPassword)); err != nil {
		return err
	}

	// 清除重置 Token
	_ = s.userRepo.ClearPasswordResetToken(ctx, user.ID)

	return nil
}

// VerifyEmail 验证邮箱
func (s *AuthService) VerifyEmail(ctx context.Context, token string) error {
	// 查找具有该 Token 的用户
	user, err := s.userRepo.FindByEmailVerifyToken(ctx, token)
	if err != nil {
		return apperrors.ErrInvalidToken
	}

	// 更新邮箱验证状态
	if err := s.userRepo.VerifyEmail(ctx, user.ID); err != nil {
		return err
	}

	// 发送欢迎邮件（异步）
	if s.emailService != nil {
		go func() {
			if err := s.emailService.SendWelcomeEmail(user.Email, user.Username); err != nil {
				fmt.Printf("Failed to send welcome email: %v\n", err)
			}
		}()
	}

	return nil
}

// ResendVerification 重发验证邮件
func (s *AuthService) ResendVerification(ctx context.Context, email string) error {
	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		return nil
	}

	if user.EmailVerified {
		return stderrors.New("email already verified")
	}

	// 生成新的验证 Token
	emailVerifyToken := generateVerifyToken()
	if err := s.userRepo.SetEmailVerifyToken(ctx, user.ID, emailVerifyToken); err != nil {
		return err
	}

	// 发送验证邮件（异步）
	if s.emailService != nil {
		go func() {
			verifyLink := fmt.Sprintf("https://cloud.example.com/verify-email?token=%s", emailVerifyToken)
			if err := s.emailService.SendVerificationEmail(user.Email, user.Username, verifyLink); err != nil {
				fmt.Printf("Failed to send verification email: %v\n", err)
			}
		}()
	}

	return nil
}

// Setup2FA 设置双因素认证
func (s *AuthService) Setup2FA(ctx context.Context, userID primitive.ObjectID) (*TOTPSetupResponse, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	// 生成 TOTP 设置信息
	setup, err := s.totp.GenerateSecretWithBackup(user.Email)
	if err != nil {
		return nil, err
	}

	// 暂存密钥（不启用，需要验证后启用）
	if err := s.userRepo.Set2FASecret(ctx, userID, setup.Secret); err != nil {
		return nil, err
	}

	return &TOTPSetupResponse{
		Secret:      setup.Secret,
		URI:         setup.URI,
		QRCode:      setup.QRCode,
		BackupCodes: setup.BackupCodes,
	}, nil
}

// Enable2FA 启用双因素认证
func (s *AuthService) Enable2FA(ctx context.Context, userID primitive.ObjectID, code string) error {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}

	if user.TwoFASecret == "" {
		return stderrors.New("2FA not set up, call setup-2fa first")
	}

	// 验证代码
	if !s.totp.Validate(user.TwoFASecret, code) {
		return apperrors.ErrInvalid2FACode
	}

	// 启用 2FA
	if err := s.userRepo.Enable2FA(ctx, userID, user.TwoFASecret); err != nil {
		return err
	}

	return nil
}

// Verify2FA 验证双因素认证
func (s *AuthService) Verify2FA(ctx context.Context, userID primitive.ObjectID, code string) error {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}

	if !user.TwoFAEnabled {
		return apperrors.Err2FANotEnabled
	}

	// 验证 TOTP 代码
	if !s.totp.Validate(user.TwoFASecret, code) {
		return apperrors.ErrInvalid2FACode
	}

	return nil
}

// TOTPSetupResponse TOTP 设置响应
type TOTPSetupResponse struct {
	Secret      string   `json:"secret"`
	URI         string   `json:"uri"`
	QRCode      string   `json:"qr_code"`
	BackupCodes []string `json:"backup_codes"`
}

// Disable2FA 禁用双因素认证
func (s *AuthService) Disable2FA(ctx context.Context, userID primitive.ObjectID, code string) error {
	// 先验证代码
	if err := s.Verify2FA(ctx, userID, code); err != nil {
		return err
	}

	return s.userRepo.Disable2FA(ctx, userID)
}

// GetByID 根据 ID 获取用户
func (s *AuthService) GetByID(ctx context.Context, id primitive.ObjectID) (*model.User, error) {
	return s.userRepo.FindByID(ctx, id)
}

// 辅助函数
func generateUserID() string {
	bytes := make([]byte, 4)
	rand.Read(bytes)
	return "U" + hex.EncodeToString(bytes)
}

func generateRefreshToken() string {
	bytes := make([]byte, 32)
	rand.Read(bytes)
	return hex.EncodeToString(bytes)
}

func generateVerifyToken() string {
	bytes := make([]byte, 32)
	rand.Read(bytes)
	return hex.EncodeToString(bytes)
}

func parseUserAgent(ua string) string {
	// 简化处理，实际应该解析 User-Agent
	if len(ua) > 50 {
		return ua[:50]
	}
	return ua
}
