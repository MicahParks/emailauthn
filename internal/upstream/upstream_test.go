package upstream

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/MicahParks/emailauthn/internal/egress"
)

const (
	testClientID = "client-123"
	testCallback = "https://auth.example.com/api/projects/p/social/x/callback"
	orgTenant    = "11111111-2222-3333-4444-555555555555"
)

var fixedHosts = map[string]bool{
	"accounts.google.com":       true,
	"oauth2.googleapis.com":     true,
	"www.googleapis.com":        true,
	"appleid.apple.com":         true,
	"github.com":                true,
	"api.github.com":            true,
	"login.microsoftonline.com": true,
	"discord.com":               true,
}

type fake struct {
	t      *testing.T
	server *httptest.Server
	key    *rsa.PrivateKey
	kid    string

	mu         sync.Mutex
	claims     jwt.MapClaims
	tokenError string
	user       map[string]any
	emails     []map[string]any
	discovery  map[string]any
	form       url.Values
	basic      string
	accept     map[string]string
	keyFetches int
	appleKey   *ecdsa.PublicKey
}

func newFake(t *testing.T) *fake {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fake{t: t, key: key, kid: "k1", accept: map[string]string{}}
	f.server = httptest.NewServer(f)
	t.Cleanup(f.server.Close)
	return f
}

type reroute string

func (r reroute) RoundTrip(req *http.Request) (*http.Response, error) {
	if fixedHosts[req.URL.Host] {
		target, err := url.Parse(string(r))
		if err != nil {
			return nil, err
		}
		req = req.Clone(req.Context())
		req.URL.Scheme, req.URL.Host = target.Scheme, target.Host
	}
	return http.DefaultTransport.RoundTrip(req)
}

func (f *fake) service(allowPrivate bool) *Service {
	return New(Options{Client: &http.Client{Transport: reroute(f.server.URL)}, AllowPrivateIssuers: allowPrivate})
}

func (f *fake) idToken(claims jwt.MapClaims) string {
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = f.kid
	signed, err := token.SignedString(f.key)
	if err != nil {
		f.t.Fatal(err)
	}
	return signed
}

func (f *fake) jwks() map[string]any {
	return map[string]any{"keys": []any{map[string]any{
		"kty": "RSA",
		"kid": f.kid,
		"use": "sig",
		"alg": "RS256",
		"n":   base64.RawURLEncoding.EncodeToString(f.key.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(f.key.E)).Bytes()),
	}}}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	path := r.URL.Path
	if fixedHosts[r.Host] {
		path = r.Host + path
	}
	f.accept[path] = r.Header.Get("Accept")
	switch path {
	case "accounts.google.com/.well-known/openid-configuration":
		writeJSON(w, 200, map[string]any{
			"issuer":                 googleIssuer,
			"authorization_endpoint": googleAuthorize,
			"token_endpoint":         "https://oauth2.googleapis.com/token",
			"jwks_uri":               "https://www.googleapis.com/oauth2/v3/certs",
		})
	case "/.well-known/openid-configuration":
		writeJSON(w, 200, f.discovery)
	case "www.googleapis.com/oauth2/v3/certs", "appleid.apple.com/auth/keys", "/jwks",
		"login.microsoftonline.com/common/discovery/v2.0/keys", "login.microsoftonline.com/" + orgTenant + "/discovery/v2.0/keys",
		"login.microsoftonline.com/consumers/discovery/v2.0/keys", "login.microsoftonline.com/organizations/discovery/v2.0/keys":
		f.keyFetches++
		writeJSON(w, 200, f.jwks())
	case "oauth2.googleapis.com/token", "appleid.apple.com/auth/token", "/token", "github.com/login/oauth/access_token",
		"login.microsoftonline.com/common/oauth2/v2.0/token", "login.microsoftonline.com/" + orgTenant + "/oauth2/v2.0/token",
		"login.microsoftonline.com/consumers/oauth2/v2.0/token", "login.microsoftonline.com/organizations/oauth2/v2.0/token",
		"discord.com/api/oauth2/token":
		if err := r.ParseForm(); err != nil {
			writeJSON(w, 400, map[string]any{"error": "invalid_request"})
			return
		}
		f.form = r.PostForm
		f.basic = r.Header.Get("Authorization")
		if f.tokenError != "" {
			writeJSON(w, 200, map[string]any{"error": f.tokenError, "error_description": "denied by the test"})
			return
		}
		if f.appleKey != nil {
			if _, err := jwt.Parse(r.PostForm.Get("client_secret"), func(*jwt.Token) (any, error) { return f.appleKey, nil },
				jwt.WithValidMethods([]string{"ES256"}), jwt.WithAudience(appleIssuer), jwt.WithIssuer("TEAM123456"), jwt.WithSubject(testClientID)); err != nil {
				writeJSON(w, 400, map[string]any{"error": "invalid_client", "error_description": err.Error()})
				return
			}
		}
		out := map[string]any{"access_token": "at", "token_type": "Bearer"}
		if f.claims != nil {
			out["id_token"] = f.idToken(f.claims)
		}
		writeJSON(w, 200, out)
	case "api.github.com/user", "discord.com/api/users/@me":
		if r.Header.Get("Authorization") != "Bearer at" {
			writeJSON(w, 401, map[string]any{})
			return
		}
		writeJSON(w, 200, f.user)
	case "api.github.com/user/emails":
		writeJSON(w, 200, f.emails)
	default:
		http.NotFound(w, r)
	}
}

