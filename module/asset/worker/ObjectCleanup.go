package worker

import (
	"context"
	"github.com/google/uuid"
	"time"
)

type ObjectCleanup struct {
	ID      uuid.UUID
	Path    string
	Staging bool
}
type ExtraCleanupRecords interface {
	ListExtraCleanup(context.Context, time.Time) ([]ObjectCleanup, error)
	CompleteExtraCleanup(context.Context, uuid.UUID, bool, time.Time) error
	RetryExtraCleanup(context.Context, uuid.UUID, bool, time.Time) error
}
