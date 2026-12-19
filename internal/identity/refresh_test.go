package identity

import (
	"crypto/hmac"
	"testing"
	"uuid"

	"github.com/MicahParks/emailauthn/internal/secret"
)

func TestRefreshToken(t *testing.T) {
	session := uuid.NewV7()
	seed := secret.Bytes(refreshSeedSize)
	token := encodeRefreshToken(session, seed, 7)
	gotSession, counter, mac, ok := decodeRefreshToken(token)
	if !ok || gotSession != session || counter != 7 {
		t.Fatalf("decode = %v %d %v", gotSession, counter, ok)
	}
	if !hmac.Equal(mac, refreshMAC(seed, 7)) {
		t.Fatal("MAC does not verify against its own seed")
	}
	if hmac.Equal(mac, refreshMAC(seed, 8)) {
		t.Fatal("MAC verifies for another counter")
	}
	if hmac.Equal(mac, refreshMAC(secret.Bytes(refreshSeedSize), 7)) {
		t.Fatal("MAC verifies for another seed")
	}
	if encodeRefreshToken(session, seed, 7) != token {
		t.Fatal("the token for one counter is not stable")
	}
	for name, bad := range map[string]string{
		"empty":        "",
		"wrong prefix": "ea_lt_" + token[len(refreshPrefix):],
		"truncated":    token[:len(token)-4],
		"not base64":   refreshPrefix + "!!!",
		"extended":     token + "AAAA",
	} {
		if _, _, _, ok := decodeRefreshToken(bad); ok {
			t.Errorf("%s token decoded", name)
		}
	}
}

func TestNormalizeEmail(t *testing.T) {
	tests := map[string]struct {
		in      string
		want    string
		wantErr bool
	}{
		"plain":              {in: "user@example.com", want: "user@example.com"},
		"case and space":     {in: "  User@Example.COM ", want: "user@example.com"},
		"plus tag":           {in: "user+tag@example.com", want: "user+tag@example.com"},
		"subdomain":          {in: "a@mail.example.co.uk", want: "a@mail.example.co.uk"},
		"display name":       {in: "User <user@example.com>", wantErr: true},
		"no domain dot":      {in: "user@localhost", wantErr: true},
		"no at":              {in: "user.example.com", wantErr: true},
		"two addresses":      {in: "a@example.com,b@example.com", wantErr: true},
		"empty":              {in: "", wantErr: true},
		"trailing dot":       {in: "user@example.com.", wantErr: true},
		"header injection":   {in: "user@example.com\r\nBcc: x@evil.test", wantErr: true},
		"quoted local part":  {in: `"a b"@example.com`, wantErr: true},
		"long local part":    {in: string(make([]byte, 0)) + repeat("a", 65) + "@example.com", wantErr: true},
		"too long":           {in: repeat("a", 60) + "@" + repeat("b", 200) + ".com", wantErr: true},
		"leading dot domain": {in: "user@.example.com", wantErr: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := NormalizeEmail(tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("NormalizeEmail(%q) error = %v, wantErr %v", tc.in, err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("NormalizeEmail(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func repeat(s string, n int) string {
	out := make([]byte, 0, len(s)*n)
	for range n {
		out = append(out, s...)
	}
	return string(out)
}
