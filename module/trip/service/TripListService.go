package service

import (
	"context"
	"time"

	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/model/request"
	"Road-To-Destination-BE/module/trip/model/response"
	"Road-To-Destination-BE/module/trip/repository"
	"github.com/google/uuid"
)

type TripListReader interface {
	ListTrips(context.Context, model.TripListQuery) ([]repository.TripListRow, error)
}

type TripListService struct{ reads TripListReader }

func NewTripListService(reads TripListReader) *TripListService { return &TripListService{reads: reads} }

func (s *TripListService) ListMine(ctx context.Context, actor uuid.UUID, in request.ListMyTripsRequest) (*response.MyTripListResponse, error) {
	query, err := (model.TripListQuery{Scope: model.MyTripsScope, UserID: actor, Hidden: in.Hidden, SortBy: in.SortBy, SortOrder: in.SortOrder}).Normalize()
	if err != nil {
		return nil, err
	}
	rows, err := s.reads.ListTrips(ctx, query)
	if err != nil {
		return nil, err
	}
	items := make([]response.MyTripResponse, 0, len(rows))
	now := time.Now().UTC()
	for i := range rows {
		items = append(items, response.MyTripResponse{TripResponse: response.FromTripAt(&rows[i].Trip, &rows[i].Role, now), Hidden: rows[i].Hidden})
	}
	return &response.MyTripListResponse{Trips: items}, nil
}

func (s *TripListService) ListPublic(ctx context.Context, in request.ListPublicTripsRequest) (*response.TripListResponse, error) {
	query, err := (model.TripListQuery{Scope: model.PublicTripsScope, Search: in.Q, SortBy: in.SortBy, SortOrder: in.SortOrder}).Normalize()
	if err != nil {
		return nil, err
	}
	rows, err := s.reads.ListTrips(ctx, query)
	if err != nil {
		return nil, err
	}
	items := make([]response.TripResponse, 0, len(rows))
	now := time.Now().UTC()
	for i := range rows {
		item := response.FromTripAt(&rows[i].Trip, nil, now)
		item.Origin, item.Destination = rows[i].Origin, rows[i].Destination
		items = append(items, item)
	}
	return &response.TripListResponse{Trips: items}, nil
}
