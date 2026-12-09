package repository

import (
	"Road-To-Destination-BE/module/asset/model"
	"Road-To-Destination-BE/module/asset/worker"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"github.com/google/uuid"
	"time"
)

func (a *AssetRepository) ListExtraCleanup(ctx context.Context, now time.Time) ([]worker.ObjectCleanup, error) {
	if err := a.db.WithContext(ctx).Raw("SELECT clock_timestamp()").Scan(&now).Error; err != nil {
		return nil, err
	}
	result := []worker.ObjectCleanup{}
	var attempts []model.ProcessingAttempt
	if err := a.db.WithContext(ctx).Where("keep = false AND cleaned_at IS NULL AND cleanup_after <= ?", now).Order("cleanup_after,id").Limit(100).Find(&attempts).Error; err != nil {
		return nil, err
	}
	for _, row := range attempts {
		result = append(result, worker.ObjectCleanup{ID: row.ID, Path: row.ObjectPath})
	}
	var staging []model.MediaAsset
	if err := a.db.WithContext(ctx).Where("status IN ? AND staging_path <> '' AND staging_cleaned_at IS NULL AND (cleanup_after IS NULL OR cleanup_after <= ?) AND COALESCE(upload_expires_at,created_at + INTERVAL '15 minutes') + INTERVAL '1 hour' <= ?", []enum.AssetStatus{enum.READY, enum.REJECTED, enum.DELETED}, now, now).Limit(100).Find(&staging).Error; err != nil {
		return nil, err
	}
	for _, row := range staging {
		result = append(result, worker.ObjectCleanup{ID: row.ID, Path: row.StagingPath, Staging: true})
	}
	return result, nil
}
func (a *AssetRepository) CompleteExtraCleanup(ctx context.Context, id uuid.UUID, staging bool, now time.Time) error {
	if staging {
		return a.db.WithContext(ctx).Model(&model.MediaAsset{}).Where("id=?", id).Update("staging_cleaned_at", now).Error
	}
	return a.db.WithContext(ctx).Model(&model.ProcessingAttempt{}).Where("id=? AND keep=false", id).Update("cleaned_at", now).Error
}
func (a *AssetRepository) RetryExtraCleanup(ctx context.Context, id uuid.UUID, staging bool, next time.Time) error {
	if staging {
		return a.db.WithContext(ctx).Model(&model.MediaAsset{}).Where("id=? AND status IN ?", id, []enum.AssetStatus{enum.READY, enum.REJECTED, enum.DELETED}).Update("cleanup_after", next).Error
	}
	return a.db.WithContext(ctx).Model(&model.ProcessingAttempt{}).Where("id=? AND keep=false", id).Update("cleanup_after", next).Error
}
