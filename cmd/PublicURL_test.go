package cmd

import (
	"os"
	"testing"
)

func TestSetPublicURL(t *testing.T) {
	t.Setenv("APP_PUBLIC_URL", "https://from-env.example")
	for _, tc := range []struct{ input, want string }{
		{"https://api.example.com/", "https://api.example.com"},
		{"0", "http://localhost:8080"},
		{"", "http://localhost:8080"},
	} {
		if err := setPublicURL(tc.input); err != nil {
			t.Fatal(err)
		}
		if got := os.Getenv("APP_PUBLIC_URL"); got != tc.want {
			t.Fatalf("%q: got %q, want %q", tc.input, got, tc.want)
		}
	}
	for _, input := range []string{"example.com", "ftp://example.com", "https://user:password@example.com", "https://example.com/?a=b", "https://example.com/#fragment"} {
		if err := setPublicURL(input); err == nil {
			t.Fatalf("accepted %q", input)
		}
	}
}
