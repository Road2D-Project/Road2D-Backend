package worker_test

import (
	"Road-To-Destination-BE/module/poll/worker"
	"context"
	"errors"
	"github.com/google/uuid"
	"testing"
)

type deadlineRows struct{ rows []worker.DuePoll }

func (r deadlineRows) ListDuePolls(context.Context, int) ([]worker.DuePoll, error) {
	return r.rows, nil
}

type deadlineCloser struct {
	fail   uuid.UUID
	called []uuid.UUID
}

func (c *deadlineCloser) CloseExpiredPoll(_ context.Context, _ uuid.UUID, id uuid.UUID) error {
	c.called = append(c.called, id)
	if id == c.fail {
		return errors.New("temporary database failure")
	}
	return nil
}
func TestDeadlineSweepContinuesOtherPollsAndRetriesFailedWork(t *testing.T) {
	first, second := uuid.New(), uuid.New()
	rows := deadlineRows{[]worker.DuePoll{{ID: first, ConversationID: uuid.New()}, {ID: second, ConversationID: uuid.New()}}}
	closer := &deadlineCloser{fail: first}
	deadlines := worker.NewDeadlineWorker(rows, closer)
	if err := deadlines.Sweep(t.Context()); err == nil || len(closer.called) != 2 {
		t.Fatal("one failed close blocked remaining polls")
	}
	closer.fail = uuid.Nil
	if err := deadlines.Sweep(t.Context()); err != nil || len(closer.called) != 4 {
		t.Fatalf("pending work was not retryable: %v", err)
	}
}
