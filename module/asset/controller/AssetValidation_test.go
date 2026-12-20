package controller

import (
	"Road-To-Destination-BE/middleware"
	authModel "Road-To-Destination-BE/module/authentication/model"
	"Road-To-Destination-BE/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAssetInvalidRequestStopsBeforeUsingDatabaseOrStorage(t *testing.T) {
	ctrl := &MediaAssetController{}
	for _, body := range []string{`{`, `{"contentType":"image/png","assetName":"a.png","sizeBytes":331}`} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("currentUser", (&authModel.User{Base: utils.Base{ID: uuid.New()}}).AuthIdentity())
		c.Request = httptest.NewRequest("POST", "/assets/upload", strings.NewReader(body))
		ctrl.HandleUploadAsset()(c)
		if w.Code != 400 || !strings.Contains(w.Body.String(), "invalid upload request") {
			t.Fatalf("response=%d %s", w.Code, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("currentUser", (&authModel.User{Base: utils.Base{ID: uuid.New()}}).AuthIdentity())
	c.Params = gin.Params{{Key: "assetsId", Value: "not-a-uuid"}}
	c.Request = httptest.NewRequest("POST", "/assets/not-a-uuid/confirm", nil)
	ctrl.HandleConfirm()(c)
	if w.Code != 400 {
		t.Fatalf("invalid UUID: %d", w.Code)
	}
}

func TestAssetRoutesRequireAuthenticationIncludingConfirm(t *testing.T) {
	router := gin.New()
	NewAssetMediaController(nil, middleware.NewAuthenticationMiddleware(nil), nil).RegisterRoutes(router.Group("/v1"))
	for _, route := range [][2]string{{"POST", "/v1/assets/upload"}, {"POST", "/v1/assets/" + uuid.NewString() + "/confirm"}, {"GET", "/v1/assets/" + uuid.NewString()}, {"DELETE", "/v1/assets/" + uuid.NewString()}} {
		method, path := route[0], route[1]
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, nil)
		router.ServeHTTP(w, req)
		if w.Code != 401 {
			t.Fatalf("%s accepted anonymous request: %d", path, w.Code)
		}
	}
	if len(router.Routes()) != 4 {
		t.Fatal("expected upload, confirm, GET and DELETE routes")
	}
}
