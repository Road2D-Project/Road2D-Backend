package persistence

import (
	common2 "Road-To-Destination-BE/module/social/internal/common"
	"errors"

	postModel "Road-To-Destination-BE/module/social/post/model"
	"Road-To-Destination-BE/module/trip/route"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Every Social read uses this predicate, including interaction and saved lists.
// Callers use the posts alias and apply the predicate before LIMIT.
// recruitmentEligibleSQL is shared by lists, direct reads and archive management.
const recruitmentEligibleSQL = `EXISTS (SELECT 1 FROM trips rt WHERE rt.id=posts.trip_id AND rt.visibility AND rt.status='planning'
 AND (SELECT COUNT(*) FROM trip_members rm WHERE rm.trip_id=rt.id AND rm.status='active') < rt.member_limit)`

func VisiblePosts(db *gorm.DB, viewer uuid.UUID) *gorm.DB {
	if viewer == uuid.Nil {
		return db.Where("FALSE")
	}
	return db.Where(`posts.deleted_at IS NULL AND posts.author_id IS NOT NULL AND (
 posts.author_id=? OR (posts.archived_at IS NULL AND (posts.type <> 'recruitment' OR `+recruitmentEligibleSQL+`) AND (
 posts.audience='authenticated' OR (posts.audience='followers' AND EXISTS
 (SELECT 1 FROM user_follows f WHERE f.follower_id=? AND f.following_id=posts.author_id)))))`, viewer, viewer)
}

// ListedPosts excludes archived content even from its author's regular feeds.
func ListedPosts(db *gorm.DB, viewer uuid.UUID) *gorm.DB {
	return VisiblePosts(db, viewer).Where("posts.archived_at IS NULL AND (posts.type <> 'recruitment' OR " + recruitmentEligibleSQL + ")")
}

func ArchivedPosts(db *gorm.DB, viewer uuid.UUID) *gorm.DB {
	return VisiblePosts(db, viewer).Where("posts.author_id=? AND (posts.archived_at IS NOT NULL OR (posts.type='recruitment' AND NOT "+recruitmentEligibleSQL+"))", viewer)
}

func FilterPostType(query *gorm.DB, postType *enum.PostType) *gorm.DB {
	if postType == nil {
		return query
	}
	return query.Where("posts.type = ?", *postType)
}

// FilterTripSearch applies the same three-field phrase search as discovery,
// inside the existing post visibility query and before cursor/limit. Unreadable
// trip attachments and endpoints hidden on a trip post cannot cause a hit.
func FilterTripSearch(query, db *gorm.DB, viewer uuid.UUID, keyword string) *gorm.DB {
	if keyword == "" {
		return query
	}
	matches := db.Session(&gorm.Session{NewDB: true}).Table("trips AS search_trip").Select("search_trip.id").
		Where(`(search_trip.visibility OR EXISTS (SELECT 1 FROM trip_members search_member
 WHERE search_member.trip_id = search_trip.id AND search_member.user_id = ? AND search_member.status = 'active'))`, viewer).
		Where(`(search_trip.id IN (?) OR ((posts.type <> ? OR posts.trip_display_fields @> ?::jsonb)
 AND search_trip.id IN (?)))`, route.MatchingTripNames(db, keyword), enum.PostTypeTrip,
			`["routeEndpoints"]`, route.MatchingTripEndpoints(db, keyword))
	return query.Where("posts.has_trip_attachment AND posts.trip_id IN (?)", matches)
}

func LockPost(db *gorm.DB, id uuid.UUID) (*postModel.Post, error) {
	var post postModel.Post
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).First(&post, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, common2.ErrNotFound
	}
	return &post, err
}

func AuthorizePost(db *gorm.DB, viewer, id uuid.UUID) error {
	var count int64
	err := VisiblePosts(db.Model(&postModel.Post{}), viewer).Where("posts.id = ?", id).Count(&count).Error
	if err != nil {
		return err
	}
	if count != 1 {
		return common2.ErrNotFound
	}
	return nil
}

func BoundaryQuery(db *gorm.DB, prefix string, key *common2.Boundary, ascending bool) *gorm.DB {
	if key == nil {
		return db
	}
	op := "<"
	if ascending {
		op = ">"
	}
	return db.Where("("+prefix+"created_at, "+prefix+"id) "+op+" (?, ?)", key.CreatedAt, key.ID)
}
