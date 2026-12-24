package notification_test

import (
	"Road-To-Destination-BE/middleware"
	authModel "Road-To-Destination-BE/module/authentication/model"
	authRepository "Road-To-Destination-BE/module/authentication/repository"
	authService "Road-To-Destination-BE/module/authentication/service"
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/chatting"
	chatController "Road-To-Destination-BE/module/chatting/controller"
	conversationRepository "Road-To-Destination-BE/module/conversation/repository"
	conversationService "Road-To-Destination-BE/module/conversation/service"
	"Road-To-Destination-BE/module/notification"
	"Road-To-Destination-BE/module/notification/controller"
	"Road-To-Destination-BE/module/notification/model"
	"Road-To-Destination-BE/module/notification/model/response"
	"Road-To-Destination-BE/module/notification/repository"
	"Road-To-Destination-BE/module/notification/service"
	"Road-To-Destination-BE/module/realtime"
	"Road-To-Destination-BE/module/share/outbox"
	followRepository "Road-To-Destination-BE/module/social/follow/repository"
	"context"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"gorm.io/gorm"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type avatarSigner struct{}

func (avatarSigner) DownloadURL(context.Context, string, string) (string, error) {
	return "https://example.test/signed-avatar", nil
}

func notificationRouter(t *testing.T, db *gorm.DB) (*gin.Engine, *chatting.ChattingHubs, *service.NotificationService) {
	t.Helper()
	t.Setenv("SECRET_JWT", "notification-access-secret-01234567890123456789")
	auth := middleware.NewAuthenticationMiddleware(authRepository.NewUserRepository(db))
	avatars := userview.NewAvatarResolver(authRepository.NewUserRepository(db), avatarSigner{})
	inbox := service.NewNotificationService(repository.NewNotificationRepository(db), avatars)
	rooms, err := chatting.NewChattingHubs(time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := rooms.Close(ctx); err != nil {
			t.Error(err)
		}
	})
	reads := conversationService.NewConversationService(conversationRepository.NewConversationRepository(db))
	chat, err := chatController.NewChattingController(auth, reads, rooms, nil)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(middleware.LiftAccessToken())
	group := router.Group("/v1")
	controller.NewNotificationController(inbox, auth, nil).RegisterRoutes(group)
	chat.RegisterRoutes(group)
	return router, rooms, inbox
}

