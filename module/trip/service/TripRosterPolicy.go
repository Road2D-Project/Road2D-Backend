package service

import (
	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/repository"
	"Road-To-Destination-BE/utils/enum"
	"context"

	"github.com/google/uuid"
)

type TripRosterFinder interface {
	FindTripByID(ctx context.Context, id uuid.UUID) (*model.Trip, error)
}

// requireMutableTripRoster keeps every membership mutation behind one policy.
//
// Admission and roster edits are only available while the trip is planning.
func requireMutableTripRoster(trip *model.Trip) error {
	if trip == nil {
		return repository.ErrTripNotFound
	}
	if trip.Status != enum.TripPlanning {
		return repository.ErrTripRosterLocked
	}
	return nil
}
