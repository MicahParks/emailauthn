package main

import (
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type token struct {
	header  map[string]any
	claims  map[string]any
	parts   []string
	encoded string
}

func parseToken(encoded string) (token, error) {
	parts := strings.Split(encoded, ".")
	if len(parts) != 3 {
		return token{}, errors.New("not a JWS compact serialization")
	}
	t := token{parts: parts, encoded: encoded}
	for i, into := range []*map[string]any{&t.header, &t.claims} {
		raw, err := base64.RawURLEncoding.DecodeString(parts[i])
		if err != nil {
			return token{}, err
		}
		if err := json.Unmarshal(raw, into); err != nil {
			return token{}, err
		}
	}
	return t, nil
}

func (t token) str(claim string) string {
	value, _ := t.claims[claim].(string)
	return value
}

func (t token) user(project string) string {
	return project + "/users/" + t.str("sub")
}

func (t token) session(project string) string {
	return t.user(project) + "/sessions/" + t.str("sid")
}

func segment(value any) string {
	raw, _ := json.Marshal(value)
	return base64.RawURLEncoding.EncodeToString(raw)
}

func forgeTokens(real token) (map[string]string, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	claims := map[string]any{}
	for name, value := range real.claims {
		claims[name] = value
	}
	claims["exp"] = time.Now().Add(10 * time.Minute).Unix()
	payload := segment(claims)
	kid, _ := real.header["kid"].(string)

	rs256 := segment(map[string]any{"alg": "RS256", "typ": "at+jwt", "kid": kid}) + "." + payload
	digest := sha256.Sum256([]byte(rs256))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return nil, err
	}

	hs256 := segment(map[string]any{"alg": "HS256", "typ": "at+jwt", "kid": kid}) + "." + payload
	mac := hmac.New(sha256.New, []byte(kid))
	mac.Write([]byte(hs256))

	tampered := map[string]any{}
	for name, value := range real.claims {
		tampered[name] = value
	}
	tampered["email"] = "attacker@example.com"
	tampered["sub"] = "01a1be04-8115-74e4-ba7b-cc8079db2e6e"

	return map[string]string{
		"a foreign key under the real kid": rs256 + "." + base64.RawURLEncoding.EncodeToString(signature),
		"alg none":                         segment(map[string]any{"alg": "none", "typ": "at+jwt"}) + "." + payload + ".",
		"HS256":                            hs256 + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)),
		"a tampered payload":               real.parts[0] + "." + segment(tampered) + "." + real.parts[2],
		"garbage":                          "not-a-token",
	}, nil
}
