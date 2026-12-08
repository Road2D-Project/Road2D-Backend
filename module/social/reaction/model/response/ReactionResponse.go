package response

import (
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
)

type ReactionResponse struct {
	PostID uuid.UUID             `json:"postId"`
	Kind   enum.PostReactionKind `json:"kind" swaggertype:"string"`
}
