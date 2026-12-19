package metrics

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
)

func TestCode(t *testing.T) {
	tests := map[string]struct {
		err  error
		want string
	}{
		"nil":           {err: nil, want: "ok"},
		"connect error": {err: connect.NewError(connect.CodePermissionDenied, "no"), want: "permission_denied"},
		"wrapped":       {err: errors.Join(errors.New("context"), connect.NewError(connect.CodeNotFound, "gone")), want: "not_found"},
		"plain error":   {err: errors.New("boom"), want: "internal"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := Code(tc.err); got != tc.want {
				t.Fatalf("Code = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHTTP(t *testing.T) {
	m := New("1.2.3", "abc1234")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /oauth/authorize", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadRequest) })
	mux.HandleFunc("GET /projects/{project}/jwks.json", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) })
	mux.HandleFunc("/rpc.Service/", func(w http.ResponseWriter, _ *http.Request) {})
	mux.Handle("GET /metrics", m.Handler("scrape"))
	handler := m.HTTP(mux, func(pattern string) bool { return pattern == "/rpc.Service/" })
	for _, path := range []string{"/oauth/authorize", "/projects/1/jwks.json", "/projects/2/jwks.json", "/rpc.Service/Call", "/nowhere"} {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}
	scrape := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	scrape.Header.Set("Authorization", "Bearer scrape")
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, scrape)
	body, _ := io.ReadAll(recorder.Body)
	for _, want := range []string{
		`emailauthn_http_requests_total{route="GET /oauth/authorize",status="400"} 1`,
		`emailauthn_http_requests_total{route="GET /projects/{project}/jwks.json",status="200"} 2`,
		`emailauthn_http_requests_total{route="unmatched",status="404"} 1`,
		`emailauthn_build_info{commit="abc1234",version="1.2.3"} 1`,
	} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("missing %s in\n%s", want, body)
		}
	}
	if strings.Contains(string(body), "rpc.Service") {
		t.Fatalf("a skipped pattern was counted:\n%s", body)
	}
}
