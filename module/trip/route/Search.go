package route

import (
	"gorm.io/gorm"
)

// These are SQL subqueries, not loaded ID slices. Callers apply visibility and
// phrase matching before LIMIT/pagination. Each field matches independently.
func MatchingTripNames(db *gorm.DB, query string) *gorm.DB {
	return db.Session(&gorm.Session{NewDB: true}).Table("trips").Select("id").
		Where(`road2d_search_text(name) LIKE road2d_search_pattern(?) ESCAPE '\'`, query)
}

func MatchingTripEndpoints(db *gorm.DB, query string) *gorm.DB {
	return db.Session(&gorm.Session{NewDB: true}).Table("(?) AS endpoints", rankedEndpoints(db, nil)).Select("trip_id").
		Where("(first_rank = 1 OR last_rank = 1)").
		Where(`road2d_search_text(name) LIKE road2d_search_pattern(?) ESCAPE '\'`, query)
}
