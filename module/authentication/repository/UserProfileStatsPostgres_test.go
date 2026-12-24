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
