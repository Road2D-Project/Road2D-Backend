package model

import (
	"encoding/json"
	"time"

	authModel "Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/utils"
	"github.com/google/uuid"
)

const (
	EventCreated            = "notification.created"
	EventRead               = "notification.readUpdated"
	FollowCreated           = "user.followed"
	TripJoinRequested       = "trip.joinRequested"
	TripJoinAccepted        = "trip.joinAccepted"
	TripJoinRejected        = "trip.joinRejected"
	TripInvitationCreated   = "trip.invitationCreated"
	TripInvitationSuggested = "trip.invitationSuggested"
	TripSuggestionRejected  = "trip.invitationSuggestionRejected"
	TripInvitationAccepted  = "trip.invitationAccepted"
	TripInvitationDeclined  = "trip.invitationDeclined"
	PostReacted             = "post.reacted"
	PostCommented           = "post.commented"
	PostReplied             = "post.replied"
	PostRated               = "post.rated"
	FriendRequested         = "friend.requested"
	FriendAccepted          = "friend.accepted"
)

func Category(kind string) string {
	switch kind {
	case FollowCreated, PostReacted, PostCommented, PostReplied, PostRated, FriendAccepted:
		return "community"
	case FriendRequested, TripJoinRequested, TripJoinAccepted, TripJoinRejected, TripInvitationCreated, TripInvitationSuggested, TripSuggestionRejected, TripInvitationAccepted, TripInvitationDeclined:
		return "invitations"
	default:
		return "explore"
	}
}

func TypesInCategory(category string) []string {
	switch category {
	case "community":
		return []string{FollowCreated, PostReacted, PostCommented, PostReplied, PostRated, FriendAccepted}
	case "invitations":
		return []string{FriendRequested, TripJoinRequested, TripJoinAccepted, TripJoinRejected, TripInvitationCreated, TripInvitationSuggested, TripSuggestionRejected, TripInvitationAccepted, TripInvitationDeclined}
	default:
		return nil
	}
}

// Notification is the recipient's durable inbox; outbox rows only deliver changes.
type Notification struct {
	utils.Base
	RecipientID uuid.UUID       `json:"-" gorm:"type:uuid;not null;index:idx_notifications_unread,where:read_at IS NULL"`
	Recipient   *authModel.User `json:"-" gorm:"foreignKey:RecipientID;constraint:OnDelete:CASCADE;"`
	ActorID     *uuid.UUID      `json:"-" gorm:"type:uuid"`
	Actor       *authModel.User `json:"-" gorm:"foreignKey:ActorID;constraint:OnDelete:SET NULL;"`
	Type        string          `json:"type" gorm:"type:varchar(64);not null"`
	Data        json.RawMessage `json:"data" gorm:"type:jsonb;not null" swaggertype:"object"`
	ReadAt      *time.Time      `json:"readAt"`
}

type Data struct {
	TripID    *uuid.UUID `json:"tripId,omitempty"`
	TripName  string     `json:"tripName,omitempty"`
	UserID    *uuid.UUID `json:"userId,omitempty"`
	PostID    *uuid.UUID `json:"postId,omitempty"`
	CommentID *uuid.UUID `json:"commentId,omitempty"`
}

// ReadUpdate is an invalidation hint for all=true; clients refetch their inbox.
type ReadUpdate struct {
	NotificationID *uuid.UUID `json:"notificationId,omitempty"`
	All            bool       `json:"all"`
	ReadAt         time.Time  `json:"readAt"`
}
