package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cloudphone/api-gateway/pkg/agent"
	"github.com/cloudphone/api-gateway/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type MockPickColorService struct {
	mock.Mock
}

func (m *MockPickColorService) PickColor(ctx context.Context, id, userID primitive.ObjectID, x, y int) (*agent.PickColorResponse, error) {
	args := m.Called(ctx, id, userID, x, y)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.PickColorResponse), args.Error(1)
}

func (m *MockPickColorService) PickColors(ctx context.Context, id, userID primitive.ObjectID, points []map[string]int) (*agent.PickColorsResponse, error) {
	args := m.Called(ctx, id, userID, points)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.PickColorsResponse), args.Error(1)
}

func (m *MockPickColorService) FindMultiColor(ctx context.Context, id, userID primitive.ObjectID, firstColor, offsetColors string, region []int, threshold float64, colorTolerance int) (*agent.FindMultiColorResponse, error) {
	args := m.Called(ctx, id, userID, firstColor, offsetColors, region, threshold, colorTolerance)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.FindMultiColorResponse), args.Error(1)
}

type pickColorHandler struct {
	service *MockPickColorService
}

func newPickColorHandler() (*pickColorHandler, *MockPickColorService) {
	svc := new(MockPickColorService)
	return &pickColorHandler{service: svc}, svc
}

func setupPickColorRouter(h *pickColorHandler, userID primitive.ObjectID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", userID.Hex())
		c.Next()
	})
	r.POST("/devices/:id/pick-color", func(c *gin.Context) {
		id, _ := primitive.ObjectIDFromHex(c.Param("id"))
		uid, _ := c.Get("user_id")
		userObjID, _ := primitive.ObjectIDFromHex(uid.(string))

		var req struct {
			X int `json:"x" binding:"required"`
			Y int `json:"y" binding:"required"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.BadRequest(c, err.Error())
			return
		}

		result, err := h.service.PickColor(c.Request.Context(), id, userObjID, req.X, req.Y)
		if err != nil {
			response.Error(c, err)
			return
		}
		response.Success(c, result)
	})
	r.POST("/devices/:id/find-multi-color", func(c *gin.Context) {
		id, _ := primitive.ObjectIDFromHex(c.Param("id"))
		uid, _ := c.Get("user_id")
		userObjID, _ := primitive.ObjectIDFromHex(uid.(string))

		var req struct {
			FirstColor     string  `json:"first_color" binding:"required"`
			OffsetColors   string  `json:"offset_colors" binding:"required"`
			Region         []int   `json:"region"`
			Threshold      float64 `json:"threshold"`
			ColorTolerance int     `json:"color_tolerance"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.BadRequest(c, err.Error())
			return
		}
		if req.Threshold == 0 {
			req.Threshold = 0.9
		}
		if req.ColorTolerance == 0 {
			req.ColorTolerance = 10
		}

		result, err := h.service.FindMultiColor(c.Request.Context(), id, userObjID, req.FirstColor, req.OffsetColors, req.Region, req.Threshold, req.ColorTolerance)
		if err != nil {
			response.Error(c, err)
			return
		}
		response.Success(c, result)
	})
	return r
}

func TestPickColor_Success(t *testing.T) {
	h, svc := newPickColorHandler()
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()

	svc.On("PickColor", mock.Anything, deviceID, userID, 100, 200).Return(&agent.PickColorResponse{
		Success: true,
		Color: &agent.ColorInfo{
			Hex: "decbb7",
			RGB: []int{222, 203, 183},
			X:   100,
			Y:   200,
		},
	}, nil)

	router := setupPickColorRouter(h, userID)
	body, _ := json.Marshal(map[string]int{"x": 100, "y": 200})
	req, _ := http.NewRequest("POST", "/devices/"+deviceID.Hex()+"/pick-color", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	assert.Equal(t, float64(0), resp["code"])

	data := resp["data"].(map[string]interface{})
	color := data["color"].(map[string]interface{})
	assert.Equal(t, "decbb7", color["hex"])

	svc.AssertExpectations(t)
}

func TestPickColor_InvalidDeviceID(t *testing.T) {
	h, svc := newPickColorHandler()
	userID := primitive.NewObjectID()

	// 对于无效 device ID，ObjectIDFromHex 返回 NilObjectID，但 handler 仍会调用 service
	// 设置 mock 返回错误以模拟无效设备的情况
	svc.On("PickColor", mock.Anything, primitive.NilObjectID, userID, 100, 200).Return(nil, assert.AnError)

	router := setupPickColorRouter(h, userID)
	body, _ := json.Marshal(map[string]int{"x": 100, "y": 200})
	req, _ := http.NewRequest("POST", "/devices/invalid/pick-color", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.NotEqual(t, http.StatusOK, w.Code)
}

func TestPickColor_MissingParams(t *testing.T) {
	h, _ := newPickColorHandler()
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()

	router := setupPickColorRouter(h, userID)
	body, _ := json.Marshal(map[string]int{"x": 100})
	req, _ := http.NewRequest("POST", "/devices/"+deviceID.Hex()+"/pick-color", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestFindMultiColor_Success(t *testing.T) {
	h, svc := newPickColorHandler()
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()

	svc.On("FindMultiColor", mock.Anything, deviceID, userID, "ffffff", "10|0|ffffff", mock.Anything, 0.9, 10).Return(&agent.FindMultiColorResponse{
		Success: true,
		Found:   true,
		X:       594,
		Y:       22,
	}, nil)

	router := setupPickColorRouter(h, userID)
	body, _ := json.Marshal(map[string]interface{}{
		"first_color":     "ffffff",
		"offset_colors":   "10|0|ffffff",
		"threshold":       0.9,
		"color_tolerance": 10,
	})
	req, _ := http.NewRequest("POST", "/devices/"+deviceID.Hex()+"/find-multi-color", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	assert.Equal(t, float64(0), resp["code"])

	data := resp["data"].(map[string]interface{})
	assert.Equal(t, true, data["found"])
	assert.Equal(t, float64(594), data["x"])
	assert.Equal(t, float64(22), data["y"])

	svc.AssertExpectations(t)
}

func TestFindMultiColor_DefaultThreshold(t *testing.T) {
	h, svc := newPickColorHandler()
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()

	svc.On("FindMultiColor", mock.Anything, deviceID, userID, "ff0000", "5|5|ff0000", mock.Anything, 0.9, 10).Return(&agent.FindMultiColorResponse{
		Success: true,
		Found:   false,
	}, nil)

	router := setupPickColorRouter(h, userID)
	body, _ := json.Marshal(map[string]interface{}{
		"first_color":   "ff0000",
		"offset_colors": "5|5|ff0000",
	})
	req, _ := http.NewRequest("POST", "/devices/"+deviceID.Hex()+"/find-multi-color", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	svc.AssertExpectations(t)
}

func TestFindMultiColor_MissingParams(t *testing.T) {
	h, _ := newPickColorHandler()
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()

	router := setupPickColorRouter(h, userID)
	body, _ := json.Marshal(map[string]interface{}{
		"first_color": "ffffff",
	})
	req, _ := http.NewRequest("POST", "/devices/"+deviceID.Hex()+"/find-multi-color", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}
