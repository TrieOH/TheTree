package db_test

import (
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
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
