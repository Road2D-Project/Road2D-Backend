package model

import (
	authModel "Road-To-Destination-BE/module/authentication/model"
	postModel "Road-To-Destination-BE/module/social/post/model"
	"Road-To-Destination-BE/utils"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

// PostReaction stores the caller's desired reaction, unique per user and post.
type PostReaction struct {
	utils.Base
	PostID uuid.UUID             `json:"postId" gorm:"type:uuid;not null;uniqueIndex:idx_post_reaction_user,priority:1"`
	Post   *postModel.Post       `json:"-" gorm:"foreignKey:PostID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
	UserID uuid.UUID             `json:"userId" gorm:"type:uuid;not null;uniqueIndex:idx_post_reaction_user,priority:2;index"`
	User   *authModel.User       `json:"-" gorm:"foreignKey:UserID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
	Kind   enum.PostReactionKind `json:"kind" gorm:"type:varchar(16);not null;check:chk_post_reaction_kind,kind = 'like'" swaggertype:"string"`
}

func (PostReaction) TableName() string { return "post_reactions" }
