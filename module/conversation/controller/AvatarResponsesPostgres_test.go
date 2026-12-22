package controller_test

import (
	"context"
	"testing"

	"Road-To-Destination-BE/middleware"
	authRepo "Road-To-Destination-BE/module/authentication/repository"
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/conversation/controller"
	"Road-To-Destination-BE/module/conversation/model/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type conversationAvatarSigner struct{}

func (conversationAvatarSigner) DownloadURL(context.Context, string, string) (string, error) {
	return "https://images.example/sender", nil
}

func TestConversationHTTPIncludesSenderAvatarsAndKeepsLegacyAvatarField(t *testing.T) {
	f := chatDatabase(t)
	c := f.trip(t)
	key := f.owner.ID.String() + "/" + uuid.NewString() + ".png"
	if err := f.db.Model(&f.owner).Update("avatar_url", key).Error; err != nil {
		t.Fatal(err)
	}
	auth := middleware.NewAuthenticationMiddleware(authRepo.NewUserRepository(f.db))
	f.router = gin.New()
	controller.NewChatController(f.db, auth, nil).WithUserAvatars(userview.NewAvatarResolver(authRepo.NewUserRepository(f.db), conversationAvatarSigner{})).RegisterRoutes(f.router.Group("/v1"))
	path := "/conversations/" + c.ID.String()
	created := decode[response.MessageResponse](t, f.send(t, &f.owner, "POST", path+"/messages", map[string]any{"clientMessageId": uuid.NewString(), "text": "Sender avatar"}, 201))
	if created.SenderAvatarURL == nil || *created.SenderAvatarURL != "https://images.example/sender" {
		t.Fatal("create response missing sender avatar")
	}
	list := decode[response.MessageListResponse](t, f.get(t, &f.owner, path+"/messages", 200))
	if len(list.Messages) != 1 || list.Messages[0].SenderAvatarURL == nil {
		t.Fatal("message list missing sender avatar")
	}
	conversations := decode[response.ConversationListResponse](t, f.get(t, &f.owner, "/conversations", 200))
	if len(conversations.Conversations) != 1 || conversations.Conversations[0].LastMessagePreview == nil || conversations.Conversations[0].LastMessagePreview.SenderAvatarURL == nil {
		t.Fatal("conversation preview missing sender avatar")
	}
	updated := decode[response.ConversationResponse](t, f.send(t, &f.owner, "PATCH", path, map[string]any{"avt_url": "https://images.example/conversation"}, 200))
	if updated.AvatarURL == nil || updated.AvtURL == nil || *updated.AvatarURL != *updated.AvtURL {
		t.Fatal("conversation avatar alias differs from legacy field")
	}
}
