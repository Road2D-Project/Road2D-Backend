package response

type ConversationLinksListResponse struct {
	Links      []ConversationLink `json:"links"`
	HasMore    bool               `json:"hasMore"`
	NextCursor string             `json:"nextCursor,omitempty"`
}
