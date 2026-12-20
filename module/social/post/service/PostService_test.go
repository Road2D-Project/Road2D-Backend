package service_test

import (
	common2 "Road-To-Destination-BE/module/social/internal/common"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"Road-To-Destination-BE/module/social/post/model"
	"Road-To-Destination-BE/module/social/post/model/request"
	"Road-To-Destination-BE/module/social/post/model/response"
	"Road-To-Destination-BE/module/social/post/service"
	"Road-To-Destination-BE/utils"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

type postRecordsStub struct {
	post             *model.Post
	attempt          *model.Post
	updates, inserts int
	calls            *[]string
}

func (s *postRecordsStub) FindAttempt(context.Context, uuid.UUID, uuid.UUID) (*model.Post, error) {
	return s.attempt, nil
}
func (s *postRecordsStub) Lock(context.Context, uuid.UUID) (*model.Post, error) {
	if s.calls != nil {
		*s.calls = append(*s.calls, "post")
	}
	copy := *s.post
	return &copy, nil
}
func (s *postRecordsStub) Authorize(context.Context, uuid.UUID, uuid.UUID) error { return nil }
func (s *postRecordsStub) Insert(_ context.Context, post *model.Post) error {
	s.inserts++
	post.ID = uuid.New()
	copy := *post
	s.post, s.attempt = &copy, &copy
	return nil
}
func (s *postRecordsStub) Update(_ context.Context, post *model.Post) error {
	s.updates++
	copy := *post
	s.post = &copy
	return nil
}
func (s *postRecordsStub) Get(context.Context, uuid.UUID, uuid.UUID) (response.PostResponse, error) {
	return response.PostResponse{ID: s.post.ID, Body: s.post.Body, Revision: s.post.Revision}, nil
}
func (s *postRecordsStub) List(context.Context, uuid.UUID, model.ListFilter, *common2.Boundary, int) ([]response.PostResponse, error) {
	return nil, nil
}

type linksStub struct {
	calls *[]string
	err   error
	count int
}

func (s *linksStub) ValidateAndLockTripAttachment(context.Context, uuid.UUID, uuid.UUID) error {
	s.count++
	if s.calls != nil {
		*s.calls = append(*s.calls, "trip")
	}
	return s.err
}
func (s *linksStub) ValidateAndLockCatalogLocation(context.Context, uuid.UUID) error { return s.err }
func postTestService(t *testing.T, records *postRecordsStub, links *linksStub) *service.PostService {
	t.Helper()
	codec, err := common2.NewCursorCodec([]byte(strings.Repeat("a", 32)))
	if err != nil {
		t.Fatal(err)
	}
	tx := func(ctx context.Context, run func(service.PostWrite) error) error {
		return run(service.PostWrite{Records: records, Links: links})
	}
	return service.NewPostService(tx, records, codec)
}

func TestPostCreateReplayDoesNotRevalidateLostTripMembership(t *testing.T) {
	actor, trip := uuid.New(), uuid.New()
	audience := enum.PostAudienceAuthenticated
	records, links := &postRecordsStub{}, &linksStub{}
	s := postTestService(t, records, links)
	in := request.CreatePostRequest{Type: enum.PostTypeTrip, ClientOperationID: uuid.New(), Audience: &audience, TripID: &trip}
	first, err := s.Create(t.Context(), actor, in)
	if err != nil {
		t.Fatal(err)
	}
	links.err = common2.ErrNotFound
	replay, err := s.Create(t.Context(), actor, in)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != replay.ID || !replay.Replayed || records.inserts != 1 || links.count != 1 {
		t.Fatal("idempotent replay validated a new link or inserted again")
	}
}

func TestPostPatchLocksTripBeforePostAndRejectsStaleRevision(t *testing.T) {
	actor, trip, operation := uuid.New(), uuid.New(), uuid.New()
	calls := []string{}
	records := &postRecordsStub{post: &model.Post{Base: utils.Base{ID: uuid.New()}, AuthorID: &actor, Type: enum.PostTypeTrip, TripID: &trip, HasTripAttachment: true, Body: "existing", Revision: 1, ClientOperationID: operation}, calls: &calls}
	links := &linksStub{calls: &calls}
	s := postTestService(t, records, links)
	in := request.UpdatePostRequest{ExpectedRevision: 1, TripID: common2.Optional[uuid.UUID]{Present: true, Value: trip}}
	if _, err := s.Update(t.Context(), actor, records.post.ID, in); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"trip", "post"}) || records.post.ClientOperationID != operation || records.post.AuthorID == nil || *records.post.AuthorID != actor {
		t.Fatal("lock order or immutable creation identity changed")
	}
	if _, err := s.Update(t.Context(), actor, records.post.ID, in); !errors.Is(err, common2.ErrConflict) {
		t.Fatalf("stale revision: %v", err)
	}
	if records.updates != 1 {
		t.Fatal("stale write changed the post")
	}
}

func TestPostPatchCannotClearItsOnlyTripContentOrAcceptNullBody(t *testing.T) {
	actor, trip := uuid.New(), uuid.New()
	records := &postRecordsStub{post: &model.Post{Base: utils.Base{ID: uuid.New()}, AuthorID: &actor, Type: enum.PostTypeTrip, Revision: 1, TripID: &trip, HasTripAttachment: true}}
	s := postTestService(t, records, &linksStub{})
	for _, in := range []request.UpdatePostRequest{
		{ExpectedRevision: 1, TripID: common2.Optional[uuid.UUID]{Present: true, Null: true}},
		{ExpectedRevision: 1, Body: common2.Optional[string]{Present: true, Null: true}},
	} {
		if _, err := s.Update(t.Context(), actor, records.post.ID, in); !errors.Is(err, common2.ErrInvalidInput) {
			t.Fatalf("invalid patch: %v", err)
		}
	}
	if records.updates != 0 {
		t.Fatal("invalid patch was persisted")
	}
}

func (s *linksStub) ValidateAndLockRecruitmentTrip(ctx context.Context, actor, id uuid.UUID) error {
	return s.ValidateAndLockTripAttachment(ctx, actor, id)
}

func TestPostCreateRetriesLegacyPayloadWithoutAcceptingNewDisplayMetadata(t *testing.T) {
	actor, trip := uuid.New(), uuid.New()
	audience := enum.PostAudienceAuthenticated
	records, links := &postRecordsStub{}, &linksStub{}
	svc := postTestService(t, records, links)
	input := request.CreatePostRequest{Type: enum.PostTypeTrip, ClientOperationID: uuid.New(), Audience: &audience, TripID: &trip}
	first, err := svc.Create(t.Context(), actor, input)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := common2.RequestHash(struct {
		Body               string
		Audience           any
		TripID, LocationID *uuid.UUID
		AssetIDs           []uuid.UUID
	}{"", audience, &trip, nil, []uuid.UUID{}})
	if err != nil {
		t.Fatal(err)
	}
	records.attempt.RequestHash = legacy
	replay, err := svc.Create(t.Context(), actor, input)
	if err != nil || !replay.Replayed || replay.ID != first.ID || records.inserts != 1 {
		t.Fatalf("legacy retry duplicated/conflicted: %+v %v", replay, err)
	}
	input.TripDisplayFields = []enum.TripDisplayField{enum.TripDisplayStatus}
	if _, err := svc.Create(t.Context(), actor, input); !errors.Is(err, common2.ErrIdempotencyConflict) {
		t.Fatalf("new display metadata matched legacy attempt: %v", err)
	}
}
