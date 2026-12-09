package request

type CancelPollRequest struct {
	Reason string `json:"reason"`
}
