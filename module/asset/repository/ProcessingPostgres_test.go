package repository_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"Road-To-Destination-BE/internal/testutil"
	"Road-To-Destination-BE/module/asset/access"
	"Road-To-Destination-BE/module/asset/model"
	"Road-To-Destination-BE/module/asset/repository"
	"Road-To-Destination-BE/module/asset/service"
	"Road-To-Destination-BE/module/asset/worker"
	"Road-To-Destination-BE/module/share/configuration/version"
	"Road-To-Destination-BE/utils"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func processingDatabase(t *testing.T) *gorm.DB {
	t.Helper()
	db := testutil.Postgres(t)
	if err := db.AutoMigrate(&model.MediaAsset{}, &model.ProcessingAttempt{}); err != nil {
		t.Fatal(err)
	}
	if err := version.V18_AddAssetProcessing(db); err != nil {
		t.Fatal(err)
	}
	return db
}
func processingAsset(t *testing.T, db *gorm.DB) model.MediaAsset {
	t.Helper()
	actor := uuid.New()
	expired := time.Now().Add(-2 * time.Hour)
	row := model.MediaAsset{UploaderId: &actor, Status: enum.PROCESSING, ContentType: "image/png", SizeBytes: 100, ObjectPath: "staging/POST/" + uuid.NewString() + ".png", UploadExpiresAt: &expired}
	row.StagingPath = row.ObjectPath
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	return row
}

