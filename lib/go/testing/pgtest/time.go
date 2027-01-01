package pgtest

import "time"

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
