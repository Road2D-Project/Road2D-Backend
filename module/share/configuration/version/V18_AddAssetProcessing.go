package version

import "gorm.io/gorm"

func V18_AddAssetProcessing(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		// Never relabel metadata-only confirmation as inspected READY. Existing
		// parent links survive, but URLs/claims fail closed until processing succeeds.
		for _, sql := range []string{
			`UPDATE media_asset SET staging_path=object_path WHERE COALESCE(staging_path,'')='' AND object_path<>'' AND status IN ('PENDING','CONFIRMED','PROCESSING')`,
			`UPDATE media_asset SET status='PROCESSING',next_processing_at=CURRENT_TIMESTAMP WHERE status='CONFIRMED' AND object_path<>''`,
			`CREATE INDEX IF NOT EXISTS idx_asset_processing_due ON media_asset(next_processing_at,id) WHERE status='PROCESSING'`,
			`CREATE INDEX IF NOT EXISTS idx_asset_uploader_created ON media_asset(uploader_id,created_at)`,
			`CREATE INDEX IF NOT EXISTS idx_asset_uploader_pending ON media_asset(uploader_id) WHERE claimed_at IS NULL AND status <> 'DELETED'`,
			`CREATE INDEX IF NOT EXISTS idx_asset_unbound_ready_expiry ON media_asset(created_at,id) WHERE claimed_at IS NULL AND status IN ('PENDING','PROCESSING','READY','REJECTED')`,
		} {
			if err := tx.Exec(sql).Error; err != nil {
				return err
			}
		}
		if !tx.Migrator().HasConstraint("media_asset", "chk_asset_ready_final") {
			if err := tx.Exec(`ALTER TABLE media_asset ADD CONSTRAINT chk_asset_ready_final CHECK (status <> 'READY' OR (inspected_at IS NOT NULL AND object_path LIKE 'final/%'))`).Error; err != nil {
				return err
			}
		}
		// Update V17's cascade cleanup to include the new lifecycle states. READY may
		// be attached; PROCESSING/REJECTED links can exist after a legacy migration.
		return tx.Exec(`CREATE OR REPLACE FUNCTION retire_deleted_message_asset() RETURNS trigger AS $$
   BEGIN
    UPDATE media_asset SET status='DELETING',cleanup_after=CURRENT_TIMESTAMP
     WHERE id=OLD.asset_id AND status IN ('CONFIRMED','READY','PROCESSING','REJECTED') AND claimed_at IS NOT NULL;
    RETURN OLD;
   END;
   $$ LANGUAGE plpgsql;`).Error
	})
}
