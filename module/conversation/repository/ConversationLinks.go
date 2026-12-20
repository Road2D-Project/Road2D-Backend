package repository

import (
	"context"
	"database/sql"
	"time"

	"Road-To-Destination-BE/module/conversation/model"
	"Road-To-Destination-BE/module/conversation/model/response"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func (r *ConversationRepository) ListConversationLinks(ctx context.Context, actor, conversation uuid.UUID, beforeSeq *int64, limit int) ([]response.ConversationLink, error) {
	if r.db == nil {
		return nil, ErrUnavailable
	}
	result := []response.ConversationLink{}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var allowed bool
		if err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM conversations c JOIN trip_members tm
			ON tm.trip_id=c.trip_id WHERE c.id=? AND tm.user_id=? AND tm.status='active')`, conversation, actor).Scan(&allowed).Error; err != nil {
			return err
		}
		if !allowed {
			return ErrConversationNotFound
		}
		query := tx.Table("messages m").
			Select("m.id AS message_id, m.seq AS message_seq, m.text, m.sender_id, u.username AS sender_username, m.created_at AS created_time, m.edited_at").
			Joins("LEFT JOIN users u ON u.id=m.sender_id").
			Where("m.conversation_id=? AND m.deleted_at IS NULL AND m.kind IN ('text','media')", conversation).
			Where("m.text ~* ?", model.MessageLinkPattern)
		if beforeSeq != nil {
			query = query.Where("m.seq < ?", *beforeSeq)
		}
		var rows []struct {
			MessageID      uuid.UUID
			MessageSeq     int64
			Text           string
			SenderID       *uuid.UUID
			SenderUsername *string
			CreatedTime    time.Time
			EditedAt       *time.Time
		}
		if err := query.Order("m.seq DESC").Limit(limit + 1).Scan(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			result = append(result, response.ConversationLink{
				MessageID: row.MessageID, MessageSeq: row.MessageSeq, Text: row.Text,
				URLs: model.ExtractMessageLinks(row.Text), SenderID: row.SenderID,
				SenderUsername: row.SenderUsername, CreatedTime: row.CreatedTime, EditedAt: row.EditedAt,
			})
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return result, err
}
