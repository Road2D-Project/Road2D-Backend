package response

import "github.com/google/uuid"

type TripPreferencesResponse struct {
	TripID uuid.UUID `json:"tripId" swaggertype:"string" format:"uuid"`
	Hidden bool      `json:"hidden"`
}
