package response

import (
	"Road-To-Destination-BE/module/authentication/userview"
	"encoding/json"
	"github.com/google/uuid"
	"time"
)

type Actor struct {
	ID          uuid.UUID `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"displayName"`
	AvatarURL   *string   `json:"avatarUrl,omitempty"`
}

type NotificationResponse struct {
	ID        uuid.UUID       `json:"id"`
	Type      string          `json:"type"`
	Category  string          `json:"category"`
	Title     string          `json:"title"`
	Body      string          `json:"body"`
	Actor     *Actor          `json:"actor"`
	Data      json.RawMessage `json:"data" swaggertype:"object"`
	CreatedAt time.Time       `json:"createdAt"`
	ReadAt    *time.Time      `json:"readAt"`
}

func (r *NotificationResponse) AvatarTargets() []userview.AvatarTarget {
	if r.Actor == nil {
		return nil
	}
	return []userview.AvatarTarget{{UserID: r.Actor.ID, URL: &r.Actor.AvatarURL}}
}

type ListResponse struct {
	Items        []NotificationResponse `json:"items"`
	HasMore      bool                   `json:"hasMore"`
	NextCursor   string                 `json:"nextCursor,omitempty"`
	UnreadCount  int64                  `json:"unreadCount"`
	UnreadCounts UnreadCounts           `json:"unreadCounts"`
}

type UnreadCounts struct {
	Community   int64 `json:"community"`
	Explore     int64 `json:"explore"`
	Invitations int64 `json:"invitations"`
}
