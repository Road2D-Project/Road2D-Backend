package version

import "gorm.io/gorm"

func V16_AddTextPolls(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, sql := range []string{
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_conversation_trip_id ON conversations (trip_id,id)`,
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_poll_option_poll_id ON poll_options (poll_id,id)`,
			`CREATE INDEX IF NOT EXISTS idx_poll_conversation_timeline ON polls (conversation_id,created_at DESC,id DESC)`,
			`CREATE INDEX IF NOT EXISTS idx_poll_due ON polls (ends_at,id) WHERE status = 'open'`,
		} {
			if err := tx.Exec(sql).Error; err != nil {
				return err
			}
		}
		constraints := []struct{ table, name, definition string }{
			{"polls", "fk_poll_message_conversation", `FOREIGN KEY (conversation_id,message_id) REFERENCES messages (conversation_id,id) ON DELETE CASCADE`},
			{"polls", "fk_poll_trip_conversation", `FOREIGN KEY (trip_id,conversation_id) REFERENCES conversations (trip_id,id) ON DELETE CASCADE`},
			{"poll_votes", "fk_poll_vote_option", `FOREIGN KEY (poll_id,option_id) REFERENCES poll_options (poll_id,id) ON DELETE CASCADE`},
			{"polls", "chk_poll_deadline", `CHECK (ends_at > created_at)`},
			{"polls", "chk_poll_lifecycle", `CHECK (
    (status = 'open' AND closed_at IS NULL AND close_reason = '' AND result_snapshot IS NULL) OR
    (status = 'closed' AND closed_at IS NOT NULL AND close_reason IN ('manual','deadline') AND result_snapshot IS NOT NULL AND jsonb_typeof(result_snapshot) = 'object') OR
    (status = 'cancelled' AND closed_at IS NOT NULL AND close_reason = 'cancelled' AND cancellation_reason <> '' AND result_snapshot IS NULL))`},
		}
		for _, item := range constraints {
			if !tx.Migrator().HasConstraint(item.table, item.name) {
				if err := tx.Exec("ALTER TABLE " + item.table + " ADD CONSTRAINT " + item.name + " " + item.definition).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}
