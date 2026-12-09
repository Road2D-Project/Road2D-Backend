package model

import (
	authModel "Road-To-Destination-BE/module/authentication/model"
	postModel "Road-To-Destination-BE/module/social/post/model"
	"Road-To-Destination-BE/utils"

	"github.com/google/uuid"
)

// PostBookmark is private saved state and never grants access to its post.
type PostBookmark struct {
	utils.Base
	PostID uuid.UUID       `json:"postId" gorm:"type:uuid;not null;uniqueIndex:idx_post_bookmark_user,priority:1"`
	Post   *postModel.Post `json:"-" gorm:"foreignKey:PostID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
	UserID uuid.UUID       `json:"-" gorm:"type:uuid;not null;uniqueIndex:idx_post_bookmark_user,priority:2;index"`
	User   *authModel.User `json:"-" gorm:"foreignKey:UserID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
}

func (PostBookmark) TableName() string { return "post_bookmarks" }
