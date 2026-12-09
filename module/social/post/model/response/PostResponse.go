package response

import (
	common2 "Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/utils/enum"
	"time"

	"github.com/google/uuid"
)

type PostResponse struct {
	Assets              []PostAssetResponse      `json:"assets"`
	ID                  uuid.UUID                `json:"id"`
	Author              *common2.UserProfile     `json:"author"`
	Body                string                   `json:"body"`
	Audience            enum.PostAudience        `json:"audience" swaggertype:"string"`
	TripAttachment      *common2.TripAttachment  `json:"tripAttachment,omitempty"`
	Location            *common2.CatalogLocation `json:"location,omitempty"`
	Revision            int64                    `json:"revision"`
	CreatedTime         time.Time                `json:"createdTime"`
	EditedAt            *time.Time               `json:"editedAt,omitempty"`
	LikeCount           int64                    `json:"likeCount"`
	CommentCount        int64                    `json:"commentCount"`
	ViewerHasLiked      bool                     `json:"viewerHasLiked"`
	ViewerHasBookmarked bool                     `json:"viewerHasBookmarked"`
	CanEdit             bool                     `json:"canEdit"`
	CanDelete           bool                     `json:"canDelete"`
	Replayed            bool                     `json:"replayed,omitempty"`
	CursorKey           common2.Boundary         `json:"-"`
}

type PostListResponse = common2.Page[PostResponse]
