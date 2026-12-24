package repository

import (
	notificationModel "Road-To-Destination-BE/module/notification/model"
	notifications "Road-To-Destination-BE/module/notification/repository"
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/module/social/internal/persistence"
	postModel "Road-To-Destination-BE/module/social/post/model"
	"Road-To-Destination-BE/module/social/rating/model"
	tripModel "Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type RatingRepository struct{ db *gorm.DB }

func NewRatingRepository(db *gorm.DB) *RatingRepository { return &RatingRepository{db: db} }

func (r *RatingRepository) Set(ctx context.Context, actor, postID uuid.UUID, score int) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var initial postModel.Post
		if err := persistence.VisiblePosts(tx.Model(&postModel.Post{}), actor).First(&initial, "posts.id=?", postID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return common.ErrNotFound
			}
			return err
		}
		if initial.Type != enum.PostTypeTrip || initial.TripID == nil {
			return common.ErrInvalidInput
		}
		// Match the Trip -> Post lock order used by publishing and trip deletion.
		var trip tripModel.Trip
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&trip, "id=?", *initial.TripID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return common.ErrNotFound
			}
			return err
		}
		post, err := persistence.LockPost(tx, postID)
		if err != nil {
			return err
		}
		if err := persistence.AuthorizePost(tx, actor, postID); err != nil {
			return err
		}
		if post.Type != enum.PostTypeTrip || post.TripID == nil || *post.TripID != trip.ID {
			return common.ErrConflict
		}
		if post.ArchivedAt != nil || trip.Status != enum.TripCompleted {
			return common.ErrConflict
		}
		var participants int64
		if err := tx.Model(&tripModel.TripMember{}).Where("trip_id=? AND user_id=? AND status='active'", trip.ID, actor).Count(&participants).Error; err != nil {
			return err
		}
		if participants != 1 {
			return common.ErrForbidden
		}
		row := model.PostRating{PostID: postID, UserID: actor, Score: score}
		var existing int64
		if err := tx.Model(&model.PostRating{}).Where("post_id=? AND user_id=?", postID, actor).Count(&existing).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "post_id"}, {Name: "user_id"}}, DoUpdates: clause.Assignments(map[string]any{"score": score, "updated_at": time.Now().UTC()})}).Create(&row).Error; err != nil {
			return err
		}
		if existing > 0 || post.AuthorID == nil {
			return nil
		}
		return notifications.Append(tx, *post.AuthorID, actor, notificationModel.PostRated, notificationModel.Data{PostID: &postID})
	})
}
func (r *RatingRepository) Remove(ctx context.Context, actor, postID uuid.UUID) error {
	return r.db.WithContext(ctx).Where("post_id=? AND user_id=?", postID, actor).Delete(&model.PostRating{}).Error
}
