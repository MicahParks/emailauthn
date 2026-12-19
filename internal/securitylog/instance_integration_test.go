//go:build integration

package securitylog_test

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

func TestRecordBoot(t *testing.T) {
	ctx := context.Background()
	db := postgrestest.New(t)
	seen := map[uuid.UUID]bool{}
	boot := func(t *testing.T, version, license, licenseID string, fingerprints map[string]string, unchanged func(name, fingerprint string) bool) map[string]string {
		t.Helper()
		if unchanged == nil {
			unchanged = func(name, fingerprint string) bool { return fingerprints[name] == fingerprint }
		}
		if err := securitylog.RecordBoot(ctx, db, securitylog.Boot{
			Version:      version,
			Fingerprints: fingerprints,
			Unchanged:    unchanged,
			License:      license,
			LicenseID:    licenseID,
		}); err != nil {
			t.Fatal(err)
		}
		events, err := db.ListSecurityEvents(ctx, sqlc.ListSecurityEventsParams{Instance: true, EveryProject: true, RowLimit: 100})
		if err != nil {
			t.Fatal(err)
		}
		written := map[string]string{}
		for _, e := range events {
			if seen[e.ID] {
				continue
			}
			seen[e.ID] = true
			if e.ProjectID != nil || e.ActorKind != "system" || e.ActorID != nil || e.Source != "system" || e.Outcome != "success" {
				t.Fatalf("%s: project %v, actor %s %v, source %s, outcome %s", e.Type, e.ProjectID, e.ActorKind, e.ActorID, e.Source, e.Outcome)
			}
			if _, twice := written[e.Type]; twice {
				t.Fatalf("one boot wrote two %s events", e.Type)
			}
			written[e.Type] = string(e.Detail)
		}
		return written
	}
	expect := func(t *testing.T, got map[string]string, want map[string]string) {
		t.Helper()
		if !slices.Equal(slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want))) {
			t.Fatalf("wrote %v, want %v", got, want)
		}
		for typ, detail := range want {
			var g, w any
			if err := json.Unmarshal([]byte(got[typ]), &g); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(detail), &w); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(g, w) {
				t.Fatalf("%s detail %s, want %s", typ, got[typ], detail)
			}
		}
	}
	state := func(t *testing.T) string {
		t.Helper()
		rows, err := postgres.Strings(ctx, db, "SELECT key || '=' || value FROM instance_state ORDER BY key")
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(rows, "\n")
	}

	first := map[string]string{"EMAILAUTHN_A": "a1", "EMAILAUTHN_B": "b1", "EMAILAUTHN_C": "c1"}

	t.Run("first boot", func(t *testing.T) {
		expect(t, boot(t, "1.0.0", "community", "", first, nil), map[string]string{
			"instance.started": `{"version":"1.0.0"}`,
		})
		want := `config_fingerprint={"EMAILAUTHN_A":"a1","EMAILAUTHN_B":"b1","EMAILAUTHN_C":"c1"}` + "\nlicense_fingerprint=community\nversion=1.0.0"
		if got := state(t); got != want {
			t.Fatalf("instance_state\n%s\nwant\n%s", got, want)
		}
	})

	t.Run("same inputs", func(t *testing.T) {
		expect(t, boot(t, "1.0.0", "community", "", first, nil), map[string]string{
			"instance.started": `{"version":"1.0.0"}`,
		})
	})

	t.Run("new version", func(t *testing.T) {
		expect(t, boot(t, "1.1.0", "community", "", first, nil), map[string]string{
			"instance.started": `{"version":"1.1.0","previous_version":"1.0.0"}`,
		})
		if got := state(t); !strings.Contains(got, "version=1.1.0") {
			t.Fatalf("instance_state\n%s", got)
		}
	})

	second := map[string]string{"EMAILAUTHN_A": "a1", "EMAILAUTHN_B": "b2", "EMAILAUTHN_D": "d1"}

	t.Run("changed settings", func(t *testing.T) {
		expect(t, boot(t, "1.1.0", "community", "", second, nil), map[string]string{
			"instance.started":        `{"version":"1.1.0"}`,
			"instance.config_changed": `{"variables":["EMAILAUTHN_B","EMAILAUTHN_C","EMAILAUTHN_D"]}`,
		})
	})

	t.Run("a new fingerprint of the same value is not a change", func(t *testing.T) {
		resalted := map[string]string{"EMAILAUTHN_A": "a1-resalted", "EMAILAUTHN_B": "b2-resalted", "EMAILAUTHN_D": "d1-resalted"}
		same := func(name, fingerprint string) bool {
			return second[name] == fingerprint || resalted[name] == fingerprint
		}
		expect(t, boot(t, "1.1.0", "community", "", resalted, same), map[string]string{
			"instance.started": `{"version":"1.1.0"}`,
		})
		expect(t, boot(t, "1.1.0", "community", "", second, same), map[string]string{
			"instance.started": `{"version":"1.1.0"}`,
		})
	})

	t.Run("a license key", func(t *testing.T) {
		expect(t, boot(t, "1.1.0", "commercial", "lic_123", second, nil), map[string]string{
			"instance.started": `{"version":"1.1.0"}`,
			"license.changed":  `{"license":"commercial","previous_license":"community","license_id":"lic_123"}`,
		})
		if got := state(t); !strings.Contains(got, "license_fingerprint=commercial:lic_123") {
			t.Fatalf("instance_state\n%s", got)
		}
	})

	t.Run("another key of the same kind", func(t *testing.T) {
		expect(t, boot(t, "1.1.0", "commercial", "lic_456", second, nil), map[string]string{
			"instance.started": `{"version":"1.1.0"}`,
			"license.changed":  `{"license":"commercial","previous_license":"commercial","license_id":"lic_456"}`,
		})
	})

	t.Run("back to a free license", func(t *testing.T) {
		expect(t, boot(t, "1.1.0", "community", "", second, nil), map[string]string{
			"instance.started": `{"version":"1.1.0"}`,
			"license.changed":  `{"license":"community","previous_license":"commercial"}`,
		})
	})

	t.Run("everything at once", func(t *testing.T) {
		expect(t, boot(t, "2.0.0", "trial", "", first, nil), map[string]string{
			"instance.started":        `{"version":"2.0.0","previous_version":"1.1.0"}`,
			"instance.config_changed": `{"variables":["EMAILAUTHN_B","EMAILAUTHN_C","EMAILAUTHN_D"]}`,
			"license.changed":         `{"license":"trial","previous_license":"community"}`,
		})
	})
}
