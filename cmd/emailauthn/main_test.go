package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthcheckURL(t *testing.T) {
	ready := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ready\n"))
	}))
	defer ready.Close()
	unready := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "database unreachable", http.StatusServiceUnavailable)
	}))
	defer unready.Close()

	tests := map[string]struct {
		args    []string
		wantErr bool
	}{
		"ready":         {args: []string{"-url", ready.URL + "/api/readyz"}},
		"not ready":     {args: []string{"-url", unready.URL + "/api/readyz"}, wantErr: true},
		"unreachable":   {args: []string{"-url", "http://127.0.0.1:1/api/readyz"}, wantErr: true},
		"stray operand": {args: []string{"-url", ready.URL, "extra"}, wantErr: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			err := healthcheck(tc.args)
			if (err != nil) != tc.wantErr {
				t.Fatalf("healthcheck(%q) = %v, want error %t", tc.args, err, tc.wantErr)
			}
		})
	}
	for address, wantErr := range map[string]bool{ready.Listener.Addr().String(): false, unready.Listener.Addr().String(): true, "8080": true} {
		t.Setenv("EMAILAUTHN_LISTEN", address)
		if err := healthcheck(nil); (err != nil) != wantErr {
			t.Errorf("healthcheck with EMAILAUTHN_LISTEN=%s = %v, want error %t", address, err, wantErr)
		}
	}
}

func TestLocalAddress(t *testing.T) {
	tests := map[string]struct {
		want    string
		wantErr bool
	}{
		":8080":           {want: "127.0.0.1:8080"},
		"0.0.0.0:8080":    {want: "127.0.0.1:8080"},
		"[::]:8080":       {want: "127.0.0.1:8080"},
		"127.0.0.1:8080":  {want: "127.0.0.1:8080"},
		"192.0.2.10:8080": {want: "192.0.2.10:8080"},
		"[::1]:8080":      {want: "[::1]:8080"},
		"emailauthn:8080": {want: "emailauthn:8080"},
		"8080":            {wantErr: true},
	}
	for listen, tc := range tests {
		t.Run(listen, func(t *testing.T) {
			if got, err := localAddress(listen); got != tc.want || (err != nil) != tc.wantErr {
				t.Fatalf("localAddress = %q (%v), want %q", got, err, tc.want)
			}
		})
	}
}
