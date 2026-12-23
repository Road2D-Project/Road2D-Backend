package service

import (
	"context"
	"errors"
	"math"
	"testing"

	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/model/request"
	"Road-To-Destination-BE/module/trip/repository"
	"Road-To-Destination-BE/utils"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

type destinationCreationStore struct {
	PlanningStore
	actor    uuid.UUID
	trip     model.Trip
	location model.Location
	pins     map[uuid.UUID]model.Destination
	touched  bool
}

func newDestinationCreationService() (*PlanningService, *destinationCreationStore) {
	store := &destinationCreationStore{
		actor:    uuid.New(),
		trip:     model.Trip{Base: utils.Base{ID: uuid.New()}, Status: enum.TripPlanning},
		location: model.Location{Base: utils.Base{ID: uuid.New()}, Name: "Catalog", Lat: 10, Lng: 106},
		pins:     make(map[uuid.UUID]model.Destination),
	}
	draft := model.NewDraftBranch(store.trip.ID)
	draft.ID = uuid.New()
	store.trip.Branches = []model.TripBranch{*draft}
	transaction := func(ctx context.Context, run func(PlanningStore) error) error { return run(store) }
	return NewPlanningService(transaction, nil, nil, nil), store
}

func (s *destinationCreationStore) FindTripByID(_ context.Context, id uuid.UUID) (*model.Trip, error) {
	if id != s.trip.ID {
		return nil, repository.ErrTripNotFound
	}
	return &s.trip, nil
}

func (s *destinationCreationStore) FindTripActiveMemberRole(_ context.Context, _, actor uuid.UUID) (enum.TripRole, error) {
	if actor != s.actor {
		return 0, repository.ErrUserNotTripMember
	}
	return enum.TripRoleMember, nil
}

func (s *destinationCreationStore) CreateDestination(_ context.Context, pin *model.Destination) error {
	pin.ID = uuid.New()
	s.pins[pin.ID] = *pin
	return nil
}

func (s *destinationCreationStore) FindTripWithBranches(ctx context.Context, id uuid.UUID) (*model.Trip, error) {
	return s.FindTripByID(ctx, id)
}

func (s *destinationCreationStore) FindDestinationsByIDs(_ context.Context, ids []uuid.UUID) ([]model.Destination, error) {
	var pins []model.Destination
	for _, id := range ids {
		if pin, ok := s.pins[id]; ok {
			pins = append(pins, pin)
		}
	}
	return pins, nil
}

func (s *destinationCreationStore) UpdateBranchStops(_ context.Context, branch model.TripBranch) error {
	s.trip.Branches[0] = branch
	return nil
}

func (s *destinationCreationStore) TouchTrip(context.Context, uuid.UUID) error {
	s.touched = true
	return nil
}

func (s *destinationCreationStore) FindLocationById(context.Context, uuid.UUID) (*model.Location, error) {
	return &s.location, nil
}

func TestCreateCustomDestinationParksEditablePinInDraft(t *testing.T) {
	svc, store := newDestinationCreationService()
	lat, lng := 0.0, 0.0
	created, err := svc.CreateDestination(t.Context(), store.actor, request.CreateDestinationRequest{
		TripID: store.trip.ID, Name: "  Map pin  ", Lat: &lat, Lng: &lng, StayOverTime: 15,
	})
	if err != nil {
		t.Fatal(err)
	}
	pin := store.pins[created.DestinationId]
	if pin.Name != "Map pin" || pin.Lat != 0 || pin.Lng != 0 || pin.StayOverTime != 15 || pin.Status != enum.Editing ||
		pin.CreatedByUserID == nil || *pin.CreatedByUserID != store.actor || pin.LocationID != nil || !pin.CoordinatesEditable() {
		t.Fatalf("custom pin: %+v", pin)
	}
	stops := store.trip.Branches[0].Stops
	if !store.touched || len(stops) != 1 || stops[0].DestinationID != pin.ID || stops[0].OrderInBranch != 0 {
		t.Fatalf("draft was not updated: %+v", stops)
	}
}

func TestCreateCustomDestinationRejectsInvalidCoordinatesAndName(t *testing.T) {
	for _, tc := range []struct {
		name     string
		lat, lng *float64
	}{
		{"", new(10.0), new(106.0)}, {"   ", new(10.0), new(106.0)},
		{"pin", nil, new(106.0)}, {"pin", new(10.0), nil},
		{"pin", new(90.1), new(106.0)}, {"pin", new(-90.1), new(106.0)},
		{"pin", new(10.0), new(180.1)}, {"pin", new(10.0), new(-180.1)},
		{"pin", new(math.NaN()), new(106.0)}, {"pin", new(10.0), new(math.Inf(1))},
	} {
		svc, store := newDestinationCreationService()
		_, err := svc.CreateDestination(t.Context(), store.actor, request.CreateDestinationRequest{
			TripID: store.trip.ID, Name: tc.name, Lat: tc.lat, Lng: tc.lng,
		})
		if !errors.Is(err, repository.ErrInvalidDestination) || len(store.pins) != 0 {
			t.Fatalf("invalid pin accepted: err=%v pins=%v", err, store.pins)
		}
	}
}

func TestDestinationCreationRequiresPlanningMembership(t *testing.T) {
	for _, fork := range []bool{false, true} {
		for _, tc := range []struct {
			name     string
			outsider bool
			status   enum.TripStatus
			want     error
		}{
			{"outsider", true, enum.TripPlanning, repository.ErrUserNotTripMember},
			{"active trip", false, enum.TripActive, repository.ErrInvalidTripGraph},
			{"completed trip", false, enum.TripCompleted, repository.ErrInvalidTripGraph},
		} {
			t.Run(tc.name, func(t *testing.T) {
				svc, store := newDestinationCreationService()
				store.trip.Status = tc.status
				actor := store.actor
				if tc.outsider {
					actor = uuid.New()
				}
				var err error
				if fork {
					_, err = svc.ForkLocation(t.Context(), actor, store.location.ID, request.ForkLocationRequest{TripID: &store.trip.ID})
				} else {
					_, err = svc.CreateDestination(t.Context(), actor, request.CreateDestinationRequest{TripID: store.trip.ID, Name: "pin", Lat: new(10.0), Lng: new(106.0)})
				}
				if !errors.Is(err, tc.want) || len(store.pins) != 0 || store.touched {
					t.Fatalf("creation bypassed policy: err=%v pins=%v", err, store.pins)
				}
			})
		}
	}
}

func TestForkLocationSupportsOptionalDraftTrip(t *testing.T) {
	for _, attach := range []bool{false, true} {
		svc, store := newDestinationCreationService()
		req := request.ForkLocationRequest{Name: "Override"}
		if attach {
			req.TripID = &store.trip.ID
		}
		created, err := svc.ForkLocation(t.Context(), store.actor, store.location.ID, req)
		if err != nil {
			t.Fatal(err)
		}
		pin := store.pins[created.DestinationId]
		if pin.Name != "Override" || pin.LocationID == nil || *pin.LocationID != store.location.ID || pin.Lat != store.location.Lat || pin.Lng != store.location.Lng || pin.CoordinatesEditable() {
			t.Fatalf("fork lost location properties: %+v", pin)
		}
		stops := store.trip.Branches[0].Stops
		if attach != (len(stops) == 1) || attach != store.touched {
			t.Fatalf("optional draft: attach=%v stops=%v touched=%v", attach, stops, store.touched)
		}
	}
}
