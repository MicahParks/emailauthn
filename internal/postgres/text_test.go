package postgres

import (
	"strings"
	"testing"
)

func TestText(t *testing.T) {
	const limit = 8
	tests := map[string]struct {
		raw  string
		want string
	}{
		"short":                         {raw: "Mozilla", want: "Mozilla"},
		"empty":                         {raw: "", want: ""},
		"at the limit":                  {raw: strings.Repeat("a", limit), want: strings.Repeat("a", limit)},
		"long":                          {raw: strings.Repeat("a", 1<<20), want: strings.Repeat("a", limit)},
		"a rune across the limit":       {raw: "a" + strings.Repeat("é", limit), want: "aééé"},
		"invalid UTF-8":                 {raw: "a\xffb", want: "a\uFFFDb"},
		"a replacement past the limit":  {raw: "aaaaaaa\xff", want: "aaaaaaa"},
		"NUL":                           {raw: "o\x00k\x00", want: "ok"},
		"NUL that held it at the limit": {raw: "aaaa\x00aaaa", want: "aaaaaaaa"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := Text(tc.raw, limit); got != tc.want {
				t.Fatalf("Text() = %q, want %q", got, tc.want)
			}
		})
	}
}
