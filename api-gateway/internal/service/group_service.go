package service

import (
	"context"
	"fmt"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/internal/repository"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type GroupService struct {
	deviceRepo *repository.DeviceRepository
}

func NewGroupService(deviceRepo *repository.DeviceRepository) *GroupService {
	return &GroupService{deviceRepo: deviceRepo}
}

func (s *GroupService) ListGroups(ctx context.Context, userID primitive.ObjectID) ([]*model.DeviceGroup, error) {
	return s.deviceRepo.FindGroupsByUserID(ctx, userID)
}

func (s *GroupService) GetGroupTree(ctx context.Context, userID primitive.ObjectID) ([]*model.DeviceGroup, error) {
	return s.deviceRepo.FindGroupsByUserID(ctx, userID)
}

func (s *GroupService) CreateGroup(ctx context.Context, userID primitive.ObjectID, name string, parentID primitive.ObjectID) (*model.DeviceGroup, error) {
	group := &model.DeviceGroup{
		Name:     name,
		UserID:   userID,
		ParentID: parentID,
	}
	if err := s.deviceRepo.CreateGroup(ctx, group); err != nil {
		return nil, err
	}
	return group, nil
}

func (s *GroupService) GetGroup(ctx context.Context, id primitive.ObjectID) (*model.DeviceGroup, error) {
	return s.deviceRepo.FindGroupByID(ctx, id)
}

func (s *GroupService) UpdateGroup(ctx context.Context, id primitive.ObjectID, name string) error {
	group, err := s.deviceRepo.FindGroupByID(ctx, id)
	if err != nil {
		return err
	}
	if group == nil {
		return fmt.Errorf("group not found")
	}
	group.Name = name
	return s.deviceRepo.UpdateGroup(ctx, group)
}

func (s *GroupService) DeleteGroup(ctx context.Context, id primitive.ObjectID) error {
	return s.deviceRepo.DeleteGroup(ctx, id)
}

func (s *GroupService) MoveGroup(ctx context.Context, id, parentID primitive.ObjectID) error {
	group, err := s.deviceRepo.FindGroupByID(ctx, id)
	if err != nil {
		return err
	}
	if group == nil {
		return fmt.Errorf("group not found")
	}
	group.ParentID = parentID
	return s.deviceRepo.UpdateGroup(ctx, group)
}

func (s *GroupService) GetGroupDevices(ctx context.Context, id primitive.ObjectID) ([]*model.Device, error) {
	return s.deviceRepo.FindByGroupID(ctx, id)
}

func (s *GroupService) BatchMoveToGroup(ctx context.Context, userID primitive.ObjectID, deviceIDs []primitive.ObjectID, groupID primitive.ObjectID) error {
	for _, deviceID := range deviceIDs {
		if err := s.deviceRepo.MoveToGroup(ctx, deviceID, groupID); err != nil {
			return err
		}
	}
	return nil
}
