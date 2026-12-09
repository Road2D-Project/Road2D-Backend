package service

import (
	"Road-To-Destination-BE/module/poll/model"
	"Road-To-Destination-BE/module/poll/model/request"
	"Road-To-Destination-BE/module/poll/model/response"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/google/uuid"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	EventPollCreated   = "chat.messageCreated"
	EventPollUpdated   = "poll.updated"
	EventPollClosed    = "poll.closed"
	EventPollCancelled = "poll.cancelled"
)

type PollService struct {
	transaction PollTransaction
	reads       PollReader
}

func NewPollService(transaction PollTransaction, reads PollReader) *PollService {
	return &PollService{transaction, reads}
}

func trimText(text string, max int) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" || !utf8.ValidString(text) || utf8.RuneCountInString(text) > max {
		return "", ErrInvalidInput
	}
	return text, nil
}
func normalizeCreate(in request.CreatePollRequest) (request.CreatePollRequest, string, error) {
	if in.ClientMessageID == uuid.Nil || in.EndsAt.IsZero() || len(in.Options) < 2 || len(in.Options) > 10 {
		return in, "", ErrInvalidInput
	}
	var err error
	in.Question, err = trimText(in.Question, 500)
	if err != nil {
		return in, "", err
	}
	in.EndsAt = in.EndsAt.UTC().Truncate(time.Microsecond)
	// Copy before normalizing; retries must not mutate the caller's request slice.
	in.Options = append([]request.TextOption(nil), in.Options...)
	seen := map[string]bool{}
	for i := range in.Options {
		if in.Options[i].Kind != "text" {
			return in, "", ErrInvalidInput
		}
		in.Options[i].Label, err = trimText(in.Options[i].Label, 200)
		if err != nil {
			return in, "", err
		}
		key := normalizeLabel(in.Options[i].Label)
		if seen[key] {
			return in, "", ErrInvalidInput
		}
		seen[key] = true
	}
	encoded, err := json.Marshal(struct {
		Question string
		EndsAt   time.Time
		Options  []request.TextOption
	}{in.Question, in.EndsAt, in.Options})
	if err != nil {
		return in, "", err
	}
	hash := sha256.Sum256(encoded)
	return in, hex.EncodeToString(hash[:]), nil
}
func normalizeLabel(label string) string {
	return cases.Fold().String(norm.NFC.String(strings.Join(strings.Fields(label), " ")))
}

func (s *PollService) CreatePoll(ctx context.Context, actor, conversation uuid.UUID, input request.CreatePollRequest) (response.PollResponse, error) {
	if actor == uuid.Nil || conversation == uuid.Nil {
		return response.PollResponse{}, ErrInvalidInput
	}
	in, hash, err := normalizeCreate(input)
	if err != nil {
		return response.PollResponse{}, err
	}
	var id uuid.UUID
	var replayed bool
	err = s.transaction(ctx, actor, conversation, false, func(tx PollWrite) error {
		previous, err := tx.Chat.FindAttempt(ctx, in.ClientMessageID)
		if err != nil {
			return err
		}
		if previous != nil {
			if !previous.IsPoll || previous.RequestHash != hash {
				return ErrIdempotencyConflict
			}
			if previous.Deleted {
				return ErrConflict
			}
			row, err := tx.Polls.FindPollByMessage(ctx, previous.ID)
			if err != nil {
				return err
			}
			id, replayed = row.ID, true
			return nil
		}
		now, err := tx.DatabaseTime(ctx)
		if err != nil {
			return err
		}
		if !in.EndsAt.After(now) {
			return ErrInvalidInput
		}
		message, err := tx.Chat.PublishMessage(ctx, actor, in.ClientMessageID, hash)
		if err != nil {
			return err
		}
		row := model.Poll{MessageID: message.ID, ConversationID: conversation, TripID: tx.Scope.TripID, CreatorID: &actor, Question: in.Question, Status: enum.PollStatusOpen, EndsAt: in.EndsAt, Revision: 1}
		row.CreatedAt, row.UpdatedAt = now, now
		if err := tx.Polls.InsertPoll(ctx, &row); err != nil {
			return err
		}
		options := make([]model.PollOption, 0, len(in.Options))
		for position, option := range in.Options {
			options = append(options, model.PollOption{PollID: row.ID, Kind: "text", Label: option.Label, NormalizedLabel: normalizeLabel(option.Label), Position: position})
		}
		if err := tx.Options.InsertOptions(ctx, options); err != nil {
			return err
		}
		if err := tx.Chat.AppendPollEvent(ctx, EventPollCreated, row.ID, row.MessageID, message.Seq, row.Revision); err != nil {
			return err
		}
		id, replayed = row.ID, false
		return nil
	})
	if err != nil {
		return response.PollResponse{}, err
	}
	view, err := s.reads.GetPoll(ctx, actor, id)
	view.Replayed = replayed
	return view, err
}

