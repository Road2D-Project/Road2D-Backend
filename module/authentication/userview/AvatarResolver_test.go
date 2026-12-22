package userview_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"Road-To-Destination-BE/module/authentication/userview"
	groupResponse "Road-To-Destination-BE/module/group/model/response"
	"Road-To-Destination-BE/module/objectStorage"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type avatarReader struct {
	paths map[uuid.UUID]*string
	ids   []uuid.UUID
	calls int
}

func (r *avatarReader) FindAvatarPaths(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]*string, error) {
	r.calls++
	r.ids = ids
	return r.paths, nil
}

type avatarSigner struct {
	calls   int
	failure error
}

func (s *avatarSigner) DownloadURL(_ context.Context, namespace, path string) (string, error) {
	s.calls++
	if namespace != objectStorage.AvatarNamespace {
		return "", errors.New("wrong namespace")
	}
	return "https://images.example/view?attempt=" + string(rune('0'+s.calls)), s.failure
}

func TestResolverBatchesDeduplicatesAndRefreshesAvatars(t *testing.T) {
	id, missing := uuid.New(), uuid.New()
	path := id.String() + "/" + uuid.NewString() + ".png"
	reader := &avatarReader{paths: map[uuid.UUID]*string{id: &path}}
	signer := &avatarSigner{}
	resolver := userview.NewAvatarResolver(reader, signer)
	var first, duplicate, absent *string
	targets := []userview.AvatarTarget{{UserID: id, URL: &first}, {UserID: id, URL: &duplicate}, {UserID: missing, URL: &absent}}
	if err := resolver.Resolve(t.Context(), targets); err != nil {
		t.Fatal(err)
	}
	if reader.calls != 1 || len(reader.ids) != 2 || signer.calls != 1 || first == nil || duplicate == nil || *first != *duplicate || absent != nil {
		t.Fatalf("unexpected batch: reads=%d users=%d signs=%d", reader.calls, len(reader.ids), signer.calls)
	}
	previous := *first
	if err := resolver.Resolve(t.Context(), targets); err != nil {
		t.Fatal(err)
	}
	if *first == previous || reader.calls != 2 || signer.calls != 2 {
		t.Fatal("cached an expiring URL across responses")
	}
}

func TestResolverRejectsForeignKeysAndClearsStaleURLs(t *testing.T) {
	id := uuid.New()
	path := uuid.NewString() + "/" + uuid.NewString() + ".png"
	reader := &avatarReader{paths: map[uuid.UUID]*string{id: &path}}
	signer := &avatarSigner{}
	old := "https://old.example/view"
	value := &old
	err := userview.NewAvatarResolver(reader, signer).Resolve(t.Context(), []userview.AvatarTarget{{UserID: id, URL: &value}})
	if !errors.Is(err, objectStorage.ErrInvalidPath) || signer.calls != 0 || value != nil {
		t.Fatalf("foreign key was signed: %v", err)
	}
}

func TestResolverPropagatesSignerFailureWithoutReturningPartialURLs(t *testing.T) {
	id := uuid.New()
	path := id.String() + "/" + uuid.NewString() + ".png"
	failure := errors.New("signer unavailable")
	var value *string
	err := userview.NewAvatarResolver(&avatarReader{paths: map[uuid.UUID]*string{id: &path}}, &avatarSigner{failure: failure}).Resolve(t.Context(), []userview.AvatarTarget{{UserID: id, URL: &value}})
	if !errors.Is(err, failure) || value != nil {
		t.Fatalf("unexpected failure behavior: %v", err)
	}
}

func TestWriteJSONHydratesValueAndPointerResponses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	id := uuid.New()
	path := id.String() + "/" + uuid.NewString() + ".png"
	for _, pointer := range []bool{false, true} {
		reader := &avatarReader{paths: map[uuid.UUID]*string{id: &path}}
		resolver := userview.NewAvatarResolver(reader, &avatarSigner{})
		page := groupResponse.GroupMemberListResponse{Members: []groupResponse.GroupMemberResponse{{UserId: id, UserName: "author"}, {UserId: id, UserName: "author"}}}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/posts", nil)
		if pointer {
			userview.WriteJSON(c, 200, &page, resolver)
		} else {
			userview.WriteJSON(c, 200, page, resolver)
		}
		var decoded groupResponse.GroupMemberListResponse
		if err := json.Unmarshal(w.Body.Bytes(), &decoded); err != nil {
			t.Fatal(err)
		}
		if w.Code != 200 || len(decoded.Members) != 2 || decoded.Members[0].AvatarURL == nil || reader.calls != 1 || strings.Contains(w.Body.String(), path) {
			t.Fatalf("invalid hydrated response: %d %s", w.Code, w.Body.String())
		}
		if w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("signed response is cacheable")
		}
	}
}
