//go:build integration

package postgrestest

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

// Hold runs fn in a transaction and returns with it open; commit commits it.
func Hold(t *testing.T, db *postgres.DB, fn func(q *sqlc.Queries) error) (commit func()) {
	t.Helper()
	ran := make(chan struct{})
	release := make(chan struct{})
	ended := make(chan error, 1)
	go func() {
		ended <- db.Tx(context.Background(), func(q *sqlc.Queries) error {
			if err := fn(q); err != nil {
				return err
			}
			close(ran)
			<-release
			return nil
		})
	}()
	select {
	case <-ran:
	case err := <-ended:
		t.Fatalf("the held transaction: %v", err)
	}
	commit = sync.OnceFunc(func() {
		close(release)
		if err := <-ended; err != nil {
			t.Errorf("commit the held transaction: %v", err)
		}
	})
	t.Cleanup(commit)
	return commit
}

// Blocked runs fn and returns once it waits for a lock another transaction
// holds; result waits for what fn returned.
func Blocked(t *testing.T, db *postgres.DB, fn func() error) (result func() error) {
	t.Helper()
	returned := make(chan error, 1)
	go func() { returned <- fn() }()
	for deadline := time.Now().Add(10 * time.Second); ; {
		waiting, err := postgres.Strings(context.Background(), db, "SELECT pid::TEXT FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'")
		if err != nil {
			t.Fatal(err)
		}
		if len(waiting) > 0 {
			return func() error { return <-returned }
		}
		select {
		case err := <-returned:
			t.Fatalf("returned %v without waiting for the open transaction", err)
		case <-time.After(10 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatal("neither returned nor waited for the open transaction")
		}
	}
}
