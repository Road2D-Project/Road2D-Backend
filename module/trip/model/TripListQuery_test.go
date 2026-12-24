package model

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestTripListQueryRequiresServerScopeAndKeepsPoliciesSeparate(t *testing.T) {
	actor := uuid.New()
	for _, q := range []TripListQuery{
		{}, {Scope: TripListScope(100)}, {Scope: MyTripsScope},
		{Scope: PublicTripsScope, Hidden: "include"},
		{Scope: MyTripsScope, UserID: actor, Hidden: "invalid"},
		{Scope: MyTripsScope, UserID: actor, Limit: 102},
		{Scope: PublicTripsScope, SortBy: "start_time; DROP TABLE trips"},
		{Scope: PublicTripsScope, SortOrder: "DESC NULLS FIRST"},
	} {
		if _, err := q.Normalize(); !errors.Is(err, ErrInvalidTripListQuery) {
			t.Fatalf("unsafe query accepted: %+v (%v)", q, err)
		}
	}
	public, err := (TripListQuery{Scope: PublicTripsScope, Limit: 10000}).Normalize()
	if err != nil || public.Limit != PublicTripListLimit || public.Hidden != "" || public.SortBy != "updatedTime" || public.SortOrder != "desc" {
		t.Fatal("invalid public defaults")
	}
	mine, err := (TripListQuery{Scope: MyTripsScope, UserID: actor}).Normalize()
	if err != nil || mine.Hidden != "exclude" || mine.Limit != 0 {
		t.Fatal("invalid personal defaults")
	}
}
