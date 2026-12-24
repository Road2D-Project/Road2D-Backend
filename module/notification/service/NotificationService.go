package service

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/notification/model"
	"Road-To-Destination-BE/module/notification/model/request"
	"Road-To-Destination-BE/module/notification/model/response"
	"Road-To-Destination-BE/module/notification/repository"
	"context"
	"encoding/base64"
	"encoding/json"
	"github.com/google/uuid"
)

type Inbox interface {
	ListFiltered(context.Context, uuid.UUID, *repository.Boundary, bool, int, string, string) ([]model.Notification, response.UnreadCounts, error)
	UnreadCounts(context.Context, uuid.UUID) (response.UnreadCounts, error)
	Get(context.Context, uuid.UUID, uuid.UUID) (*model.Notification, error)
	MarkRead(context.Context, uuid.UUID, uuid.UUID) (model.ReadUpdate, error)
	MarkAllRead(context.Context, uuid.UUID) (model.ReadUpdate, error)
}

type NotificationService struct {
	inbox   Inbox
	avatars *userview.AvatarResolver
}

func NewNotificationService(inbox Inbox, avatars *userview.AvatarResolver) *NotificationService {
	return &NotificationService{inbox: inbox, avatars: avatars}
}

type cursor struct {
	User     uuid.UUID           `json:"user"`
	Unread   bool                `json:"unread"`
	Before   repository.Boundary `json:"before"`
	Category string              `json:"category,omitempty"`
	Type     string              `json:"type,omitempty"`
}

func decodeCursor(value string, user uuid.UUID, unread bool, category, kind string) (*repository.Boundary, error) {
	if value == "" {
		return nil, nil
	}
	if len(value) > 1024 {
		return nil, ErrInvalidInput
	}
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil, ErrInvalidInput
	}
	var token cursor
	if json.Unmarshal(raw, &token) != nil || token.User != user || token.Unread != unread || token.Category != category || token.Type != kind || token.Before.ID == uuid.Nil || token.Before.CreatedAt.IsZero() {
		return nil, ErrInvalidInput
	}
	return &token.Before, nil
}

func project(row model.Notification) response.NotificationResponse {
	result := response.NotificationResponse{ID: row.ID, Type: row.Type, Category: model.Category(row.Type), Data: row.Data, CreatedAt: row.CreatedAt, ReadAt: row.ReadAt}
	if row.Actor != nil {
		result.Actor = &response.Actor{ID: row.Actor.ID, Username: row.Actor.Username, DisplayName: row.Actor.ProfileDisplayName()}
	}
	result.Title, result.Body = notificationText(row, result.Actor)
	return result
}

func (s *NotificationService) List(ctx context.Context, user uuid.UUID, input request.ListRequest) (response.ListResponse, error) {
	result := response.ListResponse{Items: make([]response.NotificationResponse, 0)}
	if user == uuid.Nil || input.Limit < 1 || input.Limit > 100 || (input.Category != "" && input.Category != "community" && input.Category != "explore" && input.Category != "invitations") || len(input.Type) > 64 {
		return result, ErrInvalidInput
	}
	before, err := decodeCursor(input.Cursor, user, input.UnreadOnly, input.Category, input.Type)
	if err != nil {
		return result, err
	}
	rows, counts, err := s.inbox.ListFiltered(ctx, user, before, input.UnreadOnly, input.Limit+1, input.Category, input.Type)
	if err != nil {
		return result, err
	}
	result.UnreadCounts = counts
	result.UnreadCount = counts.Community + counts.Explore + counts.Invitations
	result.HasMore = len(rows) > input.Limit
	if result.HasMore {
		rows = rows[:input.Limit]
	}
	for _, row := range rows {
		result.Items = append(result.Items, project(row))
	}
	if err := s.avatars.Resolve(ctx, userview.Targets(result.Items)); err != nil {
		return result, err
	}
	if result.HasMore {
		last := rows[len(rows)-1]
		raw, err := json.Marshal(cursor{User: user, Unread: input.UnreadOnly, Category: input.Category, Type: input.Type, Before: repository.Boundary{CreatedAt: last.CreatedAt, ID: last.ID}})
		if err != nil {
			return result, err
		}
		result.NextCursor = base64.RawURLEncoding.EncodeToString(raw)
	}
	return result, nil
}

func (s *NotificationService) UnreadCounts(ctx context.Context, user uuid.UUID) (response.UnreadCounts, error) {
	if user == uuid.Nil {
		return response.UnreadCounts{}, ErrInvalidInput
	}
	return s.inbox.UnreadCounts(ctx, user)
}

func (s *NotificationService) Get(ctx context.Context, user, id uuid.UUID) (*response.NotificationResponse, error) {
	if user == uuid.Nil || id == uuid.Nil {
		return nil, ErrInvalidInput
	}
	row, err := s.inbox.Get(ctx, user, id)
	if err != nil {
		return nil, err
	}
	result := project(*row)
	if err := s.avatars.Resolve(ctx, result.AvatarTargets()); err != nil {
		return nil, err
	}
	return &result, nil
}

func (s *NotificationService) MarkRead(ctx context.Context, user, id uuid.UUID) (model.ReadUpdate, error) {
	if user == uuid.Nil || id == uuid.Nil {
		return model.ReadUpdate{}, ErrInvalidInput
	}
	return s.inbox.MarkRead(ctx, user, id)
}

func (s *NotificationService) MarkAllRead(ctx context.Context, user uuid.UUID) (model.ReadUpdate, error) {
	if user == uuid.Nil {
		return model.ReadUpdate{}, ErrInvalidInput
	}
	return s.inbox.MarkAllRead(ctx, user)
}
