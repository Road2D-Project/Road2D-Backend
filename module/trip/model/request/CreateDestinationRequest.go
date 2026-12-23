package request

import (
	"time"

	"github.com/google/uuid"
)

// Coordinates are pointers so an explicit zero is accepted but omission is not.
type CreateDestinationRequest struct {
	TripID       uuid.UUID  `json:"tripId" binding:"required" swaggertype:"string" format:"uuid"`
	Name         string     `json:"name" binding:"required,max=255"`
	Lat          *float64   `json:"lat" binding:"required,gte=-90,lte=90"`
	Lng          *float64   `json:"lng" binding:"required,gte=-180,lte=180"`
	ArriveTime   *time.Time `json:"arriveTime,omitempty" binding:"omitempty,arriveTime"`
	StayOverTime int        `json:"stayOverTime" binding:"stayMinutes"`
}
