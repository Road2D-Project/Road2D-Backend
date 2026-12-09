package repository

import (
	"Road-To-Destination-BE/module/social/internal/persistence"
	"Road-To-Destination-BE/module/social/post/model/response"
	"context"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type ContentAssetStore = persistence.ContentAssetStore
type PostAssetsFactory func(*gorm.DB) ContentAssetStore
type PostAssets struct {
	attachments *persistence.ContentAttachments
	db          *gorm.DB
	media       ContentAssetStore
}

func NewPostAssets(db *gorm.DB, media ContentAssetStore) *PostAssets {
	return &PostAssets{persistence.NewContentAttachments(db, media, persistence.PostAttachments), db, media}
}
func (a *PostAssets) CountPostAssets(ctx context.Context, post uuid.UUID) (int64, error) {
	return a.attachments.CountAttachments(ctx, post)
}
func (a *PostAssets) ReplacePostAssets(ctx context.Context, actor, post uuid.UUID, ids []uuid.UUID) error {
	return a.attachments.ReplaceAttachments(ctx, actor, post, ids)
}
func (a *PostAssets) RemovePostAssets(ctx context.Context, post uuid.UUID) error {
	if err := a.attachments.ReplaceAttachments(ctx, uuid.Nil, post, nil); err != nil {
		return err
	}
	// All Comment mutations lock this Post first, so its lock serializes this sweep.
	var comments []uuid.UUID
	if err := a.db.WithContext(ctx).Table("post_comments").Where("post_id = ?", post).Order("id").Pluck("id", &comments).Error; err != nil {
		return err
	}
	attachments := persistence.NewContentAttachments(a.db, a.media, persistence.CommentAttachments)
	for _, comment := range comments {
		if err := attachments.ReplaceAttachments(ctx, uuid.Nil, comment, nil); err != nil {
			return err
		}
	}
	return nil
}
func (a *PostAssets) ListPostAssets(ctx context.Context, posts []uuid.UUID) (map[uuid.UUID][]response.PostAssetResponse, error) {
	return a.attachments.ListAttachments(ctx, posts)
}
