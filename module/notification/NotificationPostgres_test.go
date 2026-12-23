package notification_test

import (
	"Road-To-Destination-BE/internal/testutil"
	authModel "Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/module/notification/model"
	"Road-To-Destination-BE/module/notification/repository"
	"Road-To-Destination-BE/module/share/configuration"
	"Road-To-Destination-BE/module/share/outbox"
	followModel "Road-To-Destination-BE/module/social/follow/model"
	followRepository "Road-To-Destination-BE/module/social/follow/repository"
	tripModel "Road-To-Destination-BE/module/trip/model"
	tripRepository "Road-To-Destination-BE/module/trip/repository"
	tripService "Road-To-Destination-BE/module/trip/service"
	"Road-To-Destination-BE/utils/enum"
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"testing"
)

func notificationDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := testutil.Postgres(t)
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	return db
}

func notificationUser(t *testing.T, db *gorm.DB) authModel.User {
	t.Helper()
	user := authModel.User{Username: uuid.NewString(), DisplayName: "Rider", Email: uuid.NewString() + "@example.test", Password: "never-expose", VehicleNote: "private plate"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	return user
}

func assertNotification(t *testing.T, db *gorm.DB, recipient, actor uuid.UUID, kind string, count int64) {
	t.Helper()
	var got int64
	if err := db.Model(&model.Notification{}).Where("recipient_id = ? AND actor_id = ? AND type = ?", recipient, actor, kind).Count(&got).Error; err != nil {
		t.Fatal(err)
	}
	if got != count {
		t.Fatalf("%s for %s: got %d want %d", kind, recipient, got, count)
	}
}

func rejectNotificationOutbox(t *testing.T, db *gorm.DB) error {
	t.Helper()
	injected := errors.New("notification outbox failed")
	name := "test:reject_notification_outbox"
	if err := db.Callback().Create().Before("gorm:create").Register(name, func(tx *gorm.DB) {
		if event, ok := tx.Statement.Dest.(*outbox.Event); ok && event.Type == model.EventCreated {
			tx.AddError(injected)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Callback().Create().Remove(name) })
	return injected
}

func TestFollowCreatesOneInboxEventAndFailureRollsBackFollow(t *testing.T) {
	db := notificationDB(t)
	actor, target := notificationUser(t, db), notificationUser(t, db)
	follows := followRepository.NewFollowRepository(db)
	for range 2 {
		if err := follows.Set(t.Context(), actor.ID, target.ID); err != nil {
			t.Fatal(err)
		}
	}
	assertNotification(t, db, target.ID, actor.ID, model.FollowCreated, 1)
	var event outbox.Event
	if err := db.Where("type = ?", model.EventCreated).First(&event).Error; err != nil {
		t.Fatal(err)
	}
	if event.RecipientUserID == nil || *event.RecipientUserID != target.ID {
		t.Fatal("follow event has wrong recipient")
	}
	var payload struct {
		NotificationID uuid.UUID `json:"notificationId"`
	}
	if json.Unmarshal(event.Payload, &payload) != nil || payload.NotificationID != event.AggregateID {
		t.Fatal("event does not reference durable inbox")
	}
	if err := follows.Remove(t.Context(), actor.ID, target.ID); err != nil {
		t.Fatal(err)
	}
	assertNotification(t, db, target.ID, actor.ID, model.FollowCreated, 1)
	injected := rejectNotificationOutbox(t, db)
	if err := follows.Set(t.Context(), actor.ID, target.ID); !errors.Is(err, injected) {
		t.Fatalf("failure = %v", err)
	}
	var count int64
	db.Model(&followModel.UserFollow{}).Where("follower_id = ? AND following_id = ?", actor.ID, target.ID).Count(&count)
	if count != 0 {
		t.Fatal("follow committed without its notification")
	}
	assertNotification(t, db, target.ID, actor.ID, model.FollowCreated, 1)
}

func TestTripAdmissionNotifiesStaffApplicantInviteeAndOriginalProposer(t *testing.T) {
	db := notificationDB(t)
	leader, admin, member := notificationUser(t, db), notificationUser(t, db), notificationUser(t, db)
	applicant, invitee, direct, rejected := notificationUser(t, db), notificationUser(t, db), notificationUser(t, db), notificationUser(t, db)
	trip := tripModel.Trip{OwnerID: leader.ID, Name: "Test route", Status: enum.TripPlanning, TripType: enum.TripTypeBronze, MemberLimit: 15, Visibility: true, InviteToken: uuid.NewString(), IdempotencyKey: uuid.NewString(), IdempotencyHash: "test"}
	if err := db.Create(&trip).Error; err != nil {
		t.Fatal(err)
	}
	for i, user := range []authModel.User{leader, admin, member} {
		role := enum.TripRoleMember
		if i == 0 {
			role = enum.TripRoleLeader
		}
		if i == 1 {
			role = enum.TripRoleAdmin
		}
		if err := db.Create(&tripModel.TripMember{TripID: trip.ID, UserID: user.ID, Role: role, Status: enum.MembershipActive, Nickname: user.Username}).Error; err != nil {
			t.Fatal(err)
		}
	}
	members := tripRepository.NewTripMemberRepository(db)
	transaction := func(ctx context.Context, id uuid.UUID, run func(*tripModel.Trip, tripService.TripMembershipStore) error) error {
		return members.MembershipTransaction(ctx, id, func(trip *tripModel.Trip, store *tripRepository.TripMemberRepository) error { return run(trip, store) })
	}
	join := tripService.NewJoinTripService(tripRepository.NewTripRepository(db), transaction)
	requests := tripService.NewTripJoinRequestService(transaction, members, nil)
	invites := tripService.NewInviteTripMemberService(transaction)
	replies := tripService.NewTripInvitationService(transaction, members, nil)
	if _, err := join.JoinPublic(t.Context(), applicant.AuthIdentity(), trip.ID, "join message stays private"); err != nil {
		t.Fatal(err)
	}
	for _, staff := range []authModel.User{leader, admin} {
		assertNotification(t, db, staff.ID, applicant.ID, model.TripJoinRequested, 1)
	}
	assertNotification(t, db, member.ID, applicant.ID, model.TripJoinRequested, 0)
	if _, err := join.JoinPublic(t.Context(), applicant.AuthIdentity(), trip.ID, ""); !errors.Is(err, tripRepository.ErrJoinRequestPending) {
		t.Fatalf("repeat join = %v", err)
	}
	if _, err := requests.Accept(t.Context(), leader.ID, applicant.ID, trip.ID); err != nil {
		t.Fatal(err)
	}
	assertNotification(t, db, applicant.ID, leader.ID, model.TripJoinAccepted, 1)
	if _, err := invites.Invite(t.Context(), invitee.ID, trip.ID, member.ID, member.Username); err != nil {
		t.Fatal(err)
	}
	for _, staff := range []authModel.User{leader, admin} {
		assertNotification(t, db, staff.ID, member.ID, model.TripInvitationSuggested, 1)
	}
	assertNotification(t, db, invitee.ID, member.ID, model.TripInvitationCreated, 0)
	if _, err := requests.Accept(t.Context(), admin.ID, invitee.ID, trip.ID); err != nil {
		t.Fatal(err)
	}
	assertNotification(t, db, invitee.ID, admin.ID, model.TripInvitationCreated, 1)
	if _, err := replies.Accept(t.Context(), invitee.ID, trip.ID); err != nil {
		t.Fatal(err)
	}
	assertNotification(t, db, member.ID, invitee.ID, model.TripInvitationAccepted, 1)
	if _, err := invites.Invite(t.Context(), direct.ID, trip.ID, leader.ID, leader.Username); err != nil {
		t.Fatal(err)
	}
	assertNotification(t, db, direct.ID, leader.ID, model.TripInvitationCreated, 1)
	if _, err := replies.Reject(t.Context(), direct.ID, trip.ID); err != nil {
		t.Fatal(err)
	}
	assertNotification(t, db, leader.ID, direct.ID, model.TripInvitationDeclined, 1)
	if _, err := join.JoinPublic(t.Context(), rejected.AuthIdentity(), trip.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := requests.Reject(t.Context(), admin.ID, rejected.ID, trip.ID); err != nil {
		t.Fatal(err)
	}
	assertNotification(t, db, rejected.ID, admin.ID, model.TripJoinRejected, 1)
	// Rejecting a suggestion informs its proposer, not the unconsenting invitee.
	suggested := notificationUser(t, db)
	if _, err := invites.Invite(t.Context(), suggested.ID, trip.ID, member.ID, member.Username); err != nil {
		t.Fatal(err)
	}
	if _, err := requests.Reject(t.Context(), leader.ID, suggested.ID, trip.ID); err != nil {
		t.Fatal(err)
	}
	assertNotification(t, db, member.ID, leader.ID, model.TripSuggestionRejected, 1)
	assertNotification(t, db, suggested.ID, leader.ID, model.TripJoinRejected, 0)
	// A legacy invitation has no inviter ID and still accepts successfully.
	legacy := notificationUser(t, db)
	legacyName := leader.Username
	if err := db.Create(&tripModel.TripMember{TripID: trip.ID, UserID: legacy.ID, Role: enum.TripRoleMember, Status: enum.MembershipInvited, InvitorName: &legacyName}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := replies.Accept(t.Context(), legacy.ID, trip.ID); err != nil {
		t.Fatal(err)
	}
	assertNotification(t, db, leader.ID, legacy.ID, model.TripInvitationAccepted, 0)
	// Reusing a rejected row must clear the old inviter ID, not notify that person.
	if _, err := join.JoinPublic(t.Context(), direct.AuthIdentity(), trip.ID, ""); err != nil {
		t.Fatal(err)
	}
	reused, err := members.FindMemberById(t.Context(), direct.ID, trip.ID)
	if err != nil || reused.InvitorID != nil || reused.InvitorName != nil {
		t.Fatal("self-request retained invitation metadata")
	}
	// A notification failure rolls back a fresh join request and its staff inbox rows.
	newcomer := notificationUser(t, db)
	injected := rejectNotificationOutbox(t, db)
	if _, err := join.JoinPublic(t.Context(), newcomer.AuthIdentity(), trip.ID, ""); !errors.Is(err, injected) {
		t.Fatalf("join failure = %v", err)
	}
	if _, err := members.FindMemberById(t.Context(), newcomer.ID, trip.ID); !errors.Is(err, tripRepository.ErrUserNotTripMember) {
		t.Fatal("failed notification left a membership")
	}
	assertNotification(t, db, leader.ID, newcomer.ID, model.TripJoinRequested, 0)
}

func TestReadIsPrivateIdempotentAndAtomicWithOutbox(t *testing.T) {
	db := notificationDB(t)
	actor, user, other := notificationUser(t, db), notificationUser(t, db), notificationUser(t, db)
	for _, recipient := range []uuid.UUID{user.ID, user.ID, other.ID} {
		if err := db.Transaction(func(tx *gorm.DB) error {
			return repository.Append(tx, recipient, actor.ID, model.FollowCreated, model.Data{UserID: &actor.ID})
		}); err != nil {
			t.Fatal(err)
		}
	}
	inbox := repository.NewNotificationRepository(db)
	rows, count, err := inbox.List(t.Context(), user.ID, nil, false, 10)
	if err != nil || count != 2 || len(rows) != 2 {
		t.Fatalf("list len=%d count=%d err=%v", len(rows), count, err)
	}
	if _, err := inbox.MarkRead(t.Context(), other.ID, rows[0].ID); !errors.Is(err, repository.ErrNotFound) {
		t.Fatal("cross-user read accepted")
	}
	first, err := inbox.MarkRead(t.Context(), user.ID, rows[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	second, err := inbox.MarkRead(t.Context(), user.ID, rows[0].ID)
	if err != nil || !second.ReadAt.Equal(first.ReadAt) {
		t.Fatal("repeated read changed timestamp")
	}
	var events int64
	if err := db.Model(&outbox.Event{}).Where("type = ?", model.EventRead).Count(&events).Error; err != nil || events != 1 {
		t.Fatal("repeated read emitted duplicate event")
	}
	if _, err := inbox.MarkAllRead(t.Context(), user.ID); err != nil {
		t.Fatal(err)
	}
	if count, err := inbox.UnreadCount(t.Context(), user.ID); err != nil || count != 0 {
		t.Fatalf("unread=%d %v", count, err)
	}
	if count, err := inbox.UnreadCount(t.Context(), other.ID); err != nil || count != 1 {
		t.Fatal("read-all changed someone else's inbox")
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		return repository.Append(tx, user.ID, actor.ID, model.FollowCreated, model.Data{})
	}); err != nil {
		t.Fatal(err)
	}
	rows, _, err = inbox.List(t.Context(), user.ID, nil, true, 10)
	if err != nil || len(rows) != 1 {
		t.Fatal("unread filter failed")
	}
	injected := errors.New("read event failed")
	const callback = "test:reject_read_event"
	if err := db.Callback().Create().Before("gorm:create").Register(callback, func(tx *gorm.DB) {
		if e, ok := tx.Statement.Dest.(*outbox.Event); ok && e.Type == model.EventRead {
			tx.AddError(injected)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Callback().Create().Remove(callback) })
	if _, err := inbox.MarkRead(t.Context(), user.ID, rows[0].ID); !errors.Is(err, injected) {
		t.Fatalf("read failure=%v", err)
	}
	row, err := inbox.Get(t.Context(), user.ID, rows[0].ID)
	if err != nil || row.ReadAt != nil {
		t.Fatal("read state committed without event")
	}
	if _, err := inbox.MarkAllRead(t.Context(), user.ID); !errors.Is(err, injected) {
		t.Fatalf("read-all failure = %v", err)
	}
	if count, err := inbox.UnreadCount(t.Context(), user.ID); err != nil || count != 1 {
		t.Fatal("read-all committed without outbox")
	}
	if err := db.Delete(&actor).Error; err != nil {
		t.Fatal(err)
	}
	row, err = inbox.Get(t.Context(), user.ID, rows[0].ID)
	if err != nil || row.ActorID != nil || row.Actor != nil {
		t.Fatal("deleting actor removed recipient history or retained actor reference")
	}
}
