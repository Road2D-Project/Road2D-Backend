package version

import "gorm.io/gorm"

// V20_AddUserCover stores a permanent key in a separate nullable column.
// AutoMigrate supplies the column when creating a new users table.
func V20_AddUserCover(db *gorm.DB) error {
	if db == nil || !db.Migrator().HasTable("users") {
		return nil
	}
	return db.Exec(`ALTER TABLE users ADD COLUMN IF NOT EXISTS cover_url text`).Error
}
