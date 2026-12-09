package request

import "github.com/google/uuid"

type VoteRequest struct {
	OptionID uuid.UUID `json:"optionId" swaggertype:"string" format:"uuid"`
}
