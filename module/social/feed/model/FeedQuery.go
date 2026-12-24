package model

import (
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

// FeedQuery is authenticated read input, not a GORM entity or an HTTP DTO.
// The service validates cursor scope and applies visibility before pagination.
type FeedQuery struct {
	Options   common.PostListOptions
	Search    string
	ViewerID  uuid.UUID
	Mode      enum.FeedMode
	Type      *enum.PostType
	Cursor    string
	Limit     int
	Available bool
}
