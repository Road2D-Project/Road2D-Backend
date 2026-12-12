package worker

import (
	"Road-To-Destination-BE/module/asset/model"
	"Road-To-Destination-BE/module/asset/service"
	"context"
	"github.com/google/uuid"
	"log"
	"time"
)

type CleanupRecords interface {
	QueueExpiredAssets(context.Context, time.Time, int) error
	ListCleanupAssets(context.Context, time.Time, int) ([]model.MediaAsset, error)
	CompleteAssetCleanup(context.Context, uuid.UUID) error
	RetryAssetCleanup(context.Context, uuid.UUID, time.Time) error
}
type ObjectDeleter interface {
	Delete(context.Context, string, []string) error
}
type CleanupWorker struct {
	records CleanupRecords
	storage ObjectDeleter
}

func NewCleanupWorker(records CleanupRecords, storage ObjectDeleter) *CleanupWorker {
	return &CleanupWorker{records, storage}
}

// Duplicate delivery across processes is safe: keys are never reused and R2 DELETE
// is idempotent. There is no storage request in a database transaction.
func (w *CleanupWorker) Sweep(ctx context.Context, now time.Time) error {
	const batchSize = 100
	if err := w.records.QueueExpiredAssets(ctx, now, batchSize); err != nil {
		return err
	}
	rows, err := w.records.ListCleanupAssets(ctx, now, batchSize)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.ObjectPath == "" {
			continue
		}
		paths := []string{row.ObjectPath}
		if row.StagingPath != "" && row.StagingPath != row.ObjectPath {
			paths = append(paths, row.StagingPath)
		}
		if err := w.storage.Delete(ctx, service.ASSET_NAMESPACE, paths); err != nil {
			if retryErr := w.records.RetryAssetCleanup(ctx, row.ID, now.Add(5*time.Minute)); retryErr != nil {
				return retryErr
			}
			log.Printf("asset cleanup: object deletion failed for asset %s", row.ID)
			continue
		}
		if err := w.records.CompleteAssetCleanup(ctx, row.ID); err != nil {
			return err
		}
	}
	if extra, ok := w.records.(ExtraCleanupRecords); ok {
		objects, err := extra.ListExtraCleanup(ctx, now)
		if err != nil {
			return err
		}
		for _, object := range objects {
			if err := w.storage.Delete(ctx, service.ASSET_NAMESPACE, []string{object.Path}); err != nil {
				if retry := extra.RetryExtraCleanup(ctx, object.ID, object.Staging, now.Add(5*time.Minute)); retry != nil {
					return retry
				}
				continue
			}
			if err := extra.CompleteExtraCleanup(ctx, object.ID, object.Staging, now); err != nil {
				return err
			}
		}
	}
	return nil
}
func (w *CleanupWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		sweepCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		err := w.Sweep(sweepCtx, time.Now().UTC())
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Print("asset cleanup: sweep failed; will retry")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
