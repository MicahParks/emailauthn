//go:build integration

package postgres

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"
)

type Migration = migration

func SQLMigration(version int, sql string) Migration {
	return migration{version: version, description: sql, apply: func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql)
		return err
	}}
}

func MigrateWith(ctx context.Context, l *slog.Logger, db *DB, schema string, migrations []Migration) error {
	return migrate(ctx, l, db.pool, schema, migrations)
}

func Exec(ctx context.Context, db *DB, sql string, args ...any) error {
	_, err := db.pool.Exec(ctx, sql, args...)
	return err
}

func Strings(ctx context.Context, db *DB, sql string, args ...any) ([]string, error) {
	rows, err := db.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func Catalog(ctx context.Context, db *DB) ([]string, error) {
	return Strings(ctx, db, `
SELECT 'table ' || table_name
FROM information_schema.tables WHERE table_schema = 'public'
UNION ALL
SELECT 'column ' || table_name || '.' || column_name || ' ' || udt_name || COALESCE('(' || character_maximum_length || ')', '') || ' nullable=' || is_nullable || ' default=' || COALESCE(column_default, '')
FROM information_schema.columns WHERE table_schema = 'public'
UNION ALL
SELECT 'constraint ' || conrelid::regclass || ' ' || conname || ' ' || pg_get_constraintdef(oid)
FROM pg_constraint WHERE connamespace = 'public'::regnamespace
UNION ALL
SELECT 'index ' || indexdef
FROM pg_indexes WHERE schemaname = 'public'
UNION ALL
SELECT 'enum ' || t.typname || ' ' || string_agg(e.enumlabel, ',' ORDER BY e.enumsortorder)
FROM pg_type t JOIN pg_enum e ON e.enumtypid = t.oid WHERE t.typnamespace = 'public'::regnamespace GROUP BY t.typname
UNION ALL
SELECT 'schema version ' || version
FROM schema_version
ORDER BY 1`)
}
