package dashboard

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MicahParks/emailauthn/internal/identity"
)

func TestSessionCookies(t *testing.T) {
	plain := []*http.Cookie{{Name: "ea_access", Value: "a"}, {Name: "ea_refresh", Value: "r"}}
	prefixed := []*http.Cookie{{Name: "__Host-ea_access", Value: "a"}, {Name: "__Host-ea_refresh", Value: "r"}}
	tests := map[string]struct {
		publicURL string
		sent      []*http.Cookie
		read      bool
		set       []string
		path      string
		secure    bool
	}{
		"https reads the prefixed names": {publicURL: "https://auth.example.com", sent: prefixed, read: true, set: []string{"__Host-ea_access", "__Host-ea_refresh"}, path: "/", secure: true},
		"https never reads the plain":    {publicURL: "https://auth.example.com", sent: plain, set: []string{"__Host-ea_access", "__Host-ea_refresh"}, path: "/", secure: true},
		"http reads the plain names":     {publicURL: "http://localhost:8080", sent: plain, read: true, set: []string{"ea_access", "ea_refresh"}, path: "/api"},
		"http ignores the prefixed":      {publicURL: "http://localhost:8080", sent: prefixed, set: []string{"ea_access", "ea_refresh"}, path: "/api"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			s := &Sessions{PublicURL: tc.publicURL}
			r := httptest.NewRequest(http.MethodGet, "/api/x", nil)
			for _, c := range tc.sent {
				r.AddCookie(c)
			}
			wantAccess, wantRefresh := "", ""
			if tc.read {
				wantAccess, wantRefresh = "a", "r"
			}
			if access, refresh := s.readCookies(r); access != wantAccess || refresh != wantRefresh {
				t.Fatalf("read %q and %q, want %q and %q", access, refresh, wantAccess, wantRefresh)
			}
			w := httptest.NewRecorder()
			s.setCookies(w, identity.Tokens{AccessToken: "a", RefreshToken: "r", AccessExpires: time.Now().Add(time.Minute)}, time.Now().Add(time.Hour))
			s.clearCookies(w)
			cookies := w.Result().Cookies()
			if len(cookies) != 4 {
				t.Fatalf("set %d cookies, want 4", len(cookies))
			}
			for i, c := range cookies {
				if c.Name != tc.set[i%2] || c.Path != tc.path || c.Secure != tc.secure || c.Domain != "" || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
					t.Errorf("cookie %d: %+v", i, c)
				}
			}
		})
	}
}
