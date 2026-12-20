package repository

import (
	"context"

	"Road-To-Destination-BE/module/authentication/model"
)

func (u *UserRepository) FindAuthUserByUsername(ctx context.Context, username string) (*model.AuthUser, error) {
	var user model.AuthUser
	err := u.db.WithContext(ctx).Model(&model.User{}).
		Select("id, username, session_version").Where("username = ?", username).Take(&user).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}
