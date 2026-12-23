package model

import (
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
)

type ListFilter struct {
	Search          string
	Archived        bool
	RecruitmentType *enum.PostRecruitmentType

	AuthorID   *uuid.UUID
	TripID     *uuid.UUID
	LocationID *uuid.UUID
	Type       *enum.PostType
}