func notificationToken(t *testing.T, user *authModel.User) string {
	t.Helper()
	token, err := authService.CreateToken(user)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func sendNotificationHTTP(t *testing.T, router *gin.Engine, user *authModel.User, method, path string, status int) []byte {
	t.Helper()
	request := httptest.NewRequest(method, "/v1/notifications"+path, nil)
	if user != nil {
		request.Header.Set("Authorization", "Bearer "+notificationToken(t, user))
	}
	out := httptest.NewRecorder()
	router.ServeHTTP(out, request)
	if out.Code != status {
		t.Fatalf("%s %s: status=%d body=%s", method, path, out.Code, out.Body.String())
	}
	return out.Body.Bytes()
}

func TestHTTPInboxPaginatesTiesSignsAvatarsAndEnforcesOwnership(t *testing.T) {
	db := notificationDB(t)
	user, other := notificationUser(t, db), notificationUser(t, db)
	for range 3 {
		actor := notificationUser(t, db)
		path := actor.ID.String() + "/" + uuid.NewString() + ".png"
		if err := db.Model(&actor).Update("avatar_url", path).Error; err != nil {
			t.Fatal(err)
		}
		if err := followRepository.NewFollowRepository(db).Set(t.Context(), actor.ID, user.ID); err != nil {
			t.Fatal(err)
		}
	}
	// Timestamp ties must still paginate by ID without skipping or repeating rows.
	if err := db.Model(&model.Notification{}).Where("recipient_id = ?", user.ID).Update("created_at", time.Now().UTC().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	router, _, _ := notificationRouter(t, db)
	sendNotificationHTTP(t, router, nil, "GET", "", 401)
	for _, query := range []string{"?limit=0", "?limit=101", "?limit=1&limit=2", "?unreadOnly=1", "?cursor=bad", "?unknown=true"} {
		sendNotificationHTTP(t, router, &user, "GET", query, 400)
	}
	seen := map[uuid.UUID]bool{}
	cursor := ""
	var first response.ListResponse
	for range 3 {
		path := "?limit=1"
		if cursor != "" {
			path += "&cursor=" + url.QueryEscape(cursor)
		}
		raw := sendNotificationHTTP(t, router, &user, "GET", path, 200)
		for _, private := range []string{"never-expose", "private plate", "@example.test", "avatar_url", "recipientId"} {
			if strings.Contains(string(raw), private) {
				t.Fatalf("profile detail leaked: %s", private)
			}
		}
		var page response.ListResponse
		if json.Unmarshal(raw, &page) != nil || len(page.Items) != 1 || page.UnreadCount != 3 {
			t.Fatalf("page=%s", raw)
		}
		item := page.Items[0]
		if seen[item.ID] || item.Actor == nil || item.Actor.AvatarURL == nil || *item.Actor.AvatarURL != "https://example.test/signed-avatar" || item.Title == "" || item.Body == "" {
			t.Fatal("pagination, text or avatar failed")
		}
		seen[item.ID] = true
		cursor = page.NextCursor
		if len(seen) == 1 {
			first = page
		}
	}
	if cursor != "" || len(seen) != 3 {
		t.Fatal("pagination did not finish")
	}
	sendNotificationHTTP(t, router, &other, "GET", "?cursor="+url.QueryEscape(first.NextCursor), 400)
	sendNotificationHTTP(t, router, &user, "GET", "?unreadOnly=true&cursor="+url.QueryEscape(first.NextCursor), 400)
	id := first.Items[0].ID
	sendNotificationHTTP(t, router, &other, "PATCH", "/"+id.String()+"/read", 404)
	sendNotificationHTTP(t, router, &user, "PATCH", "/"+id.String()+"/read", 200)
	raw := sendNotificationHTTP(t, router, &user, "GET", "?unreadOnly=true", 200)
	var unread response.ListResponse
	if json.Unmarshal(raw, &unread) != nil || len(unread.Items) != 2 || unread.UnreadCount != 2 {
		t.Fatalf("unread page=%s", raw)
	}
	sendNotificationHTTP(t, router, &user, "POST", "/read-all", 200)
	var badge response.UnreadCountResponse
	if json.Unmarshal(sendNotificationHTTP(t, router, &user, "GET", "/unread-count", 200), &badge) != nil || badge.UnreadCount != 0 {
		t.Fatal("badge did not reset")
	}
	raw = sendNotificationHTTP(t, router, &other, "GET", "", 200)
	var empty response.ListResponse
	if json.Unmarshal(raw, &empty) != nil || empty.Items == nil || len(empty.Items) != 0 {
		t.Fatalf("empty inbox=%s", raw)
	}
}

func TestNotificationsUseExistingPersonalSocketAndOfflineInboxRecovery(t *testing.T) {
	db := notificationDB(t)
	actor, user, second := notificationUser(t, db), notificationUser(t, db), notificationUser(t, db)
	router, rooms, inbox := notificationRouter(t, db)
	delivery := notification.NewDelivery(rooms.Personal, inbox)
	dispatcher := outbox.NewDispatcher(outbox.NewRepository(db), delivery)
	flush := func() {
		t.Helper()
		for range 20 {
			n, err := dispatcher.ProcessBatch(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if n == 0 {
				return
			}
		}
		t.Fatal("outbox did not drain")
	}
	follows := followRepository.NewFollowRepository(db)
	if err := follows.Set(t.Context(), actor.ID, user.ID); err != nil {
		t.Fatal(err)
	}
	flush()
	if exists, err := rooms.Personal.HasRoom(t.Context(), user.ID.String()); err != nil || exists {
		t.Fatal("offline delivery created a room")
	}
	var recovered response.ListResponse
	raw := sendNotificationHTTP(t, router, &user, "GET", "", 200)
	if json.Unmarshal(raw, &recovered) != nil || len(recovered.Items) != 1 {
		t.Fatal("offline inbox was lost")
	}
	server := httptest.NewServer(router)
	defer server.Close()
	socket, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/v1/realtime/me", http.Header{"Authorization": []string{"Bearer " + notificationToken(t, &user)}})
	if err != nil {
		if resp != nil {
			resp.Body.Close()
		}
		t.Fatal(err)
	}
	defer socket.Close()
	next := func(kind string) realtime.Envelope {
		t.Helper()
		socket.SetReadDeadline(time.Now().Add(3 * time.Second))
		for range 10 {
			var frame realtime.Envelope
			if err := socket.ReadJSON(&frame); err != nil {
				t.Fatal(err)
			}
			if frame.Type == kind {
				return frame
			}
		}
		t.Fatalf("missing %s", kind)
		return realtime.Envelope{}
	}
	next("chat.syncRequired")
	if err := follows.Set(t.Context(), second.ID, user.ID); err != nil {
		t.Fatal(err)
	}
	flush()
	frame := next(model.EventCreated)
	var created struct {
		EventID      uuid.UUID                     `json:"eventId"`
		Notification response.NotificationResponse `json:"notification"`
	}
	if json.Unmarshal(frame.Payload, &created) != nil || created.EventID == uuid.Nil || created.Notification.Actor == nil || created.Notification.Actor.ID != second.ID {
		t.Fatalf("created frame=%s", frame.Payload)
	}
	sendNotificationHTTP(t, router, &user, "PATCH", "/"+created.Notification.ID.String()+"/read", 200)
	flush()
	frame = next(model.EventRead)
	var read struct {
		Read model.ReadUpdate `json:"read"`
	}
	if json.Unmarshal(frame.Payload, &read) != nil || read.Read.NotificationID == nil || *read.Read.NotificationID != created.Notification.ID {
		t.Fatalf("read frame=%s", frame.Payload)
	}
	if exists, err := rooms.Personal.HasRoom(t.Context(), second.ID.String()); err != nil || exists {
		t.Fatal("notification created actor's personal room")
	}
	// Clients cannot inject trusted notification events through the shared socket.
	if err := socket.WriteJSON(realtime.Envelope{Type: model.EventCreated, Payload: json.RawMessage(`{}`)}); err != nil {
		t.Fatal(err)
	}
	next(realtime.MsgTypeError)
}

func TestNotificationFiltersAndCategoryBadgesBeforePagination(t *testing.T) {
	db := notificationDB(t)
	user, actor := notificationUser(t, db), notificationUser(t, db)
	for _, kind := range []string{model.FollowCreated, model.PostReacted, model.FriendAccepted, model.TripJoinRequested, model.FriendRequested} {
		if err := db.Transaction(func(tx *gorm.DB) error { return repository.Append(tx, user.ID, actor.ID, kind, model.Data{}) }); err != nil {
			t.Fatal(err)
		}
	}
	router, _, _ := notificationRouter(t, db)
	var page response.ListResponse
	raw := sendNotificationHTTP(t, router, &user, "GET", "?category=community&limit=1", 200)
	if json.Unmarshal(raw, &page) != nil || len(page.Items) != 1 || page.Items[0].Category != "community" || !page.HasMore || page.UnreadCount != 5 || page.UnreadCounts.Community != 3 || page.UnreadCounts.Invitations != 2 || page.UnreadCounts.Explore != 0 {
		t.Fatalf("community page=%s", raw)
	}
	cursor := page.NextCursor
	sendNotificationHTTP(t, router, &user, "GET", "?category=invitations&limit=1&cursor="+url.QueryEscape(cursor), 400)
	sendNotificationHTTP(t, router, &user, "GET", "?category=bad", 400)
	sendNotificationHTTP(t, router, &user, "GET", "?category=", 400)
	sendNotificationHTTP(t, router, &user, "GET", "?type=", 400)
	raw = sendNotificationHTTP(t, router, &user, "GET", "?category=invitations", 200)
	if json.Unmarshal(raw, &page) != nil || len(page.Items) != 2 {
		t.Fatalf("invitations=%s", raw)
	}
	raw = sendNotificationHTTP(t, router, &user, "GET", "?type="+url.QueryEscape(model.FollowCreated), 200)
	if json.Unmarshal(raw, &page) != nil || len(page.Items) != 1 || page.Items[0].Type != model.FollowCreated {
		t.Fatalf("type=%s", raw)
	}
	raw = sendNotificationHTTP(t, router, &user, "GET", "?category=explore", 200)
	if json.Unmarshal(raw, &page) != nil || len(page.Items) != 0 {
		t.Fatalf("explore=%s", raw)
	}
	var badge response.UnreadCountResponse
	raw = sendNotificationHTTP(t, router, &user, "GET", "/unread-count", 200)
	if json.Unmarshal(raw, &badge) != nil || badge.UnreadCount != 5 || badge.UnreadCounts.Community != 3 || badge.UnreadCounts.Invitations != 2 {
		t.Fatalf("badges=%s", raw)
	}
}
