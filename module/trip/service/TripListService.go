package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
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

type myTripsCursor struct {
	Version   int                    `json:"v"`
	User      uuid.UUID              `json:"user"`
	Search    string                 `json:"q"`
	Hidden    string                 `json:"hidden"`
	Status    string                 `json:"status"`
	Phase     string                 `json:"phase"`
	SortBy    string                 `json:"sortBy"`
	SortOrder string                 `json:"sortOrder"`
	Now       time.Time              `json:"now"`
	Boundary  model.TripListBoundary `json:"boundary"`
}

func NewTripListService(reads TripListReader) *TripListService { return &TripListService{reads: reads} }

func (s *TripListService) ListMine(ctx context.Context, actor uuid.UUID, in request.ListMyTripsRequest) (*response.MyTripListResponse, error) {
	query, err := (model.TripListQuery{Scope: model.MyTripsScope, UserID: actor, Hidden: in.Hidden, SortBy: in.SortBy, SortOrder: in.SortOrder, Search: in.Q, Status: in.Status, TimePhase: in.TimePhase}).Normalize()
	if err != nil {
		return nil, err
	}
	paged := in.Limit != nil || in.Cursor != ""
	limit := 20
	if in.Limit != nil {
		limit = *in.Limit
	}
	if paged && (limit < 1 || limit > 100) {
		return nil, model.ErrInvalidTripListQuery
	}
	if in.Cursor != "" {
		if len(in.Cursor) > 2048 {
			return nil, model.ErrInvalidTripListQuery
		}
		raw, err := base64.RawURLEncoding.DecodeString(in.Cursor)
		if err != nil {
			return nil, model.ErrInvalidTripListQuery
		}
		var c myTripsCursor
		if json.Unmarshal(raw, &c) != nil || c.Version != 1 || c.User != actor || c.Search != query.Search || c.Hidden != query.Hidden || c.Status != query.Status || c.Phase != query.TimePhase || c.SortBy != query.SortBy || c.SortOrder != query.SortOrder || c.Now.IsZero() || c.Boundary.ID == uuid.Nil || (c.Boundary.At == nil && (query.SortBy == "createdTime" || query.SortBy == "updatedTime")) {
			return nil, model.ErrInvalidTripListQuery
		}
		query.Now, query.Boundary = c.Now, &c.Boundary
	}
	if paged {
		query.Limit = limit + 1
	}
	rows, err := s.reads.ListTrips(ctx, query)
	if err != nil {
		return nil, err
	}
	result := &response.MyTripListResponse{}
	if paged {
		hasMore := len(rows) > limit
		result.HasMore = &hasMore
		if hasMore {
			rows = rows[:limit]
			last := rows[len(rows)-1].Trip
			var at *time.Time
			switch query.SortBy {
			case "startTime":
				at = last.StartTime
			case "endTime":
				at = last.EndTime
			case "createdTime":
				at = &last.CreatedAt
			case "updatedTime":
				at = &last.UpdatedAt
			}
			c := myTripsCursor{Version: 1, User: actor, Search: query.Search, Hidden: query.Hidden, Status: query.Status, Phase: query.TimePhase, SortBy: query.SortBy, SortOrder: query.SortOrder, Now: query.Now, Boundary: model.TripListBoundary{ID: last.ID, At: at}}
			raw, err := json.Marshal(c)
			if err != nil {
				return nil, err
			}
			result.NextCursor = base64.RawURLEncoding.EncodeToString(raw)
		}
	}
	items := make([]response.MyTripResponse, 0, len(rows))
	now := query.Now
	for i := range rows {
		items = append(items, response.MyTripResponse{TripResponse: response.FromTripAt(&rows[i].Trip, &rows[i].Role, now), Hidden: rows[i].Hidden})
	}
	result.Trips = items
	return result, nil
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
