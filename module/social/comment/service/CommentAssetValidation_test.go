package service_test

import (
	"Road-To-Destination-BE/module/social/comment/model/request"
	"Road-To-Destination-BE/module/social/comment/service"
	"Road-To-Destination-BE/module/social/internal/common"
	"errors"
	"github.com/google/uuid"
	"testing"
)

func TestCommentPatchRejectsEmptyNullAndDuplicateAssetsBeforeWriting(t *testing.T) {
	svc := service.NewCommentService(nil, nil, nil)
	actor, post, id, asset := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	cases := []request.UpdateCommentRequest{
		{ExpectedRevision: 1},
		{ExpectedRevision: 1, Body: common.Optional[string]{Present: true, Null: true}},
		{ExpectedRevision: 1, Body: common.Optional[string]{Present: true, Value: "   "}},
		{ExpectedRevision: 1, AssetIDs: common.Optional[[]uuid.UUID]{Present: true, Null: true}},
		{ExpectedRevision: 1, AssetIDs: common.Optional[[]uuid.UUID]{Present: true, Value: []uuid.UUID{asset, asset}}},
		{ExpectedRevision: 1, AssetIDs: common.Optional[[]uuid.UUID]{Present: true, Value: []uuid.UUID{uuid.Nil}}},
	}
	for _, input := range cases {
		if _, err := svc.Update(t.Context(), actor, post, id, input); !errors.Is(err, common.ErrInvalidInput) {
			t.Fatalf("invalid patch reached transaction: %v", err)
		}
	}
	if _, err := svc.Create(t.Context(), actor, post, request.CreateCommentRequest{ClientOperationID: uuid.New(), Body: "", AssetIDs: []uuid.UUID{asset}}); !errors.Is(err, common.ErrInvalidInput) {
		t.Fatalf("media-only comment: %v", err)
	}
}
