package service

import (
	"context"

	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
)

// TripMembershipStore is scoped to one locked trip transaction. Admission
// decisions and writes must use this store, including the capacity check.
type TripMembershipStore interface {
	FindMemberById(context.Context, uuid.UUID, uuid.UUID) (*model.TripMember, error)
	FindTripActiveMemberRole(context.Context, uuid.UUID, uuid.UUID) (enum.TripRole, error)
	CountActiveMembers(context.Context, uuid.UUID) (int, error)
	UpdateMember(context.Context, *model.TripMember) error
	AddMember(context.Context, uuid.UUID, uuid.UUID, enum.TripRole, enum.MembershipStatus, string, *string) (*model.TripMember, error)
	NotifyMembership(context.Context, uuid.UUID, *model.TripMember, string) error
}

// TripMembershipTransaction locks the trip before loading any admission state.
// The callback receives repositories bound to the same database transaction.
type TripMembershipTransaction func(context.Context, uuid.UUID, func(*model.Trip, TripMembershipStore) error) error
