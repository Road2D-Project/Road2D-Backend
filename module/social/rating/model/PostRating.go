package model

import (
	"Road-To-Destination-BE/module/authentication/model"
	postModel "Road-To-Destination-BE/module/social/post/model"
	"Road-To-Destination-BE/utils"
	"github.com/google/uuid"
)

// PostRating belongs to a particular trip post, never implicitly to its stops.
type PostRating struct {
	utils.Base
	PostID uuid.UUID       `json:"postId" gorm:"type:uuid;not null;uniqueIndex:idx_post_rating_user,priority:1"`
	Post   *postModel.Post `json:"-" gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
	UserID uuid.UUID       `json:"userId" gorm:"type:uuid;not null;uniqueIndex:idx_post_rating_user,priority:2"`
	User   *model.User     `json:"-" gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
	Score  int             `json:"score" gorm:"not null;check:chk_post_rating_score,score BETWEEN 1 AND 5"`
}

func (PostRating) TableName() string { return "post_ratings" }
