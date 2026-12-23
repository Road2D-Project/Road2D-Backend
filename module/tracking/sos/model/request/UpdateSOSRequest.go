package request

type UpdateSOSRequest struct {
	Action          string `json:"action" enums:"resolve,extend"`
	ExpectedVersion int64  `json:"expectedVersion"`
	DurationSeconds *int   `json:"durationSeconds"`
}
