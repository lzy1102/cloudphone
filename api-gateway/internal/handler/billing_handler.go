// Package handler HTTP 处理器
package handler

import (
	"time"

	"github.com/cloudphone/api-gateway/internal/middleware"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/cloudphone/api-gateway/pkg/response"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// BillingHandler 计费处理器
type BillingHandler struct {
	billingService *service.BillingService
}

// NewBillingHandler 创建计费处理器
func NewBillingHandler(billingService *service.BillingService) *BillingHandler {
	return &BillingHandler{
		billingService: billingService,
	}
}

// GetBalance 获取余额
func (h *BillingHandler) GetBalance(c *gin.Context) {
	userID := middleware.GetUserID(c)

	balance, err := h.billingService.GetBalance(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, balance)
}

// UpdateSettings 更新计费设置
func (h *BillingHandler) UpdateSettings(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req service.UpdateSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if err := h.billingService.UpdateSettings(c.Request.Context(), userID, &req); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, nil)
}

// GetSettings 获取计费设置
func (h *BillingHandler) GetSettings(c *gin.Context) {
	userID := middleware.GetUserID(c)

	settings, err := h.billingService.GetSettings(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, settings)
}

// GetTransactions 获取交易记录
func (h *BillingHandler) GetTransactions(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req struct {
		Page      int64  `form:"page" binding:"min=1"`
		PageSize  int64  `form:"page_size" binding:"min=1,max=100"`
		StartDate string `form:"start_date"`
		EndDate   string `form:"end_date"`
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

	var start, end *time.Time
	if req.StartDate != "" {
		if t, err := time.Parse("2006-01-02", req.StartDate); err == nil {
			start = &t
		}
	}
	if req.EndDate != "" {
		if t, err := time.Parse("2006-01-02", req.EndDate); err == nil {
			// 结束日期含当天：放到当天 23:59:59
			e := t.Add(24*time.Hour - time.Second)
			end = &e
		}
	}

	transactions, total, err := h.billingService.GetTransactions(c.Request.Context(), userID, req.Page, req.PageSize, start, end)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.SuccessWithPage(c, transactions, total, int(req.Page), int(req.PageSize))
}

// GetUsage 获取使用统计
func (h *BillingHandler) GetUsage(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req struct {
		StartDate string `form:"start_date"`
		EndDate   string `form:"end_date"`
	}
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	startDate := time.Now().AddDate(0, -1, 0) // 默认最近一个月
	endDate := time.Now()

	if req.StartDate != "" {
		if t, err := time.Parse("2006-01-02", req.StartDate); err == nil {
			startDate = t
		}
	}
	if req.EndDate != "" {
		if t, err := time.Parse("2006-01-02", req.EndDate); err == nil {
			endDate = t
		}
	}

	stats, err := h.billingService.GetUsage(c.Request.Context(), userID, startDate, endDate)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, stats)
}

// GetSessions 获取使用会话
func (h *BillingHandler) GetSessions(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req struct {
		Page     int64 `form:"page" binding:"min=1"`
		PageSize int64 `form:"page_size" binding:"min=1,max=100"`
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

	sessions, total, err := h.billingService.GetSessions(c.Request.Context(), userID, req.Page, req.PageSize)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.SuccessWithPage(c, sessions, total, int(req.Page), int(req.PageSize))
}

// ==================== 代理商接口 ====================

// GetResellerBalance 获取代理商余额
func (h *BillingHandler) GetResellerBalance(c *gin.Context) {
	userID := middleware.GetUserID(c)

	balance, err := h.billingService.GetResellerBalance(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, balance)
}

// GiftBalance 赠送时长
func (h *BillingHandler) GiftBalance(c *gin.Context) {
	userID := middleware.GetUserID(c)

	// 获取目标用户 ID
	targetUserID, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的用户 ID")
		return
	}

	var req struct {
		Minutes int64 `json:"minutes" binding:"required,min=1"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if err := h.billingService.GiftBalance(c.Request.Context(), userID, targetUserID, req.Minutes); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"message": "赠送成功",
		"minutes": req.Minutes,
	})
}

// ==================== 管理员接口 ====================

// AdminAddBalance 管理员增加余额
func (h *BillingHandler) AdminAddBalance(c *gin.Context) {
	adminID := middleware.GetUserID(c)

	// 获取目标用户 ID
	targetUserID, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的用户 ID")
		return
	}

	var req struct {
		Minutes int64  `json:"minutes" binding:"required"`
		Reason  string `json:"reason" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if err := h.billingService.AdminAddBalance(c.Request.Context(), adminID, targetUserID, req.Minutes, req.Reason); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, gin.H{
		"message": "余额添加成功",
	})
}

// GetBillingOverview 获取计费概览（管理员）
func (h *BillingHandler) GetBillingOverview(c *gin.Context) {
	overview, err := h.billingService.GetBillingOverview(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, overview)
}

// GetAdminTransactions 获取所有交易记录（管理员）
func (h *BillingHandler) GetAdminTransactions(c *gin.Context) {
	var req struct {
		Page     int64  `form:"page" binding:"min=1"`
		PageSize int64  `form:"page_size" binding:"min=1,max=100"`
		UserID   string `form:"user_id"`
		Type     string `form:"type"`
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
	if req.UserID != "" {
		if userID, err := primitive.ObjectIDFromHex(req.UserID); err == nil {
			filter["user_id"] = userID
		}
	}
	if req.Type != "" {
		filter["type"] = req.Type
	}

	transactions, total, err := h.billingService.GetAdminTransactions(c.Request.Context(), req.Page, req.PageSize, filter)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.SuccessWithPage(c, transactions, total, int(req.Page), int(req.PageSize))
}

// PurchaseQuota 购买配额
func (h *BillingHandler) PurchaseQuota(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req service.QuotaPurchaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	result, err := h.billingService.PurchaseQuota(c.Request.Context(), userID, &req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, result)
}

// GetQuotaPrices 获取配额价格表
func (h *BillingHandler) GetQuotaPrices(c *gin.Context) {
	prices := []map[string]interface{}{
		{"type": "storage", "quantity": 10, "cost_minutes": 100, "description": "10GB 存储空间"},
		{"type": "storage", "quantity": 50, "cost_minutes": 400, "description": "50GB 存储空间"},
		{"type": "storage", "quantity": 100, "cost_minutes": 700, "description": "100GB 存储空间"},
		{"type": "backups", "quantity": 5, "cost_minutes": 50, "description": "5个备份位"},
		{"type": "backups", "quantity": 10, "cost_minutes": 90, "description": "10个备份位"},
		{"type": "backups", "quantity": 50, "cost_minutes": 400, "description": "50个备份位"},
		{"type": "devices", "quantity": 5, "cost_minutes": 200, "description": "5个设备位"},
		{"type": "devices", "quantity": 10, "cost_minutes": 350, "description": "10个设备位"},
	}
	response.Success(c, prices)
}
