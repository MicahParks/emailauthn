//go:build containers

package upstream

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/MicahParks/emailauthn/internal/egress"
)

const (
	mockBase     = "http://localhost:3620"
	mockClient   = "social-test"
	mockCallback = "http://127.0.0.1:1/api/projects/p/social/mock/callback"
)

func mockProvider(issuer string) Provider {
	return Provider{Kind: KindOIDC, ClientID: mockClient, ClientSecret: "mock secret", Settings: Settings{Issuer: mockBase + "/" + issuer}}
}

func authorize(t *testing.T, start Start) string {
	t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(start.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	back, err := resp.Location()
	if err != nil {
		t.Fatalf("the authorization endpoint answered %d without a redirect", resp.StatusCode)
	}
	if back.Query().Get("state") != start.State || back.Query().Get("code") == "" {
		t.Fatalf("returned %s", back)
	}
	return back.Query().Get("code")
}

func TestMockRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := New(Options{AllowPrivateIssuers: true})
	tests := map[string]struct {
		issuer       string
		secrets      func(Secrets) Secrets
		wantSubject  string
		wantEmail    string
		wantVerified bool
		wantCode     string
	}{
		"verified":       {issuer: "verified", wantSubject: "verified-user", wantEmail: "verified@example.com", wantVerified: true},
		"unverified":     {issuer: "unverified", wantSubject: "unverified-user", wantEmail: "unverified@example.com"},
		"wrong verifier": {issuer: "verified", secrets: func(in Secrets) Secrets { in.Verifier += "x"; return in }, wantCode: "invalid_grant"},
		"wrong nonce":    {issuer: "verified", secrets: func(in Secrets) Secrets { in.Nonce = "replayed"; return in }, wantCode: "invalid_response"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p := mockProvider(tc.issuer)
			settings, err := s.Prepare(ctx, p)
			if err != nil {
				t.Fatal(err)
			}
			if settings.AuthorizationEndpoint != p.Settings.Issuer+"/authorize" {
				t.Fatalf("authorization endpoint %q", settings.AuthorizationEndpoint)
			}
			p.Settings = settings
			start, err := Begin(p, mockCallback)
			if err != nil {
				t.Fatal(err)
			}
			code := authorize(t, start)
			secrets := start.Secrets
			if tc.secrets != nil {
				secrets = tc.secrets(secrets)
			}
			id, err := s.Exchange(ctx, p, mockCallback, code, secrets)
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
				t.Fatalf("identity %+v", id)
			}
			if _, err := s.Exchange(ctx, p, mockCallback, code, start.Secrets); ErrorCode(err) != "invalid_grant" {
				t.Fatalf("a spent code exchanged again: %v", err)
			}
		})
	}
}

func TestMockEgressGuard(t *testing.T) {
	ctx := context.Background()
	guarded := New(Options{})
	tests := map[string]struct {
		issuer  string
		private bool
	}{
		"plain http":      {issuer: mockBase + "/verified"},
		"private address": {issuer: "https://localhost:3620/verified", private: true},
		"loopback ip":     {issuer: "https://127.0.0.1:3620/verified", private: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p := mockProvider("verified")
			p.Settings.Issuer = tc.issuer
			_, err := guarded.Prepare(ctx, p)
			if tc.private {
				if _, ok := errors.AsType[*IssuerError](err); !ok || !errors.Is(err, egress.ErrPrivateAddress) {
					t.Fatalf("error %v, want the private address refused", err)
				}
				return
			}
			if _, ok := errors.AsType[*SettingsError](err); !ok {
				t.Fatalf("error %v, want a settings error", err)
			}
		})
	}

	open := New(Options{AllowPrivateIssuers: true})
	p := mockProvider("verified")
	settings, err := open.Prepare(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	p.Settings = settings
	start, err := Begin(p, mockCallback)
	if err != nil {
		t.Fatal(err)
	}
	code := authorize(t, start)
	if _, err := guarded.Exchange(ctx, p, mockCallback, code, start.Secrets); err == nil || errors.Is(err, errInvalid) {
		t.Fatalf("a guarded exchange with a private issuer: %v", err)
	}
}
