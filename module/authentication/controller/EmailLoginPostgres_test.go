package controller

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"Road-To-Destination-BE/internal/testutil"
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/module/authentication/model/response"
	"Road-To-Destination-BE/module/authentication/service"
	"Road-To-Destination-BE/module/share/configuration"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

func TestEmailLoginHTTPKeepsUsernameLogin(t *testing.T) {
	t.Setenv("SECRET_JWT", "access-test-secret-01234567890123456789")
	t.Setenv("SECRET_REFRESH_JWT", "refresh-test-secret-01234567890123456789")
	t.Setenv("SECRET_MAIL_JWT", "mail-test-secret-01234567890123456789")
	db := testutil.Postgres(t)
	if err := configuration.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("Password1!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	user := model.User{Username: "traveler", Email: "rider@example.com", Password: string(hash), SessionVersion: 2}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { client.Close() })
	limiter, err := middleware.NewTokenBucket(middleware.DefaultTokenBucketConfig(), client)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	NewAuthenticationController(db, client, nil, limiter, nil).RegisterRoutes(router.Group("/v1"))
	post := func(path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w
	}
	w := post("/v1/auth/user/login/email", `{"email":"rider@example.com","password":"Password1!"}`, 200)
	var out response.LoginEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	claims, err := service.VerifyAccessToken(out.Data.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ValidateUserSession(claims, &user); err != nil {
		t.Fatal(err)
	}
	if _, err := service.VerifyRefreshToken(out.Data.RefreshToken); err != nil {
		t.Fatal(err)
	}
	post("/v1/auth/user/login/email", `{"email":"rider@example.com","password":"WrongPassword1!"}`, 401)
	post("/v1/auth/user/login/email", `{"email":"missing@example.com","password":"Password1!"}`, 401)
	post("/v1/auth/user/login/email", `{"email":"bad","password":"Password1!"}`, 400)
	post("/v1/auth/user/login", `{"username":"traveler","password":"Password1!"}`, 200)
}
