package service

import (
	"Road-To-Destination-BE/module/poll/model"
	"Road-To-Destination-BE/module/poll/model/request"
	"Road-To-Destination-BE/module/poll/model/response"
	"context"
	"github.com/google/uuid"
	"time"
)

type ConversationScope struct {
	ConversationID, TripID uuid.UUID
	CanManage              bool
	Now                    time.Time
}
type PollMessage struct {
	ID              uuid.UUID
	Seq             int64
	RequestHash     string
	IsPoll, Deleted bool
}
type ConversationContext interface {
	LockConversation(context.Context, uuid.UUID, uuid.UUID, bool) (ConversationScope, error)
	ReadConversation(context.Context, uuid.UUID, uuid.UUID) (ConversationScope, error)
	FindAttempt(context.Context, uuid.UUID) (*PollMessage, error)
	PublishMessage(context.Context, uuid.UUID, uuid.UUID, string) (PollMessage, error)
	AppendPollEvent(context.Context, string, uuid.UUID, uuid.UUID, int64, int64) error
}
type PollRecords interface {
	FindPollByMessage(context.Context, uuid.UUID) (*model.Poll, error)
	LockPoll(context.Context, uuid.UUID) (*model.Poll, error)
	InsertPoll(context.Context, *model.Poll) error
	SavePoll(context.Context, *model.Poll) error
}
type OptionRecords interface {
	InsertOptions(context.Context, []model.PollOption) error
	ReadOptions(context.Context, uuid.UUID) ([]model.PollOption, error)
}
type Tally struct {
	Counts                     map[uuid.UUID]int64
	EligibleVoters, TotalVotes int64
}
type VoteRecords interface {
	ReadVote(context.Context, uuid.UUID, uuid.UUID) (*uuid.UUID, error)
	SetVote(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, time.Time) error
	RemoveVote(context.Context, uuid.UUID, uuid.UUID) error
	ReadTally(context.Context, uuid.UUID, uuid.UUID) (Tally, error)
}
type PollWrite struct {
	Scope        ConversationScope
	Polls        PollRecords
	Options      OptionRecords
	Votes        VoteRecords
	Chat         ConversationContext
	DatabaseTime func(context.Context) (time.Time, error)
}
type PollTransaction func(context.Context, uuid.UUID, uuid.UUID, bool, func(PollWrite) error) error
type PollReader interface {
	FindConversationID(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, error)
	GetPoll(context.Context, uuid.UUID, uuid.UUID) (response.PollResponse, error)
	ListPolls(context.Context, uuid.UUID, uuid.UUID, request.ListPollsRequest) (response.PollListResponse, error)
}
