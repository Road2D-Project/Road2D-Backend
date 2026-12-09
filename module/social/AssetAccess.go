package social

import (
	assetService "Road-To-Destination-BE/module/asset/service"
	"Road-To-Destination-BE/module/social/internal/persistence"
	postModel "Road-To-Destination-BE/module/social/post/model"
	"context"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// AssetReadAuthorizer is Social's public policy facade. Client reference IDs and
// upload prefixes never grant access; only a committed attachment relation does.
type AssetReadAuthorizer struct{ db *gorm.DB }

func NewAssetReadAuthorizer(db *gorm.DB) *AssetReadAuthorizer { return &AssetReadAuthorizer{db} }
func (a *AssetReadAuthorizer) AuthorizeAttachmentRead(ctx context.Context, viewer, asset uuid.UUID) error {
	var count int64
	err := persistence.VisiblePosts(a.db.WithContext(ctx).Model(&postModel.Post{}), viewer).
		Joins("JOIN post_assets ON post_assets.post_id = posts.id").Where("post_assets.asset_id = ?", asset).Count(&count).Error
	if err != nil {
		return err
	}
	if count == 1 {
		return nil
	}
	err = persistence.VisiblePosts(a.db.WithContext(ctx).Model(&postModel.Post{}), viewer).
		Joins("JOIN post_comments ON post_comments.post_id = posts.id").
		Joins("JOIN comment_assets ON comment_assets.comment_id = post_comments.id").
		Where("comment_assets.asset_id = ? AND post_comments.deleted_at IS NULL AND post_comments.author_id IS NOT NULL", asset).Count(&count).Error
	if err != nil {
		return err
	}
	if count != 1 {
		return assetService.ErrAssetNotFound
	}
	return nil
}
