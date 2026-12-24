package repository

import (
	notificationModel "Road-To-Destination-BE/module/notification/model"
	notifications "Road-To-Destination-BE/module/notification/repository"
	common2 "Road-To-Destination-BE/module/social/internal/common"
	postModel "Road-To-Destination-BE/module/social/post/model"
	"context"
	"errors"

	"Road-To-Destination-BE/module/social/comment/model"
	"Road-To-Destination-BE/module/social/comment/model/response"
	"Road-To-Destination-BE/module/social/comment/service"
	"Road-To-Destination-BE/module/social/internal/persistence"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CommentRepository struct {
	db        *gorm.DB
	newAssets CommentAssetsFactory
}

func (r *CommentRepository) WithCommentAssets(factory CommentAssetsFactory) *CommentRepository {
	r.newAssets = factory
	return r
}

func NewCommentRepository(db *gorm.DB) *CommentRepository { return &CommentRepository{db: db} }
func (r *CommentRepository) Transaction(ctx context.Context, actor, postID uuid.UUID, run func(service.CommentWrite) error) error {
	return persistence.Transaction(ctx, r.db, false, func(tx *gorm.DB) error {
		post, err := persistence.LockPost(tx, postID)
		if err != nil {
			return err
		}
		if err := persistence.AuthorizePost(tx, actor, postID); err != nil {
			return err
		}
		write := service.CommentWrite{PostAuthorID: *post.AuthorID, Records: NewCommentRepository(tx)}
		if r.newAssets != nil {
			write.Assets = NewCommentAssets(tx, r.newAssets(tx))
		}
		return run(write)
	})
}
func (r *CommentRepository) FindAttempt(ctx context.Context, actor, operation uuid.UUID) (*model.PostComment, error) {
	var row model.PostComment
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("author_id = ? AND client_operation_id = ?", actor, operation).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}
func (r *CommentRepository) Lock(ctx context.Context, postID, id uuid.UUID) (*model.PostComment, error) {
	var row model.PostComment
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("post_id = ? AND id = ?", postID, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, common2.ErrNotFound
	}
	return &row, err
}
func (r *CommentRepository) Insert(ctx context.Context, row *model.PostComment) error {
	result := r.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "author_id"}, {Name: "client_operation_id"}}, DoNothing: true}).Create(row)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return &pgconn.PgError{Code: "40001", Message: "retry concurrent comment creation"}
	}
	if row.AuthorID == nil {
		return nil
	}
	var post postModel.Post
	if err := r.db.WithContext(ctx).Select("id", "author_id").First(&post, "id = ?", row.PostID).Error; err != nil {
		return err
	}
	data := notificationModel.Data{PostID: &row.PostID, CommentID: &row.ID}
	recipients := map[uuid.UUID]bool{}
	if post.AuthorID != nil {
		recipients[*post.AuthorID] = true
	}
	if row.ParentCommentID != nil {
		var parent model.PostComment
		if err := r.db.WithContext(ctx).Select("id", "author_id").First(&parent, "id = ? AND post_id = ?", *row.ParentCommentID, row.PostID).Error; err != nil {
			return err
		}
		if parent.AuthorID != nil {
			recipients[*parent.AuthorID] = true
		}
	}
	kind := notificationModel.PostCommented
	if row.ParentCommentID != nil {
		kind = notificationModel.PostReplied
	}
	for recipient := range recipients {
		if err := persistence.AuthorizePost(r.db.WithContext(ctx), recipient, row.PostID); err != nil {
			if errors.Is(err, common2.ErrNotFound) {
				continue
			}
			return err
		}
		if err := notifications.Append(r.db.WithContext(ctx), recipient, *row.AuthorID, kind, data); err != nil {
			return err
		}
	}
	return nil
}
func (r *CommentRepository) Update(ctx context.Context, row *model.PostComment) error {
	return r.db.WithContext(ctx).Model(&model.PostComment{}).Where("id = ? AND post_id = ?", row.ID, row.PostID).Updates(map[string]any{"body": row.Body, "revision": row.Revision, "edited_at": row.EditedAt, "deleted_at": row.DeletedAt}).Error
}
func (r *CommentRepository) Get(ctx context.Context, actor, postID, id uuid.UUID) (response.CommentResponse, error) {
	var result response.CommentResponse
	err := persistence.Transaction(ctx, r.db, true, func(tx *gorm.DB) error {
		if err := persistence.AuthorizePost(tx, actor, postID); err != nil {
			return err
		}
		var row model.PostComment
		err := tx.Where("post_id = ? AND id = ?", postID, id).First(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return common2.ErrNotFound
		}
		if err != nil {
			return err
		}
		rows, err := commentViews(tx, actor, []model.PostComment{row})
		if err != nil {
			return err
		}
		if err := r.attachCommentAssets(ctx, tx, rows); err != nil {
			return err
		}
		result = rows[0]
		return nil
	})
	return result, err
}
func (r *CommentRepository) List(ctx context.Context, actor, postID uuid.UUID, parent *uuid.UUID, key *common2.Boundary, limit int) ([]response.CommentResponse, error) {
	var result []response.CommentResponse
	err := persistence.Transaction(ctx, r.db, true, func(tx *gorm.DB) error {
		if err := persistence.AuthorizePost(tx, actor, postID); err != nil {
			return err
		}
		query := tx.Model(&model.PostComment{}).Where("post_comments.post_id = ?", postID)
		if parent == nil {
			query = query.Where(`post_comments.parent_comment_id IS NULL AND (post_comments.deleted_at IS NULL OR EXISTS
				(SELECT 1 FROM post_comments reply WHERE reply.post_id = post_comments.post_id AND reply.parent_comment_id = post_comments.id AND reply.deleted_at IS NULL))`)
		} else {
			var root model.PostComment
			err := tx.Where("post_id = ? AND id = ?", postID, *parent).First(&root).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return common2.ErrNotFound
			}
			if err != nil {
				return err
			}
			if root.ParentCommentID != nil {
				return common2.ErrConflict
			}
			query = query.Where("post_comments.parent_comment_id = ? AND post_comments.deleted_at IS NULL", *parent)
		}
		var rows []model.PostComment
		if err := persistence.BoundaryQuery(query, "post_comments.", key, true).Order("post_comments.created_at, post_comments.id").Limit(limit).Find(&rows).Error; err != nil {
			return err
		}
		var err error
		result, err = commentViews(tx, actor, rows)
		if err != nil {
			return err
		}
		return r.attachCommentAssets(ctx, tx, result)
	})
	return result, err
}

