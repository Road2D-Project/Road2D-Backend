package version

import "gorm.io/gorm"

// V14_AddSocialFoundation runs after Social model DDL. Keep the same-post reply
// constraint and query indexes in one transaction, including on repair/rerun.
func V14_AddSocialFoundation(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		statements := []string{
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_post_comment_post_id ON post_comments (post_id, id)`,
			`CREATE INDEX IF NOT EXISTS idx_post_author_live ON posts (author_id, created_at DESC, id DESC)
				WHERE deleted_at IS NULL`,
			`CREATE INDEX IF NOT EXISTS idx_post_explore_live ON posts (created_at DESC, id DESC)
				WHERE deleted_at IS NULL AND audience = 'authenticated'`,
			`CREATE INDEX IF NOT EXISTS idx_post_trip_live ON posts (trip_id, created_at DESC, id DESC)
				WHERE deleted_at IS NULL AND trip_id IS NOT NULL`,
			`CREATE INDEX IF NOT EXISTS idx_post_comment_thread_live ON post_comments (post_id, parent_comment_id, created_at, id)
				WHERE deleted_at IS NULL`,
			`CREATE INDEX IF NOT EXISTS idx_post_comment_parent ON post_comments (post_id, parent_comment_id)`,
			`CREATE INDEX IF NOT EXISTS idx_post_bookmark_timeline ON post_bookmarks (user_id, created_at DESC, id DESC)`,
			`CREATE INDEX IF NOT EXISTS idx_user_follow_following_timeline ON user_follows (follower_id, created_at DESC, id DESC)`,
			`CREATE INDEX IF NOT EXISTS idx_user_follow_follower_timeline ON user_follows (following_id, created_at DESC, id DESC)`,
		}
		for _, statement := range statements {
			if err := tx.Exec(statement).Error; err != nil {
				return err
			}
		}
		if !tx.Migrator().HasConstraint("post_comments", "fk_post_comment_parent") {
			return tx.Exec(`ALTER TABLE post_comments ADD CONSTRAINT fk_post_comment_parent
				FOREIGN KEY (post_id, parent_comment_id) REFERENCES post_comments (post_id, id)
				ON UPDATE CASCADE ON DELETE NO ACTION`).Error
		}
		return nil
	})
}
