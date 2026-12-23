package version

import "gorm.io/gorm"

// New inbox and nullable trip_members.invitor_id are created by AutoMigrate.
func V24_AddNotifications(db *gorm.DB) error {
	return db.Exec(`CREATE INDEX IF NOT EXISTS idx_notifications_page ON notifications (recipient_id, created_at DESC, id DESC)`).Error
}
