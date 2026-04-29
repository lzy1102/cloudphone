package handler

import (
	"github.com/cloudphone/api-gateway/internal/middleware"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/cloudphone/api-gateway/pkg/response"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.uber.org/zap"
)

// getLogger 从 gin context 获取 logger，如果没有则使用全局 logger
func getLogger(c *gin.Context) *zap.Logger {
	if logger, exists := c.Get("logger"); exists {
		if l, ok := logger.(*zap.Logger); ok {
			return l
		}
	}
	return zap.L()
}

// AppMarketHandler 应用市场处理器
type AppMarketHandler struct {
	appMarketService   service.AppMarketServiceInterface
	fileLibraryService service.FileLibraryServiceInterface
	taskMgr            *service.BackgroundTaskManager
}

// NewAppMarketHandler 创建应用市场处理器
func NewAppMarketHandler(appMarketService service.AppMarketServiceInterface, fileLibraryService service.FileLibraryServiceInterface, taskMgr *service.BackgroundTaskManager) *AppMarketHandler {
	return &AppMarketHandler{
		appMarketService:   appMarketService,
		fileLibraryService: fileLibraryService,
		taskMgr:            taskMgr,
	}
}

// GetAppCategories 获取应用分类
func (h *AppMarketHandler) GetAppCategories(c *gin.Context) {
	logger := getLogger(c)
	logger.Info("[AppMarket] GetAppCategories called")

	// 返回固定分类列表
	categories := []map[string]interface{}{
		{"id": "all", "name": "全部", "icon": "apps"},
		{"id": "game", "name": "游戏", "icon": "game"},
		{"id": "social", "name": "社交", "icon": "chat"},
		{"id": "tool", "name": "工具", "icon": "tool"},
		{"id": "video", "name": "视频", "icon": "video"},
		{"id": "shopping", "name": "购物", "icon": "shopping"},
		{"id": "finance", "name": "金融", "icon": "finance"},
		{"id": "education", "name": "教育", "icon": "education"},
	}
	logger.Info("[AppMarket] GetAppCategories success", zap.Int("count", len(categories)))
	response.Success(c, categories)
}

// ListApps 列出应用
func (h *AppMarketHandler) ListApps(c *gin.Context) {
	logger := getLogger(c)
	userID := middleware.GetUserID(c)
	logger.Info("[AppMarket] ListApps called", zap.String("userID", userID.Hex()))

	var req service.ListFileLibraryRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		logger.Error("[AppMarket] ListApps bind query error", zap.Error(err))
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	if req.Page == 0 {
		req.Page = 1
	}
	if req.PageSize == 0 {
		req.PageSize = 20
	}
	logger.Info("[AppMarket] ListApps params",
		zap.Int64("page", req.Page),
		zap.Int64("pageSize", req.PageSize),
		zap.String("keyword", req.Keyword))

	// 从文件库中筛选 APK 文件
	files, total, err := h.fileLibraryService.List(c.Request.Context(), userID, &req)
	if err != nil {
		logger.Error("[AppMarket] ListApps fileLibraryService.List error", zap.Error(err))
		response.Error(c, err)
		return
	}
	logger.Info("[AppMarket] ListApps fileLibraryService.List result",
		zap.Int("filesCount", len(files)),
		zap.Int64("total", total))

	// 转换为应用信息格式
	apps := make([]map[string]interface{}, 0, len(files))
	for _, f := range files {
		// 只显示 APK 文件
		if len(f.FileName) > 4 && f.FileName[len(f.FileName)-4:] == ".apk" {
			apps = append(apps, map[string]interface{}{
				"id":           f.ID.Hex(),
				"name":         f.FileName,
				"package_name": "", // 无法从文件名获取包名
				"category":     "all",
				"version":      "",
				"size":         f.FileSize,
				"description":  "从文件库上传的 APK",
				"created_at":   f.CreatedAt,
			})
		}
	}
	logger.Info("[AppMarket] ListApps success",
		zap.Int("appsCount", len(apps)),
		zap.Int64("total", total),
		zap.Int("page", int(req.Page)),
		zap.Int("pageSize", int(req.PageSize)))

	response.SuccessWithPage(c, apps, total, int(req.Page), int(req.PageSize))
}

