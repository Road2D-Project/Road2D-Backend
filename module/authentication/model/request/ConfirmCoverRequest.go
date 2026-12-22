package request

type ConfirmCoverRequest struct {
	Path string `json:"path" binding:"required"`
}
