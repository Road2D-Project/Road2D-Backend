package repository

import (
	"Road-To-Destination-BE/module/conversation/model"
	"Road-To-Destination-BE/module/conversation/model/response"
	"context"
	"database/sql"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type MessageMediaStore interface {
	ClaimMedia(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID) error
	RetireMedia(context.Context, []uuid.UUID) error
	ReadMedia(context.Context, []uuid.UUID) (map[uuid.UUID]response.MessageAsset, error)
}
type MessageMediaFactory func(*gorm.DB) MessageMediaStore
type MessageAssetRepository struct {
	db       *gorm.DB
	newMedia MessageMediaFactory
}

func NewMessageAssetRepository(db *gorm.DB, factory MessageMediaFactory) *MessageAssetRepository {
	return &MessageAssetRepository{db, factory}
}
func (r *MessageAssetRepository) ClaimMessageAssets(ctx context.Context, actor, conversation, message uuid.UUID, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	if err := r.newMedia(r.db).ClaimMedia(ctx, actor, conversation, ids); err != nil {
		return err
	}
	rows := make([]model.MessageAttachment, 0, len(ids))
	for i, id := range ids {
		rows = append(rows, model.MessageAttachment{MessageID: message, AssetID: id, Position: i})
	}
	return r.db.WithContext(ctx).Omit("Message", "Asset").Create(&rows).Error
}
func (r *MessageAssetRepository) RemoveMessageAssets(ctx context.Context, message uuid.UUID) error {
	var ids []uuid.UUID
	if err := r.db.WithContext(ctx).Model(&model.MessageAttachment{}).Where("message_id = ?", message).Pluck("asset_id", &ids).Error; err != nil {
		return err
	}
	if err := r.newMedia(r.db).RetireMedia(ctx, ids); err != nil {
		return err
	}
	return r.db.WithContext(ctx).Where("message_id = ?", message).Delete(&model.MessageAttachment{}).Error
}
func (r *MessageAssetRepository) ReadMessageAssets(ctx context.Context, actor, conversation uuid.UUID, messages []uuid.UUID) (map[uuid.UUID][]response.MessageAsset, error) {
	result := map[uuid.UUID][]response.MessageAsset{}
	if len(messages) == 0 {
		return result, nil
	}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var allowed bool
		if err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM conversations c JOIN trip_members tm ON tm.trip_id=c.trip_id WHERE c.id=? AND tm.user_id=? AND tm.status='active')`, conversation, actor).Scan(&allowed).Error; err != nil {
			return err
		}
		if !allowed {
			return ErrConversationNotFound
		}
		var rows []model.MessageAttachment
		if err := tx.Table("message_attachments a").Select("a.*").Joins("JOIN messages m ON m.id=a.message_id").Where("m.conversation_id = ? AND m.deleted_at IS NULL AND m.id IN ?", conversation, messages).Order("a.message_id, a.position").Scan(&rows).Error; err != nil {
			return err
		}
		var ids []uuid.UUID
		for _, row := range rows {
			ids = append(ids, row.AssetID)
		}
		media, err := r.newMedia(tx).ReadMedia(ctx, ids)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if view, ok := media[row.AssetID]; ok {
				view.Position = row.Position
				result[row.MessageID] = append(result[row.MessageID], view)
			}
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return result, err
}
