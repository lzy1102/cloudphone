// Package service 业务逻辑层
package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/repository"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"golang.org/x/crypto/bcrypt"
)

// APIKeyService API Key 服务
type APIKeyService struct {
	apiKeyRepo *repository.APIKeyRepository
	userRepo  *repository.UserRepository
}

// NewAPIKeyService 创建 API Key 服务
func NewAPIKeyService(
	apiKeyRepo *repository.APIKeyRepository,
	userRepo *repository.UserRepository,
) *APIKeyService {
	return &APIKeyService{
		apiKeyRepo: apiKeyRepo,
		userRepo:  userRepo,
	}
}

// CreateAPIKeyRequest 创建 API Key 请求
type CreateAPIKeyRequest struct {
	Name        string   `json:"name" binding:"required,min=2,max=50"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
	ExpiresIn   int      `json:"expires_in"` // 过期时间（天），0表示永不过期
}

// CreateAPIKey 创建 API Key
func (s *APIKeyService) CreateAPIKey(ctx context.Context, userID primitive.ObjectID, req *CreateAPIKeyRequest) (*model.APIKey, string, error) {
	// 检查配额
	count, err := s.apiKeyRepo.CountByUserID(ctx, userID)
	if err != nil {
		return nil, "", err
	}

	if count >= 10 {
		return nil, "", apperrors.ErrQuotaExceeded
	}

	// 生成 Key ID 和 Secret
	keyID := generateAPIKeyID()
	keySecret := generateAPIKeySecret()

	// 哈希 Secret
	hashedSecret, err := bcrypt.GenerateFromPassword([]byte(keySecret), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", err
	}

	// 计算过期时间
	var expiresAt *time.Time
	if req.ExpiresIn > 0 {
		exp := time.Now().AddDate(0, 0, req.ExpiresIn)
		expiresAt = &exp
	}

	// 创建 API Key
	apiKey := &model.APIKey{
		UserID:      userID,
		KeyID:       keyID,
		KeySecret:   string(hashedSecret),
		Name:        req.Name,
		Description: req.Description,
		Permissions: req.Permissions,
		Status:      model.APIKeyStatusActive,
		ExpiresAt:   expiresAt,
		CreatedAt:   time.Now(),
	}

	if err := s.apiKeyRepo.Create(ctx, apiKey); err != nil {
		return nil, "", err
	}

	// 返回完整的 Key（只在创建时返回一次）
	fullKey := fmt.Sprintf("%s:%s", keyID, keySecret)

	return apiKey, fullKey, nil
}

// ListAPIKeys 列出 API Keys
func (s *APIKeyService) ListAPIKeys(ctx context.Context, userID primitive.ObjectID) ([]*model.APIKey, error) {
	return s.apiKeyRepo.ListByUserID(ctx, userID)
}

// GetAPIKey 获取 API Key
func (s *APIKeyService) GetAPIKey(ctx context.Context, id, userID primitive.ObjectID) (*model.APIKey, error) {
	apiKey, err := s.apiKeyRepo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if apiKey.UserID != userID {
		return nil, apperrors.ErrPermissionDenied
	}

	return apiKey, nil
}

// DeleteAPIKey 删除 API Key
func (s *APIKeyService) DeleteAPIKey(ctx context.Context, id, userID primitive.ObjectID) error {
	apiKey, err := s.apiKeyRepo.FindByID(ctx, id)
	if err != nil {
		return err
	}

	if apiKey.UserID != userID {
		return apperrors.ErrPermissionDenied
	}

	return s.apiKeyRepo.Delete(ctx, id)
}

// RegenerateAPIKey 重新生成 API Key Secret
func (s *APIKeyService) RegenerateAPIKey(ctx context.Context, id, userID primitive.ObjectID) (*model.APIKey, string, error) {
	apiKey, err := s.apiKeyRepo.FindByID(ctx, id)
	if err != nil {
		return nil, "", err
	}

	if apiKey.UserID != userID {
		return nil, "", apperrors.ErrPermissionDenied
	}

	// 生成新的 Secret
	newSecret := generateAPIKeySecret()
	hashedSecret, err := bcrypt.GenerateFromPassword([]byte(newSecret), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", err
	}

	// 更新
	apiKey.KeySecret = string(hashedSecret)
	apiKey.UpdatedAt = timePtr(time.Now())

	if err := s.apiKeyRepo.Update(ctx, apiKey); err != nil {
		return nil, "", err
	}

	// 返回完整的 Key
	fullKey := fmt.Sprintf("%s:%s", apiKey.KeyID, newSecret)

	return apiKey, fullKey, nil
}

// ValidateAPIKey 验证 API Key
func (s *APIKeyService) ValidateAPIKey(ctx context.Context, keyID, keySecret string) (*model.APIKey, error) {
	apiKey, err := s.apiKeyRepo.FindByKeyID(ctx, keyID)
	if err != nil {
		return nil, apperrors.ErrInvalidCredentials
	}

	// 检查状态
	if apiKey.Status != model.APIKeyStatusActive {
		return nil, apperrors.ErrAPIKeyRevoked
	}

	// 检查过期
	if apiKey.ExpiresAt != nil && apiKey.ExpiresAt.Before(time.Now()) {
		return nil, apperrors.ErrAPIKeyExpired
	}

	// 验证 Secret
	if err := bcrypt.CompareHashAndPassword([]byte(apiKey.KeySecret), []byte(keySecret)); err != nil {
		return nil, apperrors.ErrInvalidCredentials
	}

	// 更新最后使用时间
	now := time.Now()
	apiKey.LastUsedAt = &now
	_ = s.apiKeyRepo.Update(ctx, apiKey)

	return apiKey, nil
}

// UpdateAPIKey 更新 API Key
func (s *APIKeyService) UpdateAPIKey(ctx context.Context, id, userID primitive.ObjectID, req *UpdateAPIKeyRequest) (*model.APIKey, error) {
	apiKey, err := s.apiKeyRepo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if apiKey.UserID != userID {
		return nil, apperrors.ErrPermissionDenied
	}

	if req.Name != "" {
		apiKey.Name = req.Name
	}
	if req.Description != "" {
		apiKey.Description = req.Description
	}
	if req.Permissions != nil {
		apiKey.Permissions = req.Permissions
	}

	apiKey.UpdatedAt = timePtr(time.Now())

	if err := s.apiKeyRepo.Update(ctx, apiKey); err != nil {
		return nil, err
	}

	return apiKey, nil
}

// RevokeAPIKey 撤销 API Key
func (s *APIKeyService) RevokeAPIKey(ctx context.Context, id, userID primitive.ObjectID) error {
	apiKey, err := s.apiKeyRepo.FindByID(ctx, id)
	if err != nil {
		return err
	}

	if apiKey.UserID != userID {
		return apperrors.ErrPermissionDenied
	}

	apiKey.Status = model.APIKeyStatusRevoked
	apiKey.UpdatedAt = timePtr(time.Now())

	return s.apiKeyRepo.Update(ctx, apiKey)
}

// UpdateAPIKeyRequest 更新 API Key 请求
type UpdateAPIKeyRequest struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

// generateAPIKeyID 生成 API Key ID
func generateAPIKeyID() string {
	bytes := make([]byte, 8)
	rand.Read(bytes)
	return "ak_" + hex.EncodeToString(bytes)
}

// generateAPIKeySecret 生成 API Key Secret
func generateAPIKeySecret() string {
	bytes := make([]byte, 32)
	rand.Read(bytes)
	return hex.EncodeToString(bytes)
}

func timePtr(t time.Time) *time.Time {
	return &t
}
