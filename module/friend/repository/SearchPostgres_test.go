package repository_test

import (
	"fmt"
	"testing"

	"Road-To-Destination-BE/internal/testutil"
	auth "Road-To-Destination-BE/module/authentication/model"
	friend "Road-To-Destination-BE/module/friend/model"
	"Road-To-Destination-BE/module/friend/repository"
	"Road-To-Destination-BE/module/friend/service"
	"Road-To-Destination-BE/module/share/configuration"
	trip "Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
)

func TestSearchRanksBeforeLimitAndNormalizesPhone(t *testing.T) {
	db := testutil.Postgres(t)
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	viewer := auth.User{Username: "viewer", Email: "viewer@example.test", Password: "test"}
	if err := db.Create(&viewer).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 120; i++ {
		u := auth.User{Username: fmt.Sprintf("an%03d", i), Email: fmt.Sprintf("an%03d@example.test", i), Password: "test"}
		if err := db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
	}
	exact := auth.User{Username: "an", Email: "exact@example.test", Password: "test", DisplayName: "Nguyễn Hoàng Minh", NumberPhone: "0901234567"}
	if err := db.Create(&exact).Error; err != nil {
		t.Fatal(err)
	}
	repo := repository.NewFriendshipRepository(db)
	rows, err := repo.SearchCandidates(t.Context(), viewer.ID, "an", "")
	if err != nil || len(rows) == 0 || rows[0].UserID != exact.ID {
		t.Fatalf("exact ranking: %+v %v", rows, err)
	}
	rows, err = repo.SearchCandidates(t.Context(), viewer.ID, "hoang minh", "")
	if err != nil || len(rows) != 1 || rows[0].UserID != exact.ID {
		t.Fatalf("display name: %+v %v", rows, err)
	}
	rows, err = repo.SearchCandidates(t.Context(), viewer.ID, "+84901234567", "0901234567")
	if err != nil || len(rows) != 1 || rows[0].UserID != exact.ID || !rows[0].PhoneMatched {
		t.Fatalf("phone: %+v %v", rows, err)
	}
	svc := service.NewFriendService(repo, repo, nil)
	first, err := svc.SearchPage(t.Context(), viewer.ID, "an", "", 7)
	if err != nil || len(first.Users) != 7 || first.Users[0].UserID != exact.ID || !first.HasMore || first.NextCursor == "" {
		t.Fatalf("first page: %+v %v", first, err)
	}
	seen := map[uuid.UUID]bool{}
	page := first
	for {
		for _, hit := range page.Users {
			if seen[hit.UserID] {
				t.Fatalf("duplicate user %s", hit.UserID)
			}
			seen[hit.UserID] = true
		}
		if !page.HasMore {
			break
		}
		page, err = svc.SearchPage(t.Context(), viewer.ID, "an", page.NextCursor, 7)
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(seen) != 121 {
		t.Fatalf("pagination skipped: %d", len(seen))
	}
	if _, err := svc.SearchPage(t.Context(), viewer.ID, "different", first.NextCursor, 7); err == nil {
		t.Fatal("cursor accepted another query")
	}
	fuzzy, err := svc.SearchPage(t.Context(), viewer.ID, "nguyen hoang min", "", 20)
	if err != nil || len(fuzzy.Users) == 0 || fuzzy.Users[0].UserID != exact.ID {
		t.Fatalf("fuzzy: %+v %v", fuzzy, err)
	}
	phone, err := svc.SearchPage(t.Context(), viewer.ID, "+84901234567", "", 20)
	if err != nil || len(phone.Users) != 1 || phone.Users[0].UserID != exact.ID {
		t.Fatalf("phone page: %+v %v", phone, err)
	}
}

func TestExcludeTripOnlyForActiveMembers(t *testing.T) {
	db := testutil.Postgres(t)
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	users := []auth.User{{Username: "viewer", Email: "viewer@example.test", Password: "test"}, {Username: "friend", Email: "friend@example.test", Password: "test"}, {Username: "stranger", Email: "stranger@example.test", Password: "test"}}
	for i := range users {
		if err := db.Create(&users[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	low, high := friend.OrderedPair(users[0].ID, users[1].ID)
	if err := db.Create(&friend.Friendship{UserLowID: low, UserHighID: high, RequesterID: users[0].ID, Status: enum.FriendStatusAccepted}).Error; err != nil {
		t.Fatal(err)
	}
	journey := trip.Trip{OwnerID: users[0].ID, Name: "test", Status: enum.TripPlanning, MemberLimit: 15, InviteToken: uuid.NewString(), IdempotencyKey: uuid.NewString(), IdempotencyHash: "test"}
	if err := db.Create(&journey).Error; err != nil {
		t.Fatal(err)
	}
	for i, status := range []enum.MembershipStatus{enum.MembershipActive, enum.MembershipPending} {
		if err := db.Create(&trip.TripMember{TripID: journey.ID, UserID: users[i].ID, Role: enum.TripRoleMember, Status: status}).Error; err != nil {
			t.Fatal(err)
		}
	}
	repo := repository.NewFriendshipRepository(db)
	rows, err := repo.ListAcceptedForTrip(t.Context(), users[0].ID, journey.ID)
	if err != nil || len(rows) != 0 {
		t.Fatalf("pending friend: %+v %v", rows, err)
	}
	if _, err := repo.ListAcceptedForTrip(t.Context(), users[2].ID, journey.ID); err == nil {
		t.Fatal("outsider can query roster")
	}
}
