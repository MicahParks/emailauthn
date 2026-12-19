//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
)

func TestAcquireTimeout(t *testing.T) {
	ctx := context.Background()
	defer postgres.UseAcquireTimeout(200 * time.Millisecond)()
	_, url := postgrestest.EmptyAt(t)
	db, err := postgres.Open(ctx, url, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	held, release, done := make(chan struct{}), make(chan struct{}), make(chan error)
	go func() {
		done <- db.Tx(ctx, func(*sqlc.Queries) error {
			close(held)
			<-release
			return nil
		})
	}()
	<-held
	start := time.Now()
	err = db.Ping(ctx)
	waited := time.Since(start)
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !errors.Is(err, context.DeadlineExceeded) || waited > 5*time.Second {
		t.Fatalf("waiting on a pool with none free answered %v after %s, want a deadline at the acquire timeout", err, waited)
	}
	if err := db.Ping(ctx); err != nil {
		t.Fatalf("after the connection came back: %v", err)
	}
}

func TestNestedAcquirePanics(t *testing.T) {
	ctx := context.Background()
	db := postgrestest.Empty(t)
	defer func() {
		if recover() == nil {
			t.Fatal("a pool query inside a transaction did not panic")
		}
	}()
	_ = db.Tx(ctx, func(*sqlc.Queries) error {
		return db.Ping(ctx)
	})
}
