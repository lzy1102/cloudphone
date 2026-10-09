// Package service 业务逻辑层
package service

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/pkg/agent"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"github.com/cloudphone/api-gateway/pkg/storage"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// DeviceConnectionService 设备连接服务（推流、输入控制、截图、取色、文件操作）
type DeviceConnectionService struct {
	deviceRepo   DeviceRepositoryInterface
	agentMgr     AgentManagerInterface
	streamClient StreamClientInterface
	storage      storage.Storage
}

// NewDeviceConnectionService 创建设备连接服务
func NewDeviceConnectionService(
	deviceRepo DeviceRepositoryInterface,
	agentMgr AgentManagerInterface,
	streamClient StreamClientInterface,
) *DeviceConnectionService {
	return &DeviceConnectionService{
		deviceRepo:   deviceRepo,
		agentMgr:     agentMgr,
		streamClient: streamClient,
	}
}

// SetStreamClient 设置 Stream 客户端
func (s *DeviceConnectionService) SetStreamClient(client StreamClientInterface) {
	s.streamClient = client
}

// SetStorage 设置存储服务
func (s *DeviceConnectionService) SetStorage(stg storage.Storage) {
	s.storage = stg
}

// ConnectDeviceResponse 连接设备响应
type ConnectDeviceResponse struct {
	StreamURL  string `json:"stream_url"`
	SessionKey string `json:"session_key"`
	SessionID  string `json:"session_id"`
	ExpiresAt  int64  `json:"expires_at"`
}

// ConnectDevice 连接设备（获取推流信息）
func (s *DeviceConnectionService) ConnectDevice(ctx context.Context, id, userID primitive.ObjectID) (*ConnectDeviceResponse, error) {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}

	if device.Status != model.DeviceStatusRunning {
		return nil, apperrors.ErrDeviceNotRunning
	}

	tokens, err := s.streamClient.GenerateSessionTokens(
		ctx,
		device.DeviceID,
		userID.Hex(),
		device.AgentID,
		5*time.Minute,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to generate session tokens: %w", err)
	}

	// 通知 Agent 连接到 Stream Server
	go func() {
		bgCtx := context.Background()
		err := s.agentMgr.Client().ConnectStream(bgCtx, device.AgentID, &agent.StreamConnectRequest{
			DeviceID:   device.DeviceID,
			StreamURL:  tokens.StreamURL,
			SessionKey: tokens.AgentToken,
		})
		if err != nil {
			fmt.Printf("Failed to notify agent: %v\n", err)
		}
	}()

	return &ConnectDeviceResponse{
		StreamURL:  tokens.UserWSURL,
		SessionKey: tokens.UserToken,
		SessionID:  tokens.SessionID,
		ExpiresAt:  tokens.ExpiresAt,
	}, nil
}

// DisconnectDevice 断开设备连接
func (s *DeviceConnectionService) DisconnectDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}
	return s.agentMgr.Client().DisconnectStream(ctx, device.AgentID, device.DeviceID)
}

// GetMetrics 获取设备指标
func (s *DeviceConnectionService) GetMetrics(ctx context.Context, id, userID primitive.ObjectID) (*model.DeviceMetrics, error) {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}

	metrics, err := s.agentMgr.Client().GetMetrics(ctx, device.AgentID, device.DeviceID)
	if err != nil {
		return device.Metrics, nil
	}

	device.Metrics = &model.DeviceMetrics{
		CPUPercent:  metrics.CPUPercent,
		MemoryUsage: metrics.MemoryUsage,
		MemoryLimit: metrics.MemoryLimit,
		NetworkRx:   metrics.NetworkRx,
		NetworkTx:   metrics.NetworkTx,
		UpdatedAt:   time.Now(),
	}
	_ = s.deviceRepo.Update(ctx, device)

	return device.Metrics, nil
}

// GetScreenshot 获取设备截图
func (s *DeviceConnectionService) GetScreenshot(ctx context.Context, id, userID primitive.ObjectID) ([]byte, error) {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}

	if device.Status != model.DeviceStatusRunning {
		return nil, apperrors.ErrDeviceNotRunning
	}

	resp, err := s.agentMgr.Client().GetScreenshot(ctx, device.AgentID, device.DeviceID)
	if err != nil {
		return nil, apperrors.ErrAgentUnavailable
	}

	if !resp.Success {
		return nil, fmt.Errorf("screenshot failed: %s", resp.Error)
	}

	return resp.Data, nil
}

