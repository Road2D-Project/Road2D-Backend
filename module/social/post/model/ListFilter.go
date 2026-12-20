package model

import (
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
)

type ListFilter struct {
	AuthorID   *uuid.UUID
	TripID     *uuid.UUID
	LocationID *uuid.UUID
	Type       *enum.PostType
}
