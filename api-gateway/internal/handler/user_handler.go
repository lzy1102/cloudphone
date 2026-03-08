// Package handler HTTP 处理器
package handler

import (
	"github.com/cloudphone/api-gateway/internal/middleware"
	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/cloudphone/api-gateway/pkg/response"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// UserHandler 用户处理器
type UserHandler struct {
	userService *service.UserService
}

// NewUserHandler 创建用户处理器
func NewUserHandler(userService *service.UserService) *UserHandler {
	return &UserHandler{
		userService: userService,
	}
}

// GetCurrentUser 获取当前用户信息
func (h *UserHandler) GetCurrentUser(c *gin.Context) {
	userID := middleware.GetUserID(c)

	user, err := h.userService.GetByID(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	// 隐藏敏感信息
	user.Password = ""
	user.TwoFASecret = ""

	response.Success(c, user)
}

// UpdateCurrentUser 更新当前用户信息
func (h *UserHandler) UpdateCurrentUser(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req struct {
		Nickname string `json:"nickname"`
		Phone    string `json:"phone"`
		Avatar   string `json:"avatar"`
		Company  string `json:"company"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	profile := &model.UserProfile{
		Nickname: req.Nickname,
		Avatar:   req.Avatar,
		Company:  req.Company,
	}

	if err := h.userService.UpdateProfile(c.Request.Context(), userID, profile); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, nil)
}

// ChangePassword 修改密码
func (h *UserHandler) ChangePassword(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req struct {
		OldPassword string `json:"old_password" binding:"required"`
		NewPassword string `json:"new_password" binding:"required,min=8"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if err := h.userService.ChangePassword(c.Request.Context(), userID, req.OldPassword, req.NewPassword); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"message": "密码修改成功",
	})
}

// GetUsage 获取使用量
func (h *UserHandler) GetUsage(c *gin.Context) {
	userID := middleware.GetUserID(c)

	usage, err := h.userService.GetUsage(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, usage)
}

// GetPlan 获取套餐信息
func (h *UserHandler) GetPlan(c *gin.Context) {
	userID := middleware.GetUserID(c)

	plan, err := h.userService.GetPlan(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, plan)
}

// ==================== 管理员接口 ====================

// ListUsers 列出用户
func (h *UserHandler) ListUsers(c *gin.Context) {
	var req struct {
		Page     int64  `form:"page" binding:"min=1"`
		PageSize int64  `form:"page_size" binding:"min=1,max=100"`
		Role     string `form:"role"`
		Status   string `form:"status"`
		Search   string `form:"search"`
	}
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

	filter := bson.M{}
	if req.Role != "" {
		filter["role"] = req.Role
	}
	if req.Status != "" {
		filter["status"] = req.Status
	}
	if req.Search != "" {
		filter["$or"] = []bson.M{
			{"username": bson.M{"$regex": req.Search, "$options": "i"}},
			{"email": bson.M{"$regex": req.Search, "$options": "i"}},
		}
	}

	users, total, err := h.userService.ListUsers(c.Request.Context(), req.Page, req.PageSize, filter)
	if err != nil {
		response.Error(c, err)
		return
	}

	// 隐藏敏感信息
	for _, u := range users {
		u.Password = ""
		u.TwoFASecret = ""
	}

	response.SuccessWithPage(c, users, total, int(req.Page), int(req.PageSize))
}

// GetUser 获取用户详情
func (h *UserHandler) GetUser(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的用户 ID")
		return
	}

	user, err := h.userService.GetUser(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	// 隐藏敏感信息
	user.Password = ""
	user.TwoFASecret = ""

	response.Success(c, user)
}

// UpdateUser 更新用户
func (h *UserHandler) UpdateUser(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的用户 ID")
		return
	}

	var req map[string]interface{}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if err := h.userService.UpdateUser(c.Request.Context(), id, req); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, nil)
}

// UpdateUserRole 更新用户角色
func (h *UserHandler) UpdateUserRole(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的用户 ID")
		return
	}

	var req struct {
		Role string `json:"role" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if err := h.userService.UpdateUserRole(c.Request.Context(), id, req.Role); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, nil)
}

// UpdateUserQuota 更新用户配额
func (h *UserHandler) UpdateUserQuota(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的用户 ID")
		return
	}

	var quota model.UserQuota
	if err := c.ShouldBindJSON(&quota); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if err := h.userService.UpdateUserQuota(c.Request.Context(), id, &quota); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, nil)
}

// SuspendUser 暂停用户
func (h *UserHandler) SuspendUser(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的用户 ID")
		return
	}

	var req struct {
		Reason string `json:"reason" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if err := h.userService.SuspendUser(c.Request.Context(), id, req.Reason); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, nil)
}

// ActivateUser 激活用户
func (h *UserHandler) ActivateUser(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的用户 ID")
		return
	}

	if err := h.userService.ActivateUser(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, nil)
}

// DeleteUser 删除用户
func (h *UserHandler) DeleteUser(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的用户 ID")
		return
	}

	if err := h.userService.DeleteUser(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, nil)
}

// GetSystemOverview 获取系统概览
func (h *UserHandler) GetSystemOverview(c *gin.Context) {
	overview, err := h.userService.GetSystemOverview(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, overview)
}

// ==================== 代理商接口 ====================

// GetSubUsers 获取子用户列表
func (h *UserHandler) GetSubUsers(c *gin.Context) {
	userID := middleware.GetUserID(c)

	users, err := h.userService.GetSubUsers(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	// 隐藏敏感信息
	for _, u := range users {
		u.Password = ""
		u.TwoFASecret = ""
	}

	response.Success(c, users)
}

// CreateSubUser 创建子用户
func (h *UserHandler) CreateSubUser(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req service.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	user, err := h.userService.CreateSubUser(c.Request.Context(), userID, &req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"user_id":  user.UserID,
		"username": user.Username,
		"email":    user.Email,
	})
}