// BatchCapture 批量截图
func (s *DeviceConnectionService) BatchCapture(ctx context.Context, userID primitive.ObjectID, ids []primitive.ObjectID) (map[string]string, error) {
	results := make(map[string]string)
	for _, id := range ids {
		_, err := s.GetScreenshot(ctx, id, userID)
		if err != nil {
			fmt.Printf("Failed to capture device %s: %v\n", id.Hex(), err)
			results[id.Hex()] = ""
		} else {
			results[id.Hex()] = fmt.Sprintf("/api/v1/devices/%s/screenshot", id.Hex())
		}
	}
	return results, nil
}

// Tap 点击
func (s *DeviceConnectionService) Tap(ctx context.Context, id, userID primitive.ObjectID, x, y int) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}

	return s.agentMgr.Client().Tap(ctx, device.AgentID, device.DeviceID, x, y)
}

// Swipe 滑动设备
func (s *DeviceConnectionService) Swipe(ctx context.Context, id, userID primitive.ObjectID, x1, y1, x2, y2, duration int) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}

	return s.agentMgr.Client().Swipe(ctx, device.AgentID, device.DeviceID, x1, y1, x2, y2, duration)
}

// InputText 输入文本
func (s *DeviceConnectionService) InputText(ctx context.Context, id, userID primitive.ObjectID, text string) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}

	return s.agentMgr.Client().InputText(ctx, device.AgentID, device.DeviceID, text)
}

// KeyEvent 按键事件
func (s *DeviceConnectionService) KeyEvent(ctx context.Context, id, userID primitive.ObjectID, keyCode int) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}

	return s.agentMgr.Client().KeyEvent(ctx, device.AgentID, device.DeviceID, keyCode)
}

// BatchControlRequest 批量控制请求
type BatchControlRequest struct {
	DeviceIDs   []string `json:"device_ids" binding:"required"`
	ControlType string   `json:"control_type" binding:"required"`
	X           int      `json:"x,omitempty"`
	Y           int      `json:"y,omitempty"`
	X2          int      `json:"x2,omitempty"`
	Y2          int      `json:"y2,omitempty"`
	Duration    int      `json:"duration,omitempty"`
	Text        string   `json:"text,omitempty"`
	KeyCode     int      `json:"key_code,omitempty"`
	CoordSystem string   `json:"coord_system,omitempty"`
}

// BatchControlResponse 批量控制响应
type BatchControlResponse struct {
	Results map[string]string `json:"results"`
	Errors  map[string]string `json:"errors,omitempty"`
}

// BatchControl 批量控制设备
func (s *DeviceConnectionService) BatchControl(ctx context.Context, userID primitive.ObjectID, req *BatchControlRequest) (*BatchControlResponse, error) {
	results := make(map[string]string)
	errors := make(map[string]string)

	for _, deviceIDStr := range req.DeviceIDs {
		var device *model.Device
		var err error

		deviceID, objIDErr := primitive.ObjectIDFromHex(deviceIDStr)
		if objIDErr == nil {
			device, err = s.deviceRepo.FindByIDAndUserID(ctx, deviceID, userID)
		} else {
			device, err = s.deviceRepo.FindByDeviceIDAndUserID(ctx, deviceIDStr, userID)
		}

		if err != nil {
			errors[deviceIDStr] = "设备不存在或无权访问"
			continue
		}

		if device.Status != model.DeviceStatusRunning {
			errors[deviceIDStr] = "设备未运行"
			continue
		}

		x, y, x2, y2 := req.X, req.Y, req.X2, req.Y2
		if req.CoordSystem == "normalized" {
			if device.Config != nil && device.Config.Width > 0 && device.Config.Height > 0 {
				x = int(float64(req.X) * float64(device.Config.Width) / 10000)
				y = int(float64(req.Y) * float64(device.Config.Height) / 10000)
				x2 = int(float64(req.X2) * float64(device.Config.Width) / 10000)
				y2 = int(float64(req.Y2) * float64(device.Config.Height) / 10000)
			}
		}

		switch req.ControlType {
		case "touch":
			err = s.agentMgr.Client().Tap(ctx, device.AgentID, device.DeviceID, x, y)
		case "swipe":
			err = s.agentMgr.Client().Swipe(ctx, device.AgentID, device.DeviceID, x, y, x2, y2, req.Duration)
		case "key":
			err = s.agentMgr.Client().KeyEvent(ctx, device.AgentID, device.DeviceID, req.KeyCode)
		case "text":
			err = s.agentMgr.Client().InputText(ctx, device.AgentID, device.DeviceID, req.Text)
		default:
			errors[deviceIDStr] = "不支持的控制类型"
			continue
		}

		if err != nil {
			errors[deviceIDStr] = err.Error()
		} else {
			results[deviceIDStr] = "success"
		}
	}

	return &BatchControlResponse{
		Results: results,
		Errors:  errors,
	}, nil
}

