package persistence

import (
	common2 "Road-To-Destination-BE/module/social/internal/common"
	"errors"

	postModel "Road-To-Destination-BE/module/social/post/model"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Every Social read uses this predicate, including interaction and saved lists.
// Callers use the posts alias and apply the predicate before LIMIT.
func VisiblePosts(db *gorm.DB, viewer uuid.UUID) *gorm.DB {
	if viewer == uuid.Nil {
		return db.Where("FALSE")
	}
	return db.Where(`posts.deleted_at IS NULL AND posts.author_id IS NOT NULL AND
		(posts.author_id = ? OR posts.audience = 'authenticated' OR
		(posts.audience = 'followers' AND EXISTS
		(SELECT 1 FROM user_follows f WHERE f.follower_id = ? AND f.following_id = posts.author_id)))`, viewer, viewer)
}

func FilterPostType(query *gorm.DB, postType *enum.PostType) *gorm.DB {
	if postType == nil {
		return query
	}
	switch *postType {
	case enum.PostTypeCommon:
		return query.Where("posts.location_id IS NULL AND posts.trip_id IS NULL AND NOT posts.has_trip_attachment")
	case enum.PostTypeExperiment:
		// Deleted trips retain an unavailable attachment and its classification.
		return query.Where("(posts.location_id IS NOT NULL OR posts.trip_id IS NOT NULL OR posts.has_trip_attachment)")
	default:
		return query.Where("FALSE")
	}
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
