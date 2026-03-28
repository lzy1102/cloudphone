// Package handler HTTP 处理器
package handler

import (
	"github.com/cloudphone/api-gateway/internal/middleware"
	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/service"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"github.com/cloudphone/api-gateway/pkg/response"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// BackupHandler 备份处理器
type BackupHandler struct {
	backupService *service.BackupService
}

// NewBackupHandler 创建备份处理器
func NewBackupHandler(backupService *service.BackupService) *BackupHandler {
	return &BackupHandler{
		backupService: backupService,
	}
}

// requireAdminRole 检查用户是否为管理员
// 备份功能仅限 admin/super_admin，用于设备迁移
func (h *BackupHandler) requireAdminRole(c *gin.Context) bool {
	return middleware.IsAdmin(c)
}

// Create 创建备份 (仅限管理员)
// 备份功能用于设备迁移，仅限管理员使用
func (h *BackupHandler) Create(c *gin.Context) {
	if !h.requireAdminRole(c) {
		response.Error(c, apperrors.ErrForbidden.WithMessage("备份功能仅限管理员使用，用于设备迁移"))
		return
	}

	userID := middleware.GetUserID(c)

	var req service.CreateBackupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	backup, err := h.backupService.CreateBackup(c.Request.Context(), userID, &req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"backup_id": backup.BackupID,
		"status":    backup.Status,
	})
}

// GetDeviceBackups 获取设备备份信息（latest/standby）
func (h *BackupHandler) GetDeviceBackups(c *gin.Context) {
	userID := middleware.GetUserID(c)
	deviceID, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	info, err := h.backupService.GetDeviceBackups(c.Request.Context(), deviceID, userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, info)
}

// RestoreRequest 恢复备份请求
type RestoreRequest struct {
	BackupType    string `json:"backup_type" binding:"required"`     // latest 或 standby
	TargetAgentID string `json:"target_agent_id,omitempty"`          // 目标 Agent ID (可选，用于设备迁移)
}

// Restore 恢复备份 (仅限管理员)
// 备份恢复用于设备迁移，仅限管理员使用
// 如果指定 target_agent_id，设备将恢复到指定的 Agent 节点
func (h *BackupHandler) Restore(c *gin.Context) {
	if !h.requireAdminRole(c) {
		response.Error(c, apperrors.ErrForbidden.WithMessage("备份恢复功能仅限管理员使用"))
		return
	}

	userID := middleware.GetUserID(c)
	deviceID, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	var req RestoreRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if req.BackupType != model.BackupTypeLatest && req.BackupType != model.BackupTypeStandby {
		response.BadRequest(c, "无效的备份类型")
		return
	}

	if err := h.backupService.RestoreBackup(c.Request.Context(), userID, deviceID, req.BackupType, req.TargetAgentID); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"status": "restoring",
	})
}

// Download 下载备份 (仅限管理员)
// 备份下载用于设备迁移，仅限管理员使用
func (h *BackupHandler) Download(c *gin.Context) {
	if !h.requireAdminRole(c) {
		response.Error(c, apperrors.ErrForbidden.WithMessage("备份下载功能仅限管理员使用"))
		return
	}

	userID := middleware.GetUserID(c)
	backupID, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的备份 ID")
		return
	}

	url, err := h.backupService.DownloadBackup(c.Request.Context(), userID, backupID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"url": url,
	 })
}

// Verify 验证备份 (仅限管理员)
// 备份验证用于设备迁移，仅限管理员使用
func (h *BackupHandler) Verify(c *gin.Context) {
	if !h.requireAdminRole(c) {
		response.Error(c, apperrors.ErrForbidden.WithMessage("备份验证功能仅限管理员使用"))
		return
	}

	userID := middleware.GetUserID(c)
	backupID, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的备份 ID")
		return
	}

	valid, err := h.backupService.VerifyBackup(c.Request.Context(), userID, backupID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"valid": valid,
	 })
}

// List 列出备份
func (h *BackupHandler) List(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req service.ListBackupsRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if req.Page == 0 {
		req.Page = 1
	}
	if req.PageSize == 0 {
		req.PageSize = 20
	}

	backups, total, err := h.backupService.List(c.Request.Context(), userID, &req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.SuccessWithPage(c, backups, total, int(req.Page), int(req.PageSize))
}

// Delete 删除备份 (仅限管理员)
// 备份删除仅限管理员使用
func (h *BackupHandler) Delete(c *gin.Context) {
	if !h.requireAdminRole(c) {
		response.Error(c, apperrors.ErrForbidden.WithMessage("备份删除功能仅限管理员使用"))
		return
	}

	userID := middleware.GetUserID(c)
	backupID := c.Param("id")

	if backupID == "" {
		response.BadRequest(c, "备份 ID 不能为空")
		return
	}

	if err := h.backupService.DeleteBackup(c.Request.Context(), backupID, userID); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"message": "备份已删除",
	})
}
