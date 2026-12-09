package service

import (
	"context"
	"github.com/google/uuid"
)

// Invoked only after the parent has been authorized and locked, in its transaction.
type PostAssets interface {
	ReplacePostAssets(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID) error
	CountPostAssets(context.Context, uuid.UUID) (int64, error)
	RemovePostAssets(context.Context, uuid.UUID) error
}
