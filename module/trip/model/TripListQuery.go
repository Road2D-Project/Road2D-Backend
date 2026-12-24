package model

import (
	"Road-To-Destination-BE/module/share/search"
	"errors"
	"time"

	"github.com/google/uuid"
)

type TripListScope uint8

const (
	MyTripsScope TripListScope = iota + 1
	PublicTripsScope
	PublicTripListLimit = 50
)

var ErrInvalidTripListQuery = errors.New("invalid trip list query")

type TripListBoundary struct {
	ID uuid.UUID  `json:"id"`
	At *time.Time `json:"at"`
}

// Scope, UserID and Limit are server-owned policy, never bound from HTTP.
type TripListQuery struct {
	Scope     TripListScope
	UserID    uuid.UUID
	Hidden    string
	SortBy    string
	SortOrder string
	Limit     int
	Search    string
	Status    string
	TimePhase string
	Now       time.Time
	Boundary  *TripListBoundary
}

func (q TripListQuery) Normalize() (TripListQuery, error) {
	normalized, err := search.ParseQuery(q.Search)
	if err != nil {
		return TripListQuery{}, ErrInvalidTripListQuery
	}
	q.Search = normalized
	if q.SortBy == "" {
		q.SortBy = "updatedTime"
	}
	if q.SortOrder == "" {
		q.SortOrder = "desc"
	}
	switch q.SortBy {
	case "startTime", "endTime", "createdTime", "updatedTime":
	default:
		return TripListQuery{}, ErrInvalidTripListQuery
	}
	if q.SortOrder != "asc" && q.SortOrder != "desc" {
		return TripListQuery{}, ErrInvalidTripListQuery
	}
	switch q.Scope {
	case MyTripsScope:
		if q.UserID == uuid.Nil || q.Limit < 0 || q.Limit > 101 {
			return TripListQuery{}, ErrInvalidTripListQuery
		}
		switch q.Status {
		case "", "planning", "locked", "active", "stay", "completed":
		default:
			return TripListQuery{}, ErrInvalidTripListQuery
		}
		switch q.TimePhase {
		case "", "upcoming", "ongoing", "past":
		default:
			return TripListQuery{}, ErrInvalidTripListQuery
		}
		if q.Now.IsZero() {
			q.Now = time.Now().UTC()
		}
		if q.Hidden == "" {
			q.Hidden = "exclude"
		}
		if q.Hidden != "exclude" && q.Hidden != "only" && q.Hidden != "include" {
			return TripListQuery{}, ErrInvalidTripListQuery
		}
	case PublicTripsScope:
		if q.Hidden != "" || q.Status != "" || q.TimePhase != "" || q.Boundary != nil {
			return TripListQuery{}, ErrInvalidTripListQuery
		}
		if q.Limit <= 0 || q.Limit > PublicTripListLimit {
			q.Limit = PublicTripListLimit
		}
	default:
		// An unspecified scope must never become an unrestricted query.
		return TripListQuery{}, ErrInvalidTripListQuery
	}
	return q, nil
}
