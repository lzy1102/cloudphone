// Package handler HTTP 处理器
package handler

import (
	"github.com/cloudphone/api-gateway/internal/middleware"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/cloudphone/api-gateway/pkg/response"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// AppMarketHandler 应用市场处理器
type AppMarketHandler struct {
	deviceService *service.DeviceService
}

// NewAppMarketHandler 创建应用市场处理器
func NewAppMarketHandler(deviceService *service.DeviceService) *AppMarketHandler {
	return &AppMarketHandler{
		deviceService: deviceService,
	}
}

// GetAppCategories 获取应用分类
func (h *AppMarketHandler) GetAppCategories(c *gin.Context) {
	categories, err := h.deviceService.GetAppCategories(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, categories)
}

// ListApps 列出应用
func (h *AppMarketHandler) ListApps(c *gin.Context) {
	var req struct {
		Page     int64  `form:"page"`
		PageSize int64  `form:"page_size"`
		Category string `form:"category"`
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
	apps, total, err := h.deviceService.ListApps(c.Request.Context(), req.Category, req.Page, req.PageSize)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.SuccessWithPage(c, apps, total, int(req.Page), int(req.PageSize))
}

// GetApp 获取应用
func (h *AppMarketHandler) GetApp(c *gin.Context) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的应用 ID")
		return
	}
	app, err := h.deviceService.GetApp(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, app)
}

// InstallApp 安装应用
func (h *AppMarketHandler) InstallApp(c *gin.Context) {
	_ = middleware.GetUserID(c)
	appID, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的应用 ID")
		return
	}
	var req struct {
		DeviceID string `json:"device_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	deviceID, err := primitive.ObjectIDFromHex(req.DeviceID)
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}
	if err := h.deviceService.InstallApp(c.Request.Context(), deviceID, appID); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// BatchInstallApps 批量安装应用
func (h *AppMarketHandler) BatchInstallApps(c *gin.Context) {
	var req struct {
		DeviceIDs []string `json:"device_ids" binding:"required"`
		AppIDs    []string `json:"app_ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	deviceIDs := make([]primitive.ObjectID, 0, len(req.DeviceIDs))
	for _, idStr := range req.DeviceIDs {
		if id, err := primitive.ObjectIDFromHex(idStr); err == nil {
			deviceIDs = append(deviceIDs, id)
		}
	}
	appIDs := make([]primitive.ObjectID, 0, len(req.AppIDs))
	for _, idStr := range req.AppIDs {
		if id, err := primitive.ObjectIDFromHex(idStr); err == nil {
			appIDs = append(appIDs, id)
		}
	}
	if err := h.deviceService.BatchInstallApps(c.Request.Context(), deviceIDs, appIDs); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// GetInstalledApps 获取已安装应用
func (h *AppMarketHandler) GetInstalledApps(c *gin.Context) {
	userID := middleware.GetUserID(c)
	_ = userID // TODO: 使用
	deviceID, err := primitive.ObjectIDFromHex(c.Query("device_id"))
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}
	apps, err := h.deviceService.GetInstalledApps(c.Request.Context(), deviceID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, apps)
}

// UninstallApp 卸载应用
func (h *AppMarketHandler) UninstallApp(c *gin.Context) {
	userID := middleware.GetUserID(c)
	_ = userID // TODO: 使用
	appID, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的应用 ID")
		return
	}
	var req struct {
		DeviceID string `json:"device_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	deviceID, err := primitive.ObjectIDFromHex(req.DeviceID)
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}
	if err := h.deviceService.UninstallApp(c.Request.Context(), deviceID, appID); err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, nil)
}

// UploadApp 上传应用
func (h *AppMarketHandler) UploadApp(c *gin.Context) {
	userID := middleware.GetUserID(c)
	// TODO: 处理文件上传
	_ = userID
	response.Success(c, nil)
}

// SearchApps 搜索应用
func (h *AppMarketHandler) SearchApps(c *gin.Context) {
	keyword := c.Query("keyword")
	if keyword == "" {
		response.BadRequest(c, "搜索关键词不能为空")
		return
	}
	apps, err := h.deviceService.SearchApps(c.Request.Context(), keyword)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Success(c, apps)
}
