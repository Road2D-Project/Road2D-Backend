package request

import "github.com/google/uuid"

type ListPollsRequest struct {
	Status   string     `form:"status"`
	BeforeID *uuid.UUID `form:"beforeId"`
	Limit    int        `form:"limit"`
}