func commentViews(db *gorm.DB, actor uuid.UUID, rows []model.PostComment) ([]response.CommentResponse, error) {
	result := make([]response.CommentResponse, 0, len(rows))
	if len(rows) == 0 {
		return result, nil
	}
	var authors, ids, postIDs []uuid.UUID
	for _, row := range rows {
		ids = append(ids, row.ID)
		postIDs = append(postIDs, row.PostID)
		if row.AuthorID != nil && row.DeletedAt == nil {
			authors = append(authors, *row.AuthorID)
		}
	}
	profiles, err := persistence.Profiles(db, authors)
	if err != nil {
		return nil, err
	}
	type replyCount struct {
		ID    uuid.UUID
		Count int64
	}
	var counts []replyCount
	if err := db.Table("post_comments").Select("parent_comment_id AS id, count(*) AS count").Where("parent_comment_id IN ? AND deleted_at IS NULL", ids).Group("parent_comment_id").Scan(&counts).Error; err != nil {
		return nil, err
	}
	countMap := map[uuid.UUID]int64{}
	for _, row := range counts {
		countMap[row.ID] = row.Count
	}
	type owner struct {
		ID       uuid.UUID
		AuthorID *uuid.UUID
	}
	var owners []owner
	if err := db.Table("posts").Select("id, author_id").Where("id IN ?", postIDs).Scan(&owners).Error; err != nil {
		return nil, err
	}
	postOwners := map[uuid.UUID]bool{}
	for _, row := range owners {
		postOwners[row.ID] = row.AuthorID != nil && *row.AuthorID == actor
	}
	for _, row := range rows {
		view := response.CommentResponse{ID: row.ID, PostID: row.PostID, ParentCommentID: row.ParentCommentID, Revision: row.Revision, CreatedTime: row.CreatedAt, EditedAt: row.EditedAt, DeletedAt: row.DeletedAt, ReplyCount: countMap[row.ID], CursorKey: common2.Boundary{CreatedAt: row.CreatedAt, ID: row.ID}}
		view.Assets = []common2.MediaAssetView{}
		own := row.AuthorID != nil && *row.AuthorID == actor
		view.CanEdit = own && row.DeletedAt == nil
		view.CanDelete = (own || postOwners[row.PostID]) && row.DeletedAt == nil
		if row.DeletedAt == nil {
			body := row.Body
			view.Body = &body
			if row.AuthorID != nil {
				if author, ok := profiles[*row.AuthorID]; ok {
					view.Author = &author
				}
			}
		}
		result = append(result, view)
	}
	return result, nil
}

func (r *CommentRepository) attachCommentAssets(ctx context.Context, tx *gorm.DB, rows []response.CommentResponse) error {
	if r.newAssets == nil {
		return nil
	}
	var live []uuid.UUID
	for _, row := range rows {
		if row.DeletedAt == nil && row.Author != nil {
			live = append(live, row.ID)
		}
	}
	assets, err := NewCommentAssets(tx, r.newAssets(tx)).ListCommentAssets(ctx, live)
	if err != nil {
		return err
	}
	for i := range rows {
		if rows[i].DeletedAt == nil && len(assets[rows[i].ID]) > 0 {
			rows[i].Assets = assets[rows[i].ID]
		}
	}
	return nil
}
