package service

import (
	"Road-To-Destination-BE/module/conversation/model/response"
	"context"
	"github.com/google/uuid"
)

type MessageAssets interface {
	ClaimMessageAssets(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, []uuid.UUID) error
	RemoveMessageAssets(context.Context, uuid.UUID) error
	ReadMessageAssets(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID) (map[uuid.UUID][]response.MessageAsset, error)
}

func (s *ConversationService) WithMessageAssets(reader MessageAssets) *ConversationService {
	s.messageAssets = reader
	return s
}
