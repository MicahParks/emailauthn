package apikey

import (
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"
)

func TestGeneratePersonalAccessToken(t *testing.T) {
	token, prefix := GeneratePersonalAccessToken()
	body, ok := strings.CutPrefix(token, PersonalAccessTokenPrefix)
	if !ok || !IsPersonalAccessToken(token) || IsBootstrapToken(token) || LooksLikeKey(token) {
		t.Fatalf("token %q has the wrong prefix", token)
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil || len(raw) != tokenBytes {
		t.Fatalf("token body %q is not %d bytes of base64url: %v", body, tokenBytes, err)
	}
	if !strings.HasPrefix(token, prefix) || len(prefix) != len(PersonalAccessTokenPrefix)+prefixVisible {
		t.Fatalf("prefix %q does not open token %q", prefix, token)
	}
	if other, _ := GeneratePersonalAccessToken(); other == token {
		t.Fatal("two tokens are the same")
	}
}

func TestBootstrapToken(t *testing.T) {
	token, sum := GenerateBootstrapToken()
	digest, err := hex.DecodeString(sum)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := GenerateBootstrapToken()
	tests := map[string]struct {
		token string
		sum   []byte
		want  bool
	}{
		"its own sum":     {token: token, sum: digest, want: true},
		"another token":   {token: other, sum: digest},
		"no sum":          {token: token},
		"a short sum":     {token: token, sum: digest[:16]},
		"not a bootstrap": {token: strings.Replace(token, BootstrapTokenPrefix, PersonalAccessTokenPrefix, 1), sum: digest},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := MatchesBootstrapToken(tc.token, tc.sum); got != tc.want {
				t.Fatalf("MatchesBootstrapToken = %v, want %v", got, tc.want)
			}
		})
	}
}
