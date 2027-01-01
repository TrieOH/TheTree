package pgtest

import (
	"context"
	"time"
)

// SetTime makes NOW() give t in the whole database, columns' defaults included,
// until it's set again. Call it with no transaction open.
func (db *Database) SetTime(tb TB, t time.Time) {
	tb.Helper()
	if !db.timed {
		db.timed = true
		db.replaceNow(tb)
	}
	db.Exec(tb, `UPDATE pgtest.time SET now = $1`, t)
}

// replaceNow puts a now() of ours where Postgres looks before its own: a search
// path that names pg_catalog last finds the others first.
func (db *Database) replaceNow(tb TB) {
	tb.Helper()
	db.Exec(tb, `CREATE SCHEMA pgtest`)
	db.Exec(tb, `CREATE TABLE pgtest.time AS SELECT now()`)
	db.Exec(tb, `CREATE FUNCTION pgtest.now() RETURNS timestamptz LANGUAGE sql STABLE AS 'SELECT now FROM pgtest.time'`)
	db.Exec(tb, `ALTER DATABASE `+db.Name+` SET search_path = pgtest, public, pg_catalog`)

	// A column's default already points at Postgres's now().
	for _, alter := range db.All[string](tb, `
		SELECT format('ALTER TABLE %I.%I ALTER COLUMN %I SET DEFAULT pgtest.now()', table_schema, table_name, column_name)
		FROM information_schema.columns WHERE table_schema = 'public' AND column_default = 'now()'`) {
		db.Exec(tb, alter)
	}
	db.reset() // only new connections get the search path
}

// TimePasses makes everything in the database older, as if that long had gone by
// since. Unlike SetTime, code that reads the clock in Go sees it too. What isn't
// a column of its own stays the same, like a date inside of a JSON or a token.
func (db *Database) TimePasses(tb TB, d time.Duration) {
	tb.Helper()
	ctx := context.Background()
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		tb.Fatalf("pgtest: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Without triggers: time also passes for what can't change.
	_, err = tx.Exec(ctx, `SET LOCAL session_replication_role = replica`)
	if err != nil {
		tb.Fatalf("pgtest: %v", err)
	}
	for _, update := range db.All[string](tb, `
		SELECT format('UPDATE %I.%I SET %s', table_schema, table_name,
			string_agg(format('%1$I = %1$I - $1 * INTERVAL ''1 microsecond''', column_name), ', '))
		FROM information_schema.columns JOIN information_schema.tables USING (table_schema, table_name)
		WHERE table_schema = 'public' AND table_type = 'BASE TABLE' AND data_type LIKE 'timestamp%' AND is_generated = 'NEVER'
		GROUP BY table_schema, table_name`) {
		_, err = tx.Exec(ctx, update, d.Microseconds())
		if err != nil {
			tb.Fatalf("%s: %v", update, err)
		}
	}
	err = tx.Commit(ctx)
	if err != nil {
		tb.Fatalf("pgtest: %v", err)
	}
}
