package service

import (
	"Road-To-Destination-BE/module/share/search"
	common2 "Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"time"

	"Road-To-Destination-BE/module/social/post/model"
	"Road-To-Destination-BE/module/social/post/model/request"
	"Road-To-Destination-BE/module/social/post/model/response"

	"github.com/google/uuid"
)

type PostRecords interface {
	FindAttempt(context.Context, uuid.UUID, uuid.UUID) (*model.Post, error)
	Lock(context.Context, uuid.UUID) (*model.Post, error)
	Authorize(context.Context, uuid.UUID, uuid.UUID) error
	Insert(context.Context, *model.Post) error
	Update(context.Context, *model.Post) error
}
type PostWrite struct {
	Records PostRecords
	Links   ContextLinks
	Assets  PostAssets
}
type PostTransaction func(context.Context, func(PostWrite) error) error
type PostReader interface {
	Get(context.Context, uuid.UUID, uuid.UUID) (response.PostResponse, error)
	List(context.Context, uuid.UUID, model.ListFilter, *common2.Boundary, int) ([]response.PostResponse, error)
}
type PostService struct {
	transaction PostTransaction
	reads       PostReader
	cursors     *common2.CursorCodec
}

func NewPostService(transaction PostTransaction, reads PostReader, cursors *common2.CursorCodec) *PostService {
	return &PostService{transaction: transaction, reads: reads, cursors: cursors}
}

func (s *PostService) Create(ctx context.Context, actor uuid.UUID, in request.CreatePostRequest) (response.PostResponse, error) {
	if actor == uuid.Nil || in.ClientOperationID == uuid.Nil || in.Audience == nil || !in.Audience.IsAPostAudience() || in.Body.Null || invalidID(in.TripID) || invalidID(in.LocationID) {
		return response.PostResponse{}, common2.ErrInvalidInput
	}
	if err := validatePostConfiguration(in.Type, in.TripID, in.RecruitmentType, in.TripDisplayFields); err != nil {
		return response.PostResponse{}, err
	}
	if in.TripDisplayFields == nil {
		in.TripDisplayFields = []enum.TripDisplayField{}
	}
	body, err := common2.Text(in.Body.Value, 5000)
	if err != nil {
		return response.PostResponse{}, err
	}
	if err := validateAssets(in.AssetIDs); err != nil {
		return response.PostResponse{}, err
	}
	assets := in.AssetIDs
	if assets == nil {
		assets = []uuid.UUID{}
	}
	hash, err := common2.RequestHash(struct {
		Type               enum.PostType
		Recruitment        *enum.PostRecruitmentType
		Fields             []enum.TripDisplayField
		Body               string
		Audience           any
		TripID, LocationID *uuid.UUID
		AssetIDs           []uuid.UUID
	}{in.Type, in.RecruitmentType, in.TripDisplayFields, body, *in.Audience, in.TripID, in.LocationID, assets})
	if err != nil {
		return response.PostResponse{}, err
	}
	var id uuid.UUID
	var replayed bool
	err = s.transaction(ctx, func(tx PostWrite) error {
		existing, err := tx.Records.FindAttempt(ctx, actor, in.ClientOperationID)
		if err != nil {
			return err
		}
		if existing != nil {
			if existing.RequestHash != hash && !matchesLegacyPostAttempt(existing, in, body, assets) {
				return common2.ErrIdempotencyConflict
			}
			if existing.DeletedAt != nil {
				return common2.ErrTargetDeleted
			}
			id, replayed = existing.ID, true
			return nil
		}
		if len(in.AssetIDs) > 0 && tx.Assets == nil {
			return common2.ErrMediaUnavailable
		}
		if body == "" && in.TripID == nil && len(in.AssetIDs) == 0 {
			return common2.ErrInvalidInput
		}
		if in.TripID != nil {
			var err error
			if in.Type == enum.PostTypeRecruitment {
				err = tx.Links.ValidateAndLockRecruitmentTrip(ctx, actor, *in.TripID)
			} else {
				err = tx.Links.ValidateAndLockTripAttachment(ctx, actor, *in.TripID)
			}
			if err != nil {
				return err
			}
		}
		if in.LocationID != nil {
			if err := tx.Links.ValidateAndLockCatalogLocation(ctx, *in.LocationID); err != nil {
				return err
			}
		}
		row := model.Post{Type: in.Type, RecruitmentType: in.RecruitmentType, TripDisplayFields: in.TripDisplayFields, AuthorID: &actor, Audience: *in.Audience, Body: body, TripID: in.TripID, HasTripAttachment: in.TripID != nil, LocationID: in.LocationID, ClientOperationID: in.ClientOperationID, RequestHash: hash, Revision: 1}
		if err := tx.Records.Insert(ctx, &row); err != nil {
			return err
		}
		if tx.Assets != nil {
			if err := tx.Assets.ReplacePostAssets(ctx, actor, row.ID, in.AssetIDs); err != nil {
				return err
			}
		}
		id, replayed = row.ID, false
		return nil
	})
	if err != nil {
		return response.PostResponse{}, err
	}
	view, err := s.reads.Get(ctx, actor, id)
	view.Replayed = replayed
	return view, err
}

