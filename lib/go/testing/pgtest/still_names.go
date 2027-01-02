package pgtest

import (
	"slices"
	"uuid"

	"github.com/jackc/pgx/v5"
)

// StillNames is where the database has an ID, and in how many rows: nowhere, once
// what it's of is erased. A text or a JSON with the ID inside counts too. Leave
// out the tables that may keep it:
//
//	left := db.StillNames(t, user.ID, "audit_log") // map[bans.actor_id:1]
func (db *Database) StillNames(tb TB, id uuid.UUID, except ...string) map[string]int {
	tb.Helper()
	tables := db.All[string](tb, `SELECT table_name::text FROM information_schema.tables
		WHERE table_schema = 'public' AND table_type = 'BASE TABLE'`)
	for _, table := range except {
		if !slices.Contains(tables, table) {
			tb.Fatalf("pgtest: there's no table %s to leave out", table)
		}
	}
	found := map[string]int{}
	for _, table := range tables {
		if slices.Contains(except, table) {
			continue
		}
		columns := db.All[string](tb, `SELECT field.key FROM `+pgx.Identifier{table}.Sanitize()+` AS a_row,
			jsonb_each_text(to_jsonb(a_row)) AS field WHERE strpos(field.value, $1) > 0`, id.String())
		for _, column := range columns {
			found[table+"."+column]++
		}
	}
	return found
}
