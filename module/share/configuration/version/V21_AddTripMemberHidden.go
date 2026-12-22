package version

import "gorm.io/gorm"

// Personal visibility belongs to the membership, never the shared trip.
func V21_AddTripMemberHidden(db *gorm.DB) error {
	if db == nil || !db.Migrator().HasTable("trip_members") {
		return nil
	}
	return db.Exec(`ALTER TABLE trip_members ADD COLUMN IF NOT EXISTS hidden boolean NOT NULL DEFAULT false`).Error
}
