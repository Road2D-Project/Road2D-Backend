package controller_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"Road-To-Destination-BE/internal/testutil"
	"Road-To-Destination-BE/middleware"
	authModel "Road-To-Destination-BE/module/authentication/model"
	authRepository "Road-To-Destination-BE/module/authentication/repository"
	authService "Road-To-Destination-BE/module/authentication/service"
	"Road-To-Destination-BE/module/share/configuration"
	"Road-To-Destination-BE/module/social/follow/controller"
	"Road-To-Destination-BE/module/social/follow/model"
	"Road-To-Destination-BE/module/social/follow/model/response"
	"Road-To-Destination-BE/module/social/follow/repository"
	"Road-To-Destination-BE/module/social/follow/service"
	"Road-To-Destination-BE/module/social/internal/common"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type followAvatarSigner struct{ paths []string }

func (s *followAvatarSigner) DownloadURL(_ context.Context, namespace, path string) (string, error) {
	s.paths = append(s.paths, namespace+"/"+path)
	return "https://example.test/signed-avatar", nil
}

func TestFollowHTTPSearchesBothDirectionsPaginatesAndReturnsPublicProfiles(t *testing.T) {
	t.Setenv("SECRET_JWT", "follow-test-secret-01234567890123456789")
	db := testutil.Postgres(t)
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	users := []authModel.User{
		{Username: "target", DisplayName: "Target"},
		{Username: "viewer"},
		{Username: "alice_blue", DisplayName: "Rider Alpha"},
		{Username: "bob", DisplayName: "Rider Beta"},
		{Username: "percent", DisplayName: "100%_sure"},
		{Username: "outsider", DisplayName: "Rider Outsider"},
	}
	for i := range users {
		users[i].Email = users[i].Username + "@example.test"
		users[i].Password = "private-hash"
		users[i].SessionVersion = 1
		users[i].VehicleNote = "private license plate"
		if err := db.Create(&users[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	target, viewer, alice, bob, percent, outsider := users[0], users[1], users[2], users[3], users[4], users[5]
	avatar := alice.ID.String() + "/" + uuid.NewString() + ".png"
	if err := db.Model(&authModel.User{}).Where("id=?", alice.ID).Update("avatar_url", avatar).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Add(-time.Hour)
	for i, pair := range [][2]uuid.UUID{{alice.ID, target.ID}, {bob.ID, target.ID}, {percent.ID, target.ID}, {viewer.ID, target.ID}, {target.ID, alice.ID}, {target.ID, bob.ID}} {
		edge := model.UserFollow{FollowerID: pair[0], FollowingID: pair[1]}
		edge.CreatedAt = now.Add(time.Duration(i) * time.Second)
		if err := db.Create(&edge).Error; err != nil {
			t.Fatal(err)
		}
	}
	codec, err := common.NewCursorCodec([]byte(strings.Repeat("f", 32)))
	if err != nil {
		t.Fatal(err)
	}
	signer := &followAvatarSigner{}
	repo := repository.NewFollowRepository(db)
	svc := service.NewFollowService(repo, repo, codec).WithAvatarSigner(signer)
	auth := middleware.NewAuthenticationMiddleware(authRepository.NewUserRepository(db))
	router := gin.New()
	controller.NewFollowController(svc, auth, nil).RegisterRoutes(router.Group("/v1"))
	read := func(actor *authModel.User, path string, status int) response.FollowListResponse {
		t.Helper()
		req := httptest.NewRequest("GET", "/v1"+path, nil)
		if actor != nil {
			token, err := authService.CreateToken(actor)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s: HTTP %d, want %d: %s", path, w.Code, status, w.Body.String())
		}
		var out response.FollowListResponse
		if status == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			if w.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatal("follow search cacheable")
			}
			for _, private := range []string{"private-hash", "private license plate", "@example.test", avatar, "avatarPath"} {
				if strings.Contains(w.Body.String(), private) {
					t.Fatalf("leaked %q", private)
				}
			}
		}
		return out
	}
	for _, direction := range []string{"followers", "following"} {
		base := "/users/" + target.ID.String() + "/" + direction
		first := read(&viewer, base+"?q=RIDER&limit=1", 200)
		if len(first.Items) != 1 || first.Items[0].User.ID != bob.ID || !first.HasMore || first.NextCursor == "" {
			t.Fatalf("filtered first page: %+v", first)
		}
		second := read(&viewer, base+"?q=RIDER&limit=1&cursor="+url.QueryEscape(first.NextCursor), 200)
		if len(second.Items) != 1 || second.Items[0].User.ID != alice.ID || second.HasMore || second.Items[0].User.DisplayName != "Rider Alpha" || second.Items[0].User.AvatarURL == nil {
			t.Fatalf("second page: %+v", second)
		}
		read(&viewer, base+"?q=bob&cursor="+url.QueryEscape(first.NextCursor), 400)
		read(&outsider, base+"?q=RIDER&cursor="+url.QueryEscape(first.NextCursor), 400)
		read(&viewer, base+"?q=RIDER&cursor="+url.QueryEscape(first.NextCursor)+"&q=bob", 400)
		byUsername := read(&viewer, base+"?q=alice_", 200)
		if len(byUsername.Items) != 1 || byUsername.Items[0].User.ID != alice.ID {
			t.Fatalf("username search: %+v", byUsername)
		}
	}
	base := "/users/" + target.ID.String() + "/followers"
	literal := read(&viewer, base+"?q="+url.QueryEscape("%_"), 200)
	if len(literal.Items) != 1 || literal.Items[0].User.ID != percent.ID {
		t.Fatalf("wildcards were not escaped: %+v", literal)
	}
	missing := read(&viewer, base+"?q=outsider", 200)
	if missing.Items == nil || len(missing.Items) != 0 || missing.HasMore {
		t.Fatalf("search escaped follower scope: %+v", missing)
	}
	all := read(&viewer, base, 200)
	if len(all.Items) != 4 {
		t.Fatalf("unfiltered list: %+v", all)
	}
	for _, item := range all.Items {
		if item.User.ID == viewer.ID && item.User.DisplayName != viewer.Username {
			t.Fatal("display name fallback missing")
		}
	}
	self := read(&target, base+"?q=bob", 200)
	if len(self.Items) != 1 || self.Items[0].User.ID != bob.ID {
		t.Fatal("cannot search own followers")
	}
	for _, query := range []string{"q=" + strings.Repeat("a", 101), "q=%00", "q=x&q=y", "limit=51", "cursor=bad"} {
		read(&viewer, base+"?"+query, 400)
	}
	read(nil, base, 401)
	read(&viewer, "/users/"+uuid.NewString()+"/followers?q=no-match", 404)
	if len(signer.paths) == 0 {
		t.Fatal("avatar signer was never called")
	}
	for _, path := range signer.paths {
		if path != "avatar/"+avatar {
			t.Fatalf("wrong avatar signing namespace: %s", path)
		}
	}
}
