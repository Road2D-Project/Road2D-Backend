package worker_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"testing"
	"time"

	"Road-To-Destination-BE/module/asset/inspection"
	"Road-To-Destination-BE/module/asset/model"
	"Road-To-Destination-BE/module/asset/service"
	"Road-To-Destination-BE/module/asset/worker"
	"Road-To-Destination-BE/module/objectStorage"
)

type processingRecords struct {
	job                          worker.ProcessingJob
	completed, rejected, retried bool
}

func (r *processingRecords) LeaseProcessing(context.Context, time.Time) (*worker.ProcessingJob, error) {
	return &r.job, nil
}
func (r *processingRecords) CompleteProcessing(context.Context, worker.ProcessingJob, time.Time) (bool, error) {
	r.completed = true
	return true, nil
}
func (r *processingRecords) RejectProcessing(context.Context, worker.ProcessingJob, string) error {
	r.rejected = true
	return nil
}
func (r *processingRecords) RetryProcessing(context.Context, worker.ProcessingJob, time.Time) error {
	r.retried = true
	return nil
}

type processingStorage struct {
	data    map[string][]byte
	copyErr error
	copied  int
}

func (s *processingStorage) CopyObject(_ context.Context, _, from, to string) error {
	s.copied++
	if s.copyErr != nil {
		return s.copyErr
	}
	s.data[to] = bytes.Clone(s.data[from])
	return nil
}
func (s *processingStorage) OpenObject(_ context.Context, _, path string) (io.ReadCloser, objectStorage.ObjectInfo, error) {
	data := s.data[path]
	return io.NopCloser(bytes.NewReader(data)), objectStorage.ObjectInfo{ContentType: "image/png", SizeBytes: int64(len(data))}, nil
}
func (*processingStorage) ValidateSignedUpload(objectStorage.SignOptions) error { return nil }

type unavailableInspector struct{}

func (unavailableInspector) CheckAvailable(string) error { return service.ErrInspectorUnavailable }
func (unavailableInspector) InspectFile(context.Context, string, string) error {
	panic("unavailable inspector must not run")
}

func TestProcessingInspectsFinalSnapshotAndRejectsInvalidBytes(t *testing.T) {
	var valid bytes.Buffer
	if err := png.Encode(&valid, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{valid.Bytes(), []byte("not an image")} {
		records := &processingRecords{job: worker.ProcessingJob{Asset: model.MediaAsset{StagingPath: "staging/source.png", SizeBytes: int64(len(data)), ContentType: "image/png"}, Attempt: model.ProcessingAttempt{ObjectPath: "final/attempt.png"}}}
		storage := &processingStorage{data: map[string][]byte{"staging/source.png": data}}
		if err := worker.NewProcessingWorker(records, storage, inspection.NewMediaInspector()).Sweep(t.Context()); err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(data, valid.Bytes()) {
			if !records.completed || records.rejected {
				t.Fatal("valid image not promoted")
			}
			storage.data["staging/source.png"] = []byte("overwritten by still-valid PUT URL")
			if !bytes.Equal(storage.data["final/attempt.png"], valid.Bytes()) {
				t.Fatal("staging overwrite changed served bytes")
			}
		} else if !records.rejected || records.completed {
			t.Fatal("invalid bytes published")
		}
	}
}
func TestProcessingRetriesInfrastructureFailuresWithoutPublishing(t *testing.T) {
	records := &processingRecords{}
	storage := &processingStorage{}
	err := worker.NewProcessingWorker(records, storage, unavailableInspector{}).Sweep(t.Context())
	if !errors.Is(err, service.ErrInspectorUnavailable) || !records.retried || records.rejected || records.completed || storage.copied != 0 {
		t.Fatalf("unavailable inspector: %v %+v", err, records)
	}
	records = &processingRecords{job: worker.ProcessingJob{Asset: model.MediaAsset{ContentType: "image/png"}}}
	storage.copyErr = errors.New("temporary storage outage")
	err = worker.NewProcessingWorker(records, storage, inspection.NewMediaInspector()).Sweep(t.Context())
	if !errors.Is(err, storage.copyErr) || !records.retried || records.rejected || records.completed {
		t.Fatalf("storage failure: %v", err)
	}
}
