package response

import (
	common2 "Road-To-Destination-BE/module/social/internal/common"
	"time"
)

type FollowListItem struct {
	User       common2.UserProfile `json:"user"`
	FollowedAt time.Time           `json:"followedAt"`
	CursorKey  common2.Boundary    `json:"-"`
}
type FollowListResponse = common2.Page[FollowListItem]
