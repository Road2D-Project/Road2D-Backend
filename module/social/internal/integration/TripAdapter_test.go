package integration_test

import (
	"Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/module/social/internal/integration"
	tripAccess "Road-To-Destination-BE/module/trip/access"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"testing"
)

type tripSourceStub struct {
	err       error
	actor     uuid.UUID
	id        uuid.UUID
	trips     []tripAccess.TripCard
	locations []tripAccess.CatalogCard
}

func (s *tripSourceStub) LockAttachment(_ context.Context, actor, id uuid.UUID) error {
	s.actor, s.id = actor, id
	return s.err
}
func (s *tripSourceStub) LockCatalogLocation(_ context.Context, id uuid.UUID) error {
	s.id = id
	return s.err
}
func (s *tripSourceStub) ReadTrips(_ context.Context, viewer uuid.UUID, ids []uuid.UUID) ([]tripAccess.TripCard, error) {
	s.actor = viewer
	return s.trips, s.err
}
func (s *tripSourceStub) ReadLocations(context.Context, []uuid.UUID) ([]tripAccess.CatalogCard, error) {
	return s.locations, s.err
}

func TestTripAdapterTranslatesProviderErrorsAndPreservesDependencyFailures(t *testing.T) {
	source := &tripSourceStub{}
	adapter := integration.NewTripAdapter(source)
	actor, id := uuid.New(), uuid.New()
	unavailable := errors.New("database unavailable")
	for _, providerErr := range []error{fmt.Errorf("context: %w", tripAccess.ErrContextNotFound), unavailable} {
		source.err = providerErr
		want := unavailable
		if errors.Is(providerErr, tripAccess.ErrContextNotFound) {
			want = common.ErrNotFound
		}
		tripErr := adapter.ValidateAndLockTripAttachment(t.Context(), actor, id)
		locationErr := adapter.ValidateAndLockCatalogLocation(t.Context(), id)
		_, readTripErr := adapter.GetVisibleTripSummaries(t.Context(), actor, []uuid.UUID{id})
		_, readLocationErr := adapter.GetVerifiedCatalogLocations(t.Context(), []uuid.UUID{id})
		for _, got := range []error{tripErr, locationErr, readTripErr, readLocationErr} {
			if !errors.Is(got, want) {
				t.Fatalf("got %v want %v", got, want)
			}
			if want == common.ErrNotFound && errors.Is(got, tripAccess.ErrContextNotFound) {
				t.Fatal("provider error escaped Social boundary")
			}
		}
	}
	if source.actor != actor || source.id != id {
		t.Fatal("adapter changed authorization scope")
	}
}

func TestTripAdapterMapsOnlyProviderApprovedSummariesToConsumerTypes(t *testing.T) {
	id, viewer, locationID := uuid.New(), uuid.New(), uuid.New()
	source := &tripSourceStub{trips: []tripAccess.TripCard{{ID: id, Name: "Visible trip", Status: enum.TripCompleted}}, locations: []tripAccess.CatalogCard{{ID: locationID, Name: "Catalog", Lat: 10, Lng: 106}}}
	adapter := integration.NewTripAdapter(source)
	trips, err := adapter.GetVisibleTripSummaries(t.Context(), viewer, []uuid.UUID{id, uuid.New()})
	if err != nil {
		t.Fatal(err)
	}
	if len(trips) != 1 || trips[0].ID != id || trips[0].Name != "Visible trip" || trips[0].Status != enum.TripCompleted {
		t.Fatal("adapter changed the provider's permitted result set")
	}
	locations, err := adapter.GetVerifiedCatalogLocations(t.Context(), []uuid.UUID{locationID})
	if err != nil {
		t.Fatal(err)
	}
	if len(locations) != 1 || locations[0].ID != locationID || locations[0].Lat != 10 || locations[0].Lng != 106 {
		t.Fatal("catalog mapping lost coordinates/identity")
	}
	source.trips = nil
	trips, err = adapter.GetVisibleTripSummaries(t.Context(), viewer, []uuid.UUID{uuid.New()})
	if err != nil || len(trips) != 0 {
		t.Fatal("adapter invented an inaccessible trip summary")
	}
}

func (s *tripSourceStub) LockRecruitment(ctx context.Context, actor, id uuid.UUID) error {
	return s.LockAttachment(ctx, actor, id)
}
