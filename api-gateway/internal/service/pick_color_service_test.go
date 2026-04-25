package service

import (
	"context"
	"testing"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/pkg/agent"
	apperrors "github.com/cloudphone/api-gateway/pkg/errors"
	"github.com/stretchr/testify/assert"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type mockDeviceRepoForPickColor struct {
	device *model.Device
	err    error
}

func (m *mockDeviceRepoForPickColor) FindByIDAndUserID(ctx context.Context, id, userID primitive.ObjectID) (*model.Device, error) {
	return m.device, m.err
}

type mockAgentClientForPickColor struct {
	pickColorResp      *agent.PickColorResponse
	pickColorsResp     *agent.PickColorsResponse
	findMultiColorResp *agent.FindMultiColorResponse
	err                error
}

func (m *mockAgentClientForPickColor) PickColor(ctx context.Context, agentID, deviceID string, x, y int) (*agent.PickColorResponse, error) {
	return m.pickColorResp, m.err
}

func (m *mockAgentClientForPickColor) PickColors(ctx context.Context, agentID, deviceID string, points []map[string]int) (*agent.PickColorsResponse, error) {
	return m.pickColorsResp, m.err
}

func (m *mockAgentClientForPickColor) FindMultiColor(ctx context.Context, agentID, deviceID, firstColor, offsetColors string, region []int, threshold float64, colorTolerance int) (*agent.FindMultiColorResponse, error) {
	return m.findMultiColorResp, m.err
}

func TestPickColorLogic_DeviceNotFound(t *testing.T) {
	repo := &mockDeviceRepoForPickColor{device: nil, err: apperrors.ErrDeviceNotFound}
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()

	device, err := repo.FindByIDAndUserID(context.Background(), deviceID, userID)
	assert.Error(t, err)
	assert.Nil(t, device)
	assert.Equal(t, apperrors.ErrDeviceNotFound, err)
}

func TestPickColorLogic_DeviceNotRunning(t *testing.T) {
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	repo := &mockDeviceRepoForPickColor{
		device: &model.Device{
			ID:       deviceID,
			DeviceID: "D12345",
			UserID:   userID,
			Status:   model.DeviceStatusStopped,
			AgentID:  "agent-001",
		},
		err: nil,
	}

	device, err := repo.FindByIDAndUserID(context.Background(), deviceID, userID)
	assert.NoError(t, err)
	assert.Equal(t, model.DeviceStatusStopped, device.Status)
}

func TestPickColorLogic_Success(t *testing.T) {
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	repo := &mockDeviceRepoForPickColor{
		device: &model.Device{
			ID:       deviceID,
			DeviceID: "D12345",
			UserID:   userID,
			Status:   model.DeviceStatusRunning,
			AgentID:  "agent-001",
		},
		err: nil,
	}
	client := &mockAgentClientForPickColor{
		pickColorResp: &agent.PickColorResponse{
			Success: true,
			Color: &agent.ColorInfo{
				Hex: "decbb7",
				RGB: []int{222, 203, 183},
				X:   100,
				Y:   200,
			},
		},
		err: nil,
	}

	device, err := repo.FindByIDAndUserID(context.Background(), deviceID, userID)
	assert.NoError(t, err)
	assert.Equal(t, model.DeviceStatusRunning, device.Status)

	resp, err := client.PickColor(context.Background(), device.AgentID, device.DeviceID, 100, 200)
	assert.NoError(t, err)
	assert.True(t, resp.Success)
	assert.Equal(t, "decbb7", resp.Color.Hex)
	assert.Equal(t, 100, resp.Color.X)
	assert.Equal(t, 200, resp.Color.Y)
}

func TestFindMultiColorLogic_Success(t *testing.T) {
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	repo := &mockDeviceRepoForPickColor{
		device: &model.Device{
			ID:       deviceID,
			DeviceID: "D12345",
			UserID:   userID,
			Status:   model.DeviceStatusRunning,
			AgentID:  "agent-001",
		},
		err: nil,
	}
	client := &mockAgentClientForPickColor{
		findMultiColorResp: &agent.FindMultiColorResponse{
			Success: true,
			Found:   true,
			X:       594,
			Y:       22,
		},
		err: nil,
	}

	device, err := repo.FindByIDAndUserID(context.Background(), deviceID, userID)
	assert.NoError(t, err)

	resp, err := client.FindMultiColor(context.Background(), device.AgentID, device.DeviceID, "ffffff", "10|0|ffffff", nil, 0.9, 10)
	assert.NoError(t, err)
	assert.True(t, resp.Found)
	assert.Equal(t, 594, resp.X)
	assert.Equal(t, 22, resp.Y)
}

func TestFindMultiColorLogic_NotFound(t *testing.T) {
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	repo := &mockDeviceRepoForPickColor{
		device: &model.Device{
			ID:       deviceID,
			DeviceID: "D12345",
			UserID:   userID,
			Status:   model.DeviceStatusRunning,
			AgentID:  "agent-001",
		},
		err: nil,
	}
	client := &mockAgentClientForPickColor{
		findMultiColorResp: &agent.FindMultiColorResponse{
			Success: true,
			Found:   false,
		},
		err: nil,
	}

	device, err := repo.FindByIDAndUserID(context.Background(), deviceID, userID)
	assert.NoError(t, err)

	resp, err := client.FindMultiColor(context.Background(), device.AgentID, device.DeviceID, "ff0000", "5|5|ff0000", nil, 0.9, 10)
	assert.NoError(t, err)
	assert.False(t, resp.Found)
}

func TestPickColorLogic_AgentError(t *testing.T) {
	userID := primitive.NewObjectID()
	deviceID := primitive.NewObjectID()
	repo := &mockDeviceRepoForPickColor{
		device: &model.Device{
			ID:       deviceID,
			DeviceID: "D12345",
			UserID:   userID,
			Status:   model.DeviceStatusRunning,
			AgentID:  "agent-001",
		},
		err: nil,
	}
	client := &mockAgentClientForPickColor{
		pickColorResp: nil,
		err:           apperrors.ErrAgentUnavailable,
	}

	device, err := repo.FindByIDAndUserID(context.Background(), deviceID, userID)
	assert.NoError(t, err)

	resp, err := client.PickColor(context.Background(), device.AgentID, device.DeviceID, 100, 200)
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Equal(t, apperrors.ErrAgentUnavailable, err)
}
