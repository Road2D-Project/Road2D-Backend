package response

import (
	"time"

	"github.com/google/uuid"
)

// ConversationLink groups the URLs from one live message or media caption.
type ConversationLink struct {
	SenderAvatarURL *string    `json:"senderAvatarUrl,omitempty"`
	MessageID       uuid.UUID  `json:"messageId"`
	MessageSeq      int64      `json:"messageSeq"`
	Text            string     `json:"text"`
	URLs            []string   `json:"urls"`
	SenderID        *uuid.UUID `json:"senderId"`
	SenderUsername  *string    `json:"senderUsername"`
	CreatedTime     time.Time  `json:"createdTime"`
	EditedAt        *time.Time `json:"editedAt,omitempty"`
}
