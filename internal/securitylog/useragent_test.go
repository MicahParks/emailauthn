package securitylog

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestUserAgent(t *testing.T) {
	tests := map[string]struct {
		raw  string
		want string
	}{
		"short":                   {raw: "Mozilla/5.0 (X11; Linux x86_64)", want: "Mozilla/5.0 (X11; Linux x86_64)"},
		"empty":                   {raw: "", want: ""},
		"at the bound":            {raw: strings.Repeat("a", maxUserAgent), want: strings.Repeat("a", maxUserAgent)},
		"long":                    {raw: strings.Repeat("a", 1<<20), want: strings.Repeat("a", maxUserAgent)},
		"a rune across the bound": {raw: "a" + strings.Repeat("é", maxUserAgent), want: "a" + strings.Repeat("é", (maxUserAgent-1)/2)},
		"invalid UTF-8":           {raw: "Mozilla\xff/5.0", want: "Mozilla�/5.0"},
		"NUL":                     {raw: "Mozilla\x00/5.0", want: "Mozilla/5.0"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := UserAgent(tc.raw)
			if got != tc.want || len(got) > maxUserAgent || !utf8.ValidString(got) {
				t.Fatalf("UserAgent() = %q (%d bytes), want %q", got, len(got), tc.want)
			}
		})
	}
}
