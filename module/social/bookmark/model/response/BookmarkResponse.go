package response

import "github.com/google/uuid"

type BookmarkResponse struct {
	PostID     uuid.UUID `json:"postId"`
	Bookmarked bool      `json:"bookmarked"`
}
