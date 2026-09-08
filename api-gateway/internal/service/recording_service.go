// Package service 业务逻辑层
package service

import (
	"context"
	"path/filepath"
	"sync"
	"time"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/repository"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// RecordingService 录制服务
type RecordingService struct {
	recordingRepo *repository.RecordingRepository
	deviceRepo    *repository.DeviceRepository
	storage       RecordingStorage
	mu            sync.Mutex
	recordings    map[string]*activeRecording // 正在录制的会话
}

// RecordingStorage 录制存储接口
type RecordingStorage interface {
	// SaveRecording 保存录制文件
	SaveRecording(ctx context.Context, deviceID string, data []byte, filename string) error
	// GetRecording 获取录制文件
	GetRecording(ctx context.Context, deviceID string, filename string) ([]byte, error)
	// DeleteRecording 删除录制文件
	DeleteRecording(ctx context.Context, deviceID string, filename string) error
	// ListRecordings 列出录制文件
	ListRecordings(ctx context.Context, deviceID string) ([]string, error)
}

// activeRecording 活动录制
type activeRecording struct {
	DeviceID    primitive.ObjectID
	RecordingID primitive.ObjectID
	StartTime   time.Time
	OutputPath  string
	Done        chan struct{}
}

// NewRecordingService 创建录制服务
func NewRecordingService(
	recordingRepo *repository.RecordingRepository,
	deviceRepo *repository.DeviceRepository,
	storage RecordingStorage,
) *RecordingService {
	return &RecordingService{
		recordingRepo: recordingRepo,
		deviceRepo:    deviceRepo,
		storage:       storage,
		recordings:    make(map[string]*activeRecording),
	}
}

// StartRecordingRequest 开始录制请求
type StartRecordingRequest struct {
	Format       string `json:"format"`   // mp4, webm
	Duration     int    `json:"duration"` // 录制时长（秒），0表示无限
	IncludeAudio bool   `json:"include_audio"`
}

// StartRecording 开始录制
func (s *RecordingService) StartRecording(ctx context.Context, deviceID, userID primitive.ObjectID, req *StartRecordingRequest) (*model.Recording, error) {
	// 检查设备
	device, err := s.deviceRepo.FindByIDAndUserID(ctx, deviceID, userID)
	if err != nil {
		return nil, apperrors.ErrDeviceNotFound
	}

	if device.Status != model.DeviceStatusRunning {
		return nil, apperrors.ErrDeviceNotRunning
	}

	// 检查是否已在录制
	s.mu.Lock()
	_, exists := s.recordings[deviceID.Hex()]
	s.mu.Unlock()

	if exists {
		return nil, apperrors.ErrDeviceBusy
	}

	// 创建录制记录
	recording := &model.Recording{
		DeviceID:  deviceID,
		UserID:    userID,
		StartTime: time.Now(),
		Status:    model.RecordingStatusRecording,
		Format:    req.Format,
	}

	if err := s.recordingRepo.Create(ctx, recording); err != nil {
		return nil, err
	}

	// 开始录制（实际实现需要与 Agent 通信）
	// 这里简化处理，实际应该通过 WebSocket 或其他方式获取视频流
	outputPath := filepath.Join("recordings", deviceID.Hex(), recording.ID.Hex()+"."+req.Format)

	activeRec := &activeRecording{
		DeviceID:    deviceID,
		RecordingID: recording.ID,
		StartTime:   time.Now(),
		OutputPath:  outputPath,
		Done:        make(chan struct{}),
	}

	s.mu.Lock()
	s.recordings[deviceID.Hex()] = activeRec
	s.mu.Unlock()

	// 如果有设置时长，启动定时器
	if req.Duration > 0 {
		go func() {
			<-time.After(time.Duration(req.Duration) * time.Second)
			s.stopRecordingInternal(ctx, deviceID, recording.ID)
		}()
	}

	return recording, nil
}

// StopRecording 停止录制
func (s *RecordingService) StopRecording(ctx context.Context, deviceID, userID primitive.ObjectID) error {
	// 检查设备
	_, err := s.deviceRepo.FindByIDAndUserID(ctx, deviceID, userID)
	if err != nil {
		return apperrors.ErrDeviceNotFound
	}

	s.mu.Lock()
	activeRec, exists := s.recordings[deviceID.Hex()]
	s.mu.Unlock()

	if !exists {
		return apperrors.ErrNotFound
	}

	return s.stopRecordingInternal(ctx, deviceID, activeRec.RecordingID)
}

// stopRecordingInternal 内部停止录制方法
func (s *RecordingService) stopRecordingInternal(ctx context.Context, deviceID, recordingID primitive.ObjectID) error {
	s.mu.Lock()
	activeRec, exists := s.recordings[deviceID.Hex()]
	if exists {
		delete(s.recordings, deviceID.Hex())
	}
	s.mu.Unlock()

	if !exists {
		return nil
	}

	// 更新录制状态
	recording, err := s.recordingRepo.FindByID(ctx, recordingID)
	if err != nil {
		return err
	}

	now := time.Now()
	recording.EndTime = &now
	recording.Status = model.RecordingStatusCompleted
	recording.Duration = int(now.Sub(recording.StartTime).Seconds())
	recording.FilePath = activeRec.OutputPath

	return s.recordingRepo.Update(ctx, recording)
}

// GetRecording 获取录制
func (s *RecordingService) GetRecording(ctx context.Context, id, userID primitive.ObjectID) (*model.Recording, error) {
	recording, err := s.recordingRepo.FindByID(ctx, id)
	if err != nil {
		return nil, apperrors.ErrNotFound
	}

	// 检查权限
	if recording.UserID != userID {
		return nil, apperrors.ErrPermissionDenied
	}

	return recording, nil
}

// ListRecordings 列出录制
func (s *RecordingService) ListRecordings(ctx context.Context, deviceID, userID primitive.ObjectID, page, pageSize int64) ([]*model.Recording, int64, error) {
	// 检查设备权限
	_, err := s.deviceRepo.FindByIDAndUserID(ctx, deviceID, userID)
	if err != nil {
		return nil, 0, apperrors.ErrDeviceNotFound
	}

	return s.recordingRepo.ListByDeviceID(ctx, deviceID, page, pageSize)
}

// DeleteRecording 删除录制
func (s *RecordingService) DeleteRecording(ctx context.Context, id, userID primitive.ObjectID) error {
	recording, err := s.recordingRepo.FindByID(ctx, id)
	if err != nil {
		return apperrors.ErrNotFound
	}

	// 检查权限
	if recording.UserID != userID {
		return apperrors.ErrPermissionDenied
	}

	// 删除文件
	if recording.FilePath != "" {
		if err := s.storage.DeleteRecording(ctx, recording.DeviceID.Hex(), filepath.Base(recording.FilePath)); err != nil {
			// 忽略错误
		}
	}

	return s.recordingRepo.Delete(ctx, id)
}

// DownloadRecording 下载录制
func (s *RecordingService) DownloadRecording(ctx context.Context, id, userID primitive.ObjectID) ([]byte, string, error) {
	recording, err := s.GetRecording(ctx, id, userID)
	if err != nil {
		return nil, "", err
	}

	if recording.FilePath == "" {
		return nil, "", apperrors.ErrNotFound
	}

	// 从存储获取文件
	data, err := s.storage.GetRecording(ctx, recording.DeviceID.Hex(), filepath.Base(recording.FilePath))
	if err != nil {
		return nil, "", err
	}

	filename := filepath.Base(recording.FilePath)
	return data, filename, nil
}
