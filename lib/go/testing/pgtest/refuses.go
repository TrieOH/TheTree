package pgtest

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// Refuses checks that the database itself refuses each of these, by a constraint
// or a trigger. An error in the SQL isn't a refusal.
func (db *Database) Refuses(tb TB, sqls ...string) {
	tb.Helper()
	for _, sql := range sqls {
		_, err := db.Pool.Exec(context.Background(), sql)
		if err == nil {
			tb.Fatalf("the database allowed %s", sql)
		}
		refused, ok := errors.AsType[*pgconn.PgError](err)
		if !ok || refused.Code != raised && !strings.HasPrefix(refused.Code, violated) {
			tb.Fatalf("%s: %v", sql, err)
		}
	}
}

const (
	raised   = "P0001" // RAISE EXCEPTION
	violated = "23"    // the codes of every constraint
)
