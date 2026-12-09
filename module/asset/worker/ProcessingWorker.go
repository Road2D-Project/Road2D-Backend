package worker

import (
	"Road-To-Destination-BE/module/asset/model"
	"Road-To-Destination-BE/module/asset/service"
	"Road-To-Destination-BE/module/objectStorage"
	"context"
	"errors"
	"io"
	"log"
	"os"
	"time"
)

type ProcessingJob struct {
	Asset   model.MediaAsset
	Attempt model.ProcessingAttempt
}
type ProcessingRecords interface {
	LeaseProcessing(context.Context, time.Time) (*ProcessingJob, error)
	CompleteProcessing(context.Context, ProcessingJob, time.Time) (bool, error)
	RejectProcessing(context.Context, ProcessingJob, string) error
	RetryProcessing(context.Context, ProcessingJob, time.Time) error
}
type ProcessingStorage interface {
	CopyObject(context.Context, string, string, string) error
	OpenObject(context.Context, string, string) (io.ReadCloser, objectStorage.ObjectInfo, error)
	ValidateSignedUpload(objectStorage.SignOptions) error
}
type MediaInspector interface {
	CheckAvailable(string) error
	InspectFile(context.Context, string, string) error
}
type ProcessingWorker struct {
	records   ProcessingRecords
	storage   ProcessingStorage
	inspector MediaInspector
}

func NewProcessingWorker(records ProcessingRecords, storage ProcessingStorage, inspector MediaInspector) *ProcessingWorker {
	return &ProcessingWorker{records, storage, inspector}
}
func (w *ProcessingWorker) Sweep(ctx context.Context) error {
	job, err := w.records.LeaseProcessing(ctx, time.Now().UTC())
	if err != nil || job == nil {
		return err
	}
	err = w.process(ctx, *job)
	if err == nil {
		_, err = w.records.CompleteProcessing(ctx, *job, time.Now().UTC())
		return err
	}
	if errors.Is(err, service.ErrInvalidMedia) || errors.Is(err, objectStorage.ErrUnsupportedType) || errors.Is(err, objectStorage.ErrFileTooLarge) || errors.Is(err, objectStorage.ErrInvalidSize) {
		return w.records.RejectProcessing(ctx, *job, "invalid_media")
	}
	// Missing ffprobe or transient storage/disk errors do not publish uninspected
	// files and do not permanently reject valid uploads. A new lease retries later.
	if retryErr := w.records.RetryProcessing(ctx, *job, time.Now().UTC().Add(5*time.Minute)); retryErr != nil {
		return retryErr
	}
	return err
}
func (w *ProcessingWorker) process(ctx context.Context, job ProcessingJob) error {
	if err := w.inspector.CheckAvailable(job.Asset.ContentType); err != nil {
		return err
	}
	if err := w.storage.CopyObject(ctx, service.ASSET_NAMESPACE, job.Asset.StagingPath, job.Attempt.ObjectPath); err != nil {
		return err
	}
	body, info, err := w.storage.OpenObject(ctx, service.ASSET_NAMESPACE, job.Attempt.ObjectPath)
	if err != nil {
		return err
	}
	defer body.Close()
	if info.SizeBytes != job.Asset.SizeBytes || info.ContentType != job.Asset.ContentType {
		return service.ErrInvalidMedia
	}
	if err := w.storage.ValidateSignedUpload(objectStorage.SignOptions{ContentType: info.ContentType, SizeBytes: info.SizeBytes}); err != nil {
		return err
	}
	file, err := os.CreateTemp("", "road2d-inspect-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	n, copyErr := io.Copy(file, io.LimitReader(body, job.Asset.SizeBytes+1))
	closeErr := file.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if n != job.Asset.SizeBytes {
		return service.ErrInvalidMedia
	}
	return w.inspector.InspectFile(ctx, file.Name(), job.Asset.ContentType)
}
func (w *ProcessingWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		work, cancel := context.WithTimeout(ctx, 90*time.Second)
		err := w.Sweep(work)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Print("asset processing failed or inspector unavailable; job will retry")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
