package service

import (
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/module/social/reaction/model/request"
	"Road-To-Destination-BE/module/social/reaction/model/response"
	"Road-To-Destination-BE/utils/enum"
	"context"

	"github.com/google/uuid"
)

type ReactionWriter interface {
	Set(context.Context, uuid.UUID, uuid.UUID) error
	Remove(context.Context, uuid.UUID, uuid.UUID) error
}
type ReactionService struct{ writes ReactionWriter }

func NewReactionService(writes ReactionWriter) *ReactionService {
	return &ReactionService{writes: writes}
}
func (s *ReactionService) Set(ctx context.Context, actor, postID uuid.UUID, in request.SetReactionRequest) (response.ReactionResponse, error) {
	if actor == uuid.Nil || postID == uuid.Nil || in.Kind == nil || *in.Kind != enum.PostReactionKindLike {
		return response.ReactionResponse{}, common.ErrInvalidInput
	}
	err := s.writes.Set(ctx, actor, postID)
	return response.ReactionResponse{PostID: postID, Kind: enum.PostReactionKindLike}, err
}
func (s *ReactionService) Remove(ctx context.Context, actor, postID uuid.UUID) error {
	if actor == uuid.Nil || postID == uuid.Nil {
		return common.ErrInvalidInput
	}
	return s.writes.Remove(ctx, actor, postID)
}
