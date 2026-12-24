package version

import (
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// pg_trgm may already live in a different schema on managed PostgreSQL.
func V25_AddFriendSearchSimilarity(db *gorm.DB) error {
	var schema string
	if err := db.Raw(`SELECT n.nspname FROM pg_extension e JOIN pg_namespace n ON n.oid=e.extnamespace WHERE e.extname='pg_trgm'`).Scan(&schema).Error; err != nil {
		return err
	}
	if schema == "" {
		return fmt.Errorf("required PostgreSQL extension pg_trgm is not installed")
	}
	identifier := `"` + strings.ReplaceAll(schema, `"`, `""`) + `"`
	return db.Exec(`CREATE OR REPLACE FUNCTION road2d_search_similarity(a text, b text) RETURNS real LANGUAGE sql STABLE STRICT AS $road2d_similarity$
 SELECT ` + identifier + `.similarity(road2d_search_text(a), road2d_search_text(b)) $road2d_similarity$`).Error
}
