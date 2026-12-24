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

// FilterAvailableTrip keeps only attachments the viewer can read, before paging.
func FilterAvailableTrip(query *gorm.DB, viewer uuid.UUID, available bool) *gorm.DB {
	if !available {
		return query
	}
	return query.Where(`posts.has_trip_attachment AND EXISTS (SELECT 1 FROM trips available_trip WHERE available_trip.id = posts.trip_id AND (available_trip.visibility OR EXISTS (SELECT 1 FROM trip_members available_member WHERE available_member.trip_id = available_trip.id AND available_member.user_id = ? AND available_member.status = 'active')))`, viewer)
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

type ListedPost struct {
	postModel.Post `gorm:"embedded"`
	SortValue      *float64 `gorm:"column:list_sort_value"`
}

// ApplyPostListOptions computes sort keys in the same snapshot as the post
// list. A trip field contributes only when its card exposes that field.
func ApplyPostListOptions(query *gorm.DB, viewer uuid.UUID, options common2.PostListOptions, key *common2.Boundary) *gorm.DB {
	if options.SortBy == "" {
		options.SortBy = "createdAt"
	}
	if options.SortOrder == "" {
		options.SortOrder = "desc"
	}
	query = query.Select("posts.*")
	needDistance := options.SortBy == "distance" || options.MinDistanceM != nil || options.MaxDistanceM != nil
	needDays := options.MinDays != nil || options.MaxDays != nil
	if needDistance || needDays {
		query = query.Joins(`LEFT JOIN trips list_trip ON list_trip.id = posts.trip_id AND posts.has_trip_attachment AND
 (list_trip.visibility OR EXISTS (SELECT 1 FROM trip_members list_member WHERE list_member.trip_id = list_trip.id AND list_member.user_id = ? AND list_member.status = 'active'))`, viewer)
	}
	if needDistance {
		query = query.Joins(`LEFT JOIN LATERAL (
 SELECT CASE WHEN posts.type <> 'trip' OR posts.trip_display_fields @> '["totalDistance"]'::jsonb THEN
 COALESCE((SELECT SUM(tr.distance_m) FROM (
   SELECT bd.destination_id AS from_id, LEAD(bd.destination_id) OVER (ORDER BY bd.order_in_branch, bd.id) AS to_id
   FROM branch_destinations bd WHERE bd.trip_branch_id = (
     SELECT b.id FROM trip_branches b WHERE b.trip_id=list_trip.id AND NOT b.is_draft
       AND b.split_from_destination_id IS NULL AND b.merge_to_destination_id IS NULL ORDER BY b.created_at,b.id LIMIT 1)
 ) hops LEFT JOIN travels tr ON tr.trip_id=list_trip.id AND tr.from_destination_id=hops.from_id AND tr.to_destination_id=hops.to_id AND tr.vehicle='bike'), 0)::float8 END AS distance
 WHERE list_trip.id IS NOT NULL
 ) list_distance ON TRUE`)
		if options.MinDistanceM != nil {
			query = query.Where("list_distance.distance >= ?", *options.MinDistanceM)
		}
		if options.MaxDistanceM != nil {
			query = query.Where("list_distance.distance <= ?", *options.MaxDistanceM)
		}
	}
	if needDays {
		query = query.Joins(`LEFT JOIN LATERAL (
 SELECT GREATEST(1, CEIL(EXTRACT(EPOCH FROM (list_trip.end_time-list_trip.start_time))/86400)) AS days
 WHERE list_trip.start_time IS NOT NULL AND list_trip.end_time >= list_trip.start_time
 AND posts.type = 'trip' AND posts.trip_display_fields @> '["startTime", "endTime"]'::jsonb
 ) list_days ON TRUE`)
		if options.MinDays != nil {
			query = query.Where("list_days.days >= ?", *options.MinDays)
		}
		if options.MaxDays != nil {
			query = query.Where("list_days.days <= ?", *options.MaxDays)
		}
	}
	if options.SortBy == "createdAt" {
		ascending := options.SortOrder == "asc"
		query = BoundaryQuery(query, "posts.", key, ascending)
		if ascending {
			return query.Order("posts.created_at ASC, posts.id ASC")
		}
		return query.Order("posts.created_at DESC, posts.id DESC")
	}
	value := "list_distance.distance"
	if options.SortBy == "rating" {
		query = query.Joins(`LEFT JOIN LATERAL (SELECT AVG(r.score)::float8 AS average FROM post_ratings r WHERE r.post_id=posts.id) list_rating ON TRUE`)
		value = "list_rating.average"
	}
	query = query.Select("posts.*, " + value + " AS list_sort_value")
	if key != nil {
		if key.SortValue == nil {
			query = query.Where(value+" IS NULL AND (posts.created_at,posts.id) < (?,?)", key.CreatedAt, key.ID)
		} else {
			op := "<"
			if options.SortOrder == "asc" {
				op = ">"
			}
			query = query.Where("("+value+" IS NULL OR "+value+" "+op+" ? OR ("+value+" = ? AND (posts.created_at,posts.id) < (?,?)))", *key.SortValue, *key.SortValue, key.CreatedAt, key.ID)
		}
	}
	if options.SortOrder == "asc" {
		return query.Order(value + " ASC NULLS LAST, posts.created_at DESC, posts.id DESC")
	}
	return query.Order(value + " DESC NULLS LAST, posts.created_at DESC, posts.id DESC")
}
