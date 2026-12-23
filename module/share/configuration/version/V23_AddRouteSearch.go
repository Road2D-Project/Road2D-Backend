package version

import (
	"Road-To-Destination-BE/module/share/search"
	"fmt"
	"gorm.io/gorm"
)

func V23_AddRouteSearch(db *gorm.DB) error {
	var schema string
	if err := db.Raw(`SELECT n.nspname FROM pg_extension e JOIN pg_namespace n ON n.oid = e.extnamespace WHERE e.extname = 'unaccent'`).Scan(&schema).Error; err != nil {
		return err
	}
	if schema == "" {
		return fmt.Errorf("required PostgreSQL extension unaccent is not installed")
	}
	if err := db.Exec(search.SQLDefinition(schema)).Error; err != nil {
		return err
	}
	return db.Exec(search.SQLPatternDefinition()).Error
}
