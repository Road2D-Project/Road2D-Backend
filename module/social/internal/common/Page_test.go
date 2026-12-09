package common_test

import (
	common2 "Road-To-Destination-BE/module/social/internal/common"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCursorBindsViewerQueryAndSigningKey(t *testing.T) {
	codec, err := common2.NewCursorCodec([]byte(strings.Repeat("a", 32)))
	if err != nil {
		t.Fatal(err)
	}
	key := common2.Boundary{CreatedAt: time.Now().UTC().Truncate(time.Microsecond), ID: uuid.New()}
	token, err := codec.Encode("feed/viewer-1/explore", key)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := codec.Decode("feed/viewer-1/explore", token)
	if err != nil || decoded.ID != key.ID || !decoded.CreatedAt.Equal(key.CreatedAt) {
		t.Fatalf("roundtrip: %+v %v", decoded, err)
	}
	for _, scope := range []string{"feed/viewer-2/explore", "feed/viewer-1/home", "posts/viewer-1/explore"} {
		if _, err := codec.Decode(scope, token); !errors.Is(err, common2.ErrInvalidCursor) {
			t.Fatalf("cursor accepted wrong scope %s", scope)
		}
	}
	other, err := common2.NewCursorCodec([]byte(strings.Repeat("b", 32)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Decode("feed/viewer-1/explore", token); !errors.Is(err, common2.ErrInvalidCursor) {
		t.Fatal("cursor accepted another signing key")
	}
	for _, invalid := range []string{token + "tamper", "bad", strings.Repeat("a", 2049), "a.b.c"} {
		if _, err := codec.Decode("feed/viewer-1/explore", invalid); !errors.Is(err, common2.ErrInvalidCursor) {
			t.Fatal("invalid cursor accepted")
		}
	}
}
