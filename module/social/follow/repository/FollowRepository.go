package repository

import (
	authModel "Road-To-Destination-BE/module/authentication/model"
	notificationModel "Road-To-Destination-BE/module/notification/model"
	notifications "Road-To-Destination-BE/module/notification/repository"
	"Road-To-Destination-BE/module/social/follow/model"
	common2 "Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/module/social/internal/persistence"
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type FollowRepository struct{ db *gorm.DB }

func NewFollowRepository(db *gorm.DB) *FollowRepository { return &FollowRepository{db: db} }
func (r *FollowRepository) Set(ctx context.Context, actor, target uuid.UUID) error {
	return persistence.Transaction(ctx, r.db, false, func(tx *gorm.DB) error {
		var user authModel.User
		err := tx.Select("id").Clauses(clause.Locking{Strength: "KEY SHARE"}).First(&user, "id = ?", target).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return common2.ErrNotFound
		}
		if err != nil {
			return err
		}
		row := model.UserFollow{FollowerID: actor, FollowingID: target}
		result := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "follower_id"}, {Name: "following_id"}}, DoNothing: true}).Create(&row)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		return notifications.Append(tx, target, actor, notificationModel.FollowCreated, notificationModel.Data{UserID: &actor})
	})
}
func (r *FollowRepository) Remove(ctx context.Context, actor, target uuid.UUID) error {
	return persistence.Transaction(ctx, r.db, false, func(tx *gorm.DB) error {
		return tx.Where("follower_id = ? AND following_id = ?", actor, target).Delete(&model.UserFollow{}).Error
	})
}
func (r *FollowRepository) List(ctx context.Context, viewer, target uuid.UUID, followers bool, search string, key *common2.Boundary, limit int) ([]FollowRow, error) {
	var result []FollowRow
	err := persistence.Transaction(ctx, r.db, true, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&authModel.User{}).Where("id = ?", target).Count(&count).Error; err != nil {
			return err
		}
		if count != 1 {
			return common2.ErrNotFound
		}
		own, other := "follower_id", "following_id"
		if followers {
			own, other = other, own
		}
		query := tx.Table("user_follows AS follows").Joins("JOIN users ON users.id = follows."+other).Where("follows."+own+" = ?", target)
		if search != "" {
			pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search) + "%"
			query = query.Where(`(users.username ILIKE ? ESCAPE '\' OR users.display_name ILIKE ? ESCAPE '\')`, pattern, pattern)
		}
		return persistence.BoundaryQuery(query, "follows.", key, false).
			Select("follows.id, follows.created_at, users.id AS user_id, users.username, users.display_name, users.avatar_url AS avatar_path, EXISTS (SELECT 1 FROM user_follows mine WHERE mine.follower_id = ? AND mine.following_id = users.id) AS viewer_is_following", viewer).
			Order("follows.created_at DESC, follows.id DESC").Limit(limit).Scan(&result).Error
	})
	return result, err
}
