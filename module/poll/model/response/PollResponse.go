package response

import (
	"Road-To-Destination-BE/module/poll/model"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
	"time"
)

type OptionResponse struct {
	ID        uuid.UUID `json:"id"`
	Kind      string    `json:"kind"`
	Label     string    `json:"label"`
	Position  int       `json:"position"`
	VoteCount int64     `json:"voteCount"`
}
type PollResponse struct {
	ID                 uuid.UUID        `json:"id"`
	ConversationID     uuid.UUID        `json:"conversationId"`
	MessageID          uuid.UUID        `json:"messageId"`
	CreatorID          *uuid.UUID       `json:"creatorId"`
	Question           string           `json:"question"`
	Status             enum.PollStatus  `json:"status" swaggertype:"string" enums:"open,closed,cancelled"`
	EndsAt             time.Time        `json:"endsAt"`
	ClosedAt           *time.Time       `json:"closedAt,omitempty"`
	CloseReason        string           `json:"closeReason,omitempty"`
	CancellationReason string           `json:"cancellationReason,omitempty"`
	Revision           int64            `json:"revision"`
	CreatedTime        time.Time        `json:"createdTime"`
	Options            []OptionResponse `json:"options"`
	TotalVotes         int64            `json:"totalVotes"`
	EligibleVoterCount int64            `json:"eligibleVoterCount"`
	ViewerOptionID     *uuid.UUID       `json:"viewerOptionId,omitempty"`
	CanVote            bool             `json:"canVote"`
	CanManage          bool             `json:"canManage"`
	IsExpired          bool             `json:"isExpired"`
	Result             *model.Result    `json:"result,omitempty"`
	Replayed           bool             `json:"replayed,omitempty"`
}
type PollListResponse struct {
	Items        []PollResponse `json:"items"`
	HasMore      bool           `json:"hasMore"`
	NextBeforeID *uuid.UUID     `json:"nextBeforeId,omitempty"`
}
