package response

import "github.com/google/uuid"

type FollowUserProfile struct {
	ViewerIsFollowing bool      `json:"viewerIsFollowing"`
	ID                uuid.UUID `json:"id"`
	Username          string    `json:"username"`
	DisplayName       string    `json:"displayName"`
	AvatarURL         *string   `json:"avatarUrl,omitempty"`
}
