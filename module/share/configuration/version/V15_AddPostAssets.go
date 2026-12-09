package version

import "gorm.io/gorm"

// Model migration creates the attachment relation, unique asset/position indexes,
// foreign keys and cleanup columns. Keep worker indexes idempotent on upgrades.
func V15_AddPostAssets(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`UPDATE media_asset SET cleanup_after = NOW()
			WHERE status = 'DELETING' AND cleanup_after IS NULL AND object_path <> ''`).Error; err != nil {
			return err
		}
		return tx.Exec(`CREATE INDEX IF NOT EXISTS idx_media_asset_unclaimed_expiry
  ON media_asset (created_at, id)
  WHERE claimed_at IS NULL AND reference_id IS NULL AND object_path <> '' AND status IN ('PENDING','CONFIRMED')`).Error
	})
}
