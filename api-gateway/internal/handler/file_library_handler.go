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

type FileLibraryHandler struct {
	fileLibraryService service.FileLibraryServiceInterface
	taskMgr            *service.BackgroundTaskManager
}

func NewFileLibraryHandler(fileLibraryService service.FileLibraryServiceInterface, taskMgr *service.BackgroundTaskManager) *FileLibraryHandler {
	return &FileLibraryHandler{
		fileLibraryService: fileLibraryService,
		taskMgr:            taskMgr,
	}
}

func (h *FileLibraryHandler) Upload(c *gin.Context) {
	userID := middleware.GetUserID(c)

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "请选择要上传的文件")
		return
	}
	defer file.Close()

	result, err := h.fileLibraryService.Upload(c.Request.Context(), userID, file, header.Filename, header.Size)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, result)
}

func (h *FileLibraryHandler) List(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req service.ListFileLibraryRequest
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

	files, total, err := h.fileLibraryService.List(c.Request.Context(), userID, &req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.SuccessWithPage(c, files, total, int(req.Page), int(req.PageSize))
}

func (h *FileLibraryHandler) Delete(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的文件 ID")
		return
	}

	if err := h.fileLibraryService.Delete(c.Request.Context(), userID, id); err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, nil)
}

// PushToDevice 异步推送文件到设备，立即返回 task_id
func (h *FileLibraryHandler) PushToDevice(c *gin.Context) {
	logger := getLogger(c)
	userID := middleware.GetUserID(c)
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "无效的文件 ID")
		return
	}

	var req struct {
		DeviceID   string `json:"device_id" binding:"required"`
		RemotePath string `json:"remote_path"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if req.RemotePath == "" {
		req.RemotePath = "/sdcard/Download/"
	}

	logger.Info("[FileLibrary] PushToDevice async request",
		zap.String("userID", userID.Hex()),
		zap.String("fileID", id.Hex()),
		zap.String("deviceID", req.DeviceID),
		zap.String("remotePath", req.RemotePath))

	// 异步推送，立即返回 task_id
	task, err := h.fileLibraryService.AsyncPushFile(c.Request.Context(), userID, id, req.DeviceID, req.RemotePath, h.taskMgr)
	if err != nil {
		logger.Error("[FileLibrary] PushToDevice AsyncPushFile error", zap.Error(err))
		response.Error(c, err)
		return
	}

	logger.Info("[FileLibrary] PushToDevice async task created",
		zap.String("taskID", task.ID),
		zap.String("deviceID", req.DeviceID))

	response.Success(c, map[string]interface{}{
		"task_id": task.ID,
		"status":  task.Status,
		"message": task.Message,
	})
}

// GetPushTask 查询推送任务状态
func (h *FileLibraryHandler) GetPushTask(c *gin.Context) {
	logger := getLogger(c)
	userID := middleware.GetUserID(c)
	taskID := c.Param("id")
	logger.Info("[FileLibrary] GetPushTask called",
		zap.String("userID", userID.Hex()),
		zap.String("taskID", taskID))

	task := h.taskMgr.GetTask(taskID)
	if task == nil {
		logger.Warn("[FileLibrary] GetPushTask task not found", zap.String("taskID", taskID))
		response.BadRequest(c, "任务不存在")
		return
	}

	if task.UserID != userID.Hex() {
		logger.Warn("[FileLibrary] GetPushTask permission denied",
			zap.String("taskUserID", task.UserID),
			zap.String("requestUserID", userID.Hex()))
		response.Error(c, apperrors.ErrForbidden)
		return
	}

	logger.Info("[FileLibrary] GetPushTask success",
		zap.String("taskID", taskID),
		zap.String("status", string(task.Status)))
	response.Success(c, task)
}

// ListPushTasks 列出用户的推送任务
func (h *FileLibraryHandler) ListPushTasks(c *gin.Context) {
	logger := getLogger(c)
	userID := middleware.GetUserID(c)
	logger.Info("[FileLibrary] ListPushTasks called", zap.String("userID", userID.Hex()))

	tasks := h.taskMgr.GetUserTasks(userID.Hex(), 50)
	logger.Info("[FileLibrary] ListPushTasks success", zap.Int("count", len(tasks)))
	response.Success(c, tasks)
}
