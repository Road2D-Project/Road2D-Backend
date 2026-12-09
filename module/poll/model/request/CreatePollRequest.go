package request

import (
	"github.com/google/uuid"
	"time"
)

type TextOption struct {
	Kind  string `json:"kind" enums:"text"`
	Label string `json:"label"`
}
type CreatePollRequest struct {
	ClientMessageID uuid.UUID    `json:"clientMessageId" swaggertype:"string" format:"uuid"`
	Question        string       `json:"question"`
	EndsAt          time.Time    `json:"endsAt"`
	Options         []TextOption `json:"options"`
}
