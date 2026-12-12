package request

import "github.com/google/uuid"

type ListConversationMediaRequest struct {
	Type     string     `form:"type"`
	SenderID *uuid.UUID `form:"senderId,parser=encoding.TextUnmarshaler"`
	Cursor   string     `form:"cursor"`
	Limit    int        `form:"limit"`
}
