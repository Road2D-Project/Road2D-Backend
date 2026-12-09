package access

import (
	assetService "Road-To-Destination-BE/module/asset/service"
	"context"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type AssetAuthorizer struct{ db *gorm.DB }

func NewAssetAuthorizer(db *gorm.DB) *AssetAuthorizer { return &AssetAuthorizer{db} }
func (a *AssetAuthorizer) AuthorizeMessageUpload(ctx context.Context, actor, conversation uuid.UUID) error {
	var count int64
	err := a.db.WithContext(ctx).Table("conversations c").Joins("JOIN trip_members tm ON tm.trip_id=c.trip_id").Where("c.id=? AND tm.user_id=? AND tm.status='active'", conversation, actor).Count(&count).Error
	if err != nil {
		return err
	}
	if count != 1 {
		return assetService.ErrAssetNotFound
	}
	return nil
}
func (a *AssetAuthorizer) AuthorizeAttachmentRead(ctx context.Context, viewer, asset uuid.UUID) error {
	var count int64
	err := a.db.WithContext(ctx).Table("message_attachments a").Joins("JOIN messages m ON m.id=a.message_id").Joins("JOIN conversations c ON c.id=m.conversation_id").Joins("JOIN trip_members tm ON tm.trip_id=c.trip_id").Where("a.asset_id=? AND m.deleted_at IS NULL AND tm.user_id=? AND tm.status='active'", asset, viewer).Count(&count).Error
	if err != nil {
		return err
	}
	if count != 1 {
		return assetService.ErrAssetNotFound
	}
	return nil
}
