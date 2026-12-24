package model

import (
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
)

type ListFilter struct {
	Options         common.PostListOptions
	Search          string
	Available       bool
	Archived        bool
	RecruitmentType *enum.PostRecruitmentType

	AuthorID   *uuid.UUID
	TripID     *uuid.UUID
	LocationID *uuid.UUID
	Type       *enum.PostType
}
