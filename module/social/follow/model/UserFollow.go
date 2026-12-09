package model

import (
	authModel "Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/utils"

	"github.com/google/uuid"
)

// UserFollow is directed: the follower may read the author's followers-only posts.
// Creating a friendship does not create either follow direction.
type UserFollow struct {
	utils.Base
	FollowerID  uuid.UUID       `json:"followerId" gorm:"type:uuid;not null;uniqueIndex:idx_user_follow_pair,priority:1"`
	Follower    *authModel.User `json:"-" gorm:"foreignKey:FollowerID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
	FollowingID uuid.UUID       `json:"followingId" gorm:"type:uuid;not null;uniqueIndex:idx_user_follow_pair,priority:2;index;check:chk_user_follow_pair,follower_id <> following_id"`
	Following   *authModel.User `json:"-" gorm:"foreignKey:FollowingID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
}

func (UserFollow) TableName() string { return "user_follows" }
