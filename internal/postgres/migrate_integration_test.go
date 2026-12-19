//go:build integration

package postgres_test

import (
	"context"
	"log/slog"
	"os"
	"slices"
	"testing"

	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
)

func TestMigrate(t *testing.T) {
	ctx := context.Background()
	l := slog.New(slog.DiscardHandler)
	schema := func(version string, tables ...string) string {
		s := "CREATE TABLE schema_version (id BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (id), version INT NOT NULL, updated TIMESTAMPTZ NOT NULL DEFAULT now()); INSERT INTO schema_version (version) VALUES (" + version + ");"
		for _, table := range tables {
			s += " CREATE TABLE " + table + " (id INT);"
		}
		return s
	}
	one := postgres.SQLMigration(1, "CREATE TABLE one (id INT)")
	two := postgres.SQLMigration(2, "CREATE TABLE two (id INT)")
	broken := postgres.SQLMigration(2, "SELECT nonsense")
	tests := map[string]struct {
		before      string
		migrations  []postgres.Migration
		wantErr     bool
		wantVersion string
		wantTables  []string
	}{
		"loads the schema into an empty database": {migrations: []postgres.Migration{one, two}, wantVersion: "2", wantTables: []string{"one", "schema_version", "two"}},
		"applies what is pending":                 {before: schema("0"), migrations: []postgres.Migration{one, two}, wantVersion: "2", wantTables: []string{"one", "schema_version", "two"}},
		"skips what is applied":                   {before: schema("1", "one"), migrations: []postgres.Migration{one, two}, wantVersion: "2", wantTables: []string{"one", "schema_version", "two"}},
		"refuses a newer database":                {before: schema("2", "one", "two"), migrations: []postgres.Migration{one}, wantErr: true, wantVersion: "2", wantTables: []string{"one", "schema_version", "two"}},
		"rolls back a failure":                    {before: schema("0"), migrations: []postgres.Migration{one, broken}, wantErr: true, wantVersion: "0", wantTables: []string{"schema_version"}},
		"refuses a gap":                           {before: schema("0"), migrations: []postgres.Migration{two}, wantErr: true, wantVersion: "0", wantTables: []string{"schema_version"}},
		"refuses tables without schema_version":   {before: "CREATE TABLE stray (id INT)", migrations: []postgres.Migration{one}, wantErr: true, wantTables: []string{"stray"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			db := postgrestest.Empty(t)
			if tc.before != "" {
				if err := postgres.Exec(ctx, db, tc.before); err != nil {
					t.Fatalf("before: %v", err)
				}
			}
			err := postgres.MigrateWith(ctx, l, db, schema("2", "one", "two"), tc.migrations)
			if (err != nil) != tc.wantErr {
				t.Fatalf("migrate error = %v, wantErr %v", err, tc.wantErr)
			}
			tables, err := postgres.Strings(ctx, db, "SELECT table_name::text FROM information_schema.tables WHERE table_schema = 'public' ORDER BY 1")
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(tables, tc.wantTables) {
				t.Fatalf("tables = %v, want %v", tables, tc.wantTables)
			}
			if tc.wantVersion == "" {
				return
			}
			version, err := postgres.Strings(ctx, db, "SELECT version::text FROM schema_version")
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(version, []string{tc.wantVersion}) {
				t.Fatalf("schema version = %v, want %s", version, tc.wantVersion)
			}
		})
	}
}

func TestMigrationsReachSchema(t *testing.T) {
	path := os.Getenv("EMAILAUTHN_BASELINE_SCHEMA")
	if path == "" {
		t.Skip("EMAILAUTHN_BASELINE_SCHEMA names the released schema.sql; `just check-schema` sets it")
	}
	baseline, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	upgraded := postgrestest.Empty(t)
	if err := postgres.Exec(ctx, upgraded, string(baseline)); err != nil {
		t.Fatalf("load the released schema: %v", err)
	}
	if err := upgraded.Migrate(ctx, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("migrate the released schema: %v", err)
	}
	got, err := postgres.Catalog(ctx, upgraded)
	if err != nil {
		t.Fatal(err)
	}
	want, err := postgres.Catalog(ctx, postgrestest.New(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range want {
		if !slices.Contains(got, line) {
			t.Errorf("schema.sql has what the migrations do not produce: %s", line)
		}
	}
	for _, line := range got {
		if !slices.Contains(want, line) {
			t.Errorf("the migrations leave what schema.sql does not have: %s", line)
		}
	}
}
