package response

type UnreadCountResponse struct {
	UnreadCount  int64        `json:"unreadCount"`
	UnreadCounts UnreadCounts `json:"unreadCounts"`
}
