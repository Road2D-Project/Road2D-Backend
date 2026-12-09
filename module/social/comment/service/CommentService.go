package service

import (
	common2 "Road-To-Destination-BE/module/social/internal/common"
	"context"
	"errors"
	"time"

	"Road-To-Destination-BE/module/social/comment/model"
	"Road-To-Destination-BE/module/social/comment/model/request"
	"Road-To-Destination-BE/module/social/comment/model/response"

	"github.com/google/uuid"
)

type CommentRecords interface {
	FindAttempt(context.Context, uuid.UUID, uuid.UUID) (*model.PostComment, error)
	Lock(context.Context, uuid.UUID, uuid.UUID) (*model.PostComment, error)
	Insert(context.Context, *model.PostComment) error
	Update(context.Context, *model.PostComment) error
}
type CommentWrite struct {
	PostAuthorID uuid.UUID
	Records      CommentRecords
	Assets       CommentAssets
}
type CommentTransaction func(context.Context, uuid.UUID, uuid.UUID, func(CommentWrite) error) error
type CommentReader interface {
	Get(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (response.CommentResponse, error)
	List(context.Context, uuid.UUID, uuid.UUID, *uuid.UUID, *common2.Boundary, int) ([]response.CommentResponse, error)
}
type CommentService struct {
	transaction CommentTransaction
	reads       CommentReader
	cursors     *common2.CursorCodec
}

func NewCommentService(transaction CommentTransaction, reads CommentReader, cursors *common2.CursorCodec) *CommentService {
	return &CommentService{transaction: transaction, reads: reads, cursors: cursors}
}

func (s *CommentService) Create(ctx context.Context, actor, postID uuid.UUID, in request.CreateCommentRequest) (response.CommentResponse, error) {
	if actor == uuid.Nil || postID == uuid.Nil || in.ClientOperationID == uuid.Nil || (in.ParentCommentID != nil && *in.ParentCommentID == uuid.Nil) {
		return response.CommentResponse{}, common2.ErrInvalidInput
	}
	body, err := common2.Text(in.Body, 2000)
	if err != nil {
		return response.CommentResponse{}, err
	}
	if body == "" {
		return response.CommentResponse{}, common2.ErrInvalidInput
	}
	if err := common2.ValidateAssetIDs(in.AssetIDs); err != nil {
		return response.CommentResponse{}, err
	}
	hash, err := common2.RequestHash(struct {
		PostID   uuid.UUID
		ParentID *uuid.UUID
		Body     string
	}{postID, in.ParentCommentID, body})
	// Preserve retry identity for comments created before media support.
	if err == nil && len(in.AssetIDs) > 0 {
		hash, err = common2.RequestHash(struct {
			ContentHash string
			AssetIDs    []uuid.UUID
		}{hash, in.AssetIDs})
	}
	if err != nil {
		return response.CommentResponse{}, err
	}
	var id uuid.UUID
	var replayed bool
	err = s.transaction(ctx, actor, postID, func(tx CommentWrite) error {
		existing, err := tx.Records.FindAttempt(ctx, actor, in.ClientOperationID)
		if err != nil {
			return err
		}
		if existing != nil {
			if existing.RequestHash != hash {
				return common2.ErrIdempotencyConflict
			}
			if existing.DeletedAt != nil {
				return common2.ErrTargetDeleted
			}
			id, replayed = existing.ID, true
			return nil
		}
		if in.ParentCommentID != nil {
			parent, err := tx.Records.Lock(ctx, postID, *in.ParentCommentID)
			if errors.Is(err, common2.ErrNotFound) {
				return common2.ErrConflict
			}
			if err != nil {
				return err
			}
			if parent.ParentCommentID != nil || parent.DeletedAt != nil {
				return common2.ErrConflict
			}
		}
		row := model.PostComment{PostID: postID, AuthorID: &actor, ParentCommentID: in.ParentCommentID, Body: body, ClientOperationID: in.ClientOperationID, RequestHash: hash, Revision: 1}
		if err := tx.Records.Insert(ctx, &row); err != nil {
			return err
		}
		if len(in.AssetIDs) > 0 && tx.Assets == nil {
			return common2.ErrMediaUnavailable
		}
		if tx.Assets != nil {
			if err := tx.Assets.ReplaceCommentAssets(ctx, actor, row.ID, in.AssetIDs); err != nil {
				return err
			}
		}
		id, replayed = row.ID, false
		return nil
	})
	if err != nil {
		return response.CommentResponse{}, err
	}
	view, err := s.reads.Get(ctx, actor, postID, id)
	view.Replayed = replayed
	return view, err
}

func (s *CommentService) Update(ctx context.Context, actor, postID, id uuid.UUID, in request.UpdateCommentRequest) (response.CommentResponse, error) {
	if actor == uuid.Nil || postID == uuid.Nil || id == uuid.Nil || in.ExpectedRevision < 1 || (!in.Body.Present && !in.AssetIDs.Present) || in.Body.Null || in.AssetIDs.Null {
		return response.CommentResponse{}, common2.ErrInvalidInput
	}
	body, err := common2.Text(in.Body.Value, 2000)
	if err != nil {
		return response.CommentResponse{}, err
	}
	if in.Body.Present && body == "" {
		return response.CommentResponse{}, common2.ErrInvalidInput
	}
	if err := common2.ValidateAssetIDs(in.AssetIDs.Value); err != nil {
		return response.CommentResponse{}, err
	}
	err = s.transaction(ctx, actor, postID, func(tx CommentWrite) error {
		row, err := tx.Records.Lock(ctx, postID, id)
		if err != nil {
			return err
		}
		if row.DeletedAt != nil {
			return common2.ErrNotFound
		}
		if row.AuthorID == nil || *row.AuthorID != actor {
			return common2.ErrForbidden
		}
		if row.Revision != in.ExpectedRevision {
			return common2.ErrConflict
		}
		now := time.Now().UTC()
		if in.Body.Present {
			row.Body = body
		}
		if in.AssetIDs.Present {
			if tx.Assets == nil {
				return common2.ErrMediaUnavailable
			}
			if err := tx.Assets.ReplaceCommentAssets(ctx, actor, id, in.AssetIDs.Value); err != nil {
				return err
			}
		}
		row.EditedAt = &now
		row.Revision++
		return tx.Records.Update(ctx, row)
	})
	if err != nil {
		return response.CommentResponse{}, err
	}
	return s.reads.Get(ctx, actor, postID, id)
}

func (s *CommentService) Delete(ctx context.Context, actor, postID, id uuid.UUID) error {
	if actor == uuid.Nil || postID == uuid.Nil || id == uuid.Nil {
		return common2.ErrInvalidInput
	}
	return s.transaction(ctx, actor, postID, func(tx CommentWrite) error {
		row, err := tx.Records.Lock(ctx, postID, id)
		if err != nil {
			return err
		}
		if actor != tx.PostAuthorID && (row.AuthorID == nil || *row.AuthorID != actor) {
			return common2.ErrForbidden
		}
		if row.DeletedAt != nil {
			return nil
		}
		if tx.Assets != nil {
			if err := tx.Assets.RemoveCommentAssets(ctx, id); err != nil {
				return err
			}
		}
		now := time.Now().UTC()
		row.Body = ""
		row.DeletedAt = &now
		row.Revision++
		return tx.Records.Update(ctx, row)
	})
}

func (s *CommentService) List(ctx context.Context, actor, postID uuid.UUID, parent *uuid.UUID, page common2.PageQuery) (response.CommentListResponse, error) {
	if actor == uuid.Nil || postID == uuid.Nil || (parent != nil && *parent == uuid.Nil) {
		return response.CommentListResponse{}, common2.ErrInvalidInput
	}
	if err := common2.ValidatePage(page); err != nil {
		return response.CommentListResponse{}, err
	}
	parentScope := "roots"
	if parent != nil {
		parentScope = parent.String()
	}
	scope := "comments/" + actor.String() + "/" + postID.String() + "/" + parentScope
	key, err := s.cursors.Decode(scope, page.Cursor)
	if err != nil {
		return response.CommentListResponse{}, err
	}
	rows, err := s.reads.List(ctx, actor, postID, parent, key, page.Limit+1)
	if err != nil {
		return response.CommentListResponse{}, err
	}
	return common2.MakePage(s.cursors, scope, rows, page.Limit, func(row response.CommentResponse) common2.Boundary { return row.CursorKey })
}
