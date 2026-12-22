package repository

import (
	"context"

	"Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/module/objectStorage"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// UserImageRepository stores an avatar or profile cover key, never a signed URL.
type UserImageRepository struct {
	column string
	db     *gorm.DB
	cache  *redis.Client
}

type UserAvatarRepository = UserImageRepository

func NewUserCoverRepository(db *gorm.DB, cache *redis.Client) *UserImageRepository {
	return &UserImageRepository{db: db, cache: cache, column: "cover_url"}
}

func (r *UserImageRepository) storedPath(user *model.User) *string {
	if r.column == "cover_url" {
		return user.CoverPath
	}
	return user.AvatarPath
}

var _ objectStorage.ImageRepo = (*UserImageRepository)(nil)

func NewUserAvatarRepository(db *gorm.DB, cache *redis.Client) *UserAvatarRepository {
	return &UserImageRepository{db: db, cache: cache, column: "avatar_url"}
}

func (r *UserImageRepository) SetImagePath(ctx context.Context, objectID, newPath string) (string, error) {
	user, err := r.user(ctx, objectID)
	if err != nil {
		return "", err
	}
	if err := objectStorage.ValidateOwnedPath(objectID, newPath); err != nil {
		return "", err
	}
	oldKey := ""
	if r.storedPath(user) != nil {
		oldKey = *r.storedPath(user)
	}
	err = r.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", user.ID).Update(r.column, newPath).Error
	if err != nil {
		return "", err
	}
	r.forget(ctx, user.Username)
	return oldKey, nil
}

func (r *UserImageRepository) ImagePath(ctx context.Context, objectID string) (string, error) {
	user, err := r.user(ctx, objectID)
	if err != nil {
		return "", err
	}
	if r.storedPath(user) == nil || *r.storedPath(user) == "" {
		return "", nil
	}
	if err := objectStorage.ValidateOwnedPath(objectID, *r.storedPath(user)); err != nil {
		return "", err
	}
	return *r.storedPath(user), nil
}

func (r *UserImageRepository) ClearImagePath(ctx context.Context, objectID string) error {
	user, err := r.user(ctx, objectID)
	if err != nil {
		return err
	}
	err = r.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", user.ID).Update(r.column, nil).Error
	if err != nil {
		return err
	}
	r.forget(ctx, user.Username)
	return nil
}

func (r *UserImageRepository) user(ctx context.Context, objectID string) (*model.User, error) {
	id, err := uuid.Parse(objectID)
	if err != nil {
		return nil, err
	}
	var user model.User
	err = r.db.WithContext(ctx).Select("id", "username", r.column).Where("id = ?", id).First(&user).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *UserImageRepository) forget(ctx context.Context, username string) {
	if r.cache == nil || username == "" {
		return
	}
	_ = r.cache.Del(ctx, username).Err()
}