// GetApp 获取应用详情
func (h *AppMarketHandler) GetApp(c *gin.Context) {
	logger := getLogger(c)
	userID := middleware.GetUserID(c)
	appIDStr := c.Param("id")
	logger.Info("[AppMarket] GetApp called", zap.String("userID", userID.Hex()), zap.String("appID", appIDStr))

	id, err := primitive.ObjectIDFromHex(appIDStr)
	if err != nil {
		logger.Error("[AppMarket] GetApp invalid app ID", zap.String("appID", appIDStr), zap.Error(err))
		response.BadRequest(c, "无效的应用 ID")
		return
	}

	item, err := h.fileLibraryService.FindByIDForUser(c.Request.Context(), userID, id)
	if err != nil {
		logger.Error("[AppMarket] GetApp FindByIDForUser error", zap.String("appID", appIDStr), zap.Error(err))
		response.Error(c, err)
		return
	}

	logger.Info("[AppMarket] GetApp success", zap.String("appID", appIDStr), zap.String("fileName", item.FileName))
	response.Success(c, map[string]interface{}{
		"id":           item.ID.Hex(),
		"name":         item.FileName,
		"package_name": "",
		"category":     "all",
		"version":      "",
		"size":         item.FileSize,
		"description":  "从文件库上传的 APK",
		"created_at":   item.CreatedAt,
	})
}

// InstallApp 异步安装应用到设备，立即返回 task_id
func (h *AppMarketHandler) InstallApp(c *gin.Context) {
	logger := getLogger(c)
	userID := middleware.GetUserID(c)
	appIDStr := c.Param("id")
	logger.Info("[AppMarket] InstallApp called",
		zap.String("userID", userID.Hex()),
		zap.String("appID", appIDStr))

	appID, err := primitive.ObjectIDFromHex(appIDStr)
	if err != nil {
		logger.Error("[AppMarket] InstallApp invalid app ID", zap.String("appID", appIDStr), zap.Error(err))
		response.BadRequest(c, "无效的应用 ID")
		return
	}

	var req service.InstallAppRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Error("[AppMarket] InstallApp bind JSON error", zap.Error(err))
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	logger.Info("[AppMarket] InstallApp request params",
		zap.String("appID", appIDStr),
		zap.String("deviceID", req.DeviceID))

	// 异步安装，立即返回 task_id
	task, err := h.appMarketService.AsyncInstallApp(c.Request.Context(), userID, appID, req.DeviceID, h.taskMgr)
	if err != nil {
		logger.Error("[AppMarket] InstallApp AsyncInstallApp error",
			zap.String("appID", appIDStr),
			zap.String("deviceID", req.DeviceID),
			zap.Error(err))
		response.Error(c, err)
		return
	}

	logger.Info("[AppMarket] InstallApp async task created",
		zap.String("appID", appIDStr),
		zap.String("deviceID", req.DeviceID),
		zap.String("taskID", task.ID))

	response.Success(c, map[string]interface{}{
		"task_id": task.ID,
		"status":  task.Status,
		"message": task.Message,
	})
}

// GetInstallTask 查询安装任务状态
func (h *AppMarketHandler) GetInstallTask(c *gin.Context) {
	logger := getLogger(c)
	userID := middleware.GetUserID(c)
	taskID := c.Param("id")
	logger.Info("[AppMarket] GetInstallTask called",
		zap.String("userID", userID.Hex()),
		zap.String("taskID", taskID))

	task := h.taskMgr.GetTask(taskID)
	if task == nil {
		logger.Warn("[AppMarket] GetInstallTask task not found", zap.String("taskID", taskID))
		response.BadRequest(c, "任务不存在")
		return
	}

	// 检查任务是否属于当前用户
	if task.UserID != userID.Hex() {
		logger.Warn("[AppMarket] GetInstallTask permission denied",
			zap.String("taskUserID", task.UserID),
			zap.String("requestUserID", userID.Hex()))
		response.Error(c, apperrors.ErrForbidden)
		return
	}

	logger.Info("[AppMarket] GetInstallTask success",
		zap.String("taskID", taskID),
		zap.String("status", string(task.Status)))
	response.Success(c, task)
}

