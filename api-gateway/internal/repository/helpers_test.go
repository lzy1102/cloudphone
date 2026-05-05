package repository

import (
	"testing"

	"github.com/cloudphone/api-gateway/pkg/errors"
	"go.mongodb.org/mongo-driver/mongo"
)

func TestCheckUpdateResult(t *testing.T) {
	t.Run("error returned", func(t *testing.T) {
		err := checkUpdateResult(nil, mongo.ErrNoDocuments)
		if err != mongo.ErrNoDocuments {
			t.Errorf("expected mongo.ErrNoDocuments, got %v", err)
		}
	})

	t.Run("matched count > 0", func(t *testing.T) {
		result := &mongo.UpdateResult{MatchedCount: 1}
		err := checkUpdateResult(result, nil)
		if err != nil {
			t.Errorf("expected nil, got %v", err)
		}
	})

	t.Run("matched count = 0", func(t *testing.T) {
		result := &mongo.UpdateResult{MatchedCount: 0}
		err := checkUpdateResult(result, nil)
		if err != errors.ErrNotFound {
			t.Errorf("expected ErrNotFound, got %v", err)
		}
	})
}

func TestCheckDeleteResult(t *testing.T) {
	t.Run("error returned", func(t *testing.T) {
		err := checkDeleteResult(nil, mongo.ErrNoDocuments)
		if err != mongo.ErrNoDocuments {
			t.Errorf("expected mongo.ErrNoDocuments, got %v", err)
		}
	})

	t.Run("deleted count > 0", func(t *testing.T) {
		result := &mongo.DeleteResult{DeletedCount: 1}
		err := checkDeleteResult(result, nil)
		if err != nil {
			t.Errorf("expected nil, got %v", err)
		}
	})

	t.Run("deleted count = 0", func(t *testing.T) {
		result := &mongo.DeleteResult{DeletedCount: 0}
		err := checkDeleteResult(result, nil)
		if err != errors.ErrNotFound {
			t.Errorf("expected ErrNotFound, got %v", err)
		}
	})
}
