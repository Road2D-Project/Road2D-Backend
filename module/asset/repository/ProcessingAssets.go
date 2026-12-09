package repository

import (
	"Road-To-Destination-BE/module/asset/model"
	"Road-To-Destination-BE/module/asset/worker"
	"Road-To-Destination-BE/module/objectStorage"
	"Road-To-Destination-BE/utils"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

func (a *AssetRepository) LeaseProcessing(ctx context.Context, now time.Time) (*worker.ProcessingJob, error) {
	var job *worker.ProcessingJob
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw("SELECT clock_timestamp()").Scan(&now).Error; err != nil {
			return err
		}
		var row model.MediaAsset
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("status = ? AND (next_processing_at IS NULL OR next_processing_at <= ?) AND (processing_until IS NULL OR processing_until < ?)", enum.PROCESSING, now, now).Order("next_processing_at NULLS FIRST, id").First(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if row.StagingPath == "" {
			row.StagingPath = row.ObjectPath
		}
		ext, ok := objectStorage.MediaExt(row.ContentType)
		if !ok || row.StagingPath == "" {
			return tx.Model(&row).Updates(map[string]any{"status": enum.REJECTED, "rejection_reason": "unsupported_legacy_asset"}).Error
		}
		token := uuid.New()
		until := now.Add(3 * time.Minute)
		attempt := model.ProcessingAttempt{Base: utils.Base{ID: token}, AssetID: row.ID, ObjectPath: "final/" + row.ID.String() + "/" + token.String() + ext, CleanupAfter: until.Add(time.Hour)}
		if err := tx.Create(&attempt).Error; err != nil {
			return err
		}
		if err := tx.Model(&row).Updates(map[string]any{"processing_token": token, "processing_until": until, "staging_path": row.StagingPath}).Error; err != nil {
			return err
		}
		row.ProcessingToken = &token
		row.ProcessingUntil = &until
		job = &worker.ProcessingJob{Asset: row, Attempt: attempt}
		return nil
	})
	return job, err
}
func (a *AssetRepository) CompleteProcessing(ctx context.Context, job worker.ProcessingJob, now time.Time) (bool, error) {
	adopted := false
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw("SELECT clock_timestamp()").Scan(&now).Error; err != nil {
			return err
		}
		var row model.MediaAsset
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND status=? AND processing_token=? AND processing_until > ?", job.Asset.ID, enum.PROCESSING, job.Attempt.ID, now).First(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		result := tx.Model(&model.ProcessingAttempt{}).Where("id=? AND asset_id=? AND cleaned_at IS NULL", job.Attempt.ID, row.ID).Update("keep", true)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		if err := tx.Model(&row).Updates(map[string]any{"status": enum.READY, "object_path": job.Attempt.ObjectPath, "inspected_at": now, "processing_token": nil, "processing_until": nil, "next_processing_at": nil, "cleanup_after": now, "rejection_reason": ""}).Error; err != nil {
			return err
		}
		adopted = true
		return nil
	})
	return adopted, err
}
func (a *AssetRepository) RejectProcessing(ctx context.Context, job worker.ProcessingJob, reason string) error {
	return a.db.WithContext(ctx).Model(&model.MediaAsset{}).Where("id=? AND status=? AND processing_token=? AND processing_until > clock_timestamp()", job.Asset.ID, enum.PROCESSING, job.Attempt.ID).Updates(map[string]any{"status": enum.REJECTED, "rejection_reason": reason, "processing_token": nil, "processing_until": nil, "next_processing_at": nil, "cleanup_after": gorm.Expr("clock_timestamp()")}).Error
}
func (a *AssetRepository) RetryProcessing(ctx context.Context, job worker.ProcessingJob, next time.Time) error {
	return a.db.WithContext(ctx).Model(&model.MediaAsset{}).Where("id=? AND status=? AND processing_token=? AND processing_until > clock_timestamp()", job.Asset.ID, enum.PROCESSING, job.Attempt.ID).Updates(map[string]any{"processing_token": nil, "processing_until": nil, "next_processing_at": next}).Error
}
