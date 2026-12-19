//go:build integration

package postgrestest

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/MicahParks/emailauthn/internal/postgres"
)

const defaultURL = "postgres://postgres:password@127.0.0.1:5436/postgres"

func New(t *testing.T) *postgres.DB {
	t.Helper()
	db := Empty(t)
	if err := db.Migrate(context.Background(), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	return db
}

func Empty(t *testing.T) *postgres.DB {
	t.Helper()
	db, _ := EmptyAt(t)
	return db
}

func EmptyAt(t *testing.T) (*postgres.DB, string) {
	t.Helper()
	ctx := context.Background()
	adminURL := os.Getenv("EMAILAUTHN_TEST_DATABASE_URL")
	if adminURL == "" {
		adminURL = defaultURL
	}
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("connect to Postgres at %s (just db): %v", adminURL, err)
	}
	name := "emailauthn_test_" + strings.ReplaceAll(uuid.NewV4().String(), "-", "")
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	parsed, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	parsed.Path = "/" + name
	db, err := postgres.Open(ctx, parsed.String(), 8)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Close()
		if _, err := admin.Exec(ctx, fmt.Sprintf("DROP DATABASE %s WITH (FORCE)", name)); err != nil {
			t.Errorf("drop database: %v", err)
		}
		admin.Close(ctx)
	})
	return db, parsed.String()
}
