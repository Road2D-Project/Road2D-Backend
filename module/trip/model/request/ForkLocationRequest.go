package request

import (
	"time"

	"github.com/google/uuid"
)

type ForkLocationRequest struct {
	TripID       *uuid.UUID `json:"tripId,omitempty" swaggertype:"string" format:"uuid"`
	Name         string     `json:"name"`
	ArriveTime   *time.Time `json:"arriveTime,omitempty" binding:"omitempty,arriveTime"`
	StayOverTime int        `json:"stayOverTime" binding:"stayMinutes"`
}
