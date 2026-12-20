package httpx

import (
	"net/http/httptest"
	"testing"

	"Road-To-Destination-BE/utils/enum"
	"github.com/gin-gonic/gin"
)

func TestParsePostTypeQueryRejectsInvalidEmptyAndRepeatedTypes(t *testing.T) {
	for _, tc := range []struct {
		query string
		valid bool
		want  *enum.PostType
	}{
		{"", true, nil},
		{"?type=common", true, new(enum.PostTypeCommon)},
		{"?type=experiment", true, new(enum.PostTypeExperiment)},
		{"?type=", false, nil},
		{"?type=unknown", false, nil},
		{"?type=common&type=experiment", false, nil},
		{"?type=common&type=common", false, nil},
	} {
		t.Run(tc.query, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest("GET", "/posts"+tc.query, nil)
			got, ok := ParsePostTypeQuery(c)
			if ok != tc.valid || (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("got %v, %v; want %v, %v", got, ok, tc.want, tc.valid)
			}
			if !ok && recorder.Code != 400 {
				t.Fatalf("invalid type returned HTTP %d", recorder.Code)
			}
		})
	}
}
