package controller_test

import (
	"context"
	"encoding/base64"
	"testing"

	"Road-To-Destination-BE/middleware"
	authRepo "Road-To-Destination-BE/module/authentication/repository"
	"Road-To-Destination-BE/module/conversation/controller"
	"Road-To-Destination-BE/module/conversation/model/request"
	"Road-To-Destination-BE/module/conversation/model/response"
	"Road-To-Destination-BE/module/conversation/repository"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type mediaQueryReader struct {
	calls               int
	actor, conversation uuid.UUID
	query               request.ListConversationMediaRequest
	cursor              *repository.MediaCursor
}

func (r *mediaQueryReader) ListConversationMedia(_ context.Context, actor, id uuid.UUID, query request.ListConversationMediaRequest, cursor *repository.MediaCursor) ([]response.ConversationMedia, error) {
	r.calls++
	r.actor, r.conversation, r.query, r.cursor = actor, id, query, cursor
	return []response.ConversationMedia{}, nil
}

func TestConversationMediaHTTPParsesSenderAndRejectsInvalidFilters(t *testing.T) {
	f := chatDatabase(t)
	c := f.trip(t)
	reader := &mediaQueryReader{}
	auth := middleware.NewAuthenticationMiddleware(authRepo.NewUserRepository(f.db))
	f.router = gin.New()
	controller.NewChatController(f.db, auth, nil).WithConversationMedia(reader).RegisterRoutes(f.router.Group("/v1"))
	path := "/conversations/" + c.ID.String() + "/media"
	cursor := base64.RawURLEncoding.EncodeToString([]byte(`{"messageSeq":10,"position":2}`))
	f.get(t, &f.owner, path+"?type=video&senderId="+f.member.ID.String()+"&limit=1&cursor="+cursor, 200)
	if reader.calls != 1 || reader.actor != f.owner.ID || reader.conversation != c.ID || reader.query.SenderID == nil ||
		*reader.query.SenderID != f.member.ID || reader.query.Type != "video" || reader.query.Limit != 1 || reader.cursor == nil || reader.cursor.MessageSeq != 10 || reader.cursor.Position != 2 {
		t.Fatalf("incorrect media query: %+v", reader)
	}
	for _, query := range []string{
		"type=audio", "senderId=bad", "senderId=", "senderId=" + uuid.Nil.String(),
		"limit=-1", "limit=101", "limit=bad", "cursor=bad", "cursor=e30",
		"cursor=" + base64.RawURLEncoding.EncodeToString([]byte(`{"messageSeq":10,"position":6}`)),
	} {
		f.get(t, &f.owner, path+"?"+query, 400)
	}
	f.get(t, nil, path, 401)
	if reader.calls != 1 {
		t.Fatal("invalid query or unauthenticated request reached reader")
	}
}
