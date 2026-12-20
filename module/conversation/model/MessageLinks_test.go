package model

import (
	"reflect"
	"testing"
)

func TestExtractMessageLinks(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		want       []string
	}{
		{"none", "No link; example.com and mail@example.com are plain text", []string{}},
		{"schemes", "https://example.com/a?q=1&x=2 http://example.test/path", []string{"https://example.com/a?q=1&x=2", "http://example.test/path"}},
		{"www", "Xem WWW.example.com/place", []string{"https://WWW.example.com/place"}},
		{"case", "HTTPS://example.com", []string{"HTTPS://example.com"}},
		{"punctuation", "(https://example.com/a), [www.example.test].", []string{"https://example.com/a", "https://www.example.test"}},
		{"balanced", "Wiki https://en.wikipedia.org/wiki/Go_(programming_language).", []string{"https://en.wikipedia.org/wiki/Go_(programming_language)"}},
		{"markdown", "[bản đồ](https://example.com/map)", []string{"https://example.com/map"}},
		{"duplicates", "https://example.com https://example.com www.example.test", []string{"https://example.com", "https://www.example.test"}},
		{"delimiters", "<https://example.com> \"http://example.test\"\nwww.example.net", []string{"https://example.com", "http://example.test", "https://www.example.net"}},
		{"invalid", "https:// http://? www. javascript:alert(1) ftp://example.com name@www.example.com abchttps://example.com", []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExtractMessageLinks(tc.text); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
