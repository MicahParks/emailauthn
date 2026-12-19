//go:build integration

package janitor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
)

func TestSweepPrunesSecurityEventsInBatches(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	tests := map[string]struct {
		days     int
		retained int
		old      int
		recent   int
		failAt   int
	}{
		"under one batch":       {days: 30, retained: 30, old: 500, recent: 100},
		"exactly one batch":     {days: 30, retained: 30, old: securityEventBatch, recent: 100},
		"past two batches":      {days: 30, retained: 30, old: 2*securityEventBatch + 500, recent: 300},
		"the default retention": {retained: LogKeepDays, old: securityEventBatch + 1, recent: 100},
		"a failed second batch": {days: 30, retained: 30, old: securityEventBatch + 500, recent: 100, failAt: securityEventBatch + 1},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			db := postgrestest.New(t)
			before := now.AddDate(0, 0, -tc.retained)
			if err := postgres.Exec(ctx, db, `
INSERT INTO security_event (type, outcome, source, actor_kind, created_at)
SELECT 'sign_in.failed', 'failure', 'api', 'anonymous', $1::TIMESTAMPTZ + g * INTERVAL '1 second'
FROM generate_series(-$2::INT, $3::INT - 1) AS g`, before, tc.old, tc.recent); err != nil {
				t.Fatal(err)
			}
			if tc.failAt > 0 {
				for _, sql := range []string{
					`CREATE FUNCTION refuse_poison() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.actor_label = 'poison' THEN
        RAISE EXCEPTION 'refused';
    END IF;
    RETURN OLD;
END $$`,
					`CREATE TRIGGER refuse_poison BEFORE DELETE ON security_event FOR EACH ROW EXECUTE FUNCTION refuse_poison()`,
				} {
					if err := postgres.Exec(ctx, db, sql); err != nil {
						t.Fatal(err)
					}
				}
				if err := postgres.Exec(ctx, db, `UPDATE security_event SET actor_label = 'poison' WHERE created_at = $1::TIMESTAMPTZ + $2::INT * INTERVAL '1 second'`, before, tc.failAt-1-tc.old); err != nil {
					t.Fatal(err)
				}
			}

			var logs bytes.Buffer
			l := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
			clock := func() time.Time { return now }
			j := &Janitor{
				Logger:                     l,
				DB:                         db,
				Identities:                 identity.New(identity.Options{Logger: l, DB: db, Now: clock}),
				Now:                        clock,
				SecurityEventRetentionDays: tc.days,
			}
			j.Sweep(ctx)

			var pruned int64
			failed := ""
			for line := range bytes.Lines(logs.Bytes()) {
				var record struct {
					Step  string `json:"step"`
					Rows  int64  `json:"rows"`
					Error string `json:"error"`
				}
				if err := json.Unmarshal(line, &record); err != nil {
					t.Fatal(err)
				}
				if record.Step != "security events" {
					continue
				}
				pruned, failed = record.Rows, record.Error
			}
			wantPruned, wantOld := int64(tc.old), 0
			if tc.failAt > 0 {
				wantPruned, wantOld = securityEventBatch, tc.old-securityEventBatch
			}
			if pruned != wantPruned || (failed != "") != (tc.failAt > 0) {
				t.Fatalf("pruned %d rows with error %q, want %d rows and an error only for a failed batch", pruned, failed, wantPruned)
			}
			left, err := postgres.Strings(ctx, db, `
SELECT format('%s old, %s recent', count(*) FILTER (WHERE created_at < $1), count(*) FILTER (WHERE created_at >= $1))
FROM security_event`, before)
			if err != nil {
				t.Fatal(err)
			}
			if want := fmt.Sprintf("%d old, %d recent", wantOld, tc.recent); len(left) != 1 || left[0] != want {
				t.Fatalf("left %v, want %s", left, want)
			}
		})
	}
}
