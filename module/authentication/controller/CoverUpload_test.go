package controller

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"Road-To-Destination-BE/module/authentication/model"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestCoverUploadSignsSeparateNamespaceAndRequiresValidMetadata(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := avatarTestController(t)
	user := &model.User{}
	user.ID = uuid.New()
	router := gin.New()
	router.POST("/cover", func(c *gin.Context) { c.Set("currentUser", user.AuthIdentity()) }, ctrl.HandleRequestCover())
	for _, tc := range []struct {
		query  string
		status int
	}{
		{"contentType=image/png", 400},
		{"contentType=image/png&sizeBytes=0", 400},
		{"contentType=image/heic&sizeBytes=100", 400},
		{"contentType=image/png&sizeBytes=5000001", 413},
		{"contentType=image/png&sizeBytes=1234", 200},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("POST", "/cover?"+tc.query, nil))
		if w.Code != tc.status {
			t.Fatalf("%s: %d %s", tc.query, w.Code, w.Body.String())
		}
		if w.Code != 200 {
			continue
		}
		var out struct {
			URL     string            `json:"url"`
			Path    string            `json:"path"`
			Headers map[string]string `json:"headers"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(out.URL)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(u.Path, "/profile-cover/"+user.ID.String()+"/") || !strings.HasPrefix(out.Path, user.ID.String()+"/") || out.Headers["Content-Length"] != "1234" {
			t.Fatal("cover upload did not preserve namespace, owner and exact size")
		}
	}
}

func TestCoverUploadRequiresAuthentication(t *testing.T) {
	ctrl := avatarTestController(t)
	router := gin.New()
	router.POST("/cover", ctrl.HandleRequestCover())
	router.POST("/cover/confirm", ctrl.HandleConfirmCover())
	router.DELETE("/cover", ctrl.HandleDeleteCover())
	for _, tc := range []struct{ method, path string }{{"POST", "/cover"}, {"POST", "/cover/confirm"}, {"DELETE", "/cover"}} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != 401 {
			t.Fatalf("%s %s: %d", tc.method, tc.path, w.Code)
		}
	}
}
