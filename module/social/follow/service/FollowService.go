package service

import (
	"Road-To-Destination-BE/module/objectStorage"
	"Road-To-Destination-BE/module/social/follow/model/response"
	"Road-To-Destination-BE/module/social/follow/repository"
	common2 "Road-To-Destination-BE/module/social/internal/common"
	"context"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

type FollowWriter interface {
	Set(context.Context, uuid.UUID, uuid.UUID) error
	Remove(context.Context, uuid.UUID, uuid.UUID) error
}
type FollowReader interface {
	List(context.Context, uuid.UUID, uuid.UUID, bool, string, *common2.Boundary, int) ([]repository.FollowRow, error)
}
type FollowAvatarSigner interface {
	DownloadURL(context.Context, string, string) (string, error)
}
type FollowService struct {
	writes  FollowWriter
	reads   FollowReader
	cursors *common2.CursorCodec
	avatars FollowAvatarSigner
}

func (s *FollowService) WithAvatarSigner(signer FollowAvatarSigner) *FollowService {
	s.avatars = signer
	return s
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
func (s *FollowService) List(ctx context.Context, actor, target uuid.UUID, followers bool, search string, page common2.PageQuery) (response.FollowListResponse, error) {
	search = strings.TrimSpace(search)
	if actor == uuid.Nil || target == uuid.Nil || !utf8.ValidString(search) || utf8.RuneCountInString(search) > 100 || strings.ContainsRune(search, '\x00') {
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
	if search != "" {
		scope += "/q/" + search
	}
	key, err := s.cursors.Decode(scope, page.Cursor)
	if err != nil {
		return response.FollowListResponse{}, err
	}
	rows, err := s.reads.List(ctx, actor, target, followers, search, key, page.Limit+1)
	if err != nil {
		return response.FollowListResponse{}, err
	}
	pageRows, err := common2.MakePage(s.cursors, scope, rows, page.Limit, func(row repository.FollowRow) common2.Boundary {
		return common2.Boundary{CreatedAt: row.CreatedAt, ID: row.ID}
	})
	if err != nil {
		return response.FollowListResponse{}, err
	}
	// Only sign avatars that will actually be included in this page.
	items := make([]response.FollowListItem, 0, len(pageRows.Items))
	for _, row := range pageRows.Items {
		name := row.DisplayName
		if name == "" {
			name = row.Username
		}
		user := response.FollowUserProfile{ID: row.UserID, Username: row.Username, DisplayName: name, ViewerIsFollowing: row.ViewerIsFollowing}
		if row.AvatarPath != nil && *row.AvatarPath != "" {
			if s.avatars == nil || objectStorage.ValidateOwnedPath(row.UserID.String(), *row.AvatarPath) != nil {
				return response.FollowListResponse{}, common2.ErrMediaUnavailable
			}
			url, err := s.avatars.DownloadURL(ctx, objectStorage.AvatarNamespace, *row.AvatarPath)
			if err != nil {
				return response.FollowListResponse{}, common2.ErrMediaUnavailable
			}
			user.AvatarURL = &url
		}
		items = append(items, response.FollowListItem{User: user, FollowedAt: row.CreatedAt, CursorKey: common2.Boundary{CreatedAt: row.CreatedAt, ID: row.ID}})
	}
	return response.FollowListResponse{Items: items, HasMore: pageRows.HasMore, NextCursor: pageRows.NextCursor}, nil
}
