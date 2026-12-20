package controller

import (
	"Road-To-Destination-BE/middleware"
	authModel "Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/module/poll/service"
	"Road-To-Destination-BE/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAllSevenPollRoutesRequireAuthentication(t *testing.T) {
	router := gin.New()
	NewPollController(nil, middleware.NewAuthenticationMiddleware(nil), nil).RegisterRoutes(router.Group("/v1"))
	conversation, poll := uuid.NewString(), uuid.NewString()
	routes := [][2]string{{"POST", "/v1/conversations/" + conversation + "/polls"}, {"GET", "/v1/conversations/" + conversation + "/polls"}, {"GET", "/v1/polls/" + poll}, {"PUT", "/v1/polls/" + poll + "/vote"}, {"DELETE", "/v1/polls/" + poll + "/vote"}, {"POST", "/v1/polls/" + poll + "/close"}, {"POST", "/v1/polls/" + poll + "/cancel"}}
	for _, route := range routes {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(route[0], route[1], nil))
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s: %d", route[0], route[1], recorder.Code)
		}
	}
	if len(router.Routes()) != 7 {
		t.Fatal("expected seven poll routes")
	}
}
func TestInvalidPollBodiesStopBeforeDatabaseAccess(t *testing.T) {
	ctrl := NewPollController(service.NewPollService(nil, nil), nil, nil)
	for _, body := range []string{`{`, `{}`, `{"question":"Hello","destinationId":"anything"}`, `{} {}`, `{"options":[{"kind":"destination","destinationId":"anything"}]}`} {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Set("currentUser", (&authModel.User{Base: utils.Base{ID: uuid.New()}}).AuthIdentity())
		ctx.Params = gin.Params{{Key: "conversationId", Value: uuid.NewString()}}
		ctx.Request = httptest.NewRequest("POST", "/", strings.NewReader(body))
		ctrl.HandleCreatePoll()(ctx)
		if recorder.Code != 400 {
			t.Fatalf("invalid body returned %d", recorder.Code)
		}
	}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set("currentUser", (&authModel.User{Base: utils.Base{ID: uuid.New()}}).AuthIdentity())
	ctx.Params = gin.Params{{Key: "conversationId", Value: uuid.NewString()}}
	ctx.Request = httptest.NewRequest("POST", "/", strings.NewReader(`{"question":"`+strings.Repeat("a", 40*1024)+`"}`))
	ctrl.HandleCreatePoll()(ctx)
	if recorder.Code != 413 {
		t.Fatalf("oversized body: %d", recorder.Code)
	}
}
func TestInvalidPollQueriesStopBeforeDatabaseAccess(t *testing.T) {
	ctrl := NewPollController(service.NewPollService(nil, nil), nil, nil)
	for _, query := range []string{"?limit=", "?limit=0", "?limit=51", "?beforeId=", "?beforeId=bad", "?status=bad", "?limit=1&limit=2"} {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Set("currentUser", (&authModel.User{Base: utils.Base{ID: uuid.New()}}).AuthIdentity())
		ctx.Params = gin.Params{{Key: "conversationId", Value: uuid.NewString()}}
		ctx.Request = httptest.NewRequest("GET", "/"+query, nil)
		ctrl.HandleListPolls()(ctx)
		if recorder.Code != 400 {
			t.Fatalf("%s returned %d", query, recorder.Code)
		}
	}
}
