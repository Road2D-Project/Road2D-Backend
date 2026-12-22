package model

import (
	"Road-To-Destination-BE/utils"
	"errors"

	"golang.org/x/crypto/bcrypt"
)

type User struct {
	utils.Base
	Username       string `json:"username" gorm:"column:username;type:varchar(255);unique;not null"`
	Email          string `json:"email" gorm:"column:email;type:varchar(255);unique;not null" validate:"email"`
	Password       string `json:"-" gorm:"column:password;type:varchar(255);not null" swaggerignore:"true" validate:"strongPassword"`
	SessionVersion int64  `json:"-" gorm:"column:session_version;not null;default:1" swaggerignore:"true"`
	// TODO: custom validator
	NumberPhone string `json:"numberPhone" gorm:"column:number_phone;type:varchar(255);not null" validate:"numeric"`
	// The existing nullable column now holds a permanent R2 key, never an expiring URL.
	AvatarPath  *string `json:"-" gorm:"column:avatar_url;type:text"`
	AvatarURL   *string `json:"avatarUrl,omitempty" gorm:"-"`
	CoverPath   *string `json:"-" gorm:"column:cover_url;type:text"`
	CoverURL    *string `json:"coverUrl,omitempty" gorm:"-"`
	DisplayName string  `json:"displayName" gorm:"column:display_name;type:varchar(100);not null;default:'';check:chk_user_display_name,char_length(display_name) <= 100"`
	Bio         string  `json:"bio" gorm:"type:varchar(500);not null;default:'';check:chk_user_bio,char_length(bio) <= 500"`
	VehicleName string  `json:"vehicleName" gorm:"column:vehicle_name;type:varchar(100);not null;default:'';check:chk_user_vehicle_name,char_length(vehicle_name) <= 100"`
	// VehicleNote may contain a license plate; only an owner's profile DTO exposes it.
	VehicleNote string `json:"-" gorm:"column:vehicle_note;type:varchar(200);not null;default:'';check:chk_user_vehicle_note,char_length(vehicle_note) <= 200"`
}

func (user *User) ProfileDisplayName() string {
	if user.DisplayName != "" {
		return user.DisplayName
	}
	return user.Username
}

var (
	ErrPasswordMismatch = errors.New("password mismatch")
)

func (User) TableName() string {
	return "users"
}

func (user *User) CheckPassword(password string) (bool, error) {
	err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password))
	if err != nil {
		return false, ErrPasswordMismatch
	}
	return true, nil
}

func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), 14)
	return string(bytes), err
}
