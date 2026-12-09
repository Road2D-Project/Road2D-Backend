package integration

import (
	conversationAccess "Road-To-Destination-BE/module/conversation/access"
	conversationRepository "Road-To-Destination-BE/module/conversation/repository"
	"Road-To-Destination-BE/module/poll/service"
	"context"
	"errors"
	"github.com/google/uuid"
)

type ConversationSource interface {
	LockConversation(context.Context, uuid.UUID, uuid.UUID, bool) (conversationAccess.PollScope, error)
	ReadConversation(context.Context, uuid.UUID, uuid.UUID) (conversationAccess.PollScope, error)
	FindAttempt(context.Context, uuid.UUID) (*conversationAccess.PollMessage, error)
	PublishMessage(context.Context, uuid.UUID, uuid.UUID, string) (conversationAccess.PollMessage, error)
	AppendPollEvent(context.Context, string, uuid.UUID, uuid.UUID, int64, int64) error
}
type ConversationAdapter struct{ source ConversationSource }

var _ service.ConversationContext = (*ConversationAdapter)(nil)

func NewConversationAdapter(source ConversationSource) *ConversationAdapter {
	return &ConversationAdapter{source}
}
func mapConversationError(err error) error {
	if errors.Is(err, conversationRepository.ErrConversationNotFound) || errors.Is(err, conversationRepository.ErrMessageNotFound) {
		return service.ErrNotFound
	}
	return err
}
func scope(row conversationAccess.PollScope) service.ConversationScope {
	return service.ConversationScope{ConversationID: row.ConversationID, TripID: row.TripID, CanManage: row.CanManage, Now: row.Now}
}
func message(row conversationAccess.PollMessage) service.PollMessage {
	return service.PollMessage{ID: row.ID, Seq: row.Seq, RequestHash: row.RequestHash, IsPoll: row.IsPoll, Deleted: row.Deleted}
}
func (a *ConversationAdapter) LockConversation(ctx context.Context, actor, id uuid.UUID, system bool) (service.ConversationScope, error) {
	row, err := a.source.LockConversation(ctx, actor, id, system)
	return scope(row), mapConversationError(err)
}
func (a *ConversationAdapter) ReadConversation(ctx context.Context, actor, id uuid.UUID) (service.ConversationScope, error) {
	row, err := a.source.ReadConversation(ctx, actor, id)
	return scope(row), mapConversationError(err)
}
func (a *ConversationAdapter) FindAttempt(ctx context.Context, id uuid.UUID) (*service.PollMessage, error) {
	row, err := a.source.FindAttempt(ctx, id)
	if err != nil || row == nil {
		return nil, mapConversationError(err)
	}
	result := message(*row)
	return &result, nil
}
func (a *ConversationAdapter) PublishMessage(ctx context.Context, actor, id uuid.UUID, hash string) (service.PollMessage, error) {
	row, err := a.source.PublishMessage(ctx, actor, id, hash)
	return message(row), mapConversationError(err)
}
func (a *ConversationAdapter) AppendPollEvent(ctx context.Context, kind string, poll, msg uuid.UUID, seq, revision int64) error {
	return mapConversationError(a.source.AppendPollEvent(ctx, kind, poll, msg, seq, revision))
}
