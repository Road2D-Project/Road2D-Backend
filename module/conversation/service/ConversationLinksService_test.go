package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"Road-To-Destination-BE/module/conversation/model/request"
	"Road-To-Destination-BE/module/conversation/model/response"
	"github.com/google/uuid"
)

type linksReaderStub struct {
	rows      []response.ConversationLink
	calls     int
	beforeSeq *int64
	limit     int
}

func (r *linksReaderStub) ListConversationLinks(_ context.Context, _, _ uuid.UUID, beforeSeq *int64, limit int) ([]response.ConversationLink, error) {
	r.calls++
	r.beforeSeq, r.limit = beforeSeq, limit
	return r.rows, nil
}

func TestConversationLinksPaginationScopesCursorToViewerAndConversation(t *testing.T) {
	actor, conversation := uuid.New(), uuid.New()
	reader := &linksReaderStub{rows: []response.ConversationLink{{MessageSeq: 10}, {MessageSeq: 3}}}
	svc := NewConversationLinksService(reader)
	first, err := svc.ListLinks(t.Context(), actor, conversation, request.ListConversationLinksRequest{Limit: 1})
	if err != nil || len(first.Links) != 1 || !first.HasMore || first.NextCursor == "" || reader.beforeSeq != nil || reader.limit != 1 {
		t.Fatalf("first page: %+v, %v", first, err)
	}
	reader.rows = nil
	second, err := svc.ListLinks(t.Context(), actor, conversation, request.ListConversationLinksRequest{Cursor: first.NextCursor})
	if err != nil || second.Links == nil || len(second.Links) != 0 || second.HasMore || second.NextCursor != "" || reader.beforeSeq == nil || *reader.beforeSeq != 10 || reader.limit != 30 {
		t.Fatalf("second page: %+v, %v", second, err)
	}
	for _, ids := range [][2]uuid.UUID{{uuid.New(), conversation}, {actor, uuid.New()}} {
		if _, err := svc.ListLinks(t.Context(), ids[0], ids[1], request.ListConversationLinksRequest{Cursor: first.NextCursor}); !errors.Is(err, ErrInvalidQuery) {
			t.Fatalf("cursor accepted for another scope: %v", err)
		}
	}
	if reader.calls != 2 {
		t.Fatal("invalid cursor reached reader")
	}
}

func TestConversationLinksRejectsInvalidQueriesBeforeReading(t *testing.T) {
	reader := &linksReaderStub{}
	svc := NewConversationLinksService(reader)
	for _, query := range []request.ListConversationLinksRequest{
		{Limit: -1}, {Limit: 101}, {Cursor: "bad"}, {Cursor: "e30"}, {Cursor: strings.Repeat("a", 513)},
	} {
		if _, err := svc.ListLinks(t.Context(), uuid.New(), uuid.New(), query); !errors.Is(err, ErrInvalidQuery) {
			t.Fatalf("invalid query accepted: %v", err)
		}
	}
	if _, err := svc.ListLinks(t.Context(), uuid.Nil, uuid.New(), request.ListConversationLinksRequest{}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("nil viewer accepted: %v", err)
	}
	if reader.calls != 0 {
		t.Fatal("invalid query reached reader")
	}
}
