package response

import (
	common2 "Road-To-Destination-BE/module/social/internal/common"
	"time"

	"github.com/google/uuid"
)

type CommentResponse struct {
	Assets          []common2.MediaAssetView `json:"assets"`
	ID              uuid.UUID                `json:"id"`
	PostID          uuid.UUID                `json:"postId"`
	ParentCommentID *uuid.UUID               `json:"parentCommentId,omitempty"`
	Author          *common2.UserProfile     `json:"author"`
	Body            *string                  `json:"body,omitempty"`
	Revision        int64                    `json:"revision"`
	CreatedTime     time.Time                `json:"createdTime"`
	EditedAt        *time.Time               `json:"editedAt,omitempty"`
	DeletedAt       *time.Time               `json:"deletedAt,omitempty"`
	ReplyCount      int64                    `json:"replyCount"`
	CanEdit         bool                     `json:"canEdit"`
	CanDelete       bool                     `json:"canDelete"`
	Replayed        bool                     `json:"replayed,omitempty"`
	CursorKey       common2.Boundary         `json:"-"`
}
type CommentListResponse = common2.Page[CommentResponse]