func (f *fake) set(fn func(f *fake)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

func baseClaims(iss, nonce string) jwt.MapClaims {
	now := time.Now()
	return jwt.MapClaims{
		"iss":   iss,
		"aud":   testClientID,
		"sub":   "subject-1",
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
		"nonce": nonce,
	}
}

func with(c jwt.MapClaims, kv ...any) jwt.MapClaims {
	out := jwt.MapClaims{}
	for k, v := range c {
		out[k] = v
	}
	for i := 0; i < len(kv); i += 2 {
		if kv[i+1] == nil {
			delete(out, kv[i].(string))
			continue
		}
		out[kv[i].(string)] = kv[i+1]
	}
	return out
}

func appleP8(t *testing.T) (string, *ecdsa.PublicKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), &key.PublicKey
}

func TestBegin(t *testing.T) {
	tests := map[string]struct {
		provider Provider
		host     string
		scope    string
		nonce    bool
		pkce     bool
		extra    map[string]string
	}{
		"google":            {provider: Provider{Kind: KindGoogle}, host: "accounts.google.com", scope: "openid email", nonce: true, pkce: true},
		"apple":             {provider: Provider{Kind: KindApple}, host: "appleid.apple.com", scope: "email", nonce: true, extra: map[string]string{"response_mode": "form_post"}},
		"github":            {provider: Provider{Kind: KindGitHub}, host: "github.com", scope: "read:user user:email", pkce: true},
		"microsoft":         {provider: Provider{Kind: KindMicrosoft}, host: "login.microsoftonline.com", scope: "openid email profile", nonce: true, pkce: true},
		"gitlab self":       {provider: Provider{Kind: KindGitLab, Settings: Settings{BaseURI: "https://git.example.com/"}}, host: "git.example.com", scope: "openid email", nonce: true, pkce: true},
		"discord":           {provider: Provider{Kind: KindDiscord}, host: "discord.com", scope: "identify email", pkce: true},
		"oidc extra scopes": {provider: Provider{Kind: KindOIDC, Settings: Settings{AuthorizationEndpoint: "https://id.example.com/authorize?tenant=a", Scopes: []string{"profile", "email"}}}, host: "id.example.com", scope: "openid email profile", nonce: true, pkce: true, extra: map[string]string{"tenant": "a"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			tc.provider.ClientID = testClientID
			start, err := Begin(tc.provider, testCallback)
			if err != nil {
				t.Fatal(err)
			}
			u, err := url.Parse(start.URL)
			if err != nil {
				t.Fatal(err)
			}
			q := u.Query()
			if u.Host != tc.host || q.Get("client_id") != testClientID || q.Get("redirect_uri") != testCallback || q.Get("response_type") != "code" {
				t.Fatalf("authorization URL %s", start.URL)
			}
			if q.Get("scope") != tc.scope {
				t.Fatalf("scope = %q, want %q", q.Get("scope"), tc.scope)
			}
			if q.Get("state") != start.State || len(start.State) < 43 {
				t.Fatalf("state %q in URL, %q started", q.Get("state"), start.State)
			}
			if (q.Get("nonce") != "") != tc.nonce || q.Get("nonce") != start.Secrets.Nonce {
				t.Fatalf("nonce %q, secrets %+v", q.Get("nonce"), start.Secrets)
			}
			if tc.pkce {
				sum := sha256.Sum256([]byte(start.Secrets.Verifier))
				if q.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(sum[:]) || q.Get("code_challenge_method") != "S256" {
					t.Fatalf("PKCE challenge %q for verifier %q", q.Get("code_challenge"), start.Secrets.Verifier)
				}
			} else if q.Has("code_challenge") || start.Secrets.Verifier != "" {
				t.Fatalf("unexpected PKCE in %s", start.URL)
			}
			for k, v := range tc.extra {
				if q.Get(k) != v {
					t.Fatalf("%s = %q, want %q", k, q.Get(k), v)
				}
			}
		})
	}
}

