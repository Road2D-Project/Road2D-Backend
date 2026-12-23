package request

import (
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

type CreateSOSRequest struct {
	ClientMessageID uuid.UUID    `json:"clientMessageId" swaggertype:"string" format:"uuid"`
	SOSType         enum.SOSType `json:"sosType" swaggertype:"string" enums:"breakdown,accident,health"`
	DurationSeconds *int         `json:"durationSeconds"`
}
