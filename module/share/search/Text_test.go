package search

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/text/unicode/norm"
)

func TestNormalizeVietnamesePhraseAndUnicodeWhitespace(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"  GÒ\t CÔNG\u00a0", "go cong"},
		{"Đường về ĐÀ NẴNG", "duong ve da nang"},
		{norm.NFD.String("Bến Thành"), "ben thanh"},
		{"a\u2003\u202fb\n c", "a b c"},
		{whitespace, ""},
		{"100%_\\'", "100%_\\'"},
	} {
		if got := Normalize(tc.input); got != tc.want {
			t.Fatalf("Normalize(%q)=%q want=%q", tc.input, got, tc.want)
		}
	}
	for _, bad := range []string{strings.Repeat("a", MaxQueryRunes+1), string([]byte{0xff})} {
		if _, err := ParseQuery(bad); !errors.Is(err, ErrInvalidQuery) {
			t.Fatalf("invalid query accepted: %v", err)
		}
	}
	if value, err := ParseQuery(strings.Repeat(" ", 300) + "Gò Công"); err != nil || value != "go cong" {
		t.Fatalf("trim before length check: %q %v", value, err)
	}
}

func TestSearchScopePreservesEmptyAndBindsNormalizedKeywords(t *testing.T) {
	if Scope("feed/viewer", "") != "feed/viewer" {
		t.Fatal("empty search changed existing cursor scope")
	}
	if Scope("feed/viewer", Normalize("Gò Công")) != Scope("feed/viewer", Normalize("  GO  CÔNG ")) {
		t.Fatal("equivalent queries use different cursor scopes")
	}
	if Scope("feed/viewer", "go cong") == Scope("feed/viewer", "ben thanh") {
		t.Fatal("different queries share cursor scope")
	}
}
