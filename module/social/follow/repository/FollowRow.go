package repository

import (
	"github.com/google/uuid"
	"time"
)

type FollowRow struct {
	ID                uuid.UUID
	UserID            uuid.UUID
	Username          string
	DisplayName       string
	AvatarPath        *string
	CreatedAt         time.Time
	ViewerIsFollowing bool
}
