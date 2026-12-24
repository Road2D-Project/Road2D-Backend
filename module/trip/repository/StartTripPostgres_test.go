package repository_test

import (
	"errors"
	"sync"
	"testing"

	authModel "Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/module/trip/repository"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func activationTrip(t *testing.T, db *gorm.DB, owner authModel.User, status enum.TripStatus, members ...model.TripMember) model.Trip {
	t.Helper()
	trip := model.Trip{OwnerID: owner.ID, Name: "activation", Status: status, TripType: enum.TripTypeBronze, MemberLimit: 15, InviteToken: uuid.NewString(), IdempotencyKey: uuid.NewString(), IdempotencyHash: "test"}
	if err := db.Create(&trip).Error; err != nil {
		t.Fatal(err)
	}
	members = append(members, model.TripMember{UserID: owner.ID, Role: enum.TripRoleLeader, Status: enum.MembershipActive, Nickname: owner.Username})
	for i := range members {
		members[i].TripID = trip.ID
		if members[i].Nickname == "" {
			members[i].Nickname = "rider"
		}
	}
	if err := db.Create(&members).Error; err != nil {
		t.Fatal(err)
	}
	return trip
}

func TestStartTripRejectsAnyActiveMemberOnActiveOrStayTrip(t *testing.T) {
	db, owner := chatTripDatabase(t)
	otherOwner, shared := chatTripUser(t, db), chatTripUser(t, db)
	repo := repository.NewTripRepository(db)
	first := activationTrip(t, db, otherOwner, enum.TripActive, model.TripMember{UserID: shared.ID, Role: enum.TripRoleMember, Status: enum.MembershipActive, Hidden: true})
	second := activationTrip(t, db, owner, enum.TripPlanning, model.TripMember{UserID: shared.ID, Role: enum.TripRoleMember, Status: enum.MembershipActive})
	for _, status := range []enum.TripStatus{enum.TripActive, enum.TripStay} {
		if err := db.Model(&model.Trip{}).Where("id=?", first.ID).Update("status", status).Error; err != nil {
			t.Fatal(err)
		}
		if err := repo.StartTrip(t.Context(), second.ID); !errors.Is(err, repository.ErrMemberAlreadyOnActiveTrip) {
			t.Fatalf("status %v: got %v", status, err)
		}
	}
	if err := db.Model(&model.Trip{}).Where("id=?", first.ID).Update("status", enum.TripCompleted).Error; err != nil {
		t.Fatal(err)
	}
	if err := repo.StartTrip(t.Context(), second.ID); err != nil {
		t.Fatalf("completed trip must not block: %v", err)
	}
}

func TestStartTripIgnoresPendingAndInactiveSeats(t *testing.T) {
	db, owner := chatTripDatabase(t)
	otherOwner, shared := chatTripUser(t, db), chatTripUser(t, db)
	activationTrip(t, db, otherOwner, enum.TripActive, model.TripMember{UserID: shared.ID, Role: enum.TripRoleMember, Status: enum.MembershipActive})
	planning := activationTrip(t, db, owner, enum.TripPlanning, model.TripMember{UserID: shared.ID, Role: enum.TripRoleMember, Status: enum.MembershipPending})
	if err := repository.NewTripRepository(db).StartTrip(t.Context(), planning.ID); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentStartWithSharedMemberAllowsOnlyOneTrip(t *testing.T) {
	db, owner := chatTripDatabase(t)
	otherOwner, shared := chatTripUser(t, db), chatTripUser(t, db)
	first := activationTrip(t, db, owner, enum.TripPlanning, model.TripMember{UserID: shared.ID, Role: enum.TripRoleMember, Status: enum.MembershipActive})
	second := activationTrip(t, db, otherOwner, enum.TripPlanning, model.TripMember{UserID: shared.ID, Role: enum.TripRoleMember, Status: enum.MembershipActive})
	repo := repository.NewTripRepository(db)
	ready := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, id := range []uuid.UUID{first.ID, second.ID} {
		wg.Add(1)
		go func(id uuid.UUID) { defer wg.Done(); <-ready; results <- repo.StartTrip(t.Context(), id) }(id)
	}
	close(ready)
	wg.Wait()
	close(results)
	success, conflicts := 0, 0
	for err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, repository.ErrMemberAlreadyOnActiveTrip):
			conflicts++
		default:
			t.Fatalf("unexpected start error: %v", err)
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatalf("success=%d conflicts=%d", success, conflicts)
	}
}
