package service_test

import (
	"testing"
	"time"

	"Road-To-Destination-BE/module/trip/access"
	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/model/request"
	"Road-To-Destination-BE/module/trip/repository"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

func TestTripDistanceReadsCurrentMainTravelSnapshots(t *testing.T) {
	db := planningPostgres(t)
	owner := planningUser(t, db)
	tripID := planningTestTrip(t, db, owner)
	otherTrip := planningTestTrip(t, db, owner)
	svc := postgresPlanningService(db, nil)
	pins := make([]model.Destination, 6)
	for i := range pins {
		pins[i] = planningPin(t, db, owner)
	}
	a, b, c, d, e, f := pins[0].ID, pins[1].ID, pins[2].ID, pins[3].ID, pins[4].ID, pins[5].ID
	if _, err := svc.SetTripGraph(t.Context(), owner, tripID, request.SetTripGraphRequest{
		Branches: [][]uuid.UUID{{a, b, c}, {a, d, c}}, OpenTail: []bool{false, false},
	}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{e, f} {
		if _, err := svc.AddDraftDestination(t.Context(), owner, tripID, id); err != nil {
			t.Fatal(err)
		}
	}
	// Deliberately stale summary, unrelated hops and another vehicle must be ignored.
	if err := db.Model(&model.Trip{}).Where("id = ?", tripID).Update("total_distance", 999999).Error; err != nil {
		t.Fatal(err)
	}
	travels := []model.Travel{
		{TripID: tripID, FromDestinationID: a, ToDestinationID: b, Vehicle: enum.BIKE, DistanceM: 100, IsFrozen: true, LastComputedAt: time.Now().Add(-365 * 24 * time.Hour)},
		{TripID: tripID, FromDestinationID: b, ToDestinationID: c, Vehicle: enum.BIKE, DistanceM: 250.5},
		{TripID: tripID, FromDestinationID: a, ToDestinationID: d, Vehicle: enum.BIKE, DistanceM: 1000},
		{TripID: tripID, FromDestinationID: d, ToDestinationID: c, Vehicle: enum.BIKE, DistanceM: 1000},
		{TripID: tripID, FromDestinationID: e, ToDestinationID: f, Vehicle: enum.BIKE, DistanceM: 1000},
		{TripID: tripID, FromDestinationID: a, ToDestinationID: c, Vehicle: enum.BIKE, DistanceM: 1000},
		{TripID: tripID, FromDestinationID: a, ToDestinationID: b, Vehicle: enum.CAR, DistanceM: 1000},
		{TripID: otherTrip, FromDestinationID: a, ToDestinationID: b, Vehicle: enum.BIKE, DistanceM: 1000},
	}
	if err := db.Create(&travels).Error; err != nil {
		t.Fatal(err)
	}
	trips := repository.NewTripRepository(db)
	assertDistance := func(want float64) {
		t.Helper()
		trip, err := trips.FindTripByID(t.Context(), tripID)
		if err != nil || trip.TotalDistance != want {
			t.Fatalf("trip distance: got=%+v want=%v err=%v", trip, want, err)
		}
		graph, err := repository.NewTripBranchRepository(db).FindTripWithBranches(t.Context(), tripID)
		if err != nil || graph.TotalDistance != want {
			t.Fatalf("graph distance: got=%+v want=%v err=%v", graph, want, err)
		}
		viewer, err := trips.FindTripForViewer(t.Context(), tripID, owner)
		if err != nil || viewer.TotalDistance != want {
			t.Fatalf("viewer distance: got=%+v want=%v err=%v", viewer, want, err)
		}
		rows, err := trips.ListActiveTripByUser(t.Context(), owner)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, row := range rows {
			if row.Trip.ID == tripID {
				found = true
				if row.Trip.TotalDistance != want {
					t.Fatalf("list distance=%v want=%v", row.Trip.TotalDistance, want)
				}
			}
		}
		if !found {
			t.Fatal("trip missing from list")
		}
		cards, err := access.NewReader(db).ReadTrips(t.Context(), owner, []uuid.UUID{tripID})
		if err != nil || len(cards) != 1 || cards[0].TotalDistance != want {
			t.Fatalf("social distance: got=%+v want=%v err=%v", cards, want, err)
		}
	}
	assertDistance(350.5)
	if err := db.Delete(&travels[1]).Error; err != nil {
		t.Fatal(err)
	}
	assertDistance(100) // Missing hops contribute zero; frozen snapshots still count.
	if _, err := svc.SetTripGraph(t.Context(), owner, tripID, request.SetTripGraphRequest{
		Branches: [][]uuid.UUID{{c, b, a}}, OpenTail: []bool{false},
	}); err != nil {
		t.Fatal(err)
	}
	assertDistance(0) // Old forward travels cannot satisfy the reversed route.
	if err := db.Where("trip_id = ? AND NOT is_draft", tripID).Delete(&model.TripBranch{}).Error; err != nil {
		t.Fatal(err)
	}
	assertDistance(0) // Draft-only trips have no route distance.
}
