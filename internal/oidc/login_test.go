package oidc

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MicahParks/emailauthn/internal/identity/flow"
)

func TestLoginCookie(t *testing.T) {
	token := flow.NewCookieValue()
	tests := map[string]struct {
		publicURL  string
		wantName   string
		wantPath   string
		wantSecure bool
	}{
		"https": {publicURL: "https://auth.example.com", wantName: "__Host-flow", wantPath: "/", wantSecure: true},
		"http":  {publicURL: "http://localhost:8080", wantName: "flow", wantPath: "/api"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p := &Provider{PublicURL: tc.publicURL}
			cookie := flow.Cookie(p.Secure(), token)
			if cookie.Name != tc.wantName || cookie.Secure != tc.wantSecure || cookie.Path != tc.wantPath || cookie.Domain != "" || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
				t.Fatalf("unexpected cookie %+v", cookie)
			}
			if err := cookie.Valid(); err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			if got := flow.CookieValue(r, p.Secure()); got != "" {
				t.Fatalf("a request with no cookie carries the token %q", got)
			}
			r.AddCookie(&http.Cookie{Name: "login", Value: token})
			if got := flow.CookieValue(r, p.Secure()); got != "" {
				t.Fatalf("a cookie of another name was read as the token %q", got)
			}
			r.AddCookie(&http.Cookie{Name: tc.wantName, Value: "short"})
			if got := flow.CookieValue(r, p.Secure()); got != "" {
				t.Fatalf("a short value was read as the token %q", got)
			}
			r = httptest.NewRequest(http.MethodGet, "/", nil)
			r.AddCookie(cookie)
			if got := flow.CookieValue(r, p.Secure()); got != token {
				t.Fatalf("the token read back is %q", got)
			}
		})
	}
}
