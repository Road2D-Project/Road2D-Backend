package service_test

import (
	"testing"

	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/model/request"
	"Road-To-Destination-BE/module/trip/repository"
	tripservice "Road-To-Destination-BE/module/trip/service"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
)

func TestGraphPersistenceKeepsDraftAndDoesNotCreateEmptyBranches(t *testing.T) {
	db := planningPostgres(t)
	owner := planningUser(t, db)
	tripID := planningTestTrip(t, db, owner)
	svc := postgresPlanningService(db, nil)
	pins := make([]model.Destination, 7)
	for i := range pins {
		pins[i] = planningPin(t, db, owner)
	}
	if _, err := svc.AddDraftDestination(t.Context(), owner, tripID, pins[6].ID); err != nil {
		t.Fatal(err)
	}
	requestGraph := request.SetTripGraphRequest{
		Branches: [][]uuid.UUID{
			{pins[0].ID, pins[1].ID, pins[2].ID},
			{pins[0].ID, pins[2].ID},
			{pins[1].ID, pins[3].ID, pins[4].ID, pins[5].ID},
		},
		OpenTail: []bool{false, false, true},
	}
	for attempt := 0; attempt < 2; attempt++ {
		detail, err := svc.SetTripGraph(t.Context(), owner, tripID, requestGraph)
		if err != nil {
			t.Fatal(err)
		}
		if len(detail.Branches) != 3 {
			t.Fatalf("attempt %d: got %d route branches", attempt, len(detail.Branches))
		}
		if detail.Branches[0].SplitFromDestinationID != nil || len(detail.Branches[0].Stops) != 3 {
			t.Fatal("main was not first")
		}
		var draftCount int64
		if err := db.Model(&model.TripBranch{}).Where("trip_id = ? AND is_draft", tripID).Count(&draftCount).Error; err != nil || draftCount != 1 {
			t.Fatalf("draft count=%d error=%v", draftCount, err)
		}
		var emptyCount int64
		if err := db.Raw(`SELECT count(*) FROM trip_branches b WHERE b.trip_id = ? AND NOT b.is_draft AND NOT EXISTS (SELECT 1 FROM branch_destinations s WHERE s.trip_branch_id = b.id)`, tripID).Scan(&emptyCount).Error; err != nil || emptyCount != 0 {
			t.Fatalf("empty route branches=%d error=%v", emptyCount, err)
		}
		var closed, open bool
		for _, b := range detail.Branches[1:] {
			switch len(b.Stops) {
			case 2:
				closed = b.MergeToDestinationID != nil
			case 4:
				open = b.MergeToDestinationID == nil
			}
		}
		if !closed || !open {
			t.Fatalf("wrong closed/open branches: %+v", detail.Branches)
		}
		branchSvc := tripservice.NewTripBranchService(repository.NewTripBranchRepository(db), repository.NewTripRepository(db))
		draft, err := branchSvc.ListDraftDestinations(t.Context(), tripID)
		if err != nil || len(draft.Destinations) != 1 || draft.Destinations[0].DestinationID != pins[6].ID {
			t.Fatalf("draft lost: %+v, %v", draft, err)
		}
		position := 0
		if _, err := svc.UpdateBranchStop(t.Context(), owner, tripID, detail.Branches[0].ID, pins[0].ID, request.UpdateBranchStopRequest{OrderInBranch: &position}); err != nil {
			t.Fatalf("valid stop update: %v", err)
		}
	}
}

func TestGraphReadOrdersMainBeforeEarlierSubbranch(t *testing.T) {
	db := planningPostgres(t)
	owner := planningUser(t, db)
	tripID := planningTestTrip(t, db, owner)
	pins := make([]model.Destination, 4)
	for i := range pins {
		pins[i] = planningPin(t, db, owner)
	}
	split, merge := pins[1].ID, pins[2].ID
	sub := model.TripBranch{TripID: tripID, SplitFromDestinationID: &split, MergeToDestinationID: &merge}
	main := model.TripBranch{TripID: tripID}
	for _, b := range []*model.TripBranch{&sub, &main} {
		if err := db.Create(b).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, item := range []struct {
		id      uuid.UUID
		indexes []int
	}{{sub.ID, []int{1, 3, 2}}, {main.ID, []int{0, 1, 2}}} {
		for order, index := range item.indexes {
			if err := db.Create(&model.BranchDestination{TripBranchID: item.id, DestinationID: pins[index].ID, OrderInBranch: order}).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	repo := repository.NewTripBranchRepository(db)
	trip, err := repo.FindTripWithBranches(t.Context(), tripID)
	if err != nil {
		t.Fatal(err)
	}
	graph, err := model.GraphFromTrip(trip)
	if err != nil || len(graph) != 2 || graph[0][0].ID != pins[0].ID {
		t.Fatalf("wrong main matrix row: %v %v", graph, err)
	}
	service := tripservice.NewTripBranchService(repo, repository.NewTripRepository(db))
	detail, err := service.GetTripGraph(t.Context(), tripID, enum.TripRoleLeader)
	if err != nil || len(detail.Branches) != 2 || detail.Branches[0].ID != main.ID {
		t.Fatalf("wrong response order: %+v %v", detail, err)
	}
}
