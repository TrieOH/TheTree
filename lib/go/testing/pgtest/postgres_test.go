package pgtest_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
	"uuid"

	"lib/testing/pgtest"

	"github.com/jackc/pgx/v5"
)

// folder has two migrations: a table of notes, and a column for it.
func folder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, sql := range map[string]string{
		"001_notes.sql":  "-- +goose Up\nCREATE TABLE notes (id SERIAL PRIMARY KEY, text TEXT, created_at TIMESTAMPTZ NOT NULL DEFAULT now());\n-- +goose Down\nDROP TABLE notes;\n",
		"002_pinned.sql": "-- +goose Up\nALTER TABLE notes ADD COLUMN pinned BOOLEAN NOT NULL DEFAULT false;\n-- +goose Down\nALTER TABLE notes DROP COLUMN pinned;\n",
	} {
		err := os.WriteFile(filepath.Join(dir, name), []byte(sql), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestEachTestHasItsOwnDatabase(t *testing.T) {
	migrations := folder(t)
	for _, name := range []string{"a", "b", "c", "d"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := pgtest.Start(t).Migrated(t, migrations)
			db.Exec(t, `INSERT INTO notes (text) VALUES ($1)`, name)
			if got := db.All[string](t, `SELECT text FROM notes`); !slices.Equal(got, []string{name}) {
				t.Errorf("it has %q, want only its own note", got)
			}
		})
	}
}

func TestMigrationsRunOnce(t *testing.T) {
	pg, migrations := pgtest.Start(t), folder(t)
	const when = `SELECT max(tstamp) FROM goose_db_version`
	first := pg.Migrated(t, migrations).One[time.Time](t, when)
	second := pg.Migrated(t, migrations).One[time.Time](t, when)
	if !first.Equal(second) {
		t.Errorf("they ran at %s, and again at %s", first, second)
	}
}

func TestADatabaseIsGoneAfterItsTest(t *testing.T) {
	pg := pgtest.Start(t)
	var name string
	t.Run("one", func(t *testing.T) { name = pg.Empty(t).Name })
	if pg.Empty(t).Count(t, "pg_database WHERE datname = $1", name) != 0 {
		t.Errorf("%s is still there", name)
	}
}

func TestURLLeadsToTheTestsDatabase(t *testing.T) {
	db := pgtest.Start(t).Empty(t)
	conn, err := pgx.Connect(t.Context(), db.URL())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(t.Context()) }()
	if got := conn.Config().Database; got != db.Name || got != db.One[string](t, `SELECT current_database()::text`) {
		t.Errorf("it leads to %s, want %s", got, db.Name)
	}
}

func TestMigrateToGoesUpAndDown(t *testing.T) {
	db, migrations := pgtest.Start(t).Empty(t), folder(t)
	pinned := func() bool {
		return db.Count(t, "information_schema.columns WHERE table_name = 'notes' AND column_name = 'pinned'") == 1
	}
	db.MigrateTo(t, migrations, 1)
	db.Exec(t, `INSERT INTO notes (text) VALUES ('old')`)
	if pinned() {
		t.Error("it went past version 1")
	}
	db.Migrate(t, migrations)
	if !pinned() || db.Count(t, "notes WHERE NOT pinned") != 1 {
		t.Error("the old note didn't get the new column")
	}
	db.MigrateTo(t, migrations, 1)
	if pinned() {
		t.Error("it didn't go back to version 1")
	}
}

func TestCopyHasTheSameDataAndGoesItsOwnWay(t *testing.T) {
	db := pgtest.Start(t).Migrated(t, folder(t))
	db.Exec(t, `INSERT INTO notes (text) VALUES ('both')`)
	other := db.Copy(t)
	other.Exec(t, `INSERT INTO notes (text) VALUES ('copy')`)
	if a, b := db.Count(t, "notes"), other.Count(t, "notes"); a != 1 || b != 2 {
		t.Errorf("%d and %d notes, want 1 and 2", a, b)
	}
}

func TestCleanEmptiesATable(t *testing.T) {
	db := pgtest.Start(t).Migrated(t, folder(t))
	if n := db.Exec(t, `INSERT INTO notes (text) VALUES ('a'), ('b')`); n != 2 {
		t.Errorf("it says it wrote %d rows, want 2", n)
	}
	db.Clean(t, "notes")
	db.Exec(t, `INSERT INTO notes (text) VALUES ('c')`)
	if id := db.One[int](t, `SELECT id FROM notes`); id != 1 {
		t.Errorf("the first note after Clean is %d, want 1", id)
	}
}

