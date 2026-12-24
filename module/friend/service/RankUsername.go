package service

import (
	"Road-To-Destination-BE/module/share/search"
	"strings"
	"unicode"
)

const (
	usernameExact    = 0
	usernamePrefix   = 1
	usernameContains = 2

	// phoneExact sorts ahead of every username score.
	// It is only assigned when the stored number equals the full query.
	phoneExact = -1

	// searchLimit is the page returned to the client.
	// Upgrade later: cursor pagination instead of this hard cut.
	searchLimit = 20

	maxSearchQueryLen = 64
)

// rankUsername scores an accent-insensitive name against a normalized query.
func rankUsername(query, username string) (int, bool) {
	name := search.Normalize(username)
	switch {
	case query == "":
		return 0, false
	case name == query:
		return usernameExact, true
	case strings.HasPrefix(name, query):
		return usernamePrefix, true
	case strings.Contains(name, query):
		return usernameContains, true
	default:
		return 0, false
	}
}

func normalizeSearchQuery(raw string) string {
	return search.Normalize(raw)
}

// likeContains builds an ILIKE pattern. % and _ in the query are literals.
func likeContains(query string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query)
	return "%" + escaped + "%"
}

// exactPhoneQuery returns digits to compare with users.number_phone.
// The match is equality of the whole stored number, never a prefix or substring.
// Spaces, hyphens, and a leading plus are stripped only when every other
// character is a digit. A query that contains letters is not a phone lookup.
// Do not change the caller to LIKE or pg_trgm on number_phone.
func exactPhoneQuery(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var digits strings.Builder
	for _, r := range trimmed {
		switch {
		case unicode.IsDigit(r):
			digits.WriteRune(r)
		case r == ' ' || r == '-' || r == '+':
			continue
		default:
			return ""
		}
	}
	value := digits.String()
	if len(value) == 11 && strings.HasPrefix(value, "84") {
		return "0" + value[2:]
	}
	return value
}
