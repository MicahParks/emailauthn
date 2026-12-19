package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MicahParks/emailauthn"
)

var migrations []migration

type migration struct {
	version     int
	description string
	apply       func(ctx context.Context, tx pgx.Tx) error
}

const migrationLock int64 = 0x656d61696c

func (db *DB) Migrate(ctx context.Context, l *slog.Logger) error {
	return migrate(ctx, l, db.pool, emailauthn.Schema, migrations)
}

const inspect = "SELECT to_regclass('schema_version') IS NOT NULL, NOT EXISTS (SELECT FROM pg_class WHERE relnamespace = 'public'::regnamespace)"

var errForeign = errors.New("the database has tables but no schema_version table, so it is not one this binary created")

type Schema struct {
	Empty   bool
	Version int
	Latest  int
}

func (db *DB) Schema(ctx context.Context) (Schema, error) {
	schema := Schema{Latest: len(migrations)}
	var versioned bool
	if err := db.pool.QueryRow(ctx, inspect).Scan(&versioned, &schema.Empty); err != nil {
		return Schema{}, fmt.Errorf("inspect the database: %w", err)
	}
	if schema.Empty {
		return schema, nil
	}
	if !versioned {
		return Schema{}, errForeign
	}
	if err := db.pool.QueryRow(ctx, "SELECT version FROM schema_version").Scan(&schema.Version); err != nil {
		return Schema{}, fmt.Errorf("read schema version: %w", err)
	}
	if schema.Version > schema.Latest {
		return Schema{}, newer(schema.Version, schema.Latest)
	}
	return schema, nil
}

func newer(current, latest int) error {
	return fmt.Errorf("database schema version %d is newer than this binary's %d", current, latest)
}

func migrate(ctx context.Context, l *slog.Logger, pool *pgxpool.Pool, schema string, migrations []migration) error {
	for i, m := range migrations {
		if m.version != i+1 {
			return fmt.Errorf("migration %d listed where %d belongs", m.version, i+1)
		}
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin migration transaction: %w", err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", migrationLock); err != nil {
		return fmt.Errorf("lock for migration: %w", err)
	}
	var versioned, empty bool
	if err := tx.QueryRow(ctx, inspect).Scan(&versioned, &empty); err != nil {
		return fmt.Errorf("inspect the database: %w", err)
	}
	if empty {
		if _, err := tx.Exec(ctx, schema); err != nil {
			return fmt.Errorf("load schema into an empty database: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit schema: %w", err)
		}
		l.InfoContext(ctx, "loaded schema into an empty database",
			"version", len(migrations),
		)
		return nil
	}
	if !versioned {
		return errForeign
	}
	var current int
	if err := tx.QueryRow(ctx, "SELECT version FROM schema_version").Scan(&current); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if current > len(migrations) {
		return newer(current, len(migrations))
	}
	for _, m := range migrations[current:] {
		l.InfoContext(ctx, "applying migration",
			"version", m.version,
			"description", m.description,
		)
		if err := m.apply(ctx, tx); err != nil {
			return fmt.Errorf("migration %d (%s): %w", m.version, m.description, err)
		}
	}
	if current < len(migrations) {
		if _, err := tx.Exec(ctx, "UPDATE schema_version SET version = $1, updated = now()", len(migrations)); err != nil {
			return fmt.Errorf("record schema version %d: %w", len(migrations), err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit migrations: %w", err)
	}
	l.InfoContext(ctx, "schema up to date",
		"version", len(migrations),
		"applied", len(migrations)-current,
	)
	return nil
}
