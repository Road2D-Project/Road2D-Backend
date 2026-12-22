package repository

import (
	"context"

	"Road-To-Destination-BE/module/authentication/model"
	"github.com/google/uuid"
)

func (u *UserRepository) FindAvatarPaths(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*string, error) {
	paths := make(map[uuid.UUID]*string, len(ids))
	if len(ids) == 0 {
		return paths, nil
	}
	var users []model.User
	if err := u.db.WithContext(ctx).Select("id", "avatar_url").Where("id IN ?", ids).Find(&users).Error; err != nil {
		return nil, err
	}
	for _, user := range users {
		paths[user.ID] = user.AvatarPath
	}
	return paths, nil
}