func (s *PostService) Get(ctx context.Context, actor, id uuid.UUID) (response.PostResponse, error) {
	if actor == uuid.Nil || id == uuid.Nil {
		return response.PostResponse{}, common2.ErrInvalidInput
	}
	return s.reads.Get(ctx, actor, id)
}

func (s *PostService) List(ctx context.Context, actor uuid.UUID, filter model.ListFilter, page common2.PageQuery) (response.PostListResponse, error) {
	if err := filter.Options.Validate(); err != nil {
		return response.PostListResponse{}, err
	}
	normalized, err := search.ParseQuery(filter.Search)
	if err != nil {
		return response.PostListResponse{}, common2.ErrInvalidInput
	}
	filter.Search = normalized
	if filter.Archived {
		if filter.AuthorID != nil && *filter.AuthorID != actor {
			return response.PostListResponse{}, common2.ErrForbidden
		}
		filter.AuthorID = &actor
	}
	if filter.RecruitmentType != nil && !filter.RecruitmentType.IsAPostRecruitmentType() {
		return response.PostListResponse{}, common2.ErrInvalidInput
	}

	if actor == uuid.Nil || invalidID(filter.AuthorID) || invalidID(filter.TripID) || invalidID(filter.LocationID) || (filter.Type != nil && !filter.Type.IsAPostType()) {
		return response.PostListResponse{}, common2.ErrInvalidInput
	}
	if err := common2.ValidatePage(page); err != nil {
		return response.PostListResponse{}, err
	}
	scope := "posts/" + actor.String() + "/" + idScope(filter.AuthorID) + "/" + idScope(filter.TripID)
	if filter.LocationID != nil {
		scope += "/location/" + filter.LocationID.String()
	}
	scope = common2.PostTypeScope(scope, filter.Type)
	if filter.Archived {
		scope += "/archived"
	}
	if filter.RecruitmentType != nil {
		scope += "/recruitment/" + filter.RecruitmentType.String()
	}
	scope = search.Scope(scope, filter.Search)
	if filter.Available {
		scope += "/available"
	}
	scope = filter.Options.Scope(scope)
	key, err := s.cursors.Decode(scope, page.Cursor)
	if err != nil {
		return response.PostListResponse{}, err
	}
	rows, err := s.reads.List(ctx, actor, filter, key, page.Limit+1)
	if err != nil {
		return response.PostListResponse{}, err
	}
	return common2.MakePage(s.cursors, scope, rows, page.Limit, func(row response.PostResponse) common2.Boundary { return row.CursorKey })
}

