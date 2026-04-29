package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/service"
	"github.com/cloudphone/api-gateway/pkg/agent"
	"github.com/cloudphone/api-gateway/pkg/response"
	"github.com/cloudphone/api-gateway/pkg/storage"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// MockAppMarketService 应用市场服务模拟
type MockAppMarketService struct {
	mock.Mock
}

func (m *MockAppMarketService) InstallApp(ctx context.Context, userID primitive.ObjectID, fileID primitive.ObjectID, deviceID primitive.ObjectID) (*agent.AppInstallResponse, error) {
	args := m.Called(ctx, userID, fileID, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.AppInstallResponse), args.Error(1)
}

func (m *MockAppMarketService) InstallAppByDeviceID(ctx context.Context, userID primitive.ObjectID, fileID primitive.ObjectID, deviceIDStr string) (*agent.AppInstallResponse, error) {
	args := m.Called(ctx, userID, fileID, deviceIDStr)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.AppInstallResponse), args.Error(1)
}

func (m *MockAppMarketService) AsyncInstallApp(ctx context.Context, userID primitive.ObjectID, fileID primitive.ObjectID, deviceIDStr string, taskMgr *service.BackgroundTaskManager) (*service.BackgroundTask, error) {
	args := m.Called(ctx, userID, fileID, deviceIDStr, taskMgr)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*service.BackgroundTask), args.Error(1)
}

func (m *MockAppMarketService) UninstallApp(ctx context.Context, userID primitive.ObjectID, deviceID primitive.ObjectID, packageName string) error {
	args := m.Called(ctx, userID, deviceID, packageName)
	return args.Error(0)
}

func (m *MockAppMarketService) UninstallAppByDeviceID(ctx context.Context, userID primitive.ObjectID, deviceIDStr string, packageName string) error {
	args := m.Called(ctx, userID, deviceIDStr, packageName)
	return args.Error(0)
}

func (m *MockAppMarketService) ListInstalledApps(ctx context.Context, userID primitive.ObjectID, deviceID primitive.ObjectID) ([]string, error) {
	args := m.Called(ctx, userID, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockAppMarketService) ListInstalledAppsByDeviceID(ctx context.Context, userID primitive.ObjectID, deviceIDStr string) ([]string, error) {
	args := m.Called(ctx, userID, deviceIDStr)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockAppMarketService) SetStorage(st storage.Storage) {}
func (m *MockAppMarketService) SetBucketName(name string) {}

// MockFileLibraryService 文件库服务模拟
type MockFileLibraryServiceForAppMarket struct {
	mock.Mock
}

func (m *MockFileLibraryServiceForAppMarket) Upload(ctx context.Context, userID primitive.ObjectID, fileReader io.Reader, filename string, fileSize int64) (*model.FileLibraryItem, error) {
	args := m.Called(ctx, userID, fileReader, filename, fileSize)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.FileLibraryItem), args.Error(1)
}

func (m *MockFileLibraryServiceForAppMarket) List(ctx context.Context, userID primitive.ObjectID, req *service.ListFileLibraryRequest) ([]*model.FileLibraryItem, int64, error) {
	args := m.Called(ctx, userID, req)
	if args.Get(0) == nil {
		return nil, 0, args.Error(2)
	}
	return args.Get(0).([]*model.FileLibraryItem), args.Get(1).(int64), args.Error(2)
}

func (m *MockFileLibraryServiceForAppMarket) Delete(ctx context.Context, userID primitive.ObjectID, id primitive.ObjectID) error {
	args := m.Called(ctx, userID, id)
	return args.Error(0)
}

func (m *MockFileLibraryServiceForAppMarket) FindByIDForUser(ctx context.Context, userID primitive.ObjectID, id primitive.ObjectID) (*model.FileLibraryItem, error) {
	args := m.Called(ctx, userID, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.FileLibraryItem), args.Error(1)
}

func (m *MockFileLibraryServiceForAppMarket) PushToDevice(ctx context.Context, userID primitive.ObjectID, fileID primitive.ObjectID, deviceID primitive.ObjectID, remotePath string) (map[string]interface{}, error) {
	args := m.Called(ctx, userID, fileID, deviceID, remotePath)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]interface{}), args.Error(1)
}

func (m *MockFileLibraryServiceForAppMarket) AsyncPushFile(ctx context.Context, userID primitive.ObjectID, fileID primitive.ObjectID, deviceIDStr string, remotePath string, taskMgr *service.BackgroundTaskManager) (*service.BackgroundTask, error) {
	args := m.Called(ctx, userID, fileID, deviceIDStr, remotePath, taskMgr)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*service.BackgroundTask), args.Error(1)
}

