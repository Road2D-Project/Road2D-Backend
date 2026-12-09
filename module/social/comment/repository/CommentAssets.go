package repository

import (
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/module/social/internal/persistence"
	"context"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type CommentAssetsFactory func(*gorm.DB) persistence.ContentAssetStore
type CommentAssets struct {
	attachments *persistence.ContentAttachments
}

func NewCommentAssets(db *gorm.DB, media persistence.ContentAssetStore) *CommentAssets {
	return &CommentAssets{persistence.NewContentAttachments(db, media, persistence.CommentAttachments)}
}
func (a *CommentAssets) ReplaceCommentAssets(ctx context.Context, actor, comment uuid.UUID, ids []uuid.UUID) error {
	return a.attachments.ReplaceAttachments(ctx, actor, comment, ids)
}
func (a *CommentAssets) RemoveCommentAssets(ctx context.Context, comment uuid.UUID) error {
	return a.attachments.ReplaceAttachments(ctx, uuid.Nil, comment, nil)
}
func (a *CommentAssets) ListCommentAssets(ctx context.Context, comments []uuid.UUID) (map[uuid.UUID][]common.MediaAssetView, error) {
	return a.attachments.ListAttachments(ctx, comments)
}
