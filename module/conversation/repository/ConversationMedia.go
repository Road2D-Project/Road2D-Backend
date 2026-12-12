package repository

import (
	"context"
	"database/sql"
	"time"

	"Road-To-Destination-BE/module/conversation/model/request"
	"Road-To-Destination-BE/module/conversation/model/response"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type MediaCursor struct {
	MessageSeq int64 `json:"messageSeq"`
	Position   int   `json:"position"`
}

// ListConversationMedia selects attachments before signing, in the same authorized snapshot.
func (r *MessageAssetRepository) ListConversationMedia(ctx context.Context, actor, conversation uuid.UUID, query request.ListConversationMediaRequest, cursor *MediaCursor) ([]response.ConversationMedia, error) {
	if r.db == nil || r.newMedia == nil {
		return nil, ErrUnavailable
	}
	result := []response.ConversationMedia{}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var allowed bool
		if err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM conversations c JOIN trip_members tm
			ON tm.trip_id=c.trip_id WHERE c.id=? AND tm.user_id=? AND tm.status='active')`, conversation, actor).Scan(&allowed).Error; err != nil {
			return err
		}
		if !allowed {
			return ErrConversationNotFound
		}
		var rows []struct {
			AssetID, MessageID uuid.UUID
			MessageSeq         int64
			Position           int
			SenderID           *uuid.UUID
			SenderUsername     *string
			CreatedTime        time.Time
		}
		// Asset fields here are a read projection only; Asset still owns signing and lifecycle.
		selection := tx.Table("message_attachments a").
			Select("a.asset_id, a.message_id, a.position, m.seq AS message_seq, m.sender_id, u.username AS sender_username, m.created_at AS created_time").
			Joins("JOIN messages m ON m.id=a.message_id").
			Joins("JOIN media_asset asset ON asset.id=a.asset_id").
			Joins("LEFT JOIN users u ON u.id=m.sender_id").
			Where("m.conversation_id=? AND m.deleted_at IS NULL AND m.kind='media'", conversation).
			Where("asset.status='READY' AND asset.claimed_at IS NOT NULL AND asset.object_path <> ''")
		switch query.Type {
		case "image":
			selection = selection.Where("asset.content_type LIKE 'image/%'")
		case "video":
			selection = selection.Where("asset.content_type LIKE 'video/%'")
		default:
			selection = selection.Where("(asset.content_type LIKE 'image/%' OR asset.content_type LIKE 'video/%')")
		}
		if query.SenderID != nil {
			selection = selection.Where("m.sender_id=?", *query.SenderID)
		}
		if cursor != nil {
			selection = selection.Where("(m.seq < ? OR (m.seq = ? AND a.position > ?))", cursor.MessageSeq, cursor.MessageSeq, cursor.Position)
		}
		if err := selection.Order("m.seq DESC, a.position ASC").Limit(query.Limit + 1).Scan(&rows).Error; err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.AssetID)
		}
		media, err := r.newMedia(tx).ReadMedia(ctx, ids)
		if err != nil {
			return err
		}
		for _, row := range rows {
			asset, ok := media[row.AssetID]
			if !ok {
				return ErrUnavailable
			}
			asset.Position = row.Position
			result = append(result, response.ConversationMedia{MessageAsset: asset, MessageID: row.MessageID,
				MessageSeq: row.MessageSeq, SenderID: row.SenderID, SenderUsername: row.SenderUsername, CreatedTime: row.CreatedTime})
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return result, err
}
