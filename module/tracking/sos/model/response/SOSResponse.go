package response

import (
	"time"

	"Road-To-Destination-BE/module/tracking/sos/model"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

type SOSResponse struct {
	ID          uuid.UUID    `json:"id" swaggertype:"string" format:"uuid"`
	TripID      uuid.UUID    `json:"tripId" swaggertype:"string" format:"uuid"`
	UserID      uuid.UUID    `json:"userId" swaggertype:"string" format:"uuid"`
	SOSType     enum.SOSType `json:"sosType" swaggertype:"string"`
	Version     int64        `json:"version"`
	StartAt     time.Time    `json:"startAt"`
	EndAt       time.Time    `json:"endAt"`
	Status      string       `json:"status"`
	ClosedAt    *time.Time   `json:"closedAt,omitempty"`
	CloseReason string       `json:"closeReason,omitempty"`
}

func FromSOS(s model.SOS, now time.Time) SOSResponse {
	return SOSResponse{ID: s.ID, TripID: s.TripID, UserID: s.UserID, SOSType: s.SOSType,
		Version: s.Version, StartAt: s.StartAt, EndAt: s.EndAt, Status: s.Status(now),
		ClosedAt: s.ClosedAt, CloseReason: s.CloseReason}
}

func (s SOSResponse) ActiveAt(now time.Time) bool {
	return s.ClosedAt == nil && s.Status == model.StatusActive && now.Before(s.EndAt)
}
