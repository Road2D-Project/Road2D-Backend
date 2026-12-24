package request

type ListRequest struct {
	Limit      int
	Cursor     string
	UnreadOnly bool
	Category   string
	Type       string
}