func TestProcessingLeaseFencesStaleWorkersAndCleansOnlyOrphans(t *testing.T) {
	db := processingDatabase(t)
	row := processingAsset(t, db)
	repo := repository.NewAssetRepository(db)
	first, err := repo.LeaseProcessing(t.Context(), time.Now())
	if err != nil || first == nil {
		t.Fatalf("lease: %v", err)
	}
	if job, err := repo.LeaseProcessing(t.Context(), time.Now()); err != nil || job != nil {
		t.Fatalf("duplicate lease: %v", err)
	}
	db.Model(&row).Update("processing_until", time.Now().Add(-time.Minute))
	// An expired worker cannot use its own clock to adopt the object.
	if kept, err := repo.CompleteProcessing(t.Context(), *first, time.Now().Add(-time.Hour)); err != nil || kept {
		t.Fatalf("expired adopted: %v", err)
	}
	if err := repo.RejectProcessing(t.Context(), *first, "invalid_media"); err != nil {
		t.Fatal(err)
	}
	if err := repo.RetryProcessing(t.Context(), *first, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	second, err := repo.LeaseProcessing(t.Context(), time.Now())
	if err != nil || second == nil {
		t.Fatal(err)
	}
	if first.Attempt.ObjectPath == second.Attempt.ObjectPath {
		t.Fatal("attempts reused a final key")
	}
	if kept, err := repo.CompleteProcessing(t.Context(), *first, time.Now()); err != nil || kept {
		t.Fatalf("stale adopted: %v", err)
	}
	if kept, err := repo.CompleteProcessing(t.Context(), *second, time.Now()); err != nil || !kept {
		t.Fatalf("current not adopted: %v", err)
	}
	if err := db.First(&row, "id=?", row.ID).Error; err != nil {
		t.Fatal(err)
	}
	if row.Status != enum.READY || row.InspectedAt == nil || row.ObjectPath != second.Attempt.ObjectPath {
		t.Fatal("invalid READY state")
	}
	db.Model(&model.ProcessingAttempt{}).Where("asset_id=?", row.ID).Update("cleanup_after", time.Now().Add(-time.Minute))
	cleanup, err := repo.ListExtraCleanup(t.Context(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	foundOrphan, foundStaging := false, false
	for _, job := range cleanup {
		if job.Path == second.Attempt.ObjectPath {
			t.Fatal("adopted final queued for deletion")
		}
		foundOrphan = foundOrphan || job.Path == first.Attempt.ObjectPath
		foundStaging = foundStaging || job.Path == row.StagingPath
	}
	if !foundOrphan || !foundStaging {
		t.Fatal("orphan or staging key lost")
	}
}

func TestDeletionDuringProcessingPreventsResurrectionAndLegacyLinksRetire(t *testing.T) {
	db := processingDatabase(t)
	row := processingAsset(t, db)
	repo := repository.NewAssetRepository(db)
	job, err := repo.LeaseProcessing(t.Context(), time.Now())
	if err != nil || job == nil {
		t.Fatal(err)
	}
	if _, err := repo.BeginOwnedAssetDeletion(t.Context(), *row.UploaderId, row.ID); err != nil {
		t.Fatal(err)
	}
	if adopted, err := repo.CompleteProcessing(t.Context(), *job, time.Now()); err != nil || adopted {
		t.Fatalf("resurrected deleted file: %v", err)
	}
	if err := repo.RejectProcessing(t.Context(), *job, "invalid_media"); err != nil {
		t.Fatal(err)
	}
	db.First(&row, "id=?", row.ID)
	if row.Status != enum.DELETING {
		t.Fatal("stale rejection changed deletion")
	}
	linked := processingAsset(t, db)
	now := time.Now()
	db.Model(&linked).Updates(map[string]any{"claimed_at": now, "status": enum.REJECTED})
	if err := access.NewContentAssets(db).RetireAssets(t.Context(), []uuid.UUID{linked.ID}); err != nil {
		t.Fatal(err)
	}
	db.First(&linked, "id=?", linked.ID)
	if linked.Status != enum.DELETING {
		t.Fatal("legacy rejected parent link not retired")
	}
}

func TestMigrationRequeuesLegacyConfirmationAndRequiresInspectedFinal(t *testing.T) {
	db := processingDatabase(t)
	actor := uuid.New()
	now := time.Now()
	row := model.MediaAsset{UploaderId: &actor, Status: enum.CONFIRMED, ClaimedAt: &now, ObjectPath: "POST/legacy.png", ContentType: "image/png", SizeBytes: 100}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := version.V18_AddAssetProcessing(db); err != nil {
			t.Fatal(err)
		}
	}
	db.First(&row, "id=?", row.ID)
	if row.Status != enum.PROCESSING || row.StagingPath != "POST/legacy.png" || row.ClaimedAt == nil {
		t.Fatal("legacy incorrectly published or detached")
	}
	if err := db.Model(&row).Update("status", enum.READY).Error; err == nil {
		t.Fatal("uninspected READY accepted")
	}
	if err := access.NewContentAssets(db).ClaimAssets(t.Context(), actor, []uuid.UUID{row.ID}); !errors.Is(err, service.ErrAssetConflict) {
		t.Fatalf("claimed processing: %v", err)
	}
}

func TestUploadQuotaSerializesConcurrentReservationsAndCountsDeletedBytes(t *testing.T) {
	db := processingDatabase(t)
	repo := repository.NewAssetRepository(db)
	actor := uuid.New()
	var accepted atomic.Int32
	var group sync.WaitGroup
	failures := make(chan error, 30)
	for range 30 {
		group.Add(1)
		go func() {
			defer group.Done()
			row := &model.MediaAsset{UploaderId: &actor, Status: enum.PENDING, SizeBytes: 1}
			_, err := repo.CreatePendingAsset(context.Background(), row)
			if err == nil {
				accepted.Add(1)
			} else if !errors.Is(err, service.ErrUploadQuota) {
				failures <- err
			}
		}()
	}
	group.Wait()
	close(failures)
	for err := range failures {
		t.Fatal(err)
	}
	if accepted.Load() != 20 {
		t.Fatalf("accepted %d uploads", accepted.Load())
	}
	other := uuid.New()
	row := model.MediaAsset{Base: utils.Base{ID: uuid.New()}, UploaderId: &other, Status: enum.DELETED, SizeBytes: 500000000}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreatePendingAsset(t.Context(), &model.MediaAsset{UploaderId: &other, Status: enum.PENDING, SizeBytes: 1}); !errors.Is(err, service.ErrUploadQuota) {
		t.Fatalf("delete bypassed daily quota: %v", err)
	}
}

type cleanupStorage struct {
	paths []string
	fail  bool
}

func (s *cleanupStorage) Delete(_ context.Context, _ string, paths []string) error {
	s.paths = append(s.paths, paths...)
	if s.fail {
		return errors.New("temporary storage failure")
	}
	return nil
}

func TestCleanupWaitsForUploadGraceAndRetriesBothFinalAndStaging(t *testing.T) {
	db := processingDatabase(t)
	row := processingAsset(t, db)
	repo := repository.NewAssetRepository(db)
	job, err := repo.LeaseProcessing(t.Context(), time.Now())
	if err != nil || job == nil {
		t.Fatal(err)
	}
	if kept, err := repo.CompleteProcessing(t.Context(), *job, time.Now()); err != nil || !kept {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Minute)
	if err := db.Model(&row).Update("upload_expires_at", future).Error; err != nil {
		t.Fatal(err)
	}
	if jobs, err := repo.ListExtraCleanup(t.Context(), time.Now()); err != nil || len(jobs) != 0 {
		t.Fatalf("cleaned while PUT valid: %v", err)
	}
	if _, err := repo.BeginOwnedAssetDeletion(t.Context(), *row.UploaderId, row.ID); err != nil {
		t.Fatal(err)
	}
	storage := &cleanupStorage{fail: true}
	cleaner := worker.NewCleanupWorker(repo, storage)
	if err := cleaner.Sweep(t.Context(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(storage.paths) != 0 {
		t.Fatal("deleted before PUT expiry + grace")
	}
	if err := db.Model(&row).Update("upload_expires_at", time.Now().Add(-2*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	if err := cleaner.Sweep(t.Context(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&row, "id=?", row.ID).Error; err != nil {
		t.Fatal(err)
	}
	if row.Status != enum.DELETING || row.CleanupAfter == nil || !row.CleanupAfter.After(time.Now()) {
		t.Fatal("failure lost deletion intent/backoff")
	}
	storage.fail = false
	storage.paths = nil
	db.Model(&row).Update("cleanup_after", time.Now().Add(-time.Minute))
	if err := cleaner.Sweep(t.Context(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&row, "id=?", row.ID).Error; err != nil {
		t.Fatal(err)
	}
	if row.Status != enum.DELETED {
		t.Fatal("successful sweep not completed")
	}
	foundFinal, foundStaging := false, false
	for _, path := range storage.paths {
		foundFinal = foundFinal || path == job.Attempt.ObjectPath
		foundStaging = foundStaging || path == row.StagingPath
	}
	if !foundFinal || !foundStaging {
		t.Fatalf("missing deletion path: %v", storage.paths)
	}
}

func TestAbandonedAssetsExpireWithoutInterruptingActiveLeaseOrClaims(t *testing.T) {
	db := processingDatabase(t)
	repo := repository.NewAssetRepository(db)
	now := time.Now()
	abandoned := processingAsset(t, db)
	active := processingAsset(t, db)
	claimed := processingAsset(t, db)
	for _, row := range []model.MediaAsset{abandoned, active, claimed} {
		if err := db.Model(&row).Update("created_at", now.Add(-25*time.Hour)).Error; err != nil {
			t.Fatal(err)
		}
	}
	db.Model(&active).Updates(map[string]any{"processing_token": uuid.New(), "processing_until": now.Add(time.Minute)})
	db.Model(&claimed).Update("claimed_at", now)
	if err := repo.QueueExpiredAssets(t.Context(), now, 100); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[uuid.UUID]enum.AssetStatus{abandoned.ID: enum.DELETING, active.ID: enum.PROCESSING, claimed.ID: enum.PROCESSING} {
		var row model.MediaAsset
		if err := db.First(&row, "id=?", id).Error; err != nil {
			t.Fatal(err)
		}
		if row.Status != want {
			t.Fatalf("%s: %s, want %s", id, row.Status, want)
		}
	}
}
