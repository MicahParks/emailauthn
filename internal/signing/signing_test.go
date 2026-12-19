package signing

import (
	"crypto"
	"crypto/ecdsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestSignVerify(t *testing.T) {
	const issuer = "https://auth.example.com/api/projects/project"
	for _, alg := range Algorithms {
		t.Run(string(alg), func(t *testing.T) {
			privateDER, publicJWK, err := Generate(alg, "kid-1")
			if err != nil {
				t.Fatal(err)
			}
			key, err := ParsePrivate("kid-1", alg, privateDER)
			if err != nil {
				t.Fatal(err)
			}
			public, err := ParsePublicJWK(publicJWK)
			if err != nil {
				t.Fatal(err)
			}
			otherDER, _, err := Generate(alg, "kid-1")
			if err != nil {
				t.Fatal(err)
			}
			other, err := ParsePrivate("kid-1", alg, otherDER)
			if err != nil {
				t.Fatal(err)
			}
			lookup := func(kid string) (crypto.PublicKey, bool) { return public, kid == "kid-1" }
			valid := func() map[string]any {
				return map[string]any{"iss": issuer, "sub": "user-1", "exp": time.Now().Add(time.Minute).Unix()}
			}
			tests := map[string]struct {
				key     Key
				typ     string
				claims  map[string]any
				mangle  func(string) string
				wantErr bool
			}{
				"valid":        {key: key, claims: valid()},
				"an ID token":  {key: key, typ: TypeIDToken, claims: valid(), wantErr: true},
				"no type":      {key: key, typ: "-", claims: valid(), wantErr: true},
				"expired":      {key: key, claims: map[string]any{"iss": issuer, "exp": time.Now().Add(-time.Minute).Unix()}, wantErr: true},
				"no expiry":    {key: key, claims: map[string]any{"iss": issuer}, wantErr: true},
				"wrong issuer": {key: key, claims: map[string]any{"iss": "https://evil.example", "exp": time.Now().Add(time.Minute).Unix()}, wantErr: true},
				"wrong key":    {key: other, claims: valid(), wantErr: true},
				"unknown kid":  {key: Key{ID: "kid-2", Algorithm: alg, Signer: key.Signer}, claims: valid(), wantErr: true},
				"tampered": {key: key, claims: valid(), mangle: func(s string) string {
					i := strings.LastIndex(s, ".") + 1
					flipped := byte('A')
					if s[i] == flipped {
						flipped = 'B'
					}
					return s[:i] + string(flipped) + s[i+1:]
				}, wantErr: true},
				"unsigned":    {key: key, claims: valid(), mangle: func(s string) string { return s[:strings.LastIndex(s, ".")+1] }, wantErr: true},
				"not a token": {key: key, claims: valid(), mangle: func(string) string { return "nope" }, wantErr: true},
				"alg none header": {key: key, claims: valid(), mangle: func(s string) string {
					return "eyJhbGciOiJub25lIiwia2lkIjoia2lkLTEifQ" + s[strings.Index(s, "."):strings.LastIndex(s, ".")+1]
				}, wantErr: true},
			}
			for name, tc := range tests {
				t.Run(name, func(t *testing.T) {
					typ := TypeAccess
					if tc.typ != "" {
						typ = tc.typ
					}
					token, err := Sign(tc.key, typ, tc.claims)
					if err != nil {
						t.Fatal(err)
					}
					if tc.typ == "-" {
						token = stripType(t, token)
					}
					if tc.mangle != nil {
						token = tc.mangle(token)
					}
					claims, err := Verify(token, issuer, TypeAccess, time.Now(), lookup)
					if tc.wantErr {
						if !errors.Is(err, ErrInvalidToken) {
							t.Fatalf("Verify error = %v, want ErrInvalidToken", err)
						}
						return
					}
					if err != nil {
						t.Fatal(err)
					}
					if claims["sub"] != "user-1" {
						t.Fatalf("claims = %v", claims)
					}
				})
			}
		})
	}
}

func stripType(t *testing.T, token string) string {
	t.Helper()
	parts := strings.Split(token, ".")
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatal(err)
	}
	header := map[string]any{}
	if err := json.Unmarshal(raw, &header); err != nil {
		t.Fatal(err)
	}
	delete(header, "typ")
	raw, err = json.Marshal(header)
	if err != nil {
		t.Fatal(err)
	}
	parts[0] = base64.RawURLEncoding.EncodeToString(raw)
	return strings.Join(parts, ".")
}

