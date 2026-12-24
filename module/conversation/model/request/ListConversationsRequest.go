package request

type ListConversationsRequest struct {
	Cursor     string `form:"cursor"`
	Limit      int    `form:"limit"`
	Q          string `form:"q"`
	UnreadOnly bool   `form:"unreadOnly"`
}
