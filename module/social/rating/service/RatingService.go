package service

import (
	"Road-To-Destination-BE/module/social/internal/common"
	"context"
	"github.com/google/uuid"
)

type RatingStore interface {
	Set(context.Context, uuid.UUID, uuid.UUID, int) error
	Remove(context.Context, uuid.UUID, uuid.UUID) error
}
type RatingService struct{ records RatingStore }

func NewRatingService(records RatingStore) *RatingService { return &RatingService{records: records} }
func (s *RatingService) Set(ctx context.Context, actor, postID uuid.UUID, score int) error {
	if actor == uuid.Nil || postID == uuid.Nil || score < 1 || score > 5 {
		return common.ErrInvalidInput
	}
	return s.records.Set(ctx, actor, postID, score)
}
func (s *RatingService) Remove(ctx context.Context, actor, postID uuid.UUID) error {
	if actor == uuid.Nil || postID == uuid.Nil {
		return common.ErrInvalidInput
	}
	return s.records.Remove(ctx, actor, postID)
}
