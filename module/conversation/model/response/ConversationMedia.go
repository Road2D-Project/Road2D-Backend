package response

import (
	"time"

	"github.com/google/uuid"
)

type ConversationMedia struct {
	MessageAsset
	MessageID      uuid.UUID  `json:"messageId"`
	MessageSeq     int64      `json:"messageSeq"`
	SenderID       *uuid.UUID `json:"senderId"`
	SenderUsername *string    `json:"senderUsername"`
	CreatedTime    time.Time  `json:"createdTime"`
}
