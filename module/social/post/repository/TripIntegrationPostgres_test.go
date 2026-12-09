package repository_test

import (
	"Road-To-Destination-BE/internal/testutil"
	authModel "Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/module/share/configuration"
	feedModel "Road-To-Destination-BE/module/social/feed/model"
	feedRepository "Road-To-Destination-BE/module/social/feed/repository"
	"Road-To-Destination-BE/module/social/internal/integration"
	"Road-To-Destination-BE/module/social/internal/persistence"
	postModel "Road-To-Destination-BE/module/social/post/model"
	"Road-To-Destination-BE/module/social/post/repository"
	"Road-To-Destination-BE/module/social/post/service"
	tripAccess "Road-To-Destination-BE/module/trip/access"
	tripModel "Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils/enum"
	"errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"strings"
	"testing"
)

func integrationDatabase(t *testing.T) *gorm.DB {
	t.Helper()
	db := testutil.Postgres(t)
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	return db
}
func integrationUser(t *testing.T, db *gorm.DB) uuid.UUID {
	t.Helper()
	user := authModel.User{Username: uuid.NewString(), Email: uuid.NewString() + "@example.test", Password: "test"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	return user.ID
}
func integrationTrip(owner uuid.UUID) tripModel.Trip {
	return tripModel.Trip{OwnerID: owner, Name: "Trip context", Visibility: true, Status: enum.TripPlanning, MemberLimit: 15, InviteToken: uuid.NewString(), IdempotencyKey: uuid.NewString(), IdempotencyHash: "test"}
}

func TestTripValidationUsesPostTransactionAndRollsBackTogether(t *testing.T) {
	db := integrationDatabase(t)
	actor := integrationUser(t, db)
	var bound *gorm.DB
	newLinks := func(tx *gorm.DB) service.ContextLinks {
		bound = tx
		if tx.Statement.ConnPool == db.Statement.ConnPool {
			t.Fatal("write adapter used the outer database handle")
		}
		return integration.NewTripAdapter(tripAccess.NewReader(tx))
	}
	newReader := func(tx *gorm.DB) persistence.PostContextReader {
		return integration.NewTripAdapter(tripAccess.NewReader(tx))
	}
	records := repository.NewPostRepository(db, newLinks, newReader)
	trip := integrationTrip(actor)
	post := postModel.Post{AuthorID: &actor, Audience: enum.PostAudienceAuthenticated, HasTripAttachment: true, ClientOperationID: uuid.New(), RequestHash: strings.Repeat("a", 64), Revision: 1}
	abort := errors.New("force rollback after successful link validation")
	err := records.Transaction(t.Context(), func(write service.PostWrite) error {
		// Only this transaction can see these not-yet-committed Trip/member rows.
		if err := bound.Create(&trip).Error; err != nil {
			return err
		}
		member := tripModel.TripMember{TripID: trip.ID, UserID: actor, Role: enum.TripRoleLeader, Status: enum.MembershipActive}
		if err := bound.Create(&member).Error; err != nil {
			return err
		}
		if err := write.Links.ValidateAndLockTripAttachment(t.Context(), actor, trip.ID); err != nil {
			return err
		}
		post.TripID = &trip.ID
		if err := write.Records.Insert(t.Context(), &post); err != nil {
			return err
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatalf("link validation escaped transaction: %v", err)
	}
	for _, table := range []string{"trips", "trip_members", "posts"} {
		var count int64
		if err := db.Table(table).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("rollback left %d rows in %s: %v", count, table, err)
		}
	}
}

func TestFeedContextAdapterSharesPostReadSnapshot(t *testing.T) {
	db := integrationDatabase(t)
	author, viewer := integrationUser(t, db), integrationUser(t, db)
	trip := integrationTrip(author)
	if err := db.Create(&trip).Error; err != nil {
		t.Fatal(err)
	}
	post := postModel.Post{AuthorID: &author, Body: "Moment", Audience: enum.PostAudienceAuthenticated, TripID: &trip.ID, HasTripAttachment: true, ClientOperationID: uuid.New(), RequestHash: strings.Repeat("a", 64), Revision: 1}
	if err := db.Create(&post).Error; err != nil {
		t.Fatal(err)
	}
	calls := 0
	newReader := func(tx *gorm.DB) persistence.PostContextReader {
		calls++
		if tx.Statement.ConnPool == db.Statement.ConnPool {
			t.Fatal("reader used a different snapshot from the post query")
		}
		// The feed Post query has already established its repeatable-read
		// snapshot. A separate transaction now revokes public Trip visibility.
		if err := db.Model(&trip).Update("visibility", false).Error; err != nil {
			t.Fatal(err)
		}
		return integration.NewTripAdapter(tripAccess.NewReader(tx))
	}
	feeds := feedRepository.NewFeedRepository(db, newReader)
	query := feedModel.FeedQuery{ViewerID: viewer, Mode: enum.FeedModeExplore, Limit: 20}
	first, err := feeds.List(t.Context(), query, nil, 21)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 || first[0].TripAttachment == nil || !first[0].TripAttachment.Available {
		t.Fatal("context did not use the original authorized read snapshot")
	}
	second, err := feeds.List(t.Context(), query, nil, 21)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(second) != 1 || second[0].TripAttachment == nil || second[0].TripAttachment.Available || second[0].TripAttachment.ID != nil {
		t.Fatal("subsequent request failed to observe Trip visibility revocation")
	}
}
