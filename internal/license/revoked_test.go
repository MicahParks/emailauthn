package license

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRevokedScript(t *testing.T) {
	script, err := os.ReadFile("revoked.sh")
	if err != nil {
		t.Fatal(err)
	}
	const (
		first  = "01a28bf1-38e0-78dc-95ce-2cf83374ac53\n"
		second = "01a28bf1-38e0-78dc-95ce-2cf83374ac54\n"
	)
	tests := map[string]struct {
		action       string
		held         string
		store        string
		down         bool
		withoutStore bool
		wantHeld     string
		refused      string
	}{
		"sync a new ID":                   {action: "sync", held: first, store: first + second, wantHeld: first + second},
		"sync the first ID":               {action: "sync", store: first, wantHeld: first},
		"sync none":                       {action: "sync"},
		"sync a list without a held ID":   {action: "sync", held: first + second, store: second, refused: first},
		"sync an empty list over an ID":   {action: "sync", held: first, refused: first},
		"sync what is not a list":         {action: "sync", held: first, store: "<!doctype html>\n", refused: "not a UUIDv7"},
		"sync an uppercase ID":            {action: "sync", store: strings.ToUpper(first), refused: "not a UUIDv7"},
		"sync, no answer":                 {action: "sync", held: first, down: true, refused: "did not answer"},
		"sync, no answer, the override":   {action: "sync", held: first, down: true, withoutStore: true, refused: "did not answer"},
		"check the same IDs":              {action: "check", held: second + first, store: first + second},
		"check none":                      {action: "check"},
		"check a list with a new ID":      {action: "check", held: first, store: first + second, refused: second},
		"check a list without a held ID":  {action: "check", held: first + second, store: first, refused: second},
		"check, no answer":                {action: "check", down: true, refused: "PUBLISH_WITHOUT_STORE=1"},
		"check, no answer, the override":  {action: "check", down: true, withoutStore: true},
		"check, a new ID, the override":   {action: "check", store: first, withoutStore: true, refused: first},
		"check, not a list, the override": {action: "check", store: "<!doctype html>\n", withoutStore: true, refused: "not a UUIDv7"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.down || r.URL.Path != "/api/revoked.txt" {
					http.Error(w, "no store here", http.StatusBadGateway)
					return
				}
				_, _ = w.Write([]byte(tc.store))
			}))
			defer store.Close()
			dir := t.TempDir()
			held := filepath.Join(dir, "revoked.txt")
			for path, content := range map[string]string{filepath.Join(dir, "revoked.sh"): string(script), held: tc.held} {
				if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.CommandContext(t.Context(), "bash", filepath.Join(dir, "revoked.sh"), tc.action, store.URL+"/api")
			cmd.Env = append(os.Environ(), "PUBLISH_WITHOUT_STORE=")
			if tc.withoutStore {
				cmd.Env = append(cmd.Env, "PUBLISH_WITHOUT_STORE=1")
			}
			out, err := cmd.CombinedOutput()
			if (err != nil) != (tc.refused != "") || !strings.Contains(string(out), tc.refused) {
				t.Fatalf("revoked.sh %s: %v, want a refusal naming %q:\n%s", tc.action, err, tc.refused, out)
			}
			want := tc.held
			if tc.action == "sync" && tc.refused == "" {
				want = tc.wantHeld
			}
			if got, err := os.ReadFile(held); err != nil || string(got) != want {
				t.Fatalf("revoked.txt holds %q (%v), want %q", got, err, want)
			}
		})
	}
}
