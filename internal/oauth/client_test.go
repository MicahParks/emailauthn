package oauth

import (
	"cmp"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestClientAllows(t *testing.T) {
	client := Client{RedirectURIs: []string{"http://localhost/callback", "http://127.0.0.1/callback", "http://[::1]/callback", "https://app.example/callback"}}
	tests := map[string]bool{
		"https://app.example/callback":            true,
		"http://localhost/callback":               true,
		"http://localhost:53124/callback":         true,
		"http://127.0.0.1:8080/callback":          true,
		"http://[::1]:8080/callback":              true,
		"https://app.example:8443/callback":       false,
		"https://app.example/callback?x=1":        false,
		"http://localhost:53124/other":            false,
		"http://localhost:53124/callback?x=1":     false,
		"http://user@localhost:53124/callback":    false,
		"http://localhost.evil.example/callback":  false,
		"https://localhost:53124/callback":        false,
		"http://127.0.0.2:8080/callback":          false,
		"http://app.example/callback":             false,
		"https://app.example/callback/../payment": false,
	}
	for uri, want := range tests {
		t.Run(uri, func(t *testing.T) {
			if got := client.Allows(uri); got != want {
				t.Fatalf("Allows(%s) = %v, want %v", uri, got, want)
			}
		})
	}
}

func TestValidateClientID(t *testing.T) {
	tests := map[string]bool{
		"https://claude.ai/oauth/claude-code-client-metadata": true,
		"https://app.example:8443/client.json?v=2":            true,
		"https://app.example/":                                true,
		"https://app.example":                                 false,
		"http://app.example/client.json":                      false,
		"https://user:pass@app.example/client.json":           false,
		"https://app.example/client.json#fragment":            false,
		"https://app.example/a/./client.json":                 false,
		"https://app.example/a/../client.json":                false,
		"app.example/client.json":                             false,
		"":                                                    false,
		"https://app.example/" + strings.Repeat("a", 2000):    false,
	}
	for id, want := range tests {
		t.Run(id, func(t *testing.T) {
			if err := validateClientID(id); (err == nil) != want {
				t.Fatalf("validateClientID(%s) = %v, want valid %v", id, err, want)
			}
		})
	}
}

func TestCacheLifetime(t *testing.T) {
	tests := map[string]time.Duration{
		"":                              defaultClientTTL,
		"public":                        defaultClientTTL,
		"max-age=60":                    time.Minute,
		"public, max-age=3600":          time.Hour,
		"max-age=0":                     0,
		"max-age=31536000":              maxClientTTL,
		"max-age=soon":                  defaultClientTTL,
		"no-store":                      0,
		"max-age=600, no-cache":         0,
		"Max-Age=120, must-revalidate":  2 * time.Minute,
		"private, max-age=-5":           defaultClientTTL,
		"s-maxage=10, stale-if-error=5": defaultClientTTL,
	}
	for header, want := range tests {
		t.Run(header, func(t *testing.T) {
			if got := cacheLifetime(header); got != want {
				t.Fatalf("cacheLifetime(%q) = %v, want %v", header, got, want)
			}
		})
	}
}

type documents struct {
	cache string
	hits  int
}

func (d *documents) RoundTrip(r *http.Request) (*http.Response, error) {
	d.hits++
	body := `{"client_id":"` + r.URL.String() + `","client_name":"  Agent\tOne  ","redirect_uris":["http://127.0.0.1/callback"]}`
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Cache-Control": {d.cache}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    r,
	}, nil
}

func TestClientsCache(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	host := &documents{cache: "max-age=60"}
	clients := NewClients(&http.Client{Transport: host}, func() time.Time { return now })
	get := func(id string) Client {
		t.Helper()
		client, err := clients.Get(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		return client
	}
	if first := get("https://app.example/one.json"); first.Name != "Agent One" || first.ID != "https://app.example/one.json" {
		t.Fatalf("unexpected client %+v", first)
	}
	get("https://app.example/one.json")
	if host.hits != 1 {
		t.Fatalf("%d fetches inside max-age, want 1", host.hits)
	}
	now = now.Add(61 * time.Second)
	get("https://app.example/one.json")
	if host.hits != 2 {
		t.Fatalf("%d fetches after max-age, want 2", host.hits)
	}
	host.cache = "no-store"
	get("https://app.example/two.json")
	get("https://app.example/two.json")
	if host.hits != 4 {
		t.Fatalf("%d fetches with no-store, want 4", host.hits)
	}
	var refused *ClientError
	if _, err := clients.Get(context.Background(), "http://app.example/one.json"); !errors.As(err, &refused) || host.hits != 4 {
		t.Fatalf("an http client_id answered %v after %d fetches", err, host.hits)
	}
}

type fixed string

func (f fixed) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(f))), Request: r}, nil
}

