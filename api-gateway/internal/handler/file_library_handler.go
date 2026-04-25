package handler

import (
	"github.com/cloudphone/api-gateway/internal/middleware"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/cloudphone/api-gateway/pkg/response"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type FileLibraryHandler struct {
	fileLibraryService *service.FileLibraryService
}

func NewFileLibraryHandler(fileLibraryService *service.FileLibraryService) *FileLibraryHandler {
	return &FileLibraryHandler{fileLibraryService: fileLibraryService}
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

func (h *FileLibraryHandler) PushToDevice(c *gin.Context) {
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

	deviceID, err := primitive.ObjectIDFromHex(req.DeviceID)
	if err != nil {
		response.BadRequest(c, "无效的设备 ID")
		return
	}

	if req.RemotePath == "" {
		req.RemotePath = "/sdcard/Download/"
	}

	result, err := h.fileLibraryService.PushToDevice(c.Request.Context(), userID, id, deviceID, req.RemotePath)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Success(c, result)
}