func TestStillNames(t *testing.T) {
	db := pgtest.Start(t).Migrated(t, folder(t))
	db.Exec(t, `CREATE TABLE people (id UUID, friend UUID, more JSONB)`)
	ana, leo := uuid.New(), uuid.New()
	db.Exec(t, `INSERT INTO people VALUES ($1, NULL, NULL), ($2, $1, jsonb_build_object('boss', $1::uuid))`, ana, leo)
	db.Exec(t, `INSERT INTO notes (text) VALUES ('of ' || $1::text), ('about ' || $1::text), ('of nobody')`, ana)

	for name, c := range map[string]struct {
		id     uuid.UUID
		except []string
		want   map[string]int
	}{
		"everywhere":         {ana, nil, map[string]int{"people.id": 1, "people.friend": 1, "people.more": 1, "notes.text": 2}},
		"but in one table":   {ana, []string{"notes"}, map[string]int{"people.id": 1, "people.friend": 1, "people.more": 1}},
		"only their own row": {leo, nil, map[string]int{"people.id": 1}},
		"nobody":             {uuid.New(), nil, map[string]int{}},
	} {
		if got := db.StillNames(t, c.id, c.except...); !maps.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}

	// A table that was renamed would otherwise stay left out in the test forever.
	tb := &failure{}
	func() {
		defer func() { _ = recover() }()
		db.StillNames(tb, ana, "nots")
	}()
	if !tb.failed {
		t.Error("it left out a table that doesn't exist")
	}
}

func TestSetTimeMovesNowForTheWholeDatabase(t *testing.T) {
	db := pgtest.Start(t).Migrated(t, folder(t))
	hooked := db.Hook(t, func(string) error { return nil })
	_, err := hooked.Exec(t.Context(), `SELECT 1`) // it has a connection already
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, now := range []time.Time{start, start.Add(-time.Hour), start.Add(time.Hour)} {
		db.SetTime(t, now)
		var stamped time.Time
		err := hooked.QueryRow(t.Context(), `INSERT INTO notes (text) VALUES ('a') RETURNING created_at`).Scan(&stamped)
		if err != nil {
			t.Fatal(err)
		}
		if got := db.One[time.Time](t, `SELECT NOW()`); !got.Equal(now) || !stamped.Equal(now) {
			t.Errorf("NOW() is %v and the default %v, want %v", got, stamped, now)
		}
	}
}

const neverChanges = `CREATE FUNCTION never() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'it never changes'; END $$;
	CREATE TRIGGER never BEFORE UPDATE ON notes FOR EACH ROW EXECUTE FUNCTION never()`

func TestTimePassesForWhatNeverChangesToo(t *testing.T) {
	db := pgtest.Start(t).Migrated(t, folder(t))
	db.Exec(t, `INSERT INTO notes (text) VALUES ('a')`)
	db.Exec(t, neverChanges)
	before := db.One[time.Time](t, `SELECT created_at FROM notes`)

	db.TimePasses(t, 31*24*time.Hour)
	if got := db.One[time.Time](t, `SELECT created_at FROM notes`); !got.Equal(before.Add(-31 * 24 * time.Hour)) {
		t.Errorf("it's from %s, and was from %s", got, before)
	}
	db.Refuses(t, `UPDATE notes SET text = 'b'`) // the trigger is back
}

func TestRefuses(t *testing.T) {
	db := pgtest.Start(t).Migrated(t, folder(t))
	db.Exec(t, `INSERT INTO notes (text) VALUES ('a')`)
	db.Exec(t, neverChanges)
	db.Refuses(t, `UPDATE notes SET text = 'b'`, `INSERT INTO notes (id) VALUES (1)`, `INSERT INTO notes (pinned) VALUES (NULL)`)

	for name, sql := range map[string]string{
		"it's allowed":  `INSERT INTO notes (text) VALUES ('b')`,
		"it has a typo": `UPDATE nots SET text = 'b'`,
		"nothing to do": `UPDATE notes SET text = 'b' WHERE id = 99`,
	} {
		tb := &failure{}
		func() {
			defer func() { _ = recover() }()
			db.Refuses(tb, sql)
		}()
		if !tb.failed {
			t.Errorf("%s: the check passed", name)
		}
	}
}

// failure stops where a test would fail.
type failure struct{ failed bool }

func (*failure) Helper() {}

func (f *failure) Fatalf(string, ...any) { f.failed = true; panic(f) }
