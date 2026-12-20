package controller

import (
	"Road-To-Destination-BE/internal/testutil"
	"Road-To-Destination-BE/middleware"
	authModel "Road-To-Destination-BE/module/authentication/model"
	authRepo "Road-To-Destination-BE/module/authentication/repository"
	authService "Road-To-Destination-BE/module/authentication/service"
	"Road-To-Destination-BE/module/group/model"
	"Road-To-Destination-BE/module/share/configuration"
	"Road-To-Destination-BE/utils/enum"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGroupJoinMessagePersistsOnlyForStaffAndResetsOnRejoin(t *testing.T) {
	t.Setenv("SECRET_JWT", "group-message-test-secret-01234567890123456789")
	db := testutil.Postgres(t)
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	users := []authModel.User{{Username: "owner", Email: "owner@example.test", Password: "hash", SessionVersion: 1}, {Username: "applicant", Email: "applicant@example.test", Password: "hash", SessionVersion: 1}}
	tokens := []string{}
	for i := range users {
		if err := db.Create(&users[i]).Error; err != nil {
			t.Fatal(err)
		}
		token, err := authService.CreateToken(&users[i])
		if err != nil {
			t.Fatal(err)
		}
		tokens = append(tokens, token)
	}
	group := model.Group{OwnerID: users[0].ID, Name: "Crew"}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.GroupMember{GroupID: group.ID, UserID: users[0].ID, Role: enum.GroupRoleOwner, Status: enum.MembershipActive, Nickname: "owner"}).Error; err != nil {
		t.Fatal(err)
	}
	auth := middleware.NewAuthenticationMiddleware(authRepo.NewUserRepository(db))
	router := gin.New()
	NewGroupController(db, nil, nil, auth).RegisterRoutes(router.Group("/v1"))
	send := func(actor int, method, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/v1/groups/"+group.ID.String()+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tokens[actor])
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return w
	}
	send(1, "POST", "/join", `{"message":"  Please let me join  "}`, 201)
	list := send(0, "GET", "/join-requests", "", 200)
	if !strings.Contains(list.Body.String(), "Please let me join") {
		t.Fatal("staff did not receive the introduction")
	}
	send(1, "GET", "/join-requests", "", 403)
	var member model.GroupMember
	if err := db.First(&member, "group_id=? AND user_id=?", group.ID, users[1].ID).Error; err != nil || member.JoinMessage != "Please let me join" {
		t.Fatalf("message not saved: %+v %v", member, err)
	}
	send(1, "POST", "/join", `{"message":"overwrite"}`, 409)
	send(0, "POST", "/join-requests/"+users[1].ID.String()+"?action=accept", "", 200)
	roster := send(1, "GET", "/members", "", 200)
	var fields any
	json.Unmarshal(roster.Body.Bytes(), &fields)
	if strings.Contains(roster.Body.String(), "Please let me join") || strings.Contains(roster.Body.String(), `"message"`) {
		t.Fatal("private join message leaked to the roster")
	}
	if err := db.Model(&member).Update("status", enum.MembershipLeft).Error; err != nil {
		t.Fatal(err)
	}
	send(1, "POST", "/join", `{"message":"New introduction"}`, 201)
	list = send(0, "GET", "/join-requests", "", 200)
	if !strings.Contains(list.Body.String(), "New introduction") || strings.Contains(list.Body.String(), "Please let me join") {
		t.Fatal("rejoin retained the previous request message")
	}
	send(0, "POST", "/join-requests/"+users[1].ID.String()+"?action=reject", "", 200)
	send(1, "POST", "/join", "", 201)
	if err := db.First(&member, "id=?", member.ID).Error; err != nil || member.JoinMessage != "" {
		t.Fatal("legacy empty-body rejoin did not clear the message")
	}
}
