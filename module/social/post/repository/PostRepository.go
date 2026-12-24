package repository

import (
	common2 "Road-To-Destination-BE/module/social/internal/common"
	"context"
	"encoding/json"
	"errors"

	"Road-To-Destination-BE/module/social/internal/persistence"
	"Road-To-Destination-BE/module/social/post/model"
	"Road-To-Destination-BE/module/social/post/model/response"
	"Road-To-Destination-BE/module/social/post/service"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ContextLinksFactory func(*gorm.DB) service.ContextLinks

type PostRepository struct {
	db               *gorm.DB
	newLinks         ContextLinksFactory
	newContextReader persistence.ContextReaderFactory
	newAssets        PostAssetsFactory
}

func (r *PostRepository) WithPostAssets(factory PostAssetsFactory) *PostRepository {
	r.newAssets = factory
	return r
}

func NewPostRepository(db *gorm.DB, links ContextLinksFactory, readers persistence.ContextReaderFactory) *PostRepository {
	return &PostRepository{db: db, newLinks: links, newContextReader: readers}
}
func (r *PostRepository) Transaction(ctx context.Context, run func(service.PostWrite) error) error {
	return persistence.Transaction(ctx, r.db, false, func(tx *gorm.DB) error {
		bound := NewPostRepository(tx, r.newLinks, r.newContextReader)
		write := service.PostWrite{Records: bound, Links: r.newLinks(tx)}
		if r.newAssets != nil {
			write.Assets = NewPostAssets(tx, r.newAssets(tx))
		}
		return run(write)
	})
}
func (r *PostRepository) FindAttempt(ctx context.Context, actor, operation uuid.UUID) (*model.Post, error) {
	var row model.Post
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("author_id = ? AND client_operation_id = ?", actor, operation).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}
func (r *PostRepository) Lock(ctx context.Context, id uuid.UUID) (*model.Post, error) {
	return persistence.LockPost(r.db.WithContext(ctx), id)
}
func (r *PostRepository) Authorize(ctx context.Context, actor, id uuid.UUID) error {
	return persistence.AuthorizePost(r.db.WithContext(ctx), actor, id)
}
func (r *PostRepository) Insert(ctx context.Context, row *model.Post) error {
	result := r.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "author_id"}, {Name: "client_operation_id"}}, DoNothing: true}).Create(row)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		// Repeat the whole transaction against the committed winning attempt.
		return &pgconn.PgError{Code: "40001", Message: "retry concurrent post creation"}
	}
	return nil
}
func (r *PostRepository) Update(ctx context.Context, row *model.Post) error {
	if row.DeletedAt != nil {
		if err := r.db.WithContext(ctx).Exec("DELETE FROM post_ratings WHERE post_id=?", row.ID).Error; err != nil {
			return err
		}
	}
	fields, err := json.Marshal(row.TripDisplayFields)
	if err != nil {
		return err
	}
	if row.TripDisplayFields == nil {
		fields = []byte("[]")
	}
	return r.db.WithContext(ctx).Model(&model.Post{}).Where("id = ?", row.ID).Updates(map[string]any{
		"body": row.Body, "audience": row.Audience, "trip_id": row.TripID, "has_trip_attachment": row.HasTripAttachment, "location_id": row.LocationID,
		"archived_at": row.ArchivedAt, "recruitment_type": row.RecruitmentType, "trip_display_fields": string(fields),
		"revision": row.Revision, "edited_at": row.EditedAt, "deleted_at": row.DeletedAt,
	}).Error
}
func (r *PostRepository) Get(ctx context.Context, actor, id uuid.UUID) (response.PostResponse, error) {
	var view response.PostResponse
	err := persistence.Transaction(ctx, r.db, true, func(tx *gorm.DB) error {
		var err error
		view, err = persistence.ReadPost(ctx, tx, r.newContextReader(tx), actor, id)
		return err
	})
	return view, err
}
func (r *PostRepository) List(ctx context.Context, actor uuid.UUID, filter model.ListFilter, key *common2.Boundary, limit int) ([]response.PostResponse, error) {
	var views []response.PostResponse
	err := persistence.Transaction(ctx, r.db, true, func(tx *gorm.DB) error {
		contexts := r.newContextReader(tx)
		if filter.TripID != nil {
			cards, err := contexts.GetVisibleTripSummaries(ctx, actor, []uuid.UUID{*filter.TripID})
			if err != nil {
				return err
			}
			if len(cards) == 0 {
				return common2.ErrNotFound
			}
		}
		query := persistence.ListedPosts(tx.Model(&model.Post{}), actor)
		if filter.Archived {
			query = persistence.ArchivedPosts(tx.Model(&model.Post{}), actor)
		}
		if filter.RecruitmentType != nil {
			query = query.Where("posts.recruitment_type=?", *filter.RecruitmentType)
		}
		if filter.AuthorID != nil {
			query = query.Where("posts.author_id = ?", *filter.AuthorID)
		}
		if filter.TripID != nil {
			query = query.Where("posts.trip_id = ?", *filter.TripID)
		}
		if filter.LocationID != nil {
			query = query.Where("posts.location_id = ?", *filter.LocationID)
		}
		query = persistence.FilterPostType(query, filter.Type)
		query = persistence.FilterTripSearch(query, tx, actor, filter.Search)
		query = persistence.FilterAvailableTrip(query, actor, filter.Available)
		var listed []persistence.ListedPost
		if err := persistence.ApplyPostListOptions(query, actor, filter.Options, key).Limit(limit).Find(&listed).Error; err != nil {
			return err
		}
		rows := make([]model.Post, len(listed))
		for i := range listed {
			rows[i] = listed[i].Post
		}
		var err error
		views, err = persistence.PostViews(ctx, tx, contexts, actor, rows)
		for i := range views {
			views[i].CursorKey.SortValue = listed[i].SortValue
		}
		return err
	})
	return views, err
}
