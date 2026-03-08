package repository

import (
	"context"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/cloudphone/api-gateway/internal/model"
)

// AgentRepository Agent 仓库
type AgentRepository struct {
	collection *mongo.Collection
}

// NewAgentRepository 创建 Agent 仓库
func NewAgentRepository(db *mongo.Database) *AgentRepository {
	return &AgentRepository{
		collection: db.Collection("agents"),
	}
}

// Collection 获取集合
func (r *AgentRepository) Collection() *mongo.Collection {
	return r.collection
}

// FindByAgentID 根据 AgentID 查找
func (r *AgentRepository) FindByAgentID(ctx context.Context, agentID string) (*model.Agent, error) {
	var agent model.Agent
	filter := bson.M{"agent_id": agentID}
	err := r.collection.FindOne(ctx, filter).Decode(&agent)
	if err != nil {
		return nil, err
	}
	return &agent, nil
}

// FindAll 查找所有 Agent
func (r *AgentRepository) FindAll(ctx context.Context, filter bson.M) ([]*model.Agent, error) {
	cursor, err := r.collection.Find(ctx, filter)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var agents []*model.Agent
	for cursor.Next(ctx) {
		var agent model.Agent
		if err := cursor.Decode(&agent); err != nil {
			continue
		}
		agents = append(agents, &agent)
	}

	return agents, nil
}

// FindLeastLoaded 查找负载最低的在线 Agent
func (r *AgentRepository) FindLeastLoaded(ctx context.Context) (*model.Agent, error) {
	filter := bson.M{
		"status": "online",
	}
	opts := options.FindOne().
		SetSort(bson.D{
			{Key: "device_count", Value: 1},
			{Key: "last_heartbeat", Value: -1},
		})

	var agent model.Agent
	err := r.collection.FindOne(ctx, filter, opts).Decode(&agent)
	if err != nil {
		return nil, err
	}
	return &agent, nil
}

// FindLeastLoadedWithLabels 根据标签查找负载最低的 Agent
func (r *AgentRepository) FindLeastLoadedWithLabels(ctx context.Context, labels map[string]string) (*model.Agent, error) {
	filter := bson.M{
		"status": "online",
	}

	// 添加标签过滤
	for k, v := range labels {
		filter["labels."+k] = v
	}

	opts := options.FindOne().
		SetSort(bson.D{
			{Key: "device_count", Value: 1},
			{Key: "last_heartbeat", Value: -1},
		})

	var agent model.Agent
	err := r.collection.FindOne(ctx, filter, opts).Decode(&agent)
	if err != nil {
		return nil, err
	}
	return &agent, nil
}

// CreateIndexes 创建索引
func (r *AgentRepository) CreateIndexes(ctx context.Context) error {
	indexes := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "agent_id", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{{Key: "status", Value: 1}},
		},
		{
			Keys: bson.D{{Key: "last_heartbeat", Value: 1}},
		},
		{
			Keys: bson.D{{Key: "device_count", Value: 1}},
		},
	}

	_, err := r.collection.Indexes().CreateMany(ctx, indexes)
	return err
}
