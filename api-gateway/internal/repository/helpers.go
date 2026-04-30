package repository

import (
	"github.com/cloudphone/api-gateway/pkg/errors"
	"go.mongodb.org/mongo-driver/mongo"
)

func checkUpdateResult(result *mongo.UpdateResult, err error) error {
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return errors.ErrNotFound
	}
	return nil
}

func checkDeleteResult(result *mongo.DeleteResult, err error) error {
	if err != nil {
		return err
	}
	if result.DeletedCount == 0 {
		return errors.ErrNotFound
	}
	return nil
}
