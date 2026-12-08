package repository

import (
	authModel "Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/module/social/follow/model"
	"Road-To-Destination-BE/module/social/follow/model/response"
	common2 "Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/module/social/internal/persistence"
	"context"
	"errors"
	"time"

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
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "follower_id"}, {Name: "following_id"}}, DoNothing: true}).Create(&row).Error
	})
}
func (r *FollowRepository) Remove(ctx context.Context, actor, target uuid.UUID) error {
	return persistence.Transaction(ctx, r.db, false, func(tx *gorm.DB) error {
		return tx.Where("follower_id = ? AND following_id = ?", actor, target).Delete(&model.UserFollow{}).Error
	})
}
func (r *FollowRepository) List(ctx context.Context, target uuid.UUID, followers bool, key *common2.Boundary, limit int) ([]response.FollowListItem, error) {
	var result []response.FollowListItem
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
		type row struct {
			ID        uuid.UUID
			UserID    uuid.UUID
			Username  string
			CreatedAt time.Time
		}
		var rows []row
		query := tx.Table("user_follows AS follows").Joins("JOIN users ON users.id = follows."+other).Where("follows."+own+" = ?", target)
		if err := persistence.BoundaryQuery(query, "follows.", key, false).Select("follows.id, follows.created_at, users.id AS user_id, users.username").Order("follows.created_at DESC, follows.id DESC").Limit(limit).Scan(&rows).Error; err != nil {
			return err
		}
		result = make([]response.FollowListItem, 0, len(rows))
		for _, row := range rows {
			result = append(result, response.FollowListItem{User: common2.UserProfile{ID: row.UserID, Username: row.Username}, FollowedAt: row.CreatedAt, CursorKey: common2.Boundary{CreatedAt: row.CreatedAt, ID: row.ID}})
		}
		return nil
	})
	return result, err
}
