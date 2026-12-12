package repository

import (
	"context"

	"Road-To-Destination-BE/module/conversation/model"
)

func (r *MutationRepository) SaveConversationInfo(ctx context.Context) error {
	return r.db.WithContext(ctx).Model(&model.Conversation{}).Where("id = ?", r.Conversation.ID).
		Updates(map[string]any{"name": r.Conversation.Name, "avt_url": r.Conversation.AvtURL}).Error
}