func (s *PollService) GetPoll(ctx context.Context, actor, id uuid.UUID) (response.PollResponse, error) {
	if actor == uuid.Nil || id == uuid.Nil {
		return response.PollResponse{}, ErrInvalidInput
	}
	return s.reads.GetPoll(ctx, actor, id)
}
func (s *PollService) ListPolls(ctx context.Context, actor, conversation uuid.UUID, in request.ListPollsRequest) (response.PollListResponse, error) {
	if in.Limit == 0 {
		in.Limit = 20
	}
	if actor == uuid.Nil || conversation == uuid.Nil || in.Limit < 1 || in.Limit > 50 || (in.BeforeID != nil && *in.BeforeID == uuid.Nil) {
		return response.PollListResponse{}, ErrInvalidInput
	}
	if in.Status != "" && in.Status != "open" && in.Status != "closed" && in.Status != "cancelled" {
		return response.PollListResponse{}, ErrInvalidInput
	}
	return s.reads.ListPolls(ctx, actor, conversation, in)
}

func (s *PollService) mutatePoll(ctx context.Context, actor, id uuid.UUID, run func(PollWrite, *model.Poll, time.Time) error) error {
	if actor == uuid.Nil || id == uuid.Nil {
		return ErrInvalidInput
	}
	conversation, err := s.reads.FindConversationID(ctx, actor, id)
	if err != nil {
		return err
	}
	return s.transaction(ctx, actor, conversation, false, func(tx PollWrite) error {
		row, err := tx.Polls.LockPoll(ctx, id)
		if err != nil {
			return err
		}
		if row.ConversationID != conversation {
			return ErrNotFound
		}
		now, err := tx.DatabaseTime(ctx)
		if err != nil {
			return err
		}
		return run(tx, row, now)
	})
}
func recordChange(ctx context.Context, tx PollWrite, row *model.Poll, kind string) error {
	row.Revision++
	if err := tx.Polls.SavePoll(ctx, row); err != nil {
		return err
	}
	return tx.Chat.AppendPollEvent(ctx, kind, row.ID, row.MessageID, 0, row.Revision)
}
func (s *PollService) CastVote(ctx context.Context, actor, id, option uuid.UUID) (response.PollResponse, error) {
	if option == uuid.Nil {
		return response.PollResponse{}, ErrInvalidInput
	}
	err := s.mutatePoll(ctx, actor, id, func(tx PollWrite, row *model.Poll, now time.Time) error {
		if row.Status != enum.PollStatusOpen || !now.Before(row.EndsAt) {
			return ErrClosed
		}
		options, err := tx.Options.ReadOptions(ctx, id)
		if err != nil {
			return err
		}
		found := false
		for _, candidate := range options {
			if candidate.ID == option {
				found = true
			}
		}
		if !found {
			return ErrInvalidInput
		}
		previous, err := tx.Votes.ReadVote(ctx, id, actor)
		if err != nil {
			return err
		}
		if previous != nil && *previous == option {
			return nil
		}
		if err := tx.Votes.SetVote(ctx, id, actor, option, now); err != nil {
			return err
		}
		return recordChange(ctx, tx, row, EventPollUpdated)
	})
	if err != nil {
		return response.PollResponse{}, err
	}
	return s.reads.GetPoll(ctx, actor, id)
}
func (s *PollService) WithdrawVote(ctx context.Context, actor, id uuid.UUID) (response.PollResponse, error) {
	err := s.mutatePoll(ctx, actor, id, func(tx PollWrite, row *model.Poll, now time.Time) error {
		if row.Status != enum.PollStatusOpen || !now.Before(row.EndsAt) {
			return ErrClosed
		}
		previous, err := tx.Votes.ReadVote(ctx, id, actor)
		if err != nil || previous == nil {
			return err
		}
		if err := tx.Votes.RemoveVote(ctx, id, actor); err != nil {
			return err
		}
		return recordChange(ctx, tx, row, EventPollUpdated)
	})
	if err != nil {
		return response.PollResponse{}, err
	}
	return s.reads.GetPoll(ctx, actor, id)
}

