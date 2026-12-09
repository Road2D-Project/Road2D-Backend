package model

import (
	"time"

	authModel "Road-To-Destination-BE/module/authentication/model"
	postModel "Road-To-Destination-BE/module/social/post/model"
	"Road-To-Destination-BE/utils"

	"github.com/google/uuid"
)

// PostComment keeps its identity when deleted so other authors' replies survive.
// The service permits replies to live roots only, while holding the post/root locks.
type PostComment struct {
	utils.Base
	PostID   uuid.UUID       `json:"postId" gorm:"type:uuid;not null;index"`
	Post     *postModel.Post `json:"-" gorm:"foreignKey:PostID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
	AuthorID *uuid.UUID      `json:"authorId,omitempty" gorm:"type:uuid;uniqueIndex:idx_post_comment_client,priority:1"`
	Author   *authModel.User `json:"-" gorm:"foreignKey:AuthorID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL;"`
	// The migration must use (post_id, parent_comment_id) -> (post_id, id).
	// An ID-only GORM association would not prevent a cross-post reply.
	ParentCommentID   *uuid.UUID `json:"parentCommentId,omitempty" gorm:"type:uuid;index;check:chk_post_comment_parent,parent_comment_id IS NULL OR parent_comment_id <> id"`
	Body              string     `json:"body" gorm:"type:text;not null;check:chk_post_comment_body,(deleted_at IS NULL AND char_length(body) BETWEEN 1 AND 2000 AND body ~ '[^[:space:]]') OR (deleted_at IS NOT NULL AND body = '')"`
	ClientOperationID uuid.UUID  `json:"-" gorm:"type:uuid;not null;uniqueIndex:idx_post_comment_client,priority:2"`
	RequestHash       string     `json:"-" gorm:"type:varchar(64);not null;check:chk_post_comment_request_hash,char_length(request_hash) = 64"`
	Revision          int64      `json:"revision" gorm:"not null;default:1;check:chk_post_comment_revision,revision > 0"`
	EditedAt          *time.Time `json:"editedAt,omitempty"`
	DeletedAt         *time.Time `json:"deletedAt,omitempty"`
}

func (PostComment) TableName() string { return "post_comments" }
