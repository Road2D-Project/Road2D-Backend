package response

import "github.com/google/uuid"

type SOSChanged struct {
	EventID uuid.UUID   `json:"eventId" swaggertype:"string" format:"uuid"`
	SOS     SOSResponse `json:"sos"`
}
