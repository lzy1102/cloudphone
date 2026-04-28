package handler

import (
	"github.com/cloudphone/api-gateway/pkg/response"
	"github.com/gin-gonic/gin"
)

type AppMarketHandler struct{}

func NewAppMarketHandler() *AppMarketHandler {
	return &AppMarketHandler{}
}

func (h *AppMarketHandler) GetAppCategories(c *gin.Context) {
	response.Success(c, []interface{}{})
}

func (h *AppMarketHandler) ListApps(c *gin.Context) {
	response.SuccessWithPage(c, []interface{}{}, 0, 1, 20)
}

func (h *AppMarketHandler) GetApp(c *gin.Context) {
	response.BadRequest(c, "应用市场功能尚未实现")
}

func (h *AppMarketHandler) InstallApp(c *gin.Context) {
	response.BadRequest(c, "应用市场功能尚未实现")
}

func (h *AppMarketHandler) BatchInstallApps(c *gin.Context) {
	response.BadRequest(c, "应用市场功能尚未实现")
}

func (h *AppMarketHandler) GetInstalledApps(c *gin.Context) {
	response.Success(c, []interface{}{})
}

func (h *AppMarketHandler) UninstallApp(c *gin.Context) {
	response.BadRequest(c, "应用市场功能尚未实现")
}

func (h *AppMarketHandler) UploadApp(c *gin.Context) {
	response.BadRequest(c, "应用市场功能尚未实现")
}

func (h *AppMarketHandler) SearchApps(c *gin.Context) {
	response.Success(c, []interface{}{})
}
