package model

import "github.com/google/uuid"

const (
	EventMessageCreated     = "chat.messageCreated"
	EventMessageUpdated     = "chat.messageUpdated"
	EventMessageDeleted     = "chat.messageDeleted"
	EventReadUpdated        = "chat.readUpdated"
	EventPreferencesUpdated = "chat.preferencesUpdated"
	EventInfoUpdated        = "chat.conversationInfoUpdated"
	EventPollUpdated        = "poll.updated"
	EventPollClosed         = "poll.closed"
	EventPollCancelled      = "poll.cancelled"
)

// ConversationEventPayload is an invalidation hint, never message content.
type ConversationEventPayload struct {
	PollID     *uuid.UUID `json:"pollId,omitempty"`
	MessageID  *uuid.UUID `json:"messageId,omitempty"`
	MessageSeq *int64     `json:"messageSeq,omitempty"`
	Revision   *int64     `json:"revision,omitempty"`
	UserID     *uuid.UUID `json:"userId,omitempty"`
}
