package social_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"Road-To-Destination-BE/internal/testutil"
	"Road-To-Destination-BE/middleware"
	authModel "Road-To-Destination-BE/module/authentication/model"
	authRepo "Road-To-Destination-BE/module/authentication/repository"
	authService "Road-To-Destination-BE/module/authentication/service"
	"Road-To-Destination-BE/module/share/configuration"
	"Road-To-Destination-BE/module/social"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type avatarResponseSigner struct{}

func (avatarResponseSigner) DownloadURL(context.Context, string, string) (string, error) {
	return "https://images.example/fresh-avatar", nil
}

func TestSocialHTTPIncludesAuthorAvatarsAcrossPostCommentFeedAndBookmarks(t *testing.T) {
	t.Setenv("SECRET_JWT", "avatar-response-secret-01234567890123456789")
	db := testutil.Postgres(t)
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	user := authModel.User{Username: "avatar-author", Email: "avatar-author@example.test", Password: "unused", SessionVersion: 1}
	user.ID = uuid.New()
	key := user.ID.String() + "/" + uuid.NewString() + ".png"
	user.AvatarPath = &key
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	auth := middleware.NewAuthenticationMiddleware(authRepo.NewUserRepository(db))
	module, err := social.NewSocialModule(db, auth, []byte("avatar-response-secret-01234567890123456789"), nil, avatarResponseSigner{})
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	module.RegisterRoutes(router.Group("/v1"))
	token, err := authService.CreateToken(&user)
	if err != nil {
		t.Fatal(err)
	}
	send := func(method, path string, body any, status int, hasAvatar bool) map[string]any {
		t.Helper()
		var data []byte
		if body != nil {
			data, _ = json.Marshal(body)
		}
		req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(string(data)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		if hasAvatar && !strings.Contains(w.Body.String(), `"avatarUrl":"https://images.example/fresh-avatar"`) {
			t.Fatalf("missing author avatar: %s", w.Body.String())
		}
		if strings.Contains(w.Body.String(), key) {
			t.Fatal("storage key leaked")
		}
		var out map[string]any
		if w.Body.Len() > 0 {
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
		}
		return out
	}
	post := send("POST", "/posts", map[string]any{"clientOperationId": uuid.NewString(), "body": "Avatar projection", "type": "normal", "audience": "authenticated"}, 201, true)
	id := post["id"].(string)
	send("POST", "/posts/"+id+"/comments", map[string]any{"clientOperationId": uuid.NewString(), "body": "Comment avatar"}, 201, true)
	send("GET", "/posts/"+id, nil, 200, true)
	send("GET", "/posts", nil, 200, true)
	send("GET", "/posts/"+id+"/comments", nil, 200, true)
	send("GET", "/feed?mode=explore", nil, 200, true)
	send("PUT", "/posts/"+id+"/bookmark", nil, 200, false)
	send("GET", "/me/bookmarks", nil, 200, true)
}
