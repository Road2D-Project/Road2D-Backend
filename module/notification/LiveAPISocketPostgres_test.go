package notification_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"Road-To-Destination-BE/middleware"
	authModel "Road-To-Destination-BE/module/authentication/model"
	authRepository "Road-To-Destination-BE/module/authentication/repository"
	friendController "Road-To-Destination-BE/module/friend/controller"
	"Road-To-Destination-BE/module/notification"
	"Road-To-Destination-BE/module/notification/model"
	"Road-To-Destination-BE/module/notification/model/response"
	"Road-To-Destination-BE/module/realtime"
	"Road-To-Destination-BE/module/share/outbox"
	postModel "Road-To-Destination-BE/module/social/post/model"
	reactionController "Road-To-Destination-BE/module/social/reaction/controller"
	reactionRepository "Road-To-Destination-BE/module/social/reaction/repository"
	reactionService "Road-To-Destination-BE/module/social/reaction/service"
	"Road-To-Destination-BE/utils/enum"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

func TestNotificationEndToEndHTTPAndPersonalSocket(t *testing.T) {
	db := notificationDB(t)
	owner, actor := notificationUser(t, db), notificationUser(t, db)
	post := postModel.Post{AuthorID: &owner.ID, Type: enum.PostTypeNormal, Audience: enum.PostAudienceAuthenticated, Body: "test post", ClientOperationID: uuid.New(), RequestHash: strings.Repeat("a", 64), Revision: 1}
	if err := db.Create(&post).Error; err != nil {
		t.Fatal(err)
	}
	router, rooms, inbox := notificationRouter(t, db)
	auth := middleware.NewAuthenticationMiddleware(authRepository.NewUserRepository(db))
	friendController.NewFriendController(db, auth).RegisterRoutes(router.Group("/v1"))
	reactions := reactionService.NewReactionService(reactionRepository.NewReactionRepository(db))
	reactionController.NewReactionController(reactions, auth, nil).RegisterRoutes(router.Group("/v1"))
	server := httptest.NewServer(router)
	defer server.Close()
	call := func(user *authModel.User, method, path, body string, want int) []byte {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+notificationToken(t, user))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var payload json.RawMessage
		if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != want {
			t.Fatalf("%s %s HTTP %d: %s", method, path, resp.StatusCode, payload)
		}
		t.Logf("HTTP %s %s => %d %s", method, path, resp.StatusCode, payload)
		return payload
	}
	socket, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/v1/realtime/me", http.Header{"Authorization": []string{"Bearer " + notificationToken(t, &owner)}})
	if err != nil {
		if resp != nil {
			resp.Body.Close()
		}
		t.Fatal(err)
	}
	defer socket.Close()
	next := func(kind string) realtime.Envelope {
		t.Helper()
		if err := socket.SetReadDeadline(time.Now().Add(4 * time.Second)); err != nil {
			t.Fatal(err)
		}
		for range 10 {
			var frame realtime.Envelope
			if err := socket.ReadJSON(&frame); err != nil {
				t.Fatal(err)
			}
			if frame.Type == kind {
				t.Logf("WS %s %s", frame.Type, frame.Payload)
				return frame
			}
		}
		t.Fatalf("missing WS %s", kind)
		return realtime.Envelope{}
	}
	next("chat.syncRequired")
	dispatch := outbox.NewDispatcher(outbox.NewRepository(db), notification.NewDelivery(rooms.Personal, inbox))
	flush := func() {
		t.Helper()
		for range 20 {
			n, err := dispatch.ProcessBatch(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if n == 0 {
				return
			}
		}
		t.Fatal("outbox did not drain")
	}
	call(&actor, "POST", "/v1/friends/requests/"+owner.ID.String(), "", http.StatusCreated)
	flush()
	frame := next(model.EventCreated)
	var received struct {
		EventID      uuid.UUID                     `json:"eventId"`
		Notification response.NotificationResponse `json:"notification"`
	}
	if err := json.Unmarshal(frame.Payload, &received); err != nil || received.EventID == uuid.Nil || received.Notification.Type != model.FriendRequested || received.Notification.Category != "invitations" || received.Notification.Actor == nil || received.Notification.Actor.ID != actor.ID {
		t.Fatalf("friend frame=%s err=%v", frame.Payload, err)
	}
	friendNotification := received.Notification.ID
	call(&actor, "PUT", "/v1/posts/"+post.ID.String()+"/reaction", `{"kind":"like"}`, http.StatusOK)
	flush()
	frame = next(model.EventCreated)
	if err := json.Unmarshal(frame.Payload, &received); err != nil || received.Notification.Type != model.PostReacted || received.Notification.Category != "community" {
		t.Fatalf("reaction frame=%s err=%v", frame.Payload, err)
	}
	var badge response.UnreadCountResponse
	if err := json.Unmarshal(call(&owner, "GET", "/v1/notifications/unread-count", "", http.StatusOK), &badge); err != nil || badge.UnreadCount != 2 || badge.UnreadCounts.Community != 1 || badge.UnreadCounts.Invitations != 1 {
		t.Fatalf("badges=%+v err=%v", badge, err)
	}
	for _, category := range []string{"community", "invitations"} {
		var list response.ListResponse
		if err := json.Unmarshal(call(&owner, "GET", "/v1/notifications?category="+category, "", http.StatusOK), &list); err != nil || len(list.Items) != 1 || list.Items[0].Category != category {
			t.Fatalf("category=%s list=%+v err=%v", category, list, err)
		}
	}
	call(&owner, "PATCH", "/v1/notifications/"+friendNotification.String()+"/read", "", http.StatusOK)
	flush()
	frame = next(model.EventRead)
	var read struct {
		Read model.ReadUpdate `json:"read"`
	}
	if err := json.Unmarshal(frame.Payload, &read); err != nil || read.Read.NotificationID == nil || *read.Read.NotificationID != friendNotification {
		t.Fatalf("read frame=%s", frame.Payload)
	}
	if err := json.Unmarshal(call(&owner, "GET", "/v1/notifications/unread-count", "", http.StatusOK), &badge); err != nil || badge.UnreadCount != 1 || badge.UnreadCounts.Invitations != 0 || badge.UnreadCounts.Community != 1 {
		t.Fatalf("read badge=%+v err=%v", badge, err)
	}
	call(&actor, "PUT", "/v1/posts/"+post.ID.String()+"/reaction", `{"kind":"like"}`, http.StatusOK)
	flush()
	if err := json.Unmarshal(call(&owner, "GET", "/v1/notifications/unread-count", "", http.StatusOK), &badge); err != nil || badge.UnreadCount != 1 {
		t.Fatalf("duplicate changed badge: %+v %v", badge, err)
	}
	t.Log(fmt.Sprintf("verified WS event IDs, per-category badges and read update for recipient %s", owner.ID))
}
