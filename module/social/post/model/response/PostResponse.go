package response

import (
	common2 "Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/utils/enum"
	"time"

	"github.com/google/uuid"
)

type PostResponse struct {
	Type              enum.PostType             `json:"type" swaggertype:"string"`
	RecruitmentType   *enum.PostRecruitmentType `json:"recruitmentType,omitempty" swaggertype:"string"`
	TripDisplayFields []enum.TripDisplayField   `json:"tripDisplayFields" swaggertype:"array,string" enums:"status,totalDistance,startTime,endTime,routeEndpoints,note"`
	Archived          bool                      `json:"archived"`
	ArchivedAt        *time.Time                `json:"archivedAt,omitempty"`
	ArchiveReason     string                    `json:"archiveReason,omitempty"`
	RatingAverage     *float64                  `json:"ratingAverage" extensions:"x-nullable"`
	RatingCount       int64                     `json:"ratingCount"`
	ViewerRating      *int                      `json:"viewerRating" extensions:"x-nullable"`
	CanRate           bool                      `json:"canRate"`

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