func freezeResult(ctx context.Context, tx PollWrite, row *model.Poll, now time.Time) error {
	options, err := tx.Options.ReadOptions(ctx, row.ID)
	if err != nil {
		return err
	}
	tally, err := tx.Votes.ReadTally(ctx, row.ID, row.TripID)
	if err != nil {
		return err
	}
	result := model.Result{ClosedAt: now, EligibleVoterCount: tally.EligibleVoters, TotalVotes: tally.TotalVotes, Options: []model.OptionResult{}, WinnerOptionIDs: []uuid.UUID{}}
	var highest int64
	for _, option := range options {
		count := tally.Counts[option.ID]
		result.Options = append(result.Options, model.OptionResult{OptionID: option.ID, Label: option.Label, VoteCount: count})
		if count > highest {
			highest = count
			result.WinnerOptionIDs = []uuid.UUID{option.ID}
		} else if count > 0 && count == highest {
			result.WinnerOptionIDs = append(result.WinnerOptionIDs, option.ID)
		}
	}
	result.IsTie = len(result.WinnerOptionIDs) > 1
	row.ResultSnapshot, err = json.Marshal(result)
	if err != nil {
		return err
	}
	row.Status, row.ClosedAt = enum.PollStatusClosed, &now
	row.CloseReason = "manual"
	if !now.Before(row.EndsAt) {
		row.CloseReason = "deadline"
	}
	return recordChange(ctx, tx, row, EventPollClosed)
}
func (s *PollService) ClosePoll(ctx context.Context, actor, id uuid.UUID) (response.PollResponse, error) {
	err := s.mutatePoll(ctx, actor, id, func(tx PollWrite, row *model.Poll, now time.Time) error {
		if !tx.Scope.CanManage && (row.CreatorID == nil || *row.CreatorID != actor) {
			return ErrForbidden
		}
		if row.Status == enum.PollStatusClosed {
			return nil
		}
		if row.Status != enum.PollStatusOpen {
			return ErrConflict
		}
		return freezeResult(ctx, tx, row, now)
	})
	if err != nil {
		return response.PollResponse{}, err
	}
	return s.reads.GetPoll(ctx, actor, id)
}
func (s *PollService) CancelPoll(ctx context.Context, actor, id uuid.UUID, reason string) (response.PollResponse, error) {
	reason = strings.TrimSpace(reason)
	if !utf8.ValidString(reason) || utf8.RuneCountInString(reason) > 500 {
		return response.PollResponse{}, ErrInvalidInput
	}
	if reason == "" {
		reason = "Cancelled by creator or moderator"
	}
	err := s.mutatePoll(ctx, actor, id, func(tx PollWrite, row *model.Poll, now time.Time) error {
		if !tx.Scope.CanManage && (row.CreatorID == nil || *row.CreatorID != actor) {
			return ErrForbidden
		}
		if row.Status == enum.PollStatusCancelled {
			return nil
		}
		if row.Status != enum.PollStatusOpen {
			return ErrConflict
		}
		if !now.Before(row.EndsAt) {
			return ErrClosed
		}
		row.Status, row.ClosedAt, row.CloseReason, row.CancellationReason = enum.PollStatusCancelled, &now, "cancelled", reason
		return recordChange(ctx, tx, row, EventPollCancelled)
	})
	if err != nil {
		return response.PollResponse{}, err
	}
	return s.reads.GetPoll(ctx, actor, id)
}

// CloseExpiredPoll is a process-level capability; it never derives an actor from HTTP.
func (s *PollService) CloseExpiredPoll(ctx context.Context, conversation, id uuid.UUID) error {
	return s.transaction(ctx, uuid.Nil, conversation, true, func(tx PollWrite) error {
		row, err := tx.Polls.LockPoll(ctx, id)
		if err != nil {
			return err
		}
		if row.ConversationID != conversation {
			return ErrNotFound
		}
		now, err := tx.DatabaseTime(ctx)
		if err != nil {
			return err
		}
		if row.Status != enum.PollStatusOpen || now.Before(row.EndsAt) {
			return nil
		}
		return freezeResult(ctx, tx, row, now)
	})
}
