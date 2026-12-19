package wire

import (
	"testing"
	"time"
	"unicode/utf8"
)

func TestSecretHint(t *testing.T) {
	tests := map[string]struct {
		secret, want string
	}{
		"empty":                {secret: "", want: ""},
		"eleven characters":    {secret: "abcdefghijk", want: ""},
		"twelve characters":    {secret: "abcdefghijkl", want: "ijkl"},
		"a token":              {secret: "re_123456789_wxyz", want: "wxyz"},
		"surrounding space":    {secret: "  re_123456789_wxyz\n", want: "wxyz"},
		"multibyte characters": {secret: "secret-value-ñçüé", want: "ñçüé"},
		"a PEM key":            {secret: "-----BEGIN PRIVATE KEY-----\nMIGTAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBHkwdwIBAQQg\n-----END PRIVATE KEY-----\n", want: "AQQg"},
		"a short PEM body":     {secret: "-----END PRIVATE KEY-----", want: ""},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := SecretHint(tc.secret)
			if got != tc.want {
				t.Fatalf("SecretHint(%q) = %q, want %q", tc.secret, got, tc.want)
			}
			if utf8.RuneCountInString(got) > 4 {
				t.Fatalf("the hint %q is longer than four characters", got)
			}
		})
	}
}

func TestEtag(t *testing.T) {
	at := time.Date(2026, 12, 12, 10, 0, 0, 123456000, time.UTC)
	tests := map[string]struct {
		a, b time.Time
		same bool
	}{
		"the same instant":    {a: at, b: at.In(time.FixedZone("EST", -5*3600)), same: true},
		"a microsecond later": {a: at, b: at.Add(time.Microsecond), same: false},
		"a nanosecond later":  {a: at, b: at.Add(time.Nanosecond), same: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if (Etag(tc.a) == Etag(tc.b)) != tc.same {
				t.Fatalf("Etag(%v) = %s, Etag(%v) = %s", tc.a, Etag(tc.a), tc.b, Etag(tc.b))
			}
		})
	}
	if got := Etag(time.UnixMicro(36)); got != `"10"` {
		t.Fatalf("Etag of 36µs = %s, want the quoted base-36 microseconds", got)
	}
}
