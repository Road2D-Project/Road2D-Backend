package response

type ConversationMediaListResponse struct {
	Media      []ConversationMedia `json:"media"`
	HasMore    bool                `json:"hasMore"`
	NextCursor string              `json:"nextCursor,omitempty"`
}
