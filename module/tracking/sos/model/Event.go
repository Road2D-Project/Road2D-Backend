package model

import "github.com/google/uuid"

const EventChanged = "tracking.sos.changed"

// Change identifies authoritative state to reload at delivery time. SOS events
// do not use conversation sequencing or attach to a conversation's lifetime.
type Change struct {
	TripID uuid.UUID `json:"tripId"`
	UserID uuid.UUID `json:"userId"`
}
