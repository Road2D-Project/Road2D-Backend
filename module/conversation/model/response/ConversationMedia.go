package response

import (
	"time"

	"github.com/google/uuid"
)

type ConversationMedia struct {
	SenderAvatarURL *string `json:"senderAvatarUrl,omitempty"`
	MessageAsset
	MessageID      uuid.UUID  `json:"messageId"`
	MessageSeq     int64      `json:"messageSeq"`
	SenderID       *uuid.UUID `json:"senderId"`
	SenderUsername *string    `json:"senderUsername"`
	CreatedTime    time.Time  `json:"createdTime"`
}
