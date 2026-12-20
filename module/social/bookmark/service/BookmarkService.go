package service

import (
	"Road-To-Destination-BE/module/social/bookmark/model/response"
	common2 "Road-To-Destination-BE/module/social/internal/common"
	postResponse "Road-To-Destination-BE/module/social/post/model/response"
	"Road-To-Destination-BE/utils/enum"
	"context"

	"github.com/google/uuid"
)

type BookmarkWriter interface {
	Set(context.Context, uuid.UUID, uuid.UUID) error
	Remove(context.Context, uuid.UUID, uuid.UUID) error
}
type BookmarkReader interface {
	List(context.Context, uuid.UUID, *enum.PostType, *common2.Boundary, int) ([]postResponse.PostResponse, error)
}
type BookmarkService struct {
	writes  BookmarkWriter
	reads   BookmarkReader
	cursors *common2.CursorCodec
}

func NewBookmarkService(writes BookmarkWriter, reads BookmarkReader, cursors *common2.CursorCodec) *BookmarkService {
	return &BookmarkService{writes: writes, reads: reads, cursors: cursors}
}
func (s *BookmarkService) Set(ctx context.Context, actor, postID uuid.UUID) (response.BookmarkResponse, error) {
	if actor == uuid.Nil || postID == uuid.Nil {
		return response.BookmarkResponse{}, common2.ErrInvalidInput
	}
	err := s.writes.Set(ctx, actor, postID)
	return response.BookmarkResponse{PostID: postID, Bookmarked: true}, err
}
func (s *BookmarkService) Remove(ctx context.Context, actor, postID uuid.UUID) error {
	if actor == uuid.Nil || postID == uuid.Nil {
		return common2.ErrInvalidInput
	}
	return s.writes.Remove(ctx, actor, postID)
}
func (s *BookmarkService) List(ctx context.Context, actor uuid.UUID, postType *enum.PostType, page common2.PageQuery) (postResponse.PostListResponse, error) {
	if actor == uuid.Nil || (postType != nil && !postType.IsAPostType()) {
		return postResponse.PostListResponse{}, common2.ErrInvalidInput
	}
	if err := common2.ValidatePage(page); err != nil {
		return postResponse.PostListResponse{}, err
	}
	scope := "bookmarks/" + actor.String()
	scope = common2.PostTypeScope(scope, postType)
	key, err := s.cursors.Decode(scope, page.Cursor)
	if err != nil {
		return postResponse.PostListResponse{}, err
	}
	rows, err := s.reads.List(ctx, actor, postType, key, page.Limit+1)
	if err != nil {
		return postResponse.PostListResponse{}, err
	}
	return common2.MakePage(s.cursors, scope, rows, page.Limit, func(row postResponse.PostResponse) common2.Boundary { return row.CursorKey })
}
