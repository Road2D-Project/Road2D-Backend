package worker

import (
	"Road-To-Destination-BE/module/poll/service"
	"context"
	"errors"
	"github.com/google/uuid"
	"log"
	"time"
)

type DuePoll struct{ ID, ConversationID uuid.UUID }
type DeadlineReader interface {
	ListDuePolls(context.Context, int) ([]DuePoll, error)
}
type ExpiredPollCloser interface {
	CloseExpiredPoll(context.Context, uuid.UUID, uuid.UUID) error
}
type DeadlineWorker struct {
	reads  DeadlineReader
	closer ExpiredPollCloser
}

func NewDeadlineWorker(reads DeadlineReader, closer ExpiredPollCloser) *DeadlineWorker {
	return &DeadlineWorker{reads, closer}
}
func (w *DeadlineWorker) Sweep(ctx context.Context) error {
	rows, err := w.reads.ListDuePolls(ctx, 100)
	if err != nil {
		return err
	}
	var failures []error
	for _, row := range rows {
		if err := w.closer.CloseExpiredPoll(ctx, row.ConversationID, row.ID); err != nil && !errors.Is(err, service.ErrNotFound) {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
func (w *DeadlineWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		sweep, cancel := context.WithTimeout(ctx, 20*time.Second)
		err := w.Sweep(sweep)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Print("poll deadline sweep failed; pending rows will retry")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
