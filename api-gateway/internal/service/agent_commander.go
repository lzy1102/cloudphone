package service

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type AgentCommanderImpl struct {
	agentMgr   AgentManagerInterface
	deviceRepo DeviceRepositoryInterface
}

func NewAgentCommander(agentMgr AgentManagerInterface, deviceRepo DeviceRepositoryInterface) *AgentCommanderImpl {
	return &AgentCommanderImpl{
		agentMgr:   agentMgr,
		deviceRepo: deviceRepo,
	}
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
