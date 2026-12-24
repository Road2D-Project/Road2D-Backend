package repository_test

import (
	"testing"

	"Road-To-Destination-BE/internal/testutil"
	"Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/module/authentication/repository"
	friend "Road-To-Destination-BE/module/friend/model"
	"Road-To-Destination-BE/module/share/configuration"
	trip "Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
)

func TestProfileStatsRespectTripVisibilityAndFriendDirection(t *testing.T) {
	db := testutil.Postgres(t)
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	owner := model.User{Username: "owner", Email: "owner@example.test", Password: "test"}
	viewer := model.User{Username: "viewer", Email: "viewer@example.test", Password: "test"}
	for _, u := range []*model.User{&owner, &viewer} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	low, high := friend.OrderedPair(owner.ID, viewer.ID)
	if err := db.Create(&friend.Friendship{UserLowID: low, UserHighID: high, RequesterID: viewer.ID, Status: enum.FriendStatusPending}).Error; err != nil {
		t.Fatal(err)
	}
	for _, visible := range []bool{true, false} {
		row := trip.Trip{OwnerID: owner.ID, Name: "completed", Status: enum.TripCompleted, MemberLimit: 15, Visibility: visible, InviteToken: uuid.NewString(), IdempotencyKey: uuid.NewString(), IdempotencyHash: "test"}
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&trip.TripMember{TripID: row.ID, UserID: owner.ID, Role: enum.TripRoleLeader, Status: enum.MembershipActive}).Error; err != nil {
			t.Fatal(err)
		}
	}
	repo := repository.NewUserRepository(db)
	public, err := repo.FindUserProfile(t.Context(), viewer.ID, owner.ID)
	if err != nil || public.FriendRelation != "outgoing" || public.CompletedTripCount != 1 {
		t.Fatalf("viewer: %+v %v", public, err)
	}
	self, err := repo.FindUserProfile(t.Context(), owner.ID, owner.ID)
	if err != nil || self.CompletedTripCount != 2 {
		t.Fatalf("self: %+v %v", self, err)
	}
	reverse, err := repo.FindUserProfile(t.Context(), owner.ID, viewer.ID)
	if err != nil || reverse.FriendRelation != "incoming" {
		t.Fatalf("reverse: %+v %v", reverse, err)
	}
}

func TestProfileDistanceSumsPublicCompletedMainRoutesOnly(t *testing.T) {
	db := testutil.Postgres(t)
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	owner := model.User{Username: "rider", Email: "rider@example.test", Password: "test"}
	viewer := model.User{Username: "viewer", Email: "viewer@example.test", Password: "test"}
	for _, user := range []*model.User{&owner, &viewer} {
		if err := db.Create(user).Error; err != nil {
			t.Fatal(err)
		}
	}
	createTrip := func(status enum.TripStatus, visible bool, membership enum.MembershipStatus, distance float64) trip.Trip {
		t.Helper()
		row := trip.Trip{OwnerID: owner.ID, Name: "trip", Status: status, MemberLimit: 15, Visibility: visible, TotalDistance: 999999, InviteToken: uuid.NewString(), IdempotencyKey: uuid.NewString(), IdempotencyHash: "test"}
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&trip.TripMember{TripID: row.ID, UserID: owner.ID, Role: enum.TripRoleLeader, Status: membership}).Error; err != nil {
			t.Fatal(err)
		}
		points := []trip.Destination{{Name: "start", Lat: 10, Lng: 106, Status: enum.Editing}, {Name: "end", Lat: 11, Lng: 107, Status: enum.Editing}, {Name: "other", Lat: 12, Lng: 108, Status: enum.Editing}}
		for i := range points {
			if err := db.Create(&points[i]).Error; err != nil {
				t.Fatal(err)
			}
		}
		main := trip.TripBranch{TripID: row.ID}
		if err := db.Create(&main).Error; err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2; i++ {
			if err := db.Create(&trip.BranchDestination{TripBranchID: main.ID, DestinationID: points[i].ID, OrderInBranch: i}).Error; err != nil {
				t.Fatal(err)
			}
		}
		if err := db.Create(&trip.Travel{TripID: row.ID, FromDestinationID: points[0].ID, ToDestinationID: points[1].ID, Vehicle: enum.BIKE, DistanceM: distance}).Error; err != nil {
			t.Fatal(err)
		}
		branch := trip.TripBranch{TripID: row.ID, SplitFromDestinationID: &points[0].ID}
		if err := db.Create(&branch).Error; err != nil {
			t.Fatal(err)
		}
		for i, id := range []uuid.UUID{points[0].ID, points[2].ID} {
			if err := db.Create(&trip.BranchDestination{TripBranchID: branch.ID, DestinationID: id, OrderInBranch: i}).Error; err != nil {
				t.Fatal(err)
			}
		}
		if err := db.Create(&trip.Travel{TripID: row.ID, FromDestinationID: points[0].ID, ToDestinationID: points[2].ID, Vehicle: enum.BIKE, DistanceM: 100000}).Error; err != nil {
			t.Fatal(err)
		}
		return row
	}
	first := createTrip(enum.TripCompleted, true, enum.MembershipActive, 1000.5)
	createTrip(enum.TripCompleted, true, enum.MembershipActive, 2500)
	createTrip(enum.TripCompleted, false, enum.MembershipActive, 50000)
	createTrip(enum.TripActive, true, enum.MembershipActive, 50000)
	createTrip(enum.TripCompleted, true, enum.MembershipLeft, 50000)
	createTrip(enum.TripCompleted, true, enum.MembershipInvited, 50000)
	repo := repository.NewUserRepository(db)
	for _, actor := range []uuid.UUID{owner.ID, viewer.ID} {
		profile, err := repo.FindUserProfile(t.Context(), actor, owner.ID)
		if err != nil || profile.TotalDistanceM != 3500.5 {
			t.Fatalf("actor %s: %+v %v", actor, profile, err)
		}
	}
	if err := db.Model(&trip.Trip{}).Where("id=?", first.ID).Update("visibility", false).Error; err != nil {
		t.Fatal(err)
	}
	profile, err := repo.FindUserProfile(t.Context(), owner.ID, owner.ID)
	if err != nil || profile.TotalDistanceM != 2500 {
		t.Fatalf("after making trip private: %+v %v", profile, err)
	}
	empty, err := repo.FindUserProfile(t.Context(), owner.ID, viewer.ID)
	if err != nil || empty.TotalDistanceM != 0 {
		t.Fatalf("no trips: %+v %v", empty, err)
	}
}
