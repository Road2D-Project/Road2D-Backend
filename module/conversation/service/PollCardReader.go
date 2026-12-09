package service

import (
	"Road-To-Destination-BE/module/conversation/model/response"
	"context"
	"github.com/google/uuid"
)

type PollCardReader interface {
	ReadPollCards(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID) (map[uuid.UUID]response.PollCard, error)
}

func (s *ConversationService) WithPollCards(reader PollCardReader) *ConversationService {
	s.pollCards = reader
	return s
}