func setupAppMarketRouter(h *AppMarketHandler, userID string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Next()
	})
	return r
}

func TestAppMarketHandler_GetAppCategories(t *testing.T) {
	taskMgr := service.NewBackgroundTaskManager()
	mockAppMarketService := new(MockAppMarketService)
	mockFileLibraryService := new(MockFileLibraryServiceForAppMarket)
	handler := NewAppMarketHandler(mockAppMarketService, mockFileLibraryService, taskMgr)

	userID := primitive.NewObjectID()
	router := setupAppMarketRouter(handler, userID.Hex())
	router.GET("/apps/categories", handler.GetAppCategories)

	req, _ := http.NewRequest("GET", "/apps/categories", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp response.Response
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	assert.NoError(t, err)
	assert.Equal(t, 0, resp.Code)

	data, ok := resp.Data.([]interface{})
	assert.True(t, ok)
	assert.GreaterOrEqual(t, len(data), 1)
}

func TestAppMarketHandler_ListApps(t *testing.T) {
	taskMgr := service.NewBackgroundTaskManager()
	mockAppMarketService := new(MockAppMarketService)
	mockFileLibraryService := new(MockFileLibraryServiceForAppMarket)
	handler := NewAppMarketHandler(mockAppMarketService, mockFileLibraryService, taskMgr)

	userID := primitive.NewObjectID()
	files := []*model.FileLibraryItem{
		{
			ID:       primitive.NewObjectID(),
			UserID:   userID,
			FileName: "test.apk",
			FileSize: 1024 * 1024,
		},
		{
			ID:       primitive.NewObjectID(),
			UserID:   userID,
			FileName: "test.txt",
			FileSize: 1024,
		},
	}

	mockFileLibraryService.On("List", mock.Anything, userID, mock.Anything).Return(files, int64(2), nil)

	router := setupAppMarketRouter(handler, userID.Hex())
	router.GET("/apps", handler.ListApps)

	req, _ := http.NewRequest("GET", "/apps", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp response.Response
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	assert.NoError(t, err)
	assert.Equal(t, 0, resp.Code)
}

func TestAppMarketHandler_InstallApp_AsyncSuccess(t *testing.T) {
	taskMgr := service.NewBackgroundTaskManager()
	mockAppMarketService := new(MockAppMarketService)
	mockFileLibraryService := new(MockFileLibraryServiceForAppMarket)
	handler := NewAppMarketHandler(mockAppMarketService, mockFileLibraryService, taskMgr)

	userID := primitive.NewObjectID()
	appID := primitive.NewObjectID()
	deviceIDStr := "device-001"

	mockTask := &service.BackgroundTask{
		ID:        "task_123",
		Type:      service.BackgroundTaskTypeInstall,
		UserID:    userID.Hex(),
		AppID:     appID.Hex(),
		DeviceID:  deviceIDStr,
		Status:    service.BackgroundTaskStatusPending,
		Progress:  0,
		Message:   "等待执行...",
		CreatedAt: time.Now(),
	}

	mockAppMarketService.On("AsyncInstallApp", mock.Anything, userID, appID, deviceIDStr, taskMgr).Return(mockTask, nil)

	router := setupAppMarketRouter(handler, userID.Hex())
	router.POST("/apps/:id/install", handler.InstallApp)

	reqBody, _ := json.Marshal(map[string]string{"device_id": deviceIDStr})
	req, _ := http.NewRequest("POST", "/apps/"+appID.Hex()+"/install", bytes.NewBuffer(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp response.Response
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	assert.NoError(t, err)
	assert.Equal(t, 0, resp.Code)

	// 验证返回了 task_id
	data, ok := resp.Data.(map[string]interface{})
	assert.True(t, ok)
	assert.NotEmpty(t, data["task_id"])
	assert.Equal(t, "pending", data["status"])

	mockAppMarketService.AssertExpectations(t)
}

func TestAppMarketHandler_InstallApp_AsyncError(t *testing.T) {
	taskMgr := service.NewBackgroundTaskManager()
	mockAppMarketService := new(MockAppMarketService)
	mockFileLibraryService := new(MockFileLibraryServiceForAppMarket)
	handler := NewAppMarketHandler(mockAppMarketService, mockFileLibraryService, taskMgr)

	userID := primitive.NewObjectID()
	appID := primitive.NewObjectID()
	deviceIDStr := "device-001"

	mockAppMarketService.On("AsyncInstallApp", mock.Anything, userID, appID, deviceIDStr, taskMgr).Return(nil, errors.New("device not running"))

	router := setupAppMarketRouter(handler, userID.Hex())
	router.POST("/apps/:id/install", handler.InstallApp)

	reqBody, _ := json.Marshal(map[string]string{"device_id": deviceIDStr})
	req, _ := http.NewRequest("POST", "/apps/"+appID.Hex()+"/install", bytes.NewBuffer(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	// 应该返回错误
	var resp response.Response
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	assert.NoError(t, err)
	assert.NotEqual(t, 0, resp.Code)

	mockAppMarketService.AssertExpectations(t)
}

func TestAppMarketHandler_GetInstallTask(t *testing.T) {
	taskMgr := service.NewBackgroundTaskManager()
	mockAppMarketService := new(MockAppMarketService)
	mockFileLibraryService := new(MockFileLibraryServiceForAppMarket)
	handler := NewAppMarketHandler(mockAppMarketService, mockFileLibraryService, taskMgr)

	userID := primitive.NewObjectID()

	// 先创建一个任务
	task := taskMgr.CreateTask(service.BackgroundTaskTypeInstall, userID.Hex(), "device-001")
	task.AppID = "app-123"
	task.AppName = "test.apk"

	router := setupAppMarketRouter(handler, userID.Hex())
	router.GET("/apps/install/tasks/:id", handler.GetInstallTask)

	req, _ := http.NewRequest("GET", "/apps/install/tasks/"+task.ID, nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp response.Response
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	assert.NoError(t, err)
	assert.Equal(t, 0, resp.Code)

	data, ok := resp.Data.(map[string]interface{})
	assert.True(t, ok)
	assert.Equal(t, task.ID, data["id"])
	assert.Equal(t, "install", data["type"])
}

func TestAppMarketHandler_GetInstallTask_NotFound(t *testing.T) {
	taskMgr := service.NewBackgroundTaskManager()
	mockAppMarketService := new(MockAppMarketService)
	mockFileLibraryService := new(MockFileLibraryServiceForAppMarket)
	handler := NewAppMarketHandler(mockAppMarketService, mockFileLibraryService, taskMgr)

	router := setupAppMarketRouter(handler, "")
	router.GET("/apps/install/tasks/:id", handler.GetInstallTask)

	req, _ := http.NewRequest("GET", "/apps/install/tasks/non-existent-task", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	var resp response.Response
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	assert.NoError(t, err)
	assert.NotEqual(t, 0, resp.Code)
}

func TestAppMarketHandler_ListInstallTasks(t *testing.T) {
	taskMgr := service.NewBackgroundTaskManager()
	mockAppMarketService := new(MockAppMarketService)
	mockFileLibraryService := new(MockFileLibraryServiceForAppMarket)
	handler := NewAppMarketHandler(mockAppMarketService, mockFileLibraryService, taskMgr)

	userID := primitive.NewObjectID()

	// 创建几个任务
	taskMgr.CreateTask(service.BackgroundTaskTypeInstall, userID.Hex(), "device-001")
	taskMgr.CreateTask(service.BackgroundTaskTypeInstall, userID.Hex(), "device-002")

	router := setupAppMarketRouter(handler, userID.Hex())
	router.GET("/apps/install/tasks", handler.ListInstallTasks)

	req, _ := http.NewRequest("GET", "/apps/install/tasks", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp response.Response
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	assert.NoError(t, err)
	assert.Equal(t, 0, resp.Code)

	// 调试：打印实际返回的数据类型和内容
	t.Logf("resp.Data type: %T, value: %+v", resp.Data, resp.Data)

	data, ok := resp.Data.([]interface{})
	assert.True(t, ok, "resp.Data should be []interface{}, got %T", resp.Data)
	assert.Equal(t, 2, len(data))
}

func TestAppMarketHandler_GetInstalledApps(t *testing.T) {
	taskMgr := service.NewBackgroundTaskManager()
	mockAppMarketService := new(MockAppMarketService)
	mockFileLibraryService := new(MockFileLibraryServiceForAppMarket)
	handler := NewAppMarketHandler(mockAppMarketService, mockFileLibraryService, taskMgr)

	userID := primitive.NewObjectID()
	deviceIDStr := "device-001"
	packages := []string{"com.example.app1", "com.example.app2"}

	mockAppMarketService.On("ListInstalledAppsByDeviceID", mock.Anything, userID, deviceIDStr).Return(packages, nil)

	router := setupAppMarketRouter(handler, userID.Hex())
	router.GET("/apps/installed", handler.GetInstalledApps)

	req, _ := http.NewRequest("GET", "/apps/installed?device_id="+deviceIDStr, nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp response.Response
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	assert.NoError(t, err)
	assert.Equal(t, 0, resp.Code)

	data, ok := resp.Data.([]interface{})
	assert.True(t, ok)
	assert.Equal(t, 2, len(data))

	mockAppMarketService.AssertExpectations(t)
}

func TestAppMarketHandler_UninstallApp(t *testing.T) {
	taskMgr := service.NewBackgroundTaskManager()
	mockAppMarketService := new(MockAppMarketService)
	mockFileLibraryService := new(MockFileLibraryServiceForAppMarket)
	handler := NewAppMarketHandler(mockAppMarketService, mockFileLibraryService, taskMgr)

	userID := primitive.NewObjectID()
	deviceIDStr := "device-001"
	packageName := "com.example.app"

	mockAppMarketService.On("UninstallAppByDeviceID", mock.Anything, userID, deviceIDStr, packageName).Return(nil)

	router := setupAppMarketRouter(handler, userID.Hex())
	router.DELETE("/apps/installed/:id", handler.UninstallApp)

	reqBody, _ := json.Marshal(map[string]string{"device_id": deviceIDStr})
	req, _ := http.NewRequest("DELETE", "/apps/installed/"+packageName, bytes.NewBuffer(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	mockAppMarketService.AssertExpectations(t)
}

func TestAppMarketHandler_BatchInstallApps(t *testing.T) {
	taskMgr := service.NewBackgroundTaskManager()
	mockAppMarketService := new(MockAppMarketService)
	mockFileLibraryService := new(MockFileLibraryServiceForAppMarket)
	handler := NewAppMarketHandler(mockAppMarketService, mockFileLibraryService, taskMgr)

	userID := primitive.NewObjectID()
	appID := primitive.NewObjectID()
	deviceIDStr := "device-001"

	mockResult := &agent.AppInstallResponse{
		Success:   true,
		Installed: []string{"base.apk"},
	}

	mockAppMarketService.On("InstallAppByDeviceID", mock.Anything, userID, appID, deviceIDStr).Return(mockResult, nil)

	router := setupAppMarketRouter(handler, userID.Hex())
	router.POST("/apps/batch/install", handler.BatchInstallApps)

	reqBody, _ := json.Marshal(map[string]interface{}{
		"app_ids":    []string{appID.Hex()},
		"device_ids": []string{deviceIDStr},
	})
	req, _ := http.NewRequest("POST", "/apps/batch/install", bytes.NewBuffer(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp response.Response
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	assert.NoError(t, err)
	assert.Equal(t, 0, resp.Code)
}

func TestAppMarketHandler_UploadApp_InvalidFileType(t *testing.T) {
	taskMgr := service.NewBackgroundTaskManager()
	mockAppMarketService := new(MockAppMarketService)
	mockFileLibraryService := new(MockFileLibraryServiceForAppMarket)
	handler := NewAppMarketHandler(mockAppMarketService, mockFileLibraryService, taskMgr)

	router := setupAppMarketRouter(handler, "")
	router.POST("/apps/upload", handler.UploadApp)

	// 构建 multipart 请求
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, _ := writer.CreateFormFile("file", "test.txt")
	part.Write([]byte("fake content"))
	writer.Close()

	req, _ := http.NewRequest("POST", "/apps/upload", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestAppMarketHandler_SearchApps_EmptyKeyword(t *testing.T) {
	taskMgr := service.NewBackgroundTaskManager()
	mockAppMarketService := new(MockAppMarketService)
	mockFileLibraryService := new(MockFileLibraryServiceForAppMarket)
	handler := NewAppMarketHandler(mockAppMarketService, mockFileLibraryService, taskMgr)

	router := setupAppMarketRouter(handler, "")
	router.GET("/apps/search", handler.SearchApps)

	req, _ := http.NewRequest("GET", "/apps/search", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp response.Response
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	assert.NoError(t, err)
	assert.Equal(t, 0, resp.Code)

	data, ok := resp.Data.([]interface{})
	assert.True(t, ok)
	assert.Equal(t, 0, len(data))
}
