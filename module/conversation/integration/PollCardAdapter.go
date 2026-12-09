package integration

import (
	"Road-To-Destination-BE/module/conversation/model/response"
	conversationRepository "Road-To-Destination-BE/module/conversation/repository"
	"Road-To-Destination-BE/module/conversation/service"
	pollResponse "Road-To-Destination-BE/module/poll/model/response"
	pollService "Road-To-Destination-BE/module/poll/service"
	"context"
	"errors"
	"github.com/google/uuid"
)

type PollCardSource interface {
	ReadPollCards(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID) (map[uuid.UUID]pollResponse.PollResponse, error)
}
type PollCardAdapter struct{ source PollCardSource }

var _ service.PollCardReader = (*PollCardAdapter)(nil)

func NewPollCardAdapter(source PollCardSource) *PollCardAdapter { return &PollCardAdapter{source} }
func (a *PollCardAdapter) ReadPollCards(ctx context.Context, actor, conversation uuid.UUID, messages []uuid.UUID) (map[uuid.UUID]response.PollCard, error) {
	rows, err := a.source.ReadPollCards(ctx, actor, conversation, messages)
	if errors.Is(err, pollService.ErrNotFound) {
		return nil, conversationRepository.ErrConversationNotFound
	}
	if err != nil {
		return nil, err
	}
	result := map[uuid.UUID]response.PollCard{}
	for id, row := range rows {
		card := response.PollCard{ID: row.ID, Question: row.Question, Status: row.Status.String(), EndsAt: row.EndsAt, Revision: row.Revision, Options: []response.PollCardOption{}, TotalVotes: row.TotalVotes, ViewerOptionID: row.ViewerOptionID, CanVote: row.CanVote, CanManage: row.CanManage, IsExpired: row.IsExpired}
		for _, option := range row.Options {
			card.Options = append(card.Options, response.PollCardOption{ID: option.ID, Label: option.Label, VoteCount: option.VoteCount})
		}
		result[id] = card
	}
	return result, nil
}
