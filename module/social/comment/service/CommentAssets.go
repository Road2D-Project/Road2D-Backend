package service

import (
	"context"
	"github.com/google/uuid"
)

// The owning Post and Comment are authorized/locked before these operations.
type CommentAssets interface {
	ReplaceCommentAssets(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID) error
	RemoveCommentAssets(context.Context, uuid.UUID) error
}
