package version

import "gorm.io/gorm"

// V19_PreparePostTypes backfills the old inferred classification exactly once,
// before AutoMigrate introduces defaults. Subsequent writes use explicit types.
func V19_PreparePostTypes(db *gorm.DB) error {
	if !db.Migrator().HasTable("posts") || db.Migrator().HasColumn("posts", "type") {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		for _, statement := range []string{
			`ALTER TABLE posts ADD COLUMN IF NOT EXISTS has_trip_attachment boolean NOT NULL DEFAULT false`,
			`UPDATE posts SET has_trip_attachment=true WHERE trip_id IS NOT NULL`,
			`ALTER TABLE posts ADD COLUMN type varchar(16)`,
			`UPDATE posts SET type=CASE WHEN trip_id IS NOT NULL OR has_trip_attachment THEN 'trip' ELSE 'normal' END`,
			`ALTER TABLE posts ALTER COLUMN type SET DEFAULT 'normal'`,
			`ALTER TABLE posts ALTER COLUMN type SET NOT NULL`,
		} {
			if err := tx.Exec(statement).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func V19_AddPostPublishing(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, statement := range []string{
			`ALTER TABLE posts ALTER COLUMN type SET DEFAULT 'normal'`,
			`CREATE INDEX IF NOT EXISTS idx_post_type_published ON posts(type,created_at DESC,id DESC) WHERE deleted_at IS NULL AND archived_at IS NULL`,
			`CREATE INDEX IF NOT EXISTS idx_post_archive_author ON posts(author_id,created_at DESC,id DESC) WHERE deleted_at IS NULL AND archived_at IS NOT NULL`,
			`CREATE INDEX IF NOT EXISTS idx_trip_active_members ON trip_members(trip_id,user_id) WHERE status='active'`,
		} {
			if err := tx.Exec(statement).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
