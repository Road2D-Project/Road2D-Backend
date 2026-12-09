package service

import (
	"Road-To-Destination-BE/module/social/follow/model/response"
	common2 "Road-To-Destination-BE/module/social/internal/common"
	"context"

	"github.com/google/uuid"
)

type FollowWriter interface {
	Set(context.Context, uuid.UUID, uuid.UUID) error
	Remove(context.Context, uuid.UUID, uuid.UUID) error
}
type FollowReader interface {
	List(context.Context, uuid.UUID, bool, *common2.Boundary, int) ([]response.FollowListItem, error)
}
type FollowService struct {
	writes  FollowWriter
	reads   FollowReader
	cursors *common2.CursorCodec
}

func NewFollowService(writes FollowWriter, reads FollowReader, cursors *common2.CursorCodec) *FollowService {
	return &FollowService{writes: writes, reads: reads, cursors: cursors}
}
func (s *FollowService) Follow(ctx context.Context, actor, target uuid.UUID) (response.FollowResponse, error) {
	if actor == uuid.Nil || target == uuid.Nil || actor == target {
		return response.FollowResponse{}, common2.ErrInvalidInput
	}
	err := s.writes.Set(ctx, actor, target)
	return response.FollowResponse{UserID: target, Following: true}, err
}
func (s *FollowService) Unfollow(ctx context.Context, actor, target uuid.UUID) error {
	if actor == uuid.Nil || target == uuid.Nil {
		return common2.ErrInvalidInput
	}
	return s.writes.Remove(ctx, actor, target)
}
func (s *FollowService) List(ctx context.Context, actor, target uuid.UUID, followers bool, page common2.PageQuery) (response.FollowListResponse, error) {
	if actor == uuid.Nil || target == uuid.Nil {
		return response.FollowListResponse{}, common2.ErrInvalidInput
	}
	if err := common2.ValidatePage(page); err != nil {
		return response.FollowListResponse{}, err
	}
	direction := "following"
	if followers {
		direction = "followers"
	}
	scope := "follows/" + actor.String() + "/" + target.String() + "/" + direction
	key, err := s.cursors.Decode(scope, page.Cursor)
	if err != nil {
		return response.FollowListResponse{}, err
	}
	rows, err := s.reads.List(ctx, target, followers, key, page.Limit+1)
	if err != nil {
		return response.FollowListResponse{}, err
	}
	return common2.MakePage(s.cursors, scope, rows, page.Limit, func(row response.FollowListItem) common2.Boundary { return row.CursorKey })
}
