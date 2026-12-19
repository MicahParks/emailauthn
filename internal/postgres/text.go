package postgres

import (
	"strings"
	"unicode/utf8"
)

// Text makes a string from outside one a TEXT or JSONB column accepts, which
// refuse NUL and invalid UTF-8, cut to at most limit bytes between runes.
func Text(raw string, limit int) string {
	s := strings.ReplaceAll(strings.ToValidUTF8(raw, "\uFFFD"), "\x00", "")
	if len(s) <= limit {
		return s
	}
	for !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:limit]
}
