package version

import (
	"fmt"
	"gorm.io/gorm"
)

// These are required dependencies, not optional optimizations. Serialize their
// database-wide installation even when multiple processes migrate concurrently.
// Existing installations in another schema (e.g. extensions) are left in place.
func V22_RequireSearchExtensions(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(18427, 22)").Error; err != nil {
			return err
		}
		for _, name := range []string{"unaccent", "pg_trgm"} {
			if err := tx.Exec("CREATE EXTENSION IF NOT EXISTS " + name + " WITH SCHEMA public").Error; err != nil {
				return fmt.Errorf("required PostgreSQL extension %s: %w", name, err)
			}
		}
		return nil
	})
}
