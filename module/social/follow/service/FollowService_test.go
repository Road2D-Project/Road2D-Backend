package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"Road-To-Destination-BE/module/social/follow/repository"
	"Road-To-Destination-BE/module/social/internal/common"
	"github.com/google/uuid"
)

type followRowsStub struct{ rows []repository.FollowRow }

func (r followRowsStub) List(context.Context, uuid.UUID, uuid.UUID, bool, string, *common.Boundary, int) ([]repository.FollowRow, error) {
	return r.rows, nil
}

func TestFollowListSignsOnlyVisiblePageAndFailsClosedForInvalidAvatar(t *testing.T) {
	codec, err := common.NewCursorCodec([]byte(strings.Repeat("s", 32)))
	if err != nil {
		t.Fatal(err)
	}
	badPath := "../not-an-avatar.png"
	reader := followRowsStub{rows: []repository.FollowRow{
		{ID: uuid.New(), UserID: uuid.New(), Username: "first", CreatedAt: time.Now().UTC()},
		{ID: uuid.New(), UserID: uuid.New(), Username: "second", AvatarPath: &badPath, CreatedAt: time.Now().UTC().Add(-time.Second)},
	}}
	svc := NewFollowService(nil, reader, codec)
	page, err := svc.List(t.Context(), uuid.New(), uuid.New(), true, "", common.PageQuery{Limit: 1})
	if err != nil || len(page.Items) != 1 || !page.HasMore || page.NextCursor == "" {
		t.Fatalf("lookahead avatar affected visible page: %+v, %v", page, err)
	}
	reader.rows = reader.rows[1:]
	svc = NewFollowService(nil, reader, codec)
	if _, err := svc.List(t.Context(), uuid.New(), uuid.New(), true, "", common.PageQuery{Limit: 1}); !errors.Is(err, common.ErrMediaUnavailable) {
		t.Fatalf("invalid avatar accepted: %v", err)
	}
}
