package response

import "github.com/google/uuid"

type FollowResponse struct {
	UserID    uuid.UUID `json:"userId"`
	Following bool      `json:"following"`
}
