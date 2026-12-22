package common

import (
	"Road-To-Destination-BE/module/trip/route"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
	"time"
)

type UserProfile struct {
	AvatarURL *string   `json:"avatarUrl,omitempty" gorm:"-"`
	ID        uuid.UUID `json:"id"`
	Username  string    `json:"username"`
}
type TripAttachment struct {
	Type          string           `json:"type"`
	Available     bool             `json:"available"`
	ID            *uuid.UUID       `json:"id,omitempty"`
	Name          string           `json:"name,omitempty"`
	TotalDistance *float64         `json:"totalDistance,omitempty"`
	StartTime     *time.Time       `json:"startTime,omitempty"`
	EndTime       *time.Time       `json:"endTime,omitempty"`
	Origin        *route.Endpoint  `json:"origin,omitempty"`
	Destination   *route.Endpoint  `json:"destination,omitempty"`
	Note          *string          `json:"note,omitempty"`
	Status        *enum.TripStatus `json:"status,omitempty" swaggertype:"string"`
}
type CatalogLocation struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Lat  float64   `json:"lat"`
	Lng  float64   `json:"lng"`
}
