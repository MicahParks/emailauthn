package password

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func sha1Hex(s string) string {
	sum := sha1.Sum([]byte(s))
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

func TestBreached(t *testing.T) {
	breachedDigest := sha1Hex("hunter2 hunter2 hunter2")
	paddedDigest := sha1Hex("padded only, never seen")
	ranges := map[string]string{
		breachedDigest[:5]: fmt.Sprintf("0018A45C4D1DEF81644B54AB7F969B88D65:1\r\n%s:42\r\n00D4F6E8FA6EECAD2A3AA415EEC418D38EC:0\r\n", breachedDigest[5:]),
		paddedDigest[:5]:   fmt.Sprintf("%s:0\r\n0018A45C4D1DEF81644B54AB7F969B88D65:3\r\n", strings.ToLower(paddedDigest[5:])),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Add-Padding") != "true" {
			http.Error(w, "no padding requested", http.StatusBadRequest)
			return
		}
		prefix, ok := strings.CutPrefix(r.URL.Path, "/range/")
		body, known := ranges[prefix]
		if !ok || len(prefix) != 5 || !known {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	b := &Breach{Client: srv.Client(), URL: srv.URL + "/"}
	tests := map[string]struct {
		password string
		want     bool
		wantErr  bool
	}{
		"listed":                 {"hunter2 hunter2 hunter2", true, false},
		"listed after NFKC":      {"ｈｕｎｔｅｒ２ ｈｕｎｔｅｒ２ ｈｕｎｔｅｒ２", true, false},
		"padding line, count 0":  {"padded only, never seen", false, false},
		"prefix the API refuses": {"a range this stub does not hold", false, true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := b.Breached(context.Background(), tc.password)
			if (err != nil) != tc.wantErr || got != tc.want {
				t.Fatalf("Breached = %v, %v; want %v, error %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
