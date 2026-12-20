package repository

import (
	"Road-To-Destination-BE/module/social/bookmark/model"
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/module/social/internal/persistence"
	postModel "Road-To-Destination-BE/module/social/post/model"
	postResponse "Road-To-Destination-BE/module/social/post/model/response"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type BookmarkRepository struct {
	db               *gorm.DB
	newContextReader persistence.ContextReaderFactory
}

func NewBookmarkRepository(db *gorm.DB, readers persistence.ContextReaderFactory) *BookmarkRepository {
	return &BookmarkRepository{db: db, newContextReader: readers}
}
func (r *BookmarkRepository) Set(ctx context.Context, actor, postID uuid.UUID) error {
	return persistence.Transaction(ctx, r.db, false, func(tx *gorm.DB) error {
		if _, err := persistence.LockPost(tx, postID); err != nil {
			return err
		}
		if err := persistence.AuthorizePost(tx, actor, postID); err != nil {
			return err
		}
		row := model.PostBookmark{PostID: postID, UserID: actor}
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "post_id"}, {Name: "user_id"}}, DoNothing: true}).Create(&row).Error
	})
}
func (r *BookmarkRepository) Remove(ctx context.Context, actor, postID uuid.UUID) error {
	return persistence.Transaction(ctx, r.db, false, func(tx *gorm.DB) error {
		return tx.Where("post_id = ? AND user_id = ?", postID, actor).Delete(&model.PostBookmark{}).Error
	})
}
func (r *BookmarkRepository) List(ctx context.Context, actor uuid.UUID, postType *enum.PostType, key *common.Boundary, limit int) ([]postResponse.PostResponse, error) {
	var result []postResponse.PostResponse
	err := persistence.Transaction(ctx, r.db, true, func(tx *gorm.DB) error {
		type edge struct {
			ID        uuid.UUID
			PostID    uuid.UUID
			CreatedAt time.Time
		}
		var edges []edge
		query := persistence.VisiblePosts(tx.Table("post_bookmarks AS saved").Joins("JOIN posts ON posts.id = saved.post_id"), actor).Where("saved.user_id = ?", actor)
		query = persistence.FilterPostType(query, postType)
		if err := persistence.BoundaryQuery(query, "saved.", key, false).Select("saved.id, saved.post_id, saved.created_at").Order("saved.created_at DESC, saved.id DESC").Limit(limit).Scan(&edges).Error; err != nil {
			return err
		}
		result = []postResponse.PostResponse{}
		if len(edges) == 0 {
			return nil
		}
		var ids []uuid.UUID
		for _, edge := range edges {
			ids = append(ids, edge.PostID)
		}
		var posts []postModel.Post
		if err := persistence.VisiblePosts(tx.Model(&postModel.Post{}), actor).Where("posts.id IN ?", ids).Find(&posts).Error; err != nil {
			return err
		}
		views, err := persistence.PostViews(ctx, tx, r.newContextReader(tx), actor, posts)
		if err != nil {
			return err
		}
		byID := map[uuid.UUID]postResponse.PostResponse{}
		for _, view := range views {
			byID[view.ID] = view
		}
		for _, edge := range edges {
			if view, ok := byID[edge.PostID]; ok {
				view.CursorKey = common.Boundary{CreatedAt: edge.CreatedAt, ID: edge.ID}
				result = append(result, view)
			}
		}
		return nil
	})
	return result, err
}
