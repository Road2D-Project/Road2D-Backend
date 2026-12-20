package share

import (
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestJoinMessageAcceptsLegacyBodiesAndValidatesOptionalIntroduction(t *testing.T) {
	for _, tc := range []struct {
		body    string
		status  int
		message string
	}{
		{"", 200, ""}, {`{}`, 200, ""}, {`{"message":"  hello admin  "}`, 200, "hello admin"},
		{`{"message":"` + strings.Repeat("x", 500) + `"}`, 200, strings.Repeat("x", 500)},
		{`null`, 400, ""}, {`[]`, 400, ""}, {`{"message":null}`, 400, ""}, {`{"message":7}`, 400, ""},
		{`{"message":"x","userId":"other"}`, 400, ""}, {`{} {}`, 400, ""},
		{`{"message":"\u0000"}`, 400, ""}, {`{"message":"` + strings.Repeat("x", 501) + `"}`, 400, ""},
	} {
		t.Run(tc.body[:min(len(tc.body), 35)], func(t *testing.T) {
			router := gin.New()
			router.POST("/join", func(c *gin.Context) {
				message, ok := DecodeJoinMessage(c)
				if ok {
					c.String(200, message)
				}
			})
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest("POST", "/join", strings.NewReader(tc.body)))
			if w.Code != tc.status || (w.Code == 200 && w.Body.String() != tc.message) {
				t.Fatalf("HTTP %d %q", w.Code, w.Body.String())
			}
		})
	}
}
