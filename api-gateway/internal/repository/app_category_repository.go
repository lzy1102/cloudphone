package repository

import (
	"context"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/pkg/database"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type AppCategoryRepository interface {
	List(ctx context.Context) ([]*model.AppCategory, error)
	Upsert(ctx context.Context, cat *model.AppCategory) error
}

type appCategoryRepository struct {
	collection *mongo.Collection
}

func NewAppCategoryRepository(db *database.MongoDB) AppCategoryRepository {
	return &appCategoryRepository{
		collection: db.Database.Collection("app_categories"),
	}
}

func (r *appCategoryRepository) List(ctx context.Context) ([]*model.AppCategory, error) {
	opts := options.Find().SetSort(bson.D{{Key: "sort", Value: 1}})
	cursor, err := r.collection.Find(ctx, bson.M{}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var items []*model.AppCategory
	for cursor.Next(ctx) {
		var item model.AppCategory
		if err := cursor.Decode(&item); err != nil {
			continue
		}
		items = append(items, &item)
	}
	return items, nil
}

func (r *appCategoryRepository) Upsert(ctx context.Context, cat *model.AppCategory) error {
	filter := bson.M{"_id": cat.ID}
	update := bson.M{"$set": cat}
	_, err := r.collection.UpdateOne(ctx, filter, update)
	if err != nil {
		_, err = r.collection.InsertOne(ctx, cat)
	}
	return err
}
