package service

import (
	"context"
	"fmt"

	"github.com/cloudphone/api-gateway/internal/repository"
	"github.com/cloudphone/api-gateway/pkg/agent"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type AgentCommanderImpl struct {
	agentMgr   *agent.Manager
	deviceRepo *repository.DeviceRepository
}

func NewAgentCommander(agentMgr *agent.Manager, deviceRepo *repository.DeviceRepository) *AgentCommanderImpl {
	return &AgentCommanderImpl{
		agentMgr:   agentMgr,
		deviceRepo: deviceRepo,
	}
}

func (a *AgentCommanderImpl) SendAutomationCommand(ctx context.Context, agentID, deviceID string, command string, payload interface{}) (interface{}, error) {
	if a.agentMgr == nil {
		return nil, fmt.Errorf("agent manager not available")
	}

	client := a.agentMgr.Client()
	if client == nil {
		return nil, fmt.Errorf("agent client not available")
	}

	var resp map[string]interface{}
	err := client.SendCommand(ctx, agentID, command, payload, &resp)
	if err != nil {
		return nil, fmt.Errorf("failed to send automation command: %w", err)
	}

	if success, ok := resp["success"].(bool); !ok || !success {
		errMsg := "unknown error"
		if e, ok := resp["error"].(string); ok {
			errMsg = e
		}
		return nil, fmt.Errorf("agent returned error: %s", errMsg)
	}

	return resp, nil
}

func (a *AgentCommanderImpl) GetDeviceAgentID(ctx context.Context, deviceID primitive.ObjectID) (string, error) {
	if a.deviceRepo == nil {
		return "", fmt.Errorf("device repository not available")
	}

	device, err := a.deviceRepo.FindByID(ctx, deviceID)
	if err != nil {
		return "", fmt.Errorf("failed to find device: %w", err)
	}
	if device == nil {
		return "", fmt.Errorf("device not found")
	}

	return device.AgentID, nil
}
