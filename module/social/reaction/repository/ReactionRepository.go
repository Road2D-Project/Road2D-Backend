package repository

import (
	notificationModel "Road-To-Destination-BE/module/notification/model"
	notifications "Road-To-Destination-BE/module/notification/repository"
	"Road-To-Destination-BE/module/social/internal/persistence"
	"Road-To-Destination-BE/module/social/reaction/model"
	"Road-To-Destination-BE/utils/enum"
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ReactionRepository struct{ db *gorm.DB }

func NewReactionRepository(db *gorm.DB) *ReactionRepository { return &ReactionRepository{db: db} }
func (r *ReactionRepository) Set(ctx context.Context, actor, postID uuid.UUID) error {
	return persistence.Transaction(ctx, r.db, false, func(tx *gorm.DB) error {
		post, err := persistence.LockPost(tx, postID)
		if err != nil {
			return err
		}
		if err := persistence.AuthorizePost(tx, actor, postID); err != nil {
			return err
		}
		row := model.PostReaction{PostID: postID, UserID: actor, Kind: enum.PostReactionKindLike}
		result := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "post_id"}, {Name: "user_id"}}, DoNothing: true}).Create(&row)
		if result.Error != nil || result.RowsAffected == 0 || post.AuthorID == nil {
			return result.Error
		}
		return notifications.Append(tx, *post.AuthorID, actor, notificationModel.PostReacted, notificationModel.Data{PostID: &postID})
	})
}
func (r *ReactionRepository) Remove(ctx context.Context, actor, postID uuid.UUID) error {
	return persistence.Transaction(ctx, r.db, false, func(tx *gorm.DB) error {
		return tx.Where("post_id = ? AND user_id = ?", postID, actor).Delete(&model.PostReaction{}).Error
	})
}
