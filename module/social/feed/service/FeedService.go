package service

import (
	"Road-To-Destination-BE/module/share/search"
	"Road-To-Destination-BE/module/social/feed/model"
	common2 "Road-To-Destination-BE/module/social/internal/common"
	postResponse "Road-To-Destination-BE/module/social/post/model/response"
	"context"

	"github.com/google/uuid"
)

type FeedReader interface {
	List(context.Context, model.FeedQuery, *common2.Boundary, int) ([]postResponse.PostResponse, error)
}
type FeedService struct {
	reads   FeedReader
	cursors *common2.CursorCodec
}

func NewFeedService(reads FeedReader, cursors *common2.CursorCodec) *FeedService {
	return &FeedService{reads: reads, cursors: cursors}
}
func (s *FeedService) List(ctx context.Context, query model.FeedQuery) (postResponse.PostListResponse, error) {
	if err := query.Options.Validate(); err != nil {
		return postResponse.PostListResponse{}, err
	}
	normalized, err := search.ParseQuery(query.Search)
	if err != nil {
		return postResponse.PostListResponse{}, common2.ErrInvalidInput
	}
	query.Search = normalized
	if query.ViewerID == uuid.Nil || !query.Mode.IsAFeedMode() || (query.Type != nil && !query.Type.IsAPostType()) {
		return postResponse.PostListResponse{}, common2.ErrInvalidInput
	}
	if err := common2.ValidatePage(common2.PageQuery{Limit: query.Limit, Cursor: query.Cursor}); err != nil {
		return postResponse.PostListResponse{}, err
	}
	scope := "feed/" + query.ViewerID.String() + "/" + query.Mode.String()
	scope = common2.PostTypeScope(scope, query.Type)
	scope = search.Scope(scope, query.Search)
	if query.Available {
		scope += "/available"
	}
	scope = query.Options.Scope(scope)
	key, err := s.cursors.Decode(scope, query.Cursor)
	if err != nil {
		return postResponse.PostListResponse{}, err
	}
	rows, err := s.reads.List(ctx, query, key, query.Limit+1)
	if err != nil {
		return postResponse.PostListResponse{}, err
	}
	return common2.MakePage(s.cursors, scope, rows, query.Limit, func(row postResponse.PostResponse) common2.Boundary { return row.CursorKey })
}
