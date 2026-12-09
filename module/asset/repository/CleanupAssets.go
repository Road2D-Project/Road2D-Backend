package repository

import (
	"Road-To-Destination-BE/module/asset/model"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

// QueueExpiredAssets competes with claim/delete using the same row locks.
// Old reference-bearing rows are preserved because their legacy ownership is unknown.
func (a *AssetRepository) QueueExpiredAssets(ctx context.Context, now time.Time, limit int) error {
	return a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []model.MediaAsset
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("claimed_at IS NULL AND reference_id IS NULL AND object_path <> '' AND status IN ? AND created_at < ? AND (processing_until IS NULL OR processing_until < ?)", []enum.AssetStatus{enum.PENDING, enum.CONFIRMED, enum.PROCESSING, enum.READY, enum.REJECTED}, now.Add(-24*time.Hour), now).
			Order("id").Limit(limit).Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			if err := tx.Model(&row).Updates(map[string]any{"status": enum.DELETING, "cleanup_after": now}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (a *AssetRepository) ListCleanupAssets(ctx context.Context, now time.Time, limit int) ([]model.MediaAsset, error) {
	var rows []model.MediaAsset
	// Wait past the PUT expiry plus an hour for in-flight uploads. DELETED rows
	// with a marker get a final sweep too, covering direct deletion before expiry.
	err := a.db.WithContext(ctx).Where("status IN ? AND cleanup_after <= ? AND COALESCE(upload_expires_at, created_at + INTERVAL '15 minutes') + INTERVAL '1 hour' <= ?", []enum.AssetStatus{enum.DELETING, enum.DELETED}, now, now).
		Order("cleanup_after, id").Limit(limit).Find(&rows).Error
	return rows, err
}

func (a *AssetRepository) CompleteAssetCleanup(ctx context.Context, id uuid.UUID) error {
	return a.db.WithContext(ctx).Model(&model.MediaAsset{}).Where("id = ? AND status IN ?", id, []enum.AssetStatus{enum.DELETING, enum.DELETED}).
		Updates(map[string]any{"status": enum.DELETED, "cleanup_after": nil}).Error
}

func (a *AssetRepository) RetryAssetCleanup(ctx context.Context, id uuid.UUID, next time.Time) error {
	return a.db.WithContext(ctx).Model(&model.MediaAsset{}).Where("id = ? AND cleanup_after IS NOT NULL", id).Update("cleanup_after", next).Error
}
