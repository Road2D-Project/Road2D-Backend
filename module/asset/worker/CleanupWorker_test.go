package worker_test

import (
	"Road-To-Destination-BE/module/asset/model"
	"Road-To-Destination-BE/module/asset/worker"
	"Road-To-Destination-BE/utils"
	"context"
	"errors"
	"github.com/google/uuid"
	"testing"
	"time"
)

type cleanupRecords struct {
	rows               []model.MediaAsset
	completed, retried []uuid.UUID
	completeErr        error
}

func (*cleanupRecords) QueueExpiredAssets(context.Context, time.Time, int) error { return nil }
func (r *cleanupRecords) ListCleanupAssets(context.Context, time.Time, int) ([]model.MediaAsset, error) {
	return r.rows, nil
}
func (r *cleanupRecords) CompleteAssetCleanup(_ context.Context, id uuid.UUID) error {
	if r.completeErr != nil {
		return r.completeErr
	}
	r.completed = append(r.completed, id)
	return nil
}
func (r *cleanupRecords) RetryAssetCleanup(_ context.Context, id uuid.UUID, _ time.Time) error {
	r.retried = append(r.retried, id)
	return nil
}

type objectDeleter struct {
	fail  string
	paths []string
}

func (s *objectDeleter) Delete(_ context.Context, namespace string, paths []string) error {
	s.paths = append(s.paths, paths...)
	if namespace != "asset" {
		return errors.New("wrong namespace")
	}
	if paths[0] == s.fail {
		return errors.New("R2 unavailable")
	}
	return nil
}
func TestCleanupRetriesOneFailureAndContinuesOtherAssets(t *testing.T) {
	first, second := uuid.New(), uuid.New()
	records := &cleanupRecords{rows: []model.MediaAsset{{Base: utils.Base{ID: first}, ObjectPath: "POST/first.png"}, {Base: utils.Base{ID: second}, ObjectPath: "POST/second.png"}}}
	storage := &objectDeleter{fail: "POST/first.png"}
	worker := worker.NewCleanupWorker(records, storage)
	if err := worker.Sweep(t.Context(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(records.retried) != 1 || records.retried[0] != first || len(records.completed) != 1 || records.completed[0] != second {
		t.Fatal("failed object was completed or blocked another cleanup")
	}
	storage.fail = ""
	if err := worker.Sweep(t.Context(), time.Now().Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if len(storage.paths) != 4 {
		t.Fatal("retry did not reuse exact saved paths")
	}
}
func TestCleanupDatabaseFailureLeavesObjectRetryable(t *testing.T) {
	failure := errors.New("database unavailable")
	records := &cleanupRecords{rows: []model.MediaAsset{{Base: utils.Base{ID: uuid.New()}, ObjectPath: "POST/photo.png"}}, completeErr: failure}
	storage := &objectDeleter{}
	worker := worker.NewCleanupWorker(records, storage)
	if err := worker.Sweep(t.Context(), time.Now()); !errors.Is(err, failure) || len(records.completed) != 0 {
		t.Fatalf("lost durable intent: %v", err)
	}
	records.completeErr = nil
	if err := worker.Sweep(t.Context(), time.Now()); err != nil || len(storage.paths) != 2 {
		t.Fatalf("idempotent retry: %v", err)
	}
}
