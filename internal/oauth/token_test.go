package oauth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTokenRequestRefusals(t *testing.T) {
	s := &Server{}
	tests := map[string]struct {
		path        string
		body        string
		status      int
		code        string
		description string
	}{
		"a repeated grant_type": {
			path: tokenPath, body: "grant_type=refresh_token&grant_type=authorization_code",
			status: http.StatusBadRequest, code: "invalid_request", description: "grant_type is repeated",
		},
		"a repeated empty parameter": {
			path: tokenPath, body: "grant_type=refresh_token&refresh_token=a&client_id=&client_id=",
			status: http.StatusBadRequest, code: "invalid_request", description: "client_id is repeated",
		},
		"an unknown grant_type": {
			path: tokenPath, body: "grant_type=password",
			status: http.StatusBadRequest, code: "unsupported_grant_type",
		},
		"a refresh token that is not one": {
			path: tokenPath, body: "grant_type=refresh_token&refresh_token=nonsense&client_id=https://agent.example/client.json",
			status: http.StatusBadRequest, code: "invalid_grant",
		},
		"a repeated token to revoke": {
			path: revokePath, body: "token=a&token=b",
			status: http.StatusBadRequest, code: "invalid_request", description: "token is repeated",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/api"+tc.path, strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			if tc.path == revokePath {
				s.revoke(w, r)
			} else {
				s.token(w, r)
			}
			var body map[string]string
			if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
				t.Fatalf("answered %d with no JSON: %v", w.Code, err)
			}
			if w.Code != tc.status || body["error"] != tc.code || !strings.Contains(body["error_description"], tc.description) {
				t.Fatalf("answered %d %v, want %d %s with %q", w.Code, body, tc.status, tc.code, tc.description)
			}
			if w.Header().Get("WWW-Authenticate") != "" {
				t.Fatalf("a %d carries WWW-Authenticate %q", w.Code, w.Header().Get("WWW-Authenticate"))
			}
		})
	}
}

func TestClientAuthenticationFailureChallenges(t *testing.T) {
	tests := map[string]struct {
		failure   *tokenError
		status    int
		challenge string
	}{
		"invalid_client": {failure: invalidClient("the client_assertion is invalid"), status: http.StatusUnauthorized, challenge: `Basic realm="MCP"`},
		"invalid_grant":  {failure: invalidGrant("the authorization code is invalid"), status: http.StatusBadRequest},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			writeError(w, tc.failure)
			if w.Code != tc.status || w.Header().Get("WWW-Authenticate") != tc.challenge || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("answered %d with WWW-Authenticate %q, Cache-Control %q; want %d with %q",
					w.Code, w.Header().Get("WWW-Authenticate"), w.Header().Get("Cache-Control"), tc.status, tc.challenge)
			}
		})
	}
}