// SetClipboard 设置剪贴板
func (s *DeviceConnectionService) SetClipboard(ctx context.Context, id, userID primitive.ObjectID, text string, paste bool) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}
	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}
	return s.agentMgr.Client().SetClipboard(ctx, device.AgentID, device.DeviceID, text, paste)
}

// GetClipboard 获取剪贴板
func (s *DeviceConnectionService) GetClipboard(ctx context.Context, id, userID primitive.ObjectID) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}
	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}
	return s.agentMgr.Client().GetClipboard(ctx, device.AgentID, device.DeviceID)
}

// RotateDevice 旋转设备
func (s *DeviceConnectionService) RotateDevice(ctx context.Context, id, userID primitive.ObjectID) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}
	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}
	return s.agentMgr.Client().RotateDevice(ctx, device.AgentID, device.DeviceID)
}

// MockLocation 模拟定位
func (s *DeviceConnectionService) MockLocation(ctx context.Context, id, userID primitive.ObjectID, latitude, longitude float64) error {
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, id, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}
	if device.Status != model.DeviceStatusRunning {
		return apperrors.ErrDeviceNotRunning
	}
	return s.agentMgr.Client().MockLocation(ctx, device.AgentID, device.DeviceID, latitude, longitude)
}

// UploadFile 上传文件到设备
func (s *DeviceConnectionService) UploadFile(ctx context.Context, deviceID, userID primitive.ObjectID, file io.Reader, filename string, fileSize int64, remotePath string) (map[string]interface{}, error) {
	device, err := s.deviceRepo.FindByID(ctx, deviceID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}

	if device.Status != "running" {
		return nil, apperrors.ErrDeviceNotRunning
	}

	if s.storage == nil {
		return nil, fmt.Errorf("storage service not available")
	}

	objectName := fmt.Sprintf("device-files/%s/%d_%s", deviceID.Hex(), time.Now().Unix(), filepath.Base(filename))
	bucketName := "cloudphone"

	if err := s.storage.Upload(ctx, bucketName, objectName, file, fileSize, "application/octet-stream"); err != nil {
		return nil, fmt.Errorf("failed to upload file to storage: %w", err)
	}

	downloadURL, err := s.storage.GetPresignedURL(ctx, bucketName, objectName, time.Hour)
	if err != nil {
		return nil, fmt.Errorf("failed to generate download URL: %w", err)
	}

	agentID := device.AgentID
	if agentID == "" {
		return nil, fmt.Errorf("device has no agent assigned")
	}

	agentClient := s.agentMgr.Client()
	if agentClient == nil {
		return nil, fmt.Errorf("agent client not available")
	}

	result, err := agentClient.PushFile(ctx, agentID, &agent.FilePushRequest{
		DeviceID:    device.DeviceID,
		DownloadURL: downloadURL,
		RemotePath:  remotePath,
		FileName:    filename,
		Timeout:     300,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to push file to device: %w", err)
	}

	go func() {
		time.Sleep(5 * time.Minute)
		s.storage.DeleteObject(context.Background(), bucketName, objectName)
	}()

	return result, nil
}

// ListFiles 列出设备文件
func (s *DeviceConnectionService) ListFiles(ctx context.Context, deviceID, userID primitive.ObjectID, dir string) ([]*model.FileInfo, error) {
	device, err := s.deviceRepo.FindByID(ctx, deviceID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}
	if device.UserID != userID {
		return nil, apperrors.ErrDeviceNotFound
	}
	if device.Status != model.DeviceStatusRunning {
		return nil, apperrors.ErrDeviceNotRunning
	}

	agentID := device.AgentID
	if agentID == "" {
		return nil, fmt.Errorf("device has no agent assigned")
	}

	agentClient := s.agentMgr.Client()
	if agentClient == nil {
		return nil, fmt.Errorf("agent client not available")
	}

	if dir == "" {
		dir = "/sdcard/"
	}

	result, err := agentClient.ListFiles(ctx, agentID, &agent.FileListRequest{
		DeviceID:   device.DeviceID,
		RemotePath: dir,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list files: %w", err)
	}

	if success, ok := result["success"].(bool); !ok || !success {
		errMsg := "unknown error"
		if e, ok := result["error"].(string); ok {
			errMsg = e
		}
		return nil, fmt.Errorf("failed to list files: %s", errMsg)
	}

	var files []*model.FileInfo
	if rawFiles, ok := result["files"].([]interface{}); ok {
		for _, raw := range rawFiles {
			if fMap, ok := raw.(map[string]interface{}); ok {
				fi := &model.FileInfo{}
				if v, ok := fMap["name"].(string); ok {
					fi.Name = v
				}
				if v, ok := fMap["path"].(string); ok {
					fi.Path = v
				}
				if v, ok := fMap["is_dir"].(bool); ok {
					fi.IsDir = v
				}
				if v, ok := fMap["size"].(float64); ok {
					fi.Size = int64(v)
				}
				if v, ok := fMap["mod_time"].(string); ok {
					fi.ModTime = v
				}
				files = append(files, fi)
			}
		}
	}
	return files, nil
}

// DeleteFile 删除设备文件
func (s *DeviceConnectionService) DeleteFile(ctx context.Context, deviceID, userID primitive.ObjectID, filePath string) error {
	device, err := s.deviceRepo.FindByID(ctx, deviceID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}
	if device.Status != "running" {
		return apperrors.ErrDeviceNotRunning
	}

	agentID := device.AgentID
	if agentID == "" {
		return fmt.Errorf("device has no agent assigned")
	}

	agentClient := s.agentMgr.Client()
	if agentClient == nil {
		return fmt.Errorf("agent client not available")
	}

	result, err := agentClient.DeleteFile(ctx, agentID, &agent.FileDeleteRequest{
		DeviceID: device.DeviceID,
		Path:     filePath,
	})
	if err != nil {
		return fmt.Errorf("failed to delete file: %w", err)
	}

	if success, ok := result["success"].(bool); !ok || !success {
		errMsg := "unknown error"
		if e, ok := result["error"].(string); ok {
			errMsg = e
		}
		return fmt.Errorf("failed to delete file: %s", errMsg)
	}
	return nil
}

// DownloadFile 下载文件
func (s *DeviceConnectionService) DownloadFile(ctx context.Context, deviceID, userID primitive.ObjectID, filePath string) (string, error) {
	return "", apperrors.ErrNotImplemented
}

// findAgentDevice 校验设备归属/状态并返回 (device, agentClient)
func (s *DeviceConnectionService) findAgentDevice(ctx context.Context, deviceID, userID primitive.ObjectID) (*model.Device, agent.AgentClientInterface, error) {
	device, err := s.deviceRepo.FindByID(ctx, deviceID)
	if err != nil {
		return nil, nil, apperrors.ErrDeviceNotFound
	}
	if device.UserID != userID {
		return nil, nil, apperrors.ErrDeviceNotFound
	}
	if device.Status != model.DeviceStatusRunning {
		return nil, nil, apperrors.ErrDeviceNotRunning
	}
	if device.AgentID == "" {
		return nil, nil, fmt.Errorf("device has no agent assigned")
	}
	agentClient := s.agentMgr.Client()
	if agentClient == nil {
		return nil, nil, fmt.Errorf("agent client not available")
	}
	return device, agentClient, nil
}

// ListADBKeys 列出已授权的用户公钥
func (s *DeviceConnectionService) ListADBKeys(ctx context.Context, deviceID, userID primitive.ObjectID) ([]agent.ADBKeyItem, error) {
	device, agentClient, err := s.findAgentDevice(ctx, deviceID, userID)
	if err != nil {
		return nil, err
	}
	resp, err := agentClient.ListADBKeys(ctx, device.AgentID, device.DeviceID)
	if err != nil {
		return nil, fmt.Errorf("failed to list adb keys: %w", err)
	}
	if !resp.Success {
		return nil, fmt.Errorf("failed to list adb keys: %s", resp.Error)
	}
	return resp.Keys, nil
}

// AddADBKey 添加用户公钥（写完重启 adbd，当前 ADB 会话会断一次）
func (s *DeviceConnectionService) AddADBKey(ctx context.Context, deviceID, userID primitive.ObjectID, pubkey string) (string, error) {
	device, agentClient, err := s.findAgentDevice(ctx, deviceID, userID)
	if err != nil {
		return "", err
	}
	result, err := agentClient.AddADBKey(ctx, device.AgentID, device.DeviceID, pubkey)
	if err != nil {
		return "", fmt.Errorf("failed to add adb key: %w", err)
	}
	if success, ok := result["success"].(bool); !ok || !success {
		errMsg := "unknown error"
		if e, ok := result["error"].(string); ok {
			errMsg = e
		}
		return "", fmt.Errorf("failed to add adb key: %s", errMsg)
	}
	fp, _ := result["fingerprint"].(string)
	return fp, nil
}

// RemoveADBKey 删除用户公钥
func (s *DeviceConnectionService) RemoveADBKey(ctx context.Context, deviceID, userID primitive.ObjectID, fingerprint string) error {
	device, agentClient, err := s.findAgentDevice(ctx, deviceID, userID)
	if err != nil {
		return err
	}
	result, err := agentClient.RemoveADBKey(ctx, device.AgentID, device.DeviceID, fingerprint)
	if err != nil {
		return fmt.Errorf("failed to remove adb key: %w", err)
	}
	if success, ok := result["success"].(bool); !ok || !success {
		errMsg := "unknown error"
		if e, ok := result["error"].(string); ok {
			errMsg = e
		}
		return fmt.Errorf("failed to remove adb key: %s", errMsg)
	}
	return nil
}

// GenerateADBKey 生成一对钥匙（私钥只返回这一次，请提示用户保存好）
func (s *DeviceConnectionService) GenerateADBKey(ctx context.Context, deviceID, userID primitive.ObjectID) (map[string]string, error) {
	device, agentClient, err := s.findAgentDevice(ctx, deviceID, userID)
	if err != nil {
		return nil, err
	}
	result, err := agentClient.GenerateADBKey(ctx, device.AgentID, device.DeviceID)
	if err != nil {
		return nil, fmt.Errorf("failed to generate adb key: %w", err)
	}
	if success, ok := result["success"].(bool); !ok || !success {
		errMsg := "unknown error"
		if e, ok := result["error"].(string); ok {
			errMsg = e
		}
		return nil, fmt.Errorf("failed to generate adb key: %s", errMsg)
	}
	out := map[string]string{}
	if v, ok := result["private"].(string); ok {
		out["private"] = v
	}
	if v, ok := result["public"].(string); ok {
		out["public"] = v
	}
	return out, nil
}

func (s *DeviceConnectionService) StartRecording(ctx context.Context, id, userID primitive.ObjectID) error {
	return apperrors.ErrNotImplemented
}

func (s *DeviceConnectionService) StopRecording(ctx context.Context, id, userID primitive.ObjectID) (string, error) {
	return "", apperrors.ErrNotImplemented
}

func (s *DeviceConnectionService) GetRecordings(ctx context.Context, id, userID primitive.ObjectID) ([]*model.Recording, error) {
	return nil, apperrors.ErrNotImplemented
}

