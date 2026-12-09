package model

import (
	"github.com/google/uuid"
	"time"
)

type OptionResult struct {
	OptionID  uuid.UUID `json:"optionId"`
	Label     string    `json:"label"`
	VoteCount int64     `json:"voteCount"`
}
type Result struct {
	ClosedAt           time.Time      `json:"closedAt"`
	EligibleVoterCount int64          `json:"eligibleVoterCount"`
	TotalVotes         int64          `json:"totalVotes"`
	Options            []OptionResult `json:"options"`
	WinnerOptionIDs    []uuid.UUID    `json:"winnerOptionIds"`
	IsTie              bool           `json:"isTie"`
}