// ListInstallTasks 列出用户的安装任务
func (h *AppMarketHandler) ListInstallTasks(c *gin.Context) {
	logger := getLogger(c)
	userID := middleware.GetUserID(c)
	logger.Info("[AppMarket] ListInstallTasks called", zap.String("userID", userID.Hex()))

	tasks := h.taskMgr.GetUserTasks(userID.Hex(), 50)
	logger.Info("[AppMarket] ListInstallTasks success", zap.Int("count", len(tasks)))
	response.Success(c, tasks)
}

// BatchInstallApps 批量安装应用
func (h *AppMarketHandler) BatchInstallApps(c *gin.Context) {
	logger := getLogger(c)
	userID := middleware.GetUserID(c)
	logger.Info("[AppMarket] BatchInstallApps called", zap.String("userID", userID.Hex()))

	var req struct {
		AppIDs    []string `json:"app_ids" binding:"required"`
		DeviceIDs []string `json:"device_ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Error("[AppMarket] BatchInstallApps bind JSON error", zap.Error(err))
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	logger.Info("[AppMarket] BatchInstallApps request params",
		zap.Strings("appIDs", req.AppIDs),
		zap.Strings("deviceIDs", req.DeviceIDs))

	results := make(map[string]map[string]interface{})
	for _, appIDStr := range req.AppIDs {
		appID, err := primitive.ObjectIDFromHex(appIDStr)
		if err != nil {
			logger.Warn("[AppMarket] BatchInstallApps invalid app ID, skipping",
				zap.String("appID", appIDStr), zap.Error(err))
			continue
		}
		results[appIDStr] = make(map[string]interface{})
		// device_id 是字符串（如 device-001），不是 MongoDB ObjectID
		for _, deviceIDStr := range req.DeviceIDs {
			logger.Info("[AppMarket] BatchInstallApps installing",
				zap.String("appID", appIDStr),
				zap.String("deviceID", deviceIDStr))
			result, err := h.appMarketService.InstallAppByDeviceID(c.Request.Context(), userID, appID, deviceIDStr)
			if err != nil {
				logger.Error("[AppMarket] BatchInstallApps install error",
					zap.String("appID", appIDStr),
					zap.String("deviceID", deviceIDStr),
					zap.Error(err))
				results[appIDStr][deviceIDStr] = err.Error()
			} else if result.Success {
				logger.Info("[AppMarket] BatchInstallApps install success",
					zap.String("appID", appIDStr),
					zap.String("deviceID", deviceIDStr))
				results[appIDStr][deviceIDStr] = "success"
			} else {
				logger.Warn("[AppMarket] BatchInstallApps install failed",
					zap.String("appID", appIDStr),
					zap.String("deviceID", deviceIDStr),
					zap.String("error", result.Error))
				results[appIDStr][deviceIDStr] = result.Error
			}
		}
	}

	logger.Info("[AppMarket] BatchInstallApps completed", zap.Int("resultsCount", len(results)))
	response.Success(c, results)
}

// GetInstalledApps 获取已安装应用列表
func (h *AppMarketHandler) GetInstalledApps(c *gin.Context) {
	logger := getLogger(c)
	userID := middleware.GetUserID(c)
	deviceIDStr := c.Query("device_id")
	logger.Info("[AppMarket] GetInstalledApps called",
		zap.String("userID", userID.Hex()),
		zap.String("deviceID", deviceIDStr))

	if deviceIDStr == "" {
		logger.Warn("[AppMarket] GetInstalledApps device_id is empty")
		response.BadRequest(c, "device_id is required")
		return
	}

	// device_id 是字符串（如 device-001），不是 MongoDB ObjectID
	logger.Info("[AppMarket] GetInstalledApps calling ListInstalledAppsByDeviceID",
		zap.String("deviceID", deviceIDStr))
	packages, err := h.appMarketService.ListInstalledAppsByDeviceID(c.Request.Context(), userID, deviceIDStr)
	if err != nil {
		logger.Error("[AppMarket] GetInstalledApps ListInstalledAppsByDeviceID error",
			zap.String("deviceID", deviceIDStr),
			zap.Error(err))
		response.Error(c, err)
		return
	}

	logger.Info("[AppMarket] GetInstalledApps success",
		zap.String("deviceID", deviceIDStr),
		zap.Int("packagesCount", len(packages)))
	response.Success(c, packages)
}

// UninstallApp 卸载应用
func (h *AppMarketHandler) UninstallApp(c *gin.Context) {
	logger := getLogger(c)
	userID := middleware.GetUserID(c)
	packageName := c.Param("id")
	logger.Info("[AppMarket] UninstallApp called",
		zap.String("userID", userID.Hex()),
		zap.String("packageName", packageName))

	var req struct {
		DeviceID string `json:"device_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Error("[AppMarket] UninstallApp bind JSON error", zap.Error(err))
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	logger.Info("[AppMarket] UninstallApp request params",
		zap.String("packageName", packageName),
		zap.String("deviceID", req.DeviceID))

	// device_id 是字符串（如 device-001），不是 MongoDB ObjectID
	logger.Info("[AppMarket] UninstallApp calling UninstallAppByDeviceID",
		zap.String("packageName", packageName),
		zap.String("deviceID", req.DeviceID))
	if err := h.appMarketService.UninstallAppByDeviceID(c.Request.Context(), userID, req.DeviceID, packageName); err != nil {
		logger.Error("[AppMarket] UninstallApp UninstallAppByDeviceID error",
			zap.String("packageName", packageName),
			zap.String("deviceID", req.DeviceID),
			zap.Error(err))
		response.Error(c, err)
		return
	}

	logger.Info("[AppMarket] UninstallApp success",
		zap.String("packageName", packageName),
		zap.String("deviceID", req.DeviceID))
	response.Success(c, nil)
}

// UploadApp 上传应用
func (h *AppMarketHandler) UploadApp(c *gin.Context) {
	logger := getLogger(c)
	userID := middleware.GetUserID(c)
	logger.Info("[AppMarket] UploadApp called", zap.String("userID", userID.Hex()))

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		logger.Error("[AppMarket] UploadApp FormFile error", zap.Error(err))
		response.BadRequest(c, "请选择要上传的文件")
		return
	}
	defer file.Close()
	logger.Info("[AppMarket] UploadApp file received",
		zap.String("fileName", header.Filename),
		zap.Int64("fileSize", header.Size))

	// 检查文件类型: .apk / .zip / .xapk
	ext := ""
	if len(header.Filename) > 4 {
		ext = header.Filename[len(header.Filename)-4:]
	}
	if len(header.Filename) > 5 && header.Filename[len(header.Filename)-5:] == ".xapk" {
		ext = ".xapk"
	}
	validExts := map[string]bool{".apk": true, ".zip": true, ".xapk": true}
	logger.Info("[AppMarket] UploadApp file extension", zap.String("ext", ext))
	if !validExts[ext] {
		logger.Warn("[AppMarket] UploadApp invalid file extension", zap.String("ext", ext))
		response.BadRequest(c, "只支持上传 APK、ZIP 或 XAPK 文件")
		return
	}

	result, err := h.fileLibraryService.Upload(c.Request.Context(), userID, file, header.Filename, header.Size)
	if err != nil {
		logger.Error("[AppMarket] UploadApp fileLibraryService.Upload error", zap.Error(err))
		response.Error(c, err)
		return
	}

	logger.Info("[AppMarket] UploadApp success",
		zap.String("id", result.ID.Hex()),
		zap.String("fileName", result.FileName),
		zap.Int64("fileSize", result.FileSize))
	response.Success(c, map[string]interface{}{
		"id":         result.ID.Hex(),
		"name":       result.FileName,
		"size":       result.FileSize,
		"created_at": result.CreatedAt,
	})
}

// SearchApps 搜索应用
func (h *AppMarketHandler) SearchApps(c *gin.Context) {
	logger := getLogger(c)
	keyword := c.Query("keyword")
	logger.Info("[AppMarket] SearchApps called", zap.String("keyword", keyword))

	if keyword == "" {
		logger.Info("[AppMarket] SearchApps empty keyword, returning empty result")
		response.Success(c, []interface{}{})
		return
	}

	// 复用 ListApps 逻辑，传入 keyword
	c.Set("keyword", keyword)
	h.ListApps(c)
}
