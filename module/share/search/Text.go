// Package search defines the shared Vietnamese phrase-search contract for Go
// inputs and PostgreSQL fields. It does not interpret SQL wildcards from users.
package search

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const MaxQueryRunes = 256

var ErrInvalidQuery = errors.New("search query must be valid UTF-8 and at most 256 characters after normalization")

var accents = []struct {
	plain string
	forms string
}{
	{"a", "àáạảãâầấậẩẫăằắặẳẵÀÁẠẢÃÂẦẤẬẨẪĂẰẮẶẲẴ"},
	{"e", "èéẹẻẽêềếệểễÈÉẸẺẼÊỀẾỆỂỄ"},
	{"i", "ìíịỉĩÌÍỊỈĨ"},
	{"o", "òóọỏõôồốộổỗơờớợởỡÒÓỌỎÕÔỒỐỘỔỖƠỜỚỢỞỠ"},
	{"u", "ùúụủũưừứựửữÙÚỤỦŨƯỪỨỰỬỮ"},
	{"y", "ỳýỵỷỹỲÝỴỶỸ"},
	{"d", "đĐ"},
}

// These are the whitespace code points recognized by strings.Fields/IsSpace.
const whitespace = "\t\n\v\f\r \u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000"

func replacements() (string, string) {
	var from, to strings.Builder
	for _, group := range accents {
		for _, character := range group.forms {
			from.WriteRune(character)
			to.WriteString(group.plain)
		}
	}
	for _, character := range whitespace {
		from.WriteRune(character)
		to.WriteByte(' ')
	}
	return from.String(), to.String()
}

var replace = func() *strings.Replacer {
	from, to := replacements()
	target := []rune(to)
	pairs := make([]string, 0, len(target)*2)
	for i, character := range []rune(from) {
		pairs = append(pairs, string(character), string(target[i]))
	}
	return strings.NewReplacer(pairs...)
}()

func Normalize(value string) string {
	return strings.Join(strings.Fields(strings.ToLower(replace.Replace(norm.NFC.String(value)))), " ")
}

func ParseQuery(value string) (string, error) {
	if !utf8.ValidString(value) {
		return "", ErrInvalidQuery
	}
	value = Normalize(value)
	if utf8.RuneCountInString(value) > MaxQueryRunes {
		return "", ErrInvalidQuery
	}
	return value, nil
}

// Scope preserves existing cursors for empty searches and binds nonempty queries
// using a fixed-size identifier, including when the keyword contains Unicode.
func Scope(scope, query string) string {
	if query == "" {
		return scope
	}
	sum := sha256.Sum256([]byte(query))
	return scope + "/q/" + hex.EncodeToString(sum[:])
}

// SQLDefinition uses the required unaccent extension in its installed schema,
// including installations outside public. Keep this STABLE: dictionary rules
// can change. NFC handles decomposed Vietnamese, including stacked tone marks.
func SQLDefinition(schema string) string {
	quote := func(value string) string { return "'" + strings.ReplaceAll(value, "'", "''") + "'" }
	identifier := `"` + strings.ReplaceAll(schema, `"`, `""`) + `"`
	dictionary := identifier + `."unaccent"`
	return fmt.Sprintf(`CREATE OR REPLACE FUNCTION road2d_search_text(value text)
 RETURNS text LANGUAGE sql STABLE STRICT AS $road2d_search$
 SELECT btrim(regexp_replace(lower(translate(%s.unaccent(%s::regdictionary, normalize(value, NFC)), %s, %s)), ' +', ' ', 'g'))
 $road2d_search$`, identifier, quote(dictionary), quote(whitespace), quote(strings.Repeat(" ", utf8.RuneCountInString(whitespace))))
}

// Escape after DB normalization so even characters expanded by unaccent remain
// literal search input, rather than becoming LIKE wildcards.
func SQLPatternDefinition() string {
	return `CREATE OR REPLACE FUNCTION road2d_search_pattern(value text)
 RETURNS text LANGUAGE sql STABLE STRICT AS $road2d_pattern$
 SELECT '%' || replace(replace(replace(road2d_search_text(value), E'\\', E'\\\\'), '%', E'\\%'), '_', E'\\_') || '%'
 $road2d_pattern$`
}
