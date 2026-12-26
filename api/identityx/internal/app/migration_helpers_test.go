package app_test

import (
	"database/sql"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
)

func mustQueryUUID(t *testing.T, pool *pgxpool.Pool, query string, args ...any) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(t.Context(), query, args...).Scan(&id)
	if err != nil {
		t.Fatalf("query uuid (%s): %v", query, err)
	}
	return id
}

// openIsolatedDB creates a throwaway database on the testdb Postgres instance
// so migration up/down tests do not touch the shared schema or goose_db_version.
func openIsolatedDB(t *testing.T, adminPool *pgxpool.Pool) (*pgxpool.Pool, *sql.DB) {
	t.Helper()
	ctx := t.Context()
	dbName := "mig_" + strings.ReplaceAll(uuid.New().String(), "-", "")[:12]

	_, err := adminPool.Exec(ctx, "CREATE DATABASE "+dbName)
	if err != nil {
		t.Fatalf("create temp db %s: %v", dbName, err)
	}

	cfg := adminPool.Config().Copy()
	cfg.ConnConfig.Database = dbName
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		_, _ = adminPool.Exec(ctx, "DROP DATABASE IF EXISTS "+dbName+" WITH (FORCE)")
		t.Fatalf("connect temp db %s: %v", dbName, err)
	}
	sqlDB := stdlib.OpenDBFromPool(pool)

	t.Cleanup(func() {
		_ = sqlDB.Close()
		pool.Close()
		_, _ = adminPool.Exec(t.Context(), "DROP DATABASE IF EXISTS "+dbName+" WITH (FORCE)")
	})
	return pool, sqlDB
}

func mustExec(t *testing.T, pool *pgxpool.Pool, query string, args ...any) {
	t.Helper()
	_, err := pool.Exec(t.Context(), query, args...)
	if err != nil {
		t.Fatalf("exec (%s): %v", query, err)
	}
}

func execErr(t *testing.T, pool *pgxpool.Pool, query string, args ...any) error {
	t.Helper()
	_, err := pool.Exec(t.Context(), query, args...)
	return err
}
