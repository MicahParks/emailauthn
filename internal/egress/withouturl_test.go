package egress

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func closedAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return address
}

func failedPost(t *testing.T, client *http.Client, target string) error {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, target, strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err == nil {
		resp.Body.Close()
		t.Fatalf("the POST to %s succeeded", target)
	}
	return err
}

func TestWithoutURL(t *testing.T) {
	refused := "http://" + closedAddress(t) + "/hooks/path-secret-4f2a?token=query-secret-9c1e"
	withUserinfo := "http://hook-user:userinfo-secret-77b0@" + closedAddress(t) + "/in?token=query-secret-9c1e"
	release := make(chan struct{})
	stall := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer stall.Close()
	defer close(release)
	stalled := stall.URL + "/hooks/path-secret-4f2a?token=query-secret-9c1e"
	plain := errors.New("the endpoint answered nonsense")
	tests := map[string]struct {
		err       func(t *testing.T) error
		target    string
		want      string
		forbidden []string
	}{
		"connection refused": {
			err:       func(t *testing.T) error { return failedPost(t, http.DefaultClient, refused) },
			target:    refused,
			want:      "connection refused",
			forbidden: []string{"path-secret-4f2a", "query-secret-9c1e", "/hooks/", "http://", "Post "},
		},
		"userinfo in the URL": {
			err:       func(t *testing.T) error { return failedPost(t, http.DefaultClient, withUserinfo) },
			target:    withUserinfo,
			want:      "connection refused",
			forbidden: []string{"hook-user", "userinfo-secret-77b0", "query-secret-9c1e", "http://"},
		},
		"timed out": {
			err: func(t *testing.T) error {
				return failedPost(t, &http.Client{Timeout: 50 * time.Millisecond}, stalled)
			},
			target:    stalled,
			want:      "Client.Timeout exceeded",
			forbidden: []string{"path-secret-4f2a", "query-secret-9c1e", "/hooks/", "http://"},
		},
		"wrapped": {
			err: func(t *testing.T) error {
				return fmt.Errorf("deliver: %w", failedPost(t, http.DefaultClient, refused))
			},
			target:    refused,
			want:      "connection refused",
			forbidden: []string{"path-secret-4f2a", "query-secret-9c1e", "deliver:"},
		},
		"a plain error passes through": {
			err:  func(*testing.T) error { return plain },
			want: plain.Error(),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			err := tc.err(t)
			if tc.target != "" && !strings.Contains(err.Error(), "query-secret-9c1e") && !strings.Contains(err.Error(), "path-secret-4f2a") {
				t.Fatalf("the unredacted error %q does not name the URL, so the test proves nothing", err)
			}
			got := WithoutURL(err).Error()
			if tc.target == "" && got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			if !strings.Contains(got, tc.want) {
				t.Fatalf("got %q, want it to contain %q", got, tc.want)
			}
			if tc.target != "" && strings.Contains(got, tc.target) {
				t.Fatalf("%q holds the URL", got)
			}
			for _, f := range tc.forbidden {
				if strings.Contains(got, f) {
					t.Fatalf("%q holds %q", got, f)
				}
			}
		})
	}
}
