package model

import "go.mongodb.org/mongo-driver/bson/primitive"

type FileLibraryItem struct {
	ID         primitive.ObjectID `json:"id" bson:"_id,omitempty"`
	UserID     primitive.ObjectID `json:"user_id" bson:"user_id"`
	FileName   string             `json:"file_name" bson:"file_name"`
	ObjectName string             `json:"object_name" bson:"object_name"`
	FileSize   int64              `json:"file_size" bson:"file_size"`
	BucketName string             `json:"bucket_name" bson:"bucket_name"`
	Category   string             `json:"category" bson:"category"`
	FileType   string             `json:"file_type" bson:"file_type"`
	CreatedAt  primitive.DateTime `json:"created_at" bson:"created_at"`
}
