package request

type ListConversationLinksRequest struct {
	Cursor string `form:"cursor"`
	Limit  int    `form:"limit"`
}
