package repository

import (
	"context"

	"github.com/cloudphone/api-gateway/internal/model"
	"github.com/cloudphone/api-gateway/pkg/database"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type FileLibraryRepository interface {
	Create(ctx context.Context, item *model.FileLibraryItem) error
	FindByID(ctx context.Context, id primitive.ObjectID) (*model.FileLibraryItem, error)
	List(ctx context.Context, filter bson.M, page, pageSize int64) ([]*model.FileLibraryItem, int64, error)
	Delete(ctx context.Context, id primitive.ObjectID) error
	UpdateCategory(ctx context.Context, id primitive.ObjectID, category string) error
	UpdateFileType(ctx context.Context, id primitive.ObjectID, fileType string) error
	ListAll(ctx context.Context, filter bson.M, page, pageSize int64) ([]*model.FileLibraryItem, int64, error)
}

type fileLibraryRepository struct {
	collection *mongo.Collection
}

func NewFileLibraryRepository(db *database.MongoDB) FileLibraryRepository {
	return &fileLibraryRepository{
		collection: db.Database.Collection("file_library"),
	}
}

func (r *fileLibraryRepository) Create(ctx context.Context, item *model.FileLibraryItem) error {
	if item.ID.IsZero() {
		item.ID = primitive.NewObjectID()
	}
	item.CreatedAt = primitive.NewDateTimeFromTime(primitive.NewObjectID().Timestamp())

	_, err := r.collection.InsertOne(ctx, item)
	return err
}

func (r *fileLibraryRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.FileLibraryItem, error) {
	var item model.FileLibraryItem
	err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(&item)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *fileLibraryRepository) List(ctx context.Context, filter bson.M, page, pageSize int64) ([]*model.FileLibraryItem, int64, error) {
	total, err := r.collection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	opts := options.Find().
		SetSort(bson.D{{Key: "created_at", Value: -1}}).
		SetSkip((page - 1) * pageSize).
		SetLimit(pageSize)

	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)

	var items []*model.FileLibraryItem
	for cursor.Next(ctx) {
		var item model.FileLibraryItem
		if err := cursor.Decode(&item); err != nil {
			continue
		}
		items = append(items, &item)
	}

	return items, total, nil
}

func (r *fileLibraryRepository) Delete(ctx context.Context, id primitive.ObjectID) error {
	result, err := r.collection.DeleteOne(ctx, bson.M{"_id": id})
	return checkDeleteResult(result, err)
}

func (r *fileLibraryRepository) UpdateCategory(ctx context.Context, id primitive.ObjectID, category string) error {
	_, err := r.collection.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": bson.M{"category": category}})
	return err
}

func (r *fileLibraryRepository) UpdateFileType(ctx context.Context, id primitive.ObjectID, fileType string) error {
	_, err := r.collection.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": bson.M{"file_type": fileType}})
	return err
}

func (r *fileLibraryRepository) ListAll(ctx context.Context, filter bson.M, page, pageSize int64) ([]*model.FileLibraryItem, int64, error) {
	total, err := r.collection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	opts := options.Find().
		SetSort(bson.D{{Key: "created_at", Value: -1}}).
		SetSkip((page - 1) * pageSize).
		SetLimit(pageSize)

	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)

	var items []*model.FileLibraryItem
	for cursor.Next(ctx) {
		var item model.FileLibraryItem
		if err := cursor.Decode(&item); err != nil {
			continue
		}
		items = append(items, &item)
	}

	return items, total, nil
}
