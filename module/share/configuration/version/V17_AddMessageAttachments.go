package version

import "gorm.io/gorm"

func V17_AddMessageAttachments(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		// A cascade from Trip/Conversation removal must leave durable object cleanup
		// intent even though the Message and its attachment relation disappear.
		return tx.Exec(`CREATE OR REPLACE FUNCTION retire_deleted_message_asset() RETURNS trigger AS $$
   BEGIN
    UPDATE media_asset SET status='DELETING', cleanup_after=CURRENT_TIMESTAMP
     WHERE id=OLD.asset_id AND status='CONFIRMED' AND claimed_at IS NOT NULL;
    RETURN OLD;
   END;
   $$ LANGUAGE plpgsql;
   DROP TRIGGER IF EXISTS trg_retire_message_asset ON message_attachments;
   CREATE TRIGGER trg_retire_message_asset AFTER DELETE ON message_attachments
    FOR EACH ROW EXECUTE FUNCTION retire_deleted_message_asset();`).Error
	})
}