func TestClientAuthMethod(t *testing.T) {
	const id = "https://app.example/client.json"
	const key = `{"kty":"OKP","crv":"Ed25519","kid":"k1","x":"11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo"}`
	head := `{"client_id":"` + id + `","client_name":"Agent","redirect_uris":["http://127.0.0.1/callback"]`
	tests := map[string]struct {
		document string
		method   string
		refused  string
	}{
		"no method":                 {document: head + `}`, method: AuthNone},
		"none":                      {document: head + `,"token_endpoint_auth_method":"none"}`, method: AuthNone},
		"inline keys":               {document: head + `,"token_endpoint_auth_method":"private_key_jwt","jwks":{"keys":[` + key + `]}}`, method: AuthPrivateKeyJWT},
		"a key set URL":             {document: head + `,"token_endpoint_auth_method":"private_key_jwt","jwks_uri":"https://app.example/jwks.json"}`, method: AuthPrivateKeyJWT},
		"no keys":                   {document: head + `,"token_endpoint_auth_method":"private_key_jwt"}`, refused: "exactly one"},
		"both":                      {document: head + `,"token_endpoint_auth_method":"private_key_jwt","jwks":{"keys":[` + key + `]},"jwks_uri":"https://app.example/jwks.json"}`, refused: "exactly one"},
		"a key set URL over http":   {document: head + `,"token_endpoint_auth_method":"private_key_jwt","jwks_uri":"http://app.example/jwks.json"}`, refused: "https"},
		"an unusable key set":       {document: head + `,"token_endpoint_auth_method":"private_key_jwt","jwks":{"keys":[{"kty":"oct","k":"c2VjcmV0"}]}}`, refused: "usable"},
		"a client secret":           {document: head + `,"token_endpoint_auth_method":"client_secret_basic"}`, refused: "none or private_key_jwt"},
		"a null key set beside URL": {document: head + `,"token_endpoint_auth_method":"private_key_jwt","jwks":null,"jwks_uri":"https://app.example/jwks.json"}`, method: AuthPrivateKeyJWT},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			clients := NewClients(&http.Client{Transport: fixed(tc.document)}, time.Now)
			client, err := clients.Get(context.Background(), id)
			if tc.refused != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refused) {
					t.Fatalf("got %+v (%v), want a refusal with %q", client, err, tc.refused)
				}
				return
			}
			if err != nil || client.AuthMethod != tc.method {
				t.Fatalf("got %+v (%v), want method %s", client, err, tc.method)
			}
		})
	}
}

func TestKeySetVerifier(t *testing.T) {
	one := `{"kty":"OKP","crv":"Ed25519","kid":"k1","x":"11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo"}`
	two := `{"kty":"OKP","crv":"Ed25519","kid":"k2","x":"11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo"}`
	labeled := `{"kty":"OKP","crv":"Ed25519","kid":"named","alg":"EdDSA","x":"11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo"}`
	encryption := `{"kty":"OKP","crv":"Ed25519","kid":"enc","use":"enc","x":"11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo"}`
	tests := map[string]struct {
		set     string
		kid     string
		alg     string
		refused string
	}{
		"by kid":                     {set: `{"keys":[` + one + `,` + two + `]}`, kid: "k2"},
		"an unknown kid":             {set: `{"keys":[` + one + `]}`, kid: "k9", refused: "no key"},
		"no kid with one key":        {set: `{"keys":[` + one + `]}`, kid: ""},
		"no kid with two keys":       {set: `{"keys":[` + one + `,` + two + `]}`, kid: "", refused: "no key"},
		"an encryption key":          {set: `{"keys":[` + one + `,` + encryption + `]}`, kid: "enc", refused: "no key"},
		"an unsupported key skipped": {set: `{"keys":[{"kty":"oct","kid":"s","k":"c2VjcmV0"},` + one + `]}`, kid: "k1"},
		"the key's own alg":          {set: `{"keys":[` + labeled + `]}`, kid: "named", alg: "EdDSA"},
		"another alg than the key's": {set: `{"keys":[` + labeled + `]}`, kid: "named", alg: "PS256", refused: "is for EdDSA, not PS256"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			keys, err := parseKeySet([]byte(tc.set))
			if err != nil {
				t.Fatal(err)
			}
			alg := cmp.Or(tc.alg, "EdDSA")
			public, err := keys.verifier(tc.kid, alg)
			if tc.refused != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refused) {
					t.Fatalf("verifier(%q, %s) = %v, want a refusal with %q", tc.kid, alg, err, tc.refused)
				}
				return
			}
			if err != nil || public == nil {
				t.Fatalf("verifier(%q, %s) = %v", tc.kid, alg, err)
			}
		})
	}
}