func (s *PostService) Update(ctx context.Context, actor, id uuid.UUID, in request.UpdatePostRequest) (response.PostResponse, error) {
	if actor == uuid.Nil || id == uuid.Nil || in.ExpectedRevision < 1 || (!in.Body.Present && !in.Audience.Present && !in.TripID.Present && !in.LocationID.Present && !in.AssetIDs.Present && !in.Archived.Present && !in.RecruitmentType.Present && !in.TripDisplayFields.Present) || in.Archived.Null || in.RecruitmentType.Null || in.TripDisplayFields.Null || in.Body.Null || in.Audience.Null || in.AssetIDs.Null {
		return response.PostResponse{}, common2.ErrInvalidInput
	}
	if (in.Audience.Present && !in.Audience.Value.IsAPostAudience()) || (in.TripID.Present && !in.TripID.Null && in.TripID.Value == uuid.Nil) || (in.LocationID.Present && !in.LocationID.Null && in.LocationID.Value == uuid.Nil) {
		return response.PostResponse{}, common2.ErrInvalidInput
	}
	body, err := common2.Text(in.Body.Value, 5000)
	if err != nil {
		return response.PostResponse{}, err
	}
	if err := validateAssets(in.AssetIDs.Value); err != nil {
		return response.PostResponse{}, err
	}
	err = s.transaction(ctx, func(tx PostWrite) error {
		// Validate/lock new contexts before taking the Post lock.
		if in.TripID.Present && !in.TripID.Null {
			if err := tx.Links.ValidateAndLockTripAttachment(ctx, actor, in.TripID.Value); err != nil {
				return err
			}
		}
		if in.LocationID.Present && !in.LocationID.Null {
			if err := tx.Links.ValidateAndLockCatalogLocation(ctx, in.LocationID.Value); err != nil {
				return err
			}
		}
		post, err := ownedPost(ctx, tx.Records, actor, id)
		if err != nil {
			return err
		}
		if post.DeletedAt != nil {
			return common2.ErrNotFound
		}
		if post.Revision != in.ExpectedRevision {
			return common2.ErrConflict
		}
		if in.TripID.Present && (in.TripID.Null || post.TripID == nil || *post.TripID != in.TripID.Value) {
			return common2.ErrInvalidInput
		}
		if in.RecruitmentType.Present {
			post.RecruitmentType = &in.RecruitmentType.Value
		}
		if in.TripDisplayFields.Present {
			post.TripDisplayFields = in.TripDisplayFields.Value
		}
		if err := validatePostMetadata(post.Type, post.RecruitmentType, post.TripDisplayFields); err != nil {
			return err
		}
		if in.Archived.Present {
			post.ArchivedAt = nil
			if in.Archived.Value {
				now := time.Now().UTC()
				post.ArchivedAt = &now
			}
		}
		if len(in.AssetIDs.Value) > 0 && tx.Assets == nil {
			return common2.ErrMediaUnavailable
		}
		if in.Body.Present {
			post.Body = body
		}
		if in.Audience.Present {
			post.Audience = in.Audience.Value
		}
		if in.TripID.Present {
			post.TripID = nil
			post.HasTripAttachment = !in.TripID.Null
			if !in.TripID.Null {
				post.TripID = &in.TripID.Value
			}
		}
		if in.LocationID.Present {
			post.LocationID = nil
			if !in.LocationID.Null {
				post.LocationID = &in.LocationID.Value
			}
		}
		var assetCount int64
		if tx.Assets != nil {
			if in.AssetIDs.Present {
				if err := tx.Assets.ReplacePostAssets(ctx, actor, id, in.AssetIDs.Value); err != nil {
					return err
				}
			}
			var err error
			assetCount, err = tx.Assets.CountPostAssets(ctx, id)
			if err != nil {
				return err
			}
		}
		if post.Body == "" && !post.HasTripAttachment && assetCount == 0 {
			return common2.ErrInvalidInput
		}
		now := time.Now().UTC()
		post.EditedAt = &now
		post.Revision++
		return tx.Records.Update(ctx, post)
	})
	if err != nil {
		return response.PostResponse{}, err
	}
	return s.reads.Get(ctx, actor, id)
}

func (s *PostService) Delete(ctx context.Context, actor, id uuid.UUID) error {
	if actor == uuid.Nil || id == uuid.Nil {
		return common2.ErrInvalidInput
	}
	return s.transaction(ctx, func(tx PostWrite) error {
		post, err := ownedPost(ctx, tx.Records, actor, id)
		if err != nil {
			return err
		}
		if post.DeletedAt != nil {
			return nil
		}
		if tx.Assets != nil {
			if err := tx.Assets.RemovePostAssets(ctx, id); err != nil {
				return err
			}
		}
		now := time.Now().UTC()
		post.DeletedAt = &now
		post.Body = ""
		post.TripID = nil
		post.LocationID = nil
		post.HasTripAttachment = false
		post.TripDisplayFields = []enum.TripDisplayField{}
		post.RecruitmentType = nil
		post.Revision++
		return tx.Records.Update(ctx, post)
	})
}

func ownedPost(ctx context.Context, records PostRecords, actor, id uuid.UUID) (*model.Post, error) {
	post, err := records.Lock(ctx, id)
	if err != nil {
		return nil, err
	}
	if post.AuthorID == nil {
		return nil, common2.ErrNotFound
	}
	if *post.AuthorID != actor {
		if err := records.Authorize(ctx, actor, id); err != nil {
			return nil, err
		}
		return nil, common2.ErrForbidden
	}
	return post, nil
}

func invalidID(id *uuid.UUID) bool { return id != nil && *id == uuid.Nil }
func idScope(id *uuid.UUID) string {
	if id == nil {
		return "-"
	}
	return id.String()
}
func validateAssets(ids []uuid.UUID) error {
	return common2.ValidateAssetIDs(ids)
}