func TestBeginRefuses(t *testing.T) {
	tests := map[string]Provider{
		"unknown kind":         {Kind: "myspace"},
		"oidc not discovered":  {Kind: KindOIDC, Settings: Settings{Issuer: "https://id.example.com"}},
		"microsoft bad tenant": {Kind: KindMicrosoft, Settings: Settings{Tenant: "a/b"}},
	}
	for name, p := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Begin(p, testCallback); err == nil {
				t.Fatal("Begin succeeded")
			}
		})
	}
}

func TestExchange(t *testing.T) {
	f := newFake(t)
	p8, applePublic := appleP8(t)
	const nonce = "the-nonce"
	google := baseClaims(googleIssuer, nonce)
	apple := baseClaims(appleIssuer, nonce)
	ms := func(tid string, kv ...any) jwt.MapClaims {
		return with(baseClaims(microsoftHost+tid+"/v2.0", nonce), append([]any{"tid", tid, "oid", "object-1", "email", "a@example.com"}, kv...)...)
	}

	tests := map[string]struct {
		provider     Provider
		claims       jwt.MapClaims
		user         map[string]any
		emails       []map[string]any
		tokenError   string
		wantSubject  string
		wantEmail    string
		wantVerified bool
		wantCode     string
	}{
		"google verified":          {provider: Provider{Kind: KindGoogle}, claims: with(google, "email", "a@gmail.com", "email_verified", true), wantSubject: "subject-1", wantEmail: "a@gmail.com", wantVerified: true},
		"google short issuer":      {provider: Provider{Kind: KindGoogle}, claims: with(google, "iss", "accounts.google.com", "email", "a@gmail.com", "email_verified", true), wantSubject: "subject-1", wantEmail: "a@gmail.com", wantVerified: true},
		"google unverified":        {provider: Provider{Kind: KindGoogle}, claims: with(google, "email", "a@gmail.com", "email_verified", false), wantSubject: "subject-1", wantEmail: "a@gmail.com"},
		"google wrong nonce":       {provider: Provider{Kind: KindGoogle}, claims: with(google, "nonce", "other"), wantCode: "invalid_response"},
		"google wrong audience":    {provider: Provider{Kind: KindGoogle}, claims: with(google, "aud", "someone-else"), wantCode: "invalid_response"},
		"google expired":           {provider: Provider{Kind: KindGoogle}, claims: with(google, "exp", time.Now().Add(-time.Hour).Unix()), wantCode: "invalid_response"},
		"google no iat":            {provider: Provider{Kind: KindGoogle}, claims: with(google, "iat", nil), wantCode: "invalid_response"},
		"google wrong issuer":      {provider: Provider{Kind: KindGoogle}, claims: with(google, "iss", "https://evil.example.com"), wantCode: "invalid_response"},
		"google other azp":         {provider: Provider{Kind: KindGoogle}, claims: with(google, "azp", "other-client"), wantCode: "invalid_response"},
		"google token refused":     {provider: Provider{Kind: KindGoogle}, tokenError: "invalid_grant", wantCode: "invalid_grant"},
		"apple string verified":    {provider: Provider{Kind: KindApple, ClientSecret: p8, Settings: Settings{TeamID: "TEAM123456", KeyID: "KEY1234567"}}, claims: with(apple, "email", "a@example.com", "email_verified", "true"), wantSubject: "subject-1", wantEmail: "a@example.com", wantVerified: true},
		"apple relay":              {provider: Provider{Kind: KindApple, ClientSecret: p8, Settings: Settings{TeamID: "TEAM123456", KeyID: "KEY1234567"}}, claims: with(apple, "email", "x1@privaterelay.appleid.com"), wantSubject: "subject-1", wantEmail: "x1@privaterelay.appleid.com", wantVerified: true},
		"apple unverified":         {provider: Provider{Kind: KindApple, ClientSecret: p8, Settings: Settings{TeamID: "TEAM123456", KeyID: "KEY1234567"}}, claims: with(apple, "email", "a@example.com", "email_verified", "false"), wantSubject: "subject-1", wantEmail: "a@example.com"},
		"microsoft consumer":       {provider: Provider{Kind: KindMicrosoft}, claims: ms(microsoftConsumerTenant), wantSubject: microsoftConsumerTenant + ":object-1", wantEmail: "a@example.com", wantVerified: true},
		"microsoft org unverified": {provider: Provider{Kind: KindMicrosoft}, claims: ms(orgTenant), wantSubject: orgTenant + ":object-1", wantEmail: "a@example.com"},
		"microsoft org edov":       {provider: Provider{Kind: KindMicrosoft}, claims: ms(orgTenant, "xms_edov", true), wantSubject: orgTenant + ":object-1", wantEmail: "a@example.com", wantVerified: true},
		"microsoft tenant pinned":  {provider: Provider{Kind: KindMicrosoft, Settings: Settings{Tenant: orgTenant}}, claims: ms(orgTenant), wantSubject: orgTenant + ":object-1", wantEmail: "a@example.com"},
		"microsoft other tenant":   {provider: Provider{Kind: KindMicrosoft, Settings: Settings{Tenant: orgTenant}}, claims: ms(microsoftConsumerTenant), wantCode: "invalid_response"},
		"microsoft issuer not tid": {provider: Provider{Kind: KindMicrosoft}, claims: with(ms(orgTenant), "iss", microsoftHost+microsoftConsumerTenant+"/v2.0"), wantCode: "invalid_response"},
		"microsoft consumers only": {provider: Provider{Kind: KindMicrosoft, Settings: Settings{Tenant: "consumers"}}, claims: ms(orgTenant), wantCode: "invalid_response"},
		"microsoft orgs only":      {provider: Provider{Kind: KindMicrosoft, Settings: Settings{Tenant: "organizations"}}, claims: ms(microsoftConsumerTenant), wantCode: "invalid_response"},
		"microsoft no oid":         {provider: Provider{Kind: KindMicrosoft}, claims: with(ms(orgTenant), "oid", nil), wantCode: "invalid_response"},
		"github primary verified": {
			provider:    Provider{Kind: KindGitHub},
			user:        map[string]any{"id": 583231, "login": "octocat"},
			emails:      []map[string]any{{"email": "other@example.com", "primary": false, "verified": true}, {"email": "octo@example.com", "primary": true, "verified": true}},
			wantSubject: "583231", wantEmail: "octo@example.com", wantVerified: true,
		},
		"github primary unverified": {
			provider:    Provider{Kind: KindGitHub},
			user:        map[string]any{"id": 583231},
			emails:      []map[string]any{{"email": "octo@example.com", "primary": true, "verified": false}},
			wantSubject: "583231", wantEmail: "octo@example.com",
		},
		"github no primary":  {provider: Provider{Kind: KindGitHub}, user: map[string]any{"id": 7}, emails: []map[string]any{}, wantSubject: "7"},
		"github refused":     {provider: Provider{Kind: KindGitHub}, tokenError: "bad_verification_code", wantCode: "bad_verification_code"},
		"github no id":       {provider: Provider{Kind: KindGitHub}, user: map[string]any{"login": "x"}, emails: []map[string]any{}, wantCode: "invalid_response"},
		"discord verified":   {provider: Provider{Kind: KindDiscord}, user: map[string]any{"id": "80351110224678912", "email": "d@example.com", "verified": true}, wantSubject: "80351110224678912", wantEmail: "d@example.com", wantVerified: true},
		"discord unverified": {provider: Provider{Kind: KindDiscord}, user: map[string]any{"id": "8", "email": "d@example.com", "verified": false}, wantSubject: "8", wantEmail: "d@example.com"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			f.set(func(f *fake) {
				f.claims, f.user, f.emails, f.tokenError, f.appleKey = tc.claims, tc.user, tc.emails, tc.tokenError, nil
				if tc.provider.Kind == KindApple {
					f.appleKey = applePublic
				}
			})
			tc.provider.ClientID = testClientID
			if tc.provider.ClientSecret == "" {
				tc.provider.ClientSecret = "shh"
			}
			id, err := f.service(false).Exchange(context.Background(), tc.provider, testCallback, "the-code", Secrets{Verifier: "the-verifier", Nonce: nonce})
			if tc.wantCode != "" {
				if err == nil || ErrorCode(err) != tc.wantCode {
					t.Fatalf("error %v (code %q), want code %q", err, ErrorCode(err), tc.wantCode)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if id.Subject != tc.wantSubject || id.Email != tc.wantEmail || id.EmailVerified != tc.wantVerified {
				t.Fatalf("identity %+v, want subject %q email %q verified %v", id, tc.wantSubject, tc.wantEmail, tc.wantVerified)
			}
			if len(id.Claims) == 0 {
				t.Fatal("no claims kept for the dashboard test")
			}
			f.set(func(f *fake) {
				if f.form.Get("code") != "the-code" || f.form.Get("redirect_uri") != testCallback || f.form.Get("grant_type") != "authorization_code" {
					t.Fatalf("token request %v", f.form)
				}
				wantVerifier := "the-verifier"
				if tc.provider.Kind == KindApple {
					wantVerifier = ""
				}
				if f.form.Get("code_verifier") != wantVerifier {
					t.Fatalf("code_verifier = %q, want %q", f.form.Get("code_verifier"), wantVerifier)
				}
				switch tc.provider.Kind {
				case KindApple:
				case KindGoogle:
					if f.basic == "" || f.form.Has("client_secret") {
						t.Fatalf("Google's token request authenticates by basic; got %q and form %v", f.basic, f.form)
					}
				default:
					if f.form.Get("client_secret") != "shh" {
						t.Fatalf("client_secret = %q", f.form.Get("client_secret"))
					}
				}
				if tc.provider.Kind == KindGitHub && f.accept["api.github.com/user/emails"] != "application/vnd.github+json" {
					t.Fatalf("GitHub Accept = %q", f.accept["api.github.com/user/emails"])
				}
			})
		})
	}
}

func oidcDiscovery(base string) map[string]any {
	return map[string]any{
		"issuer":                 base,
		"authorization_endpoint": base + "/authorize",
		"token_endpoint":         base + "/token",
		"jwks_uri":               base + "/jwks",
	}
}

func TestOIDC(t *testing.T) {
	f := newFake(t)
	issuer := f.server.URL
	const nonce = "n-1"
	tests := map[string]struct {
		discovery    map[string]any
		settings     Settings
		claims       jwt.MapClaims
		wantBasic    bool
		wantVerified bool
		wantCode     string
	}{
		"basic by default":        {discovery: oidcDiscovery(issuer), claims: with(baseClaims(issuer, nonce), "email", "o@example.com", "email_verified", true), wantBasic: true, wantVerified: true},
		"post when only post":     {discovery: with(oidcDiscovery(issuer), "token_endpoint_auth_methods_supported", []string{"client_secret_post"}), claims: with(baseClaims(issuer, nonce), "email", "o@example.com"), wantBasic: false},
		"trust unverified":        {discovery: oidcDiscovery(issuer), settings: Settings{TrustUnverifiedEmail: true}, claims: with(baseClaims(issuer, nonce), "email", "o@example.com"), wantBasic: true, wantVerified: true},
		"issuer mismatch":         {discovery: with(oidcDiscovery(issuer), "issuer", "https://other.example.com"), claims: baseClaims(issuer, nonce), wantCode: "invalid_response"},
		"token from other issuer": {discovery: oidcDiscovery(issuer), claims: baseClaims("https://other.example.com", nonce), wantCode: "invalid_response"},
		"nonce replayed":          {discovery: oidcDiscovery(issuer), claims: baseClaims(issuer, "old"), wantCode: "invalid_response"},
		"no id token":             {discovery: oidcDiscovery(issuer), wantCode: "invalid_response"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			f.set(func(f *fake) { f.discovery, f.claims, f.tokenError = tc.discovery, tc.claims, "" })
			tc.settings.Issuer = issuer
			p := Provider{Kind: KindOIDC, ClientID: testClientID, ClientSecret: "s p@ce", Settings: tc.settings}
			id, err := f.service(true).Exchange(context.Background(), p, testCallback, "c", Secrets{Verifier: "v", Nonce: nonce})
			if tc.wantCode != "" {
				if err == nil || ErrorCode(err) != tc.wantCode {
					t.Fatalf("error %v, want code %q", err, tc.wantCode)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if id.EmailVerified != tc.wantVerified {
				t.Fatalf("verified = %v, want %v", id.EmailVerified, tc.wantVerified)
			}
			f.set(func(f *fake) {
				if tc.wantBasic {
					want := "Basic " + base64.StdEncoding.EncodeToString([]byte(testClientID+":s+p%40ce"))
					if f.basic != want || f.form.Has("client_secret") {
						t.Fatalf("basic auth %q, form %v", f.basic, f.form)
					}
				} else if f.basic != "" || f.form.Get("client_secret") != "s p@ce" {
					t.Fatalf("post auth %q, form %v", f.basic, f.form)
				}
			})
		})
	}
}

func TestKeyRotation(t *testing.T) {
	f := newFake(t)
	issuer := f.server.URL
	f.set(func(f *fake) { f.discovery = oidcDiscovery(issuer) })
	s := f.service(true)
	p := Provider{Kind: KindOIDC, ClientID: testClientID, ClientSecret: "s", Settings: Settings{Issuer: issuer}}
	exchange := func() error {
		f.set(func(f *fake) { f.claims = baseClaims(issuer, "n") })
		_, err := s.Exchange(context.Background(), p, testCallback, "c", Secrets{Nonce: "n"})
		return err
	}
	if err := exchange(); err != nil {
		t.Fatal(err)
	}
	rotated, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f.set(func(f *fake) { f.key, f.kid = rotated, "k2" })
	clock := time.Now().Add(2 * refetchAfter)
	s.now = func() time.Time { return clock }
	f.set(func(f *fake) {
		c := baseClaims(issuer, "n")
		c["iat"], c["exp"] = clock.Unix(), clock.Add(time.Hour).Unix()
		f.claims = c
	})
	if _, err := s.Exchange(context.Background(), p, testCallback, "c", Secrets{Nonce: "n"}); err != nil {
		t.Fatalf("after rotation: %v", err)
	}
	f.set(func(f *fake) {
		if f.keyFetches != 2 {
			t.Fatalf("JWKS fetched %d times, want 2", f.keyFetches)
		}
	})
}

func TestPrepare(t *testing.T) {
	f := newFake(t)
	p8, _ := appleP8(t)
	f.set(func(f *fake) { f.discovery = oidcDiscovery(f.server.URL) })
	tests := map[string]struct {
		provider     Provider
		allowPrivate bool
		want         Settings
		settingsErr  bool
		issuerErr    bool
		private      bool
	}{
		"google drops settings":    {provider: Provider{Kind: KindGoogle, Settings: Settings{Tenant: "x"}}, want: Settings{}},
		"apple":                    {provider: Provider{Kind: KindApple, ClientSecret: p8, Settings: Settings{TeamID: "TEAM123456", KeyID: "KEY1234567"}}, want: Settings{TeamID: "TEAM123456", KeyID: "KEY1234567"}},
		"apple bad team":           {provider: Provider{Kind: KindApple, ClientSecret: p8, Settings: Settings{TeamID: "team", KeyID: "KEY1234567"}}, settingsErr: true},
		"apple secret not a key":   {provider: Provider{Kind: KindApple, ClientSecret: "not pem", Settings: Settings{TeamID: "TEAM123456", KeyID: "KEY1234567"}}, settingsErr: true},
		"microsoft default tenant": {provider: Provider{Kind: KindMicrosoft}, want: Settings{Tenant: "common"}},
		"microsoft bad tenant":     {provider: Provider{Kind: KindMicrosoft, Settings: Settings{Tenant: "../x"}}, settingsErr: true},
		"no client id":             {provider: Provider{Kind: KindGoogle, ClientID: "-"}, settingsErr: true},
		"oidc private allowed":     {provider: Provider{Kind: KindOIDC, Settings: Settings{Issuer: f.server.URL, Scopes: []string{"openid", "profile", "profile"}}}, allowPrivate: true, want: Settings{Issuer: f.server.URL, Scopes: []string{"profile"}, AuthorizationEndpoint: f.server.URL + "/authorize"}},
		"oidc http refused":        {provider: Provider{Kind: KindOIDC, Settings: Settings{Issuer: f.server.URL}}, settingsErr: true},
		"oidc private refused":     {provider: Provider{Kind: KindOIDC, Settings: Settings{Issuer: "https://127.0.0.1:1"}}, issuerErr: true, private: true},
		"oidc bad scope":           {provider: Provider{Kind: KindOIDC, Settings: Settings{Issuer: f.server.URL, Scopes: []string{"a b"}}}, allowPrivate: true, settingsErr: true},
		"oidc query":               {provider: Provider{Kind: KindOIDC, Settings: Settings{Issuer: f.server.URL + "?x=1"}}, allowPrivate: true, settingsErr: true},
		"gitlab private allowed":   {provider: Provider{Kind: KindGitLab, Settings: Settings{BaseURI: f.server.URL + "/"}}, allowPrivate: true, want: Settings{BaseURI: f.server.URL}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			switch tc.provider.ClientID {
			case "":
				tc.provider.ClientID = testClientID
			case "-":
				tc.provider.ClientID = ""
			}
			if tc.provider.ClientSecret == "" {
				tc.provider.ClientSecret = "shh"
			}
			got, err := f.service(tc.allowPrivate).Prepare(context.Background(), tc.provider)
			_, isSettings := errors.AsType[*SettingsError](err)
			ie, isIssuer := errors.AsType[*IssuerError](err)
			switch {
			case tc.settingsErr:
				if !isSettings {
					t.Fatalf("error %v, want a settings error", err)
				}
				return
			case tc.issuerErr:
				if !isIssuer {
					t.Fatalf("error %v, want an issuer error", err)
				}
				if tc.private && (!errors.Is(err, egress.ErrPrivateAddress) || !strings.Contains(ie.Error(), "EMAILAUTHN_SOCIAL_ALLOW_PRIVATE_ISSUERS")) {
					t.Fatalf("issuer error %v does not name the private address", err)
				}
				return
			case err != nil:
				t.Fatal(err)
			}
			if string(got.JSON()) != string(tc.want.JSON()) {
				t.Fatalf("settings %s, want %s", got.JSON(), tc.want.JSON())
			}
		})
	}
}

func TestAppleClientSecret(t *testing.T) {
	p8, public := appleP8(t)
	now := time.Now()
	signed, err := AppleClientSecret(Provider{Kind: KindApple, ClientID: "com.example.web", ClientSecret: p8, Settings: Settings{TeamID: "TEAM123456", KeyID: "KEY1234567"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	claims := jwt.MapClaims{}
	token, err := jwt.ParseWithClaims(signed, claims, func(*jwt.Token) (any, error) { return public, nil }, jwt.WithValidMethods([]string{"ES256"}))
	if err != nil {
		t.Fatal(err)
	}
	exp, _ := claims.GetExpirationTime()
	if token.Header["kid"] != "KEY1234567" || claims["iss"] != "TEAM123456" || claims["sub"] != "com.example.web" || exp.Sub(now) > appleSecretLife+time.Second {
		t.Fatalf("client secret header %v claims %v", token.Header, claims)
	}
}

func TestOutcomeRoundTrip(t *testing.T) {
	o := Outcome{Provider: "google", Subject: "s", Email: "a@example.com", EmailVerified: true, Claims: map[string]any{"sub": "s"}}
	got, err := ParseOutcome(o.JSON())
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != o.Provider || got.Subject != o.Subject || !got.EmailVerified || got.Claims["sub"] != "s" {
		t.Fatalf("round trip %+v", got)
	}
}
