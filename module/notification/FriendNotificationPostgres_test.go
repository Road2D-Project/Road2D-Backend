package notification_test

import (
	"errors"
	"testing"

	authRepository "Road-To-Destination-BE/module/authentication/repository"
	friendRepository "Road-To-Destination-BE/module/friend/repository"
	friendService "Road-To-Destination-BE/module/friend/service"
	"Road-To-Destination-BE/module/notification/model"
)

func TestFriendRequestsAndCrossRequestsCreateNotificationsAtomically(t *testing.T) {
	db := notificationDB(t)
	a, b := notificationUser(t, db), notificationUser(t, db)
	repo := friendRepository.NewFriendshipRepository(db)
	svc := friendService.NewFriendService(repo, repo, authRepository.NewUserRepository(db))
	if _, err := svc.SendRequest(t.Context(), a.AuthIdentity(), b.ID); err != nil {
		t.Fatal(err)
	}
	assertNotification(t, db, b.ID, a.ID, model.FriendRequested, 1)
	if _, err := svc.SendRequest(t.Context(), a.AuthIdentity(), b.ID); !errors.Is(err, friendRepository.ErrRequestAlreadySent) {
		t.Fatalf("duplicate: %v", err)
	}
	assertNotification(t, db, b.ID, a.ID, model.FriendRequested, 1)
	if _, err := svc.SendRequest(t.Context(), b.AuthIdentity(), a.ID); err != nil {
		t.Fatal(err)
	}
	assertNotification(t, db, a.ID, b.ID, model.FriendAccepted, 1)
	if _, err := svc.SendRequest(t.Context(), b.AuthIdentity(), a.ID); !errors.Is(err, friendRepository.ErrAlreadyFriends) {
		t.Fatalf("already accepted: %v", err)
	}
	assertNotification(t, db, a.ID, b.ID, model.FriendAccepted, 1)
	c := notificationUser(t, db)
	injected := rejectNotificationOutbox(t, db)
	if _, err := svc.SendRequest(t.Context(), a.AuthIdentity(), c.ID); !errors.Is(err, injected) {
		t.Fatalf("outbox failure: %v", err)
	}
	row, err := repo.FindPair(t.Context(), a.ID, c.ID)
	if err != nil || row != nil {
		t.Fatalf("request survived notification failure: %+v %v", row, err)
	}
	assertNotification(t, db, c.ID, a.ID, model.FriendRequested, 0)
}
