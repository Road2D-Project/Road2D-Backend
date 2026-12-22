package response

import (
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
)

type MessagePreview struct {
	SenderID        *uuid.UUID       `json:"senderId,omitempty"`
	SenderAvatarURL *string          `json:"senderAvatarUrl,omitempty"`
	Kind            enum.MessageKind `json:"kind" swaggertype:"string"`
	Text            *string          `json:"text,omitempty"`
	Deleted         bool             `json:"deleted"`
}
