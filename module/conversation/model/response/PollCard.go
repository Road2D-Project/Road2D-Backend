package response

import (
	"github.com/google/uuid"
	"time"
)

type PollCardOption struct {
	ID        uuid.UUID `json:"id"`
	Label     string    `json:"label"`
	VoteCount int64     `json:"voteCount"`
}

// PollCard is Conversation's consumer-owned projection, not a Poll entity.
type PollCard struct {
	ID             uuid.UUID        `json:"id"`
	Question       string           `json:"question"`
	Status         string           `json:"status"`
	EndsAt         time.Time        `json:"endsAt"`
	Revision       int64            `json:"revision"`
	Options        []PollCardOption `json:"options"`
	TotalVotes     int64            `json:"totalVotes"`
	ViewerOptionID *uuid.UUID       `json:"viewerOptionId,omitempty"`
	CanVote        bool             `json:"canVote"`
	CanManage      bool             `json:"canManage"`
	IsExpired      bool             `json:"isExpired"`
}
