package service

import (
	"context"

	"Road-To-Destination-BE/module/trip/model/request"
	"Road-To-Destination-BE/module/trip/model/response"
	"Road-To-Destination-BE/module/trip/repository"
	"github.com/google/uuid"
)

type TripPreferencesWriter interface {
	SetTripHidden(context.Context, uuid.UUID, uuid.UUID, bool) error
}

type TripPreferencesService struct{ records TripPreferencesWriter }

func NewTripPreferencesService(records TripPreferencesWriter) *TripPreferencesService {
	return &TripPreferencesService{records: records}
}

func (s *TripPreferencesService) SetHidden(ctx context.Context, actor, tripID uuid.UUID, in request.UpdateTripPreferencesRequest) (*response.TripPreferencesResponse, error) {
	if actor == uuid.Nil || tripID == uuid.Nil {
		return nil, repository.ErrUserNotTripMember
	}
	if in.Hidden == nil {
		return nil, repository.ErrNoTripMemberUpdate
	}
	if err := s.records.SetTripHidden(ctx, actor, tripID, *in.Hidden); err != nil {
		return nil, err
	}
	return &response.TripPreferencesResponse{TripID: tripID, Hidden: *in.Hidden}, nil
}