func TestVerifyIgnoringExpiry(t *testing.T) {
	const issuer = "https://auth.example.com/api/projects/project"
	der, jwk, err := Generate(ES256, "kid-1")
	if err != nil {
		t.Fatal(err)
	}
	key, err := ParsePrivate("kid-1", ES256, der)
	if err != nil {
		t.Fatal(err)
	}
	public, err := ParsePublicJWK(jwk)
	if err != nil {
		t.Fatal(err)
	}
	lookup := func(kid string) (crypto.PublicKey, bool) { return public, kid == "kid-1" }
	tests := map[string]struct {
		typ     string
		claims  map[string]any
		wantErr bool
	}{
		"expired ID token":  {typ: TypeIDToken, claims: map[string]any{"iss": issuer, "sub": "u", "exp": time.Now().Add(-time.Hour).Unix()}},
		"no expiry":         {typ: TypeIDToken, claims: map[string]any{"iss": issuer, "sub": "u"}},
		"an access token":   {typ: TypeAccess, claims: map[string]any{"iss": issuer, "sub": "u", "exp": time.Now().Add(time.Hour).Unix()}, wantErr: true},
		"another issuer":    {typ: TypeIDToken, claims: map[string]any{"iss": "https://evil.example", "sub": "u"}, wantErr: true},
		"no issuer":         {typ: TypeIDToken, claims: map[string]any{"sub": "u"}, wantErr: true},
		"not yet valid too": {typ: TypeIDToken, claims: map[string]any{"iss": issuer, "sub": "u", "nbf": time.Now().Add(time.Hour).Unix()}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			token, err := Sign(key, tc.typ, tc.claims)
			if err != nil {
				t.Fatal(err)
			}
			claims, err := VerifyIgnoringExpiry(token, issuer, TypeIDToken, lookup)
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidToken) {
					t.Fatalf("error = %v, want ErrInvalidToken", err)
				}
				return
			}
			if err != nil || claims["sub"] != "u" {
				t.Fatalf("claims %v, error %v", claims, err)
			}
		})
	}
}

func TestES256JWK(t *testing.T) {
	for range 20 {
		der, jwk, err := Generate(ES256, "kid")
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]string
		if err := json.Unmarshal(jwk, &out); err != nil {
			t.Fatal(err)
		}
		if out["kty"] != "EC" || out["crv"] != "P-256" || out["alg"] != "ES256" || out["use"] != "sig" || len(out["x"]) != 43 || len(out["y"]) != 43 {
			t.Fatalf("unexpected JWK %s", jwk)
		}
		key, err := ParsePrivate("kid", ES256, der)
		if err != nil {
			t.Fatal(err)
		}
		public, err := ParsePublicJWK(jwk)
		if err != nil {
			t.Fatal(err)
		}
		if !public.(*ecdsa.PublicKey).Equal(key.Signer.Public()) {
			t.Fatal("the JWK does not hold the private key's public half")
		}
	}
}

func TestParsePublicJWK(t *testing.T) {
	ec := func(crv, x, y string) string {
		return `{"kty":"EC","crv":"` + crv + `","x":"` + x + `","y":"` + y + `"}`
	}
	const (
		x = "f83OJ3D2xF1Bg8vub9tLe1gHMzV76e8Tus9uPHvRVEU"
		y = "x_FEzRu9m36HLN_tue659LNpXW6pCyStikYjKIWI5a0"
	)
	tests := map[string]struct {
		jwk string
		ok  bool
	}{
		"P-256":                 {jwk: ec("P-256", x, y), ok: true},
		"P-384":                 {jwk: ec("P-384", x, y)},
		"a point off the curve": {jwk: ec("P-256", x, x)},
		"a short coordinate":    {jwk: ec("P-256", x[:20], y)},
		"Ed25519":               {jwk: `{"kty":"OKP","crv":"Ed25519","x":"11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo"}`, ok: true},
		"X25519":                {jwk: `{"kty":"OKP","crv":"X25519","x":"11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo"}`},
		"a symmetric key":       {jwk: `{"kty":"oct","k":"c2VjcmV0"}`},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := ParsePublicJWK([]byte(tc.jwk)); (err == nil) != tc.ok {
				t.Fatalf("ParsePublicJWK = %v, want ok %v", err, tc.ok)
			}
		})
	}
}
