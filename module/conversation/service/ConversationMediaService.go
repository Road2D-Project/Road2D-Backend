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

type ConversationMediaReader interface {
	ListConversationMedia(context.Context, uuid.UUID, uuid.UUID, request.ListConversationMediaRequest, *repository.MediaCursor) ([]response.ConversationMedia, error)
}

type ConversationMediaService struct{ reads ConversationMediaReader }

func NewConversationMediaService(reads ConversationMediaReader) *ConversationMediaService {
	return &ConversationMediaService{reads: reads}
}

func (s *ConversationMediaService) ListMedia(ctx context.Context, actor, id uuid.UUID, query request.ListConversationMediaRequest) (*response.ConversationMediaListResponse, error) {
	if query.Limit == 0 {
		query.Limit = 30
	}
	if query.Limit < 1 || query.Limit > 100 || len(query.Cursor) > 512 ||
		(query.Type != "" && query.Type != "image" && query.Type != "video") || (query.SenderID != nil && *query.SenderID == uuid.Nil) {
		return nil, ErrInvalidQuery
	}
	var cursor *repository.MediaCursor
	if query.Cursor != "" {
		cursor = &repository.MediaCursor{Position: -1}
		decoded, err := base64.RawURLEncoding.DecodeString(query.Cursor)
		if err != nil || json.Unmarshal(decoded, cursor) != nil || cursor.MessageSeq <= 0 || cursor.Position < 0 || cursor.Position >= 6 {
			return nil, ErrInvalidQuery
		}
	}
	if s == nil || s.reads == nil {
		return nil, repository.ErrUnavailable
	}
	rows, err := s.reads.ListConversationMedia(ctx, actor, id, query, cursor)
	if err != nil {
		return nil, err
	}
	out := &response.ConversationMediaListResponse{Media: []response.ConversationMedia{}, HasMore: len(rows) > query.Limit}
	if out.HasMore {
		rows = rows[:query.Limit]
		last := rows[len(rows)-1]
		encoded, err := json.Marshal(repository.MediaCursor{MessageSeq: last.MessageSeq, Position: last.Position})
		if err != nil {
			return nil, err
		}
		out.NextCursor = base64.RawURLEncoding.EncodeToString(encoded)
	}
	out.Media = append(out.Media, rows...)
	return out, nil
}
