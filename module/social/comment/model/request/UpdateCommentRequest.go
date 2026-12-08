package request

type UpdateCommentRequest struct {
	ExpectedRevision int64  `json:"expectedRevision" binding:"required,min=1"`
	Body             string `json:"body" binding:"required,max=2000"`
}
