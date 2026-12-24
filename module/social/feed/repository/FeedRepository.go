package repository

import (
	"Road-To-Destination-BE/module/social/feed/model"
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/module/social/internal/persistence"
	postModel "Road-To-Destination-BE/module/social/post/model"
	postResponse "Road-To-Destination-BE/module/social/post/model/response"
	"Road-To-Destination-BE/utils/enum"
	"context"

	"gorm.io/gorm"
)

type FeedRepository struct {
	db               *gorm.DB
	newContextReader persistence.ContextReaderFactory
}

func NewFeedRepository(db *gorm.DB, readers persistence.ContextReaderFactory) *FeedRepository {
	return &FeedRepository{db: db, newContextReader: readers}
}
func (r *FeedRepository) List(ctx context.Context, in model.FeedQuery, key *common.Boundary, limit int) ([]postResponse.PostResponse, error) {
	var result []postResponse.PostResponse
	err := persistence.Transaction(ctx, r.db, true, func(tx *gorm.DB) error {
		query := persistence.ListedPosts(tx.Model(&postModel.Post{}), in.ViewerID)
		query = persistence.FilterPostType(query, in.Type)
		query = persistence.FilterTripSearch(query, tx, in.ViewerID, in.Search)
		query = persistence.FilterAvailableTrip(query, in.ViewerID, in.Available)
		if in.Mode == enum.FeedModeHome {
			query = query.Where("posts.author_id = ? OR posts.author_id IN (SELECT following_id FROM user_follows WHERE follower_id = ?)", in.ViewerID, in.ViewerID)
		} else {
			query = query.Where("posts.audience = ?", enum.PostAudienceAuthenticated)
		}
		var listed []persistence.ListedPost
		if err := persistence.ApplyPostListOptions(query, in.ViewerID, in.Options, key).Limit(limit).Find(&listed).Error; err != nil {
			return err
		}
		posts := make([]postModel.Post, len(listed))
		for i := range listed {
			posts[i] = listed[i].Post
		}
		var err error
		result, err = persistence.PostViews(ctx, tx, r.newContextReader(tx), in.ViewerID, posts)
		for i := range result {
			result[i].CursorKey.SortValue = listed[i].SortValue
		}
		return err
	})
	return result, err
}
