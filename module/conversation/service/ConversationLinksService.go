package service

import (
	"context"
	"encoding/base64"
	"encoding/json"

	"Road-To-Destination-BE/module/conversation/model/request"
	"Road-To-Destination-BE/module/conversation/model/response"
	"Road-To-Destination-BE/module/conversation/repository"
	"github.com/google/uuid"
)

type ConversationLinksReader interface {
	ListConversationLinks(context.Context, uuid.UUID, uuid.UUID, *int64, int) ([]response.ConversationLink, error)
}

type ConversationLinksService struct{ reads ConversationLinksReader }

type conversationLinksCursor struct {
	ViewerID       uuid.UUID `json:"viewerId"`
	ConversationID uuid.UUID `json:"conversationId"`
	MessageSeq     int64     `json:"messageSeq"`
}

func NewConversationLinksService(reads ConversationLinksReader) *ConversationLinksService {
	return &ConversationLinksService{reads: reads}
}

func (s *ConversationLinksService) ListLinks(ctx context.Context, actor, id uuid.UUID, query request.ListConversationLinksRequest) (*response.ConversationLinksListResponse, error) {
	if query.Limit == 0 {
		query.Limit = 30
	}
	if actor == uuid.Nil || id == uuid.Nil || query.Limit < 1 || query.Limit > 100 || len(query.Cursor) > 512 {
		return nil, ErrInvalidQuery
	}
	var beforeSeq *int64
	if query.Cursor != "" {
		var cursor conversationLinksCursor
		decoded, err := base64.RawURLEncoding.DecodeString(query.Cursor)
		if err != nil || json.Unmarshal(decoded, &cursor) != nil || cursor.ViewerID != actor || cursor.ConversationID != id || cursor.MessageSeq <= 0 {
			return nil, ErrInvalidQuery
		}
		beforeSeq = &cursor.MessageSeq
	}
	if s == nil || s.reads == nil {
		return nil, repository.ErrUnavailable
	}
	rows, err := s.reads.ListConversationLinks(ctx, actor, id, beforeSeq, query.Limit)
	if err != nil {
		return nil, err
	}
	out := &response.ConversationLinksListResponse{Links: []response.ConversationLink{}, HasMore: len(rows) > query.Limit}
	if out.HasMore {
		rows = rows[:query.Limit]
		last := rows[len(rows)-1]
		encoded, err := json.Marshal(conversationLinksCursor{ViewerID: actor, ConversationID: id, MessageSeq: last.MessageSeq})
		if err != nil {
			return nil, err
		}
		out.NextCursor = base64.RawURLEncoding.EncodeToString(encoded)
	}
	out.Links = append(out.Links, rows...)
	return out, nil
}
