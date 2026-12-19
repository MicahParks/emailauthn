//go:build containers

package password

import (
	"context"
	"net/http"
	"testing"
)

const rangeStub = "http://127.0.0.1:3613"

func TestBreachedAgainstRangeServer(t *testing.T) {
	b := &Breach{Client: &http.Client{}, URL: rangeStub}
	tests := map[string]struct {
		password string
		want     bool
		wantErr  bool
	}{
		"listed":                  {"hunter2 hunter2 hunter2", true, false},
		"listed, typed fullwidth": {"ｈｕｎｔｅｒ２ ｈｕｎｔｅｒ２ ｈｕｎｔｅｒ２", true, false},
		"range without it":        {"tangerine orbit ladder", false, false},
		"range the server lacks":  {"a password whose range is not served", false, true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := b.Breached(context.Background(), tc.password)
			if (err != nil) != tc.wantErr || got != tc.want {
				t.Fatalf("Breached = %v, %v; want %v, error %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
	resp, err := http.Get(rangeStub + "/range/BB085")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("the stub answered %s without Add-Padding; it must refuse", resp.Status)
	}
}
