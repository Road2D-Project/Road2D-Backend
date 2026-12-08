package model

import "github.com/google/uuid"

type ListFilter struct {
	AuthorID *uuid.UUID
	TripID   *uuid.UUID
}
