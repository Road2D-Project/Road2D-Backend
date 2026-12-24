package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"Road-To-Destination-BE/internal/testutil"
	"Road-To-Destination-BE/middleware"
	auth "Road-To-Destination-BE/module/authentication/model"
	authRepo "Road-To-Destination-BE/module/authentication/repository"
	authService "Road-To-Destination-BE/module/authentication/service"
	"Road-To-Destination-BE/module/share/configuration"
	"github.com/gin-gonic/gin"
)

type testSearchLimiter struct {
	calls int
	deny  bool
}

func (l *testSearchLimiter) Allow(context.Context, string) (middleware.TokenBucketResult, error) {
	return middleware.TokenBucketResult{Allowed: !l.deny}, nil
}
func (l *testSearchLimiter) RequireLimiter() gin.HandlerFunc {
	return func(c *gin.Context) {
		l.calls++
		if l.deny {
			c.AbortWithStatus(http.StatusTooManyRequests)
			return
		}
		c.Next()
	}
}
func (l *testSearchLimiter) RequireIPLimiter() gin.HandlerFunc { return l.RequireLimiter() }

func TestSearchHTTPUsesUserLimiter(t *testing.T) {
	t.Setenv("SECRET_JWT", "friend-search-test-secret-01234567890123456789")
	db := testutil.Postgres(t)
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	viewer := auth.User{Username: "viewer", Email: "viewer@example.test", Password: "test", SessionVersion: 1}
	other := auth.User{Username: "nguyen", Email: "other@example.test", Password: "test", SessionVersion: 1}
	if err := db.Create(&viewer).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	token, err := authService.CreateToken(&viewer)
	if err != nil {
		t.Fatal(err)
	}
	limiter := &testSearchLimiter{}
	router := gin.New()
	NewFriendController(db, middleware.NewAuthenticationMiddleware(authRepo.NewUserRepository(db))).WithSearchLimiter(limiter).RegisterRoutes(router.Group("/v1"))
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	if w := get("/v1/friends/search?q=nguen&limit=1"); w.Code != 200 || !strings.Contains(w.Body.String(), `"username":"nguyen"`) {
		t.Fatalf("search: %d %s", w.Code, w.Body.String())
	}
	limiter.deny = true
	if w := get("/v1/friends/search?q=nguyen"); w.Code != 429 {
		t.Fatalf("limiter: %d", w.Code)
	}
	if limiter.calls != 2 {
		t.Fatalf("limiter calls: %d", limiter.calls)
	}
}
