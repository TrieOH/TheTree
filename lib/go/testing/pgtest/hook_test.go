package pgtest_test

import (
	"errors"
	"testing"

	"lib/testing/pgtest"

	"github.com/jackc/pgx/v5"
)

func TestHookSeesAndFailsQueries(t *testing.T) {
	down := errors.New("connection reset")
	var seen []string
	var fail string
	db := pgtest.Start(t).Migrated(t, folder(t))
	pool := db.Hook(t, func(sql string) error {
		seen = append(seen, sql)
		if sql == fail {
			return down
		}
		return nil
	})
	const insert = `INSERT INTO notes (text) VALUES ('a')`

	// A query that fails in a transaction leaves it able to roll back.
	fail = insert
	err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), insert)
		return err
	})
	if !errors.Is(err, down) {
		t.Fatalf("got %v, want %v", err, down)
	}
	batch := &pgx.Batch{}
	batch.Queue(`SELECT 1`)
	batch.Queue(insert)
	err = pool.SendBatch(t.Context(), batch).Close()
	if !errors.Is(err, down) {
		t.Fatalf("batch: got %v, want %v", err, down)
	}

	fail = ""
	_, err = pool.Exec(t.Context(), insert)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	err = pool.QueryRow(t.Context(), `SELECT count(*) FROM notes`).Scan(&n)
	if err != nil || n != 1 {
		t.Fatalf("%d notes, %v; want only the insert that didn't fail", n, err)
	}
	want := []string{"begin", insert, "rollback", `SELECT 1`, insert, insert, `SELECT count(*) FROM notes`}
	if len(seen) != len(want) {
		t.Fatalf("saw %q, want %q", seen, want)
	}
	for i := range want {
		if seen[i] != want[i] {
			t.Errorf("query %d is %q, want %q", i, seen[i], want[i])
		}
	}
}
